package plg_handler_qumulo_password

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExtractMessage(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{`{"description":"password too weak","error_class":"policy"}`, "password too weak"},
		{`{"message":"nope"}`, "nope"},
		{`not json`, ""},
		{`{}`, ""},
	}
	for _, c := range cases {
		if got := extractMessage([]byte(c.in)); got != c.want {
			t.Errorf("extractMessage(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestIsHTTPS(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "http://x/password", nil)
	if isHTTPS(req) {
		t.Error("plain http request reported as https")
	}
	req.Header.Set("X-Forwarded-Proto", "https")
	if !isHTTPS(req) {
		t.Error("X-Forwarded-Proto=https not detected")
	}
	req.Header.Set("X-Forwarded-Proto", "https, http")
	if !isHTTPS(req) {
		t.Error("left-most X-Forwarded-Proto hop should win")
	}
	req.Header.Set("X-Forwarded-Proto", "http")
	if isHTTPS(req) {
		t.Error("X-Forwarded-Proto=http wrongly reported as https")
	}
}

func TestClientIP(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/password", nil)
	req.RemoteAddr = "10.0.0.5:5555"
	if got := clientIP(req); got != "10.0.0.5" {
		t.Errorf("clientIP peer = %q, want 10.0.0.5", got)
	}
	req.Header.Set("X-Forwarded-For", "203.0.113.9, 10.0.0.1")
	if got := clientIP(req); got != "203.0.113.9" {
		t.Errorf("clientIP xff = %q, want 203.0.113.9", got)
	}
}

func TestLimiterLockoutAndReset(t *testing.T) {
	// window/maxAttempts read from config defaults via Config.Get; declare them.
	declareConfig()
	l := newLimiter()
	key := "1.2.3.4|alice"
	max := maxAttempts()
	for i := 0; i < max-1; i++ {
		l.fail(key)
		if locked, _ := l.isLocked(key); locked {
			t.Fatalf("locked too early after %d fails (max=%d)", i+1, max)
		}
	}
	l.fail(key) // reaches max
	if locked, _ := l.isLocked(key); !locked {
		t.Fatalf("expected lockout after %d fails", max)
	}
	// A successful change clears the key.
	l.success(key)
	if locked, _ := l.isLocked(key); locked {
		t.Fatal("success did not clear lockout")
	}
}

func TestQumuloLoginAndChange(t *testing.T) {
	var gotLoginBody, gotChangeBody map[string]string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/v1/session/login"):
			_ = json.NewDecoder(r.Body).Decode(&gotLoginBody)
			if gotLoginBody["password"] != "old-pw" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			json.NewEncoder(w).Encode(map[string]string{"bearer_token": "tok123"})
		case strings.HasSuffix(r.URL.Path, "/v1/session/who-am-i"):
			if r.Header.Get("Authorization") != "Bearer tok123" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			json.NewEncoder(w).Encode(userInfo{Name: "alice", CanChangePassword: true})
		case strings.HasSuffix(r.URL.Path, "/v1/session/change-password"):
			_ = json.NewDecoder(r.Body).Decode(&gotChangeBody)
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := newQumuloClient(srv.URL, true) // self-signed test cert
	ctx := context.Background()

	if _, err := c.login(ctx, "alice", "wrong"); err != errUnauthorized {
		t.Fatalf("login with wrong password: got %v, want errUnauthorized", err)
	}

	token, err := c.login(ctx, "alice", "old-pw")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if token != "tok123" {
		t.Fatalf("token = %q", token)
	}

	info, err := c.whoAmI(ctx, token)
	if err != nil || info == nil || !info.CanChangePassword {
		t.Fatalf("whoAmI: info=%+v err=%v", info, err)
	}

	if err := c.changePassword(ctx, token, "old-pw", "new-pw"); err != nil {
		t.Fatalf("changePassword: %v", err)
	}
	if gotChangeBody["old_password"] != "old-pw" || gotChangeBody["new_password"] != "new-pw" {
		t.Fatalf("change body not forwarded: %+v", gotChangeBody)
	}
}

func TestQumuloChangeRelaysPolicyError(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"description":"password does not meet complexity requirements"}`))
	}))
	defer srv.Close()
	c := newQumuloClient(srv.URL, true)
	err := c.changePassword(context.Background(), "tok", "old", "weak")
	if err == nil || !strings.Contains(err.Error(), "complexity") {
		t.Fatalf("expected relayed policy error, got %v", err)
	}
}
