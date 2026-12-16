package plg_handler_qumulo_password

import (
	"crypto/subtle"
	_ "embed"
	"html/template"
	"net/http"
	"strings"

	. "github.com/mickael-kerjean/filestash/server/common"
)

//go:embed page.html
var pageHTML string

var limiter = newLimiter()

// handlePage renders the self-service password form for the logged-in user.
func handlePage(ctx *App, res http.ResponseWriter, req *http.Request) {
	if !enabled() {
		SendErrorResult(res, ErrNotFound)
		return
	}
	res.Header().Set("Content-Type", "text/html; charset=utf-8")
	res.Header().Set("Cache-Control", "no-store")
	username := ctx.Session["username"]
	template.
		Must(template.New("qumulo_password").Parse(Page(pageHTML))).
		Execute(res, struct {
			Username  string
			MinLength int
			BackURL   string
		}{
			Username:  username,
			MinLength: minLength(),
			BackURL:   WithBase("/"),
		})
}

// handleChange performs the verify-then-change flow. It only ever acts on the
// currently logged-in user and never on anyone else.
func handleChange(ctx *App, res http.ResponseWriter, req *http.Request) {
	if !enabled() {
		SendErrorResult(res, ErrNotFound)
		return
	}
	if !isHTTPS(req) {
		SendErrorResult(res, NewError("Password changes must be made over HTTPS", http.StatusForbidden))
		return
	}

	endpoint := apiURL()
	if !strings.HasPrefix(strings.ToLower(endpoint), "https://") {
		// Refuse to send credentials over a non-TLS link to the cluster, and
		// refuse to run at all if the admin has not configured a real URL.
		Log.Error("plg_handler_qumulo_password: api_url must be an https:// URL, got %q", endpoint)
		SendErrorResult(res, NewError("Password change is not configured correctly; contact your administrator", http.StatusServiceUnavailable))
		return
	}

	username := strings.TrimSpace(ctx.Session["username"])
	if username == "" {
		SendErrorResult(res, NewError("Your session has no SMB username; password change is unavailable", http.StatusBadRequest))
		return
	}

	key := clientIP(req) + "|" + username
	if locked, retryAfter := limiter.isLocked(key); locked {
		res.Header().Set("Retry-After", retryAfter)
		Log.Warning("plg_handler_qumulo_password: locked user=%q ip=%s", username, clientIP(req))
		SendErrorResult(res, NewError("Too many attempts. Try again later.", http.StatusTooManyRequests))
		return
	}

	current, _ := ctx.Body["current_password"].(string)
	next, _ := ctx.Body["new_password"].(string)
	confirm, _ := ctx.Body["confirm_password"].(string)

	// Input validation (cheap, local). Do not count these as failed attempts:
	// they are user typos, not credential guesses.
	if current == "" || next == "" {
		SendErrorResult(res, NewError("Please fill in all fields", http.StatusBadRequest))
		return
	}
	if next != confirm {
		SendErrorResult(res, NewError("The new passwords do not match", http.StatusBadRequest))
		return
	}
	if len(next) < minLength() {
		SendErrorResult(res, NewError("The new password is too short", http.StatusBadRequest))
		return
	}
	if subtle.ConstantTimeCompare([]byte(current), []byte(next)) == 1 {
		SendErrorResult(res, NewError("The new password must be different from the current one", http.StatusBadRequest))
		return
	}

	// Re-auth proof: the password typed in must match the one this session
	// logged in with. Constant-time compare to avoid leaking via timing. This
	// is a fast local guard; Qumulo re-verifies authoritatively on login below.
	if sessPw := ctx.Session["password"]; sessPw != "" {
		if subtle.ConstantTimeCompare([]byte(current), []byte(sessPw)) != 1 {
			limiter.fail(key)
			Log.Warning("plg_handler_qumulo_password: current password mismatch user=%q ip=%s", username, clientIP(req))
			SendErrorResult(res, NewError("Your current password is incorrect", http.StatusUnauthorized))
			return
		}
	}

	client := newQumuloClient(endpoint, tlsSkipVerify())

	// Authenticate to Qumulo as the user. This independently verifies the
	// current password and gives us a token scoped to this user only.
	token, err := client.login(ctx.Context, username, current)
	if err != nil {
		if err == errUnauthorized {
			limiter.fail(key)
			Log.Warning("plg_handler_qumulo_password: qumulo rejected credentials user=%q ip=%s", username, clientIP(req))
			SendErrorResult(res, NewError("Your current password is incorrect", http.StatusUnauthorized))
			return
		}
		Log.Error("plg_handler_qumulo_password: qumulo login error user=%q err=%q", username, err.Error())
		SendErrorResult(res, NewError("Could not reach the storage system. Try again later.", http.StatusBadGateway))
		return
	}

	// Confirm this is a local user who is allowed to change their own password.
	// AD-backed accounts report can_change_password=false (passwords live in AD).
	if info, err := client.whoAmI(ctx.Context, token); err == nil && info != nil && !info.CanChangePassword {
		Log.Warning("plg_handler_qumulo_password: account cannot self-change user=%q", username)
		SendErrorResult(res, NewError("Your account's password is managed elsewhere (e.g. Active Directory) and cannot be changed here", http.StatusForbidden))
		return
	}

	if err := client.changePassword(ctx.Context, token, current, next); err != nil {
		if msg := err.Error(); msg != "" && err != errQumulo {
			// Relay Qumulo's own policy message (e.g. "password too weak"),
			// which never contains the password itself.
			SendErrorResult(res, NewError(msg, http.StatusBadRequest))
			return
		}
		Log.Error("plg_handler_qumulo_password: change failed user=%q", username)
		SendErrorResult(res, NewError("The storage system refused the password change", http.StatusBadGateway))
		return
	}

	limiter.success(key)
	Log.Info("plg_handler_qumulo_password: password changed user=%q ip=%s", username, clientIP(req))
	SendSuccessResult(res, "Password changed. Please sign in again with your new password.")
}
