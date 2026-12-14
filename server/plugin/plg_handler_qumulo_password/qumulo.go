package plg_handler_qumulo_password

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	. "github.com/mickael-kerjean/filestash/server/common"
)

var (
	// errUnauthorized means Qumulo rejected the supplied credentials (HTTP 401).
	errUnauthorized = errors.New("unauthorized")
	// errQumulo is a generic cluster-side failure with no safe message to relay.
	errQumulo = errors.New("qumulo request failed")
)

type qumuloClient struct {
	baseURL string
	http    *http.Client
}

func newQumuloClient(baseURL string, skipVerify bool) *qumuloClient {
	opts := []HTTPClientOption{}
	if skipVerify {
		opts = append(opts, WithInsecure)
	}
	c := HTTPClient(opts...)
	// Password operations should be quick; keep a tight ceiling so a stuck
	// cluster can't hold the handler open for hours.
	c.Timeout = 20 * time.Second
	return &qumuloClient{baseURL: strings.TrimRight(baseURL, "/"), http: c}
}

type userInfo struct {
	Name              string `json:"name"`
	CanChangePassword bool   `json:"can_change_password"`
}

// login authenticates as the user and returns a bearer token. The password is
// only ever placed in the JSON request body, never in a URL or a log line.
func (c *qumuloClient) login(ctx context.Context, username, password string) (string, error) {
	body := map[string]string{"username": username, "password": password}
	var out struct {
		BearerToken string `json:"bearer_token"`
	}
	if err := c.do(ctx, http.MethodPost, "/v1/session/login", "", body, &out); err != nil {
		return "", err
	}
	if out.BearerToken == "" {
		return "", errQumulo
	}
	return out.BearerToken, nil
}

func (c *qumuloClient) whoAmI(ctx context.Context, token string) (*userInfo, error) {
	var out userInfo
	if err := c.do(ctx, http.MethodGet, "/v1/session/who-am-i", token, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// changePassword changes the logged-in user's own password.
func (c *qumuloClient) changePassword(ctx context.Context, token, oldPassword, newPassword string) error {
	body := map[string]string{"old_password": oldPassword, "new_password": newPassword}
	return c.do(ctx, http.MethodPost, "/v1/session/change-password", token, body, nil)
}

// do performs one JSON request. On a non-2xx it tries to surface Qumulo's own
// human-readable "description" (which is policy text, never the password);
// otherwise it returns a sentinel error.
func (c *qumuloClient) do(ctx context.Context, method, path, token string, in interface{}, out interface{}) error {
	if ctx == nil {
		ctx = context.Background()
	}
	var reader io.Reader
	if in != nil {
		buf, err := json.Marshal(in)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(buf)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	// Cap how much we read so a misbehaving endpoint can't exhaust memory.
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return errUnauthorized
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if msg := extractMessage(raw); msg != "" {
			return NewError(msg, http.StatusBadRequest)
		}
		return errQumulo
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return errQumulo
		}
	}
	return nil
}

// extractMessage pulls a safe, human-readable error string out of a Qumulo
// error body. Qumulo returns {"description": "...", "error_class": "..."}.
func extractMessage(raw []byte) string {
	var e struct {
		Description string `json:"description"`
		Message     string `json:"message"`
	}
	if err := json.Unmarshal(raw, &e); err != nil {
		return ""
	}
	if e.Description != "" {
		return e.Description
	}
	return e.Message
}
