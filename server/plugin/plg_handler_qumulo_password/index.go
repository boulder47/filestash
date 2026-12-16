// Package plg_handler_qumulo_password adds a self-service password-change page
// for SMB users whose accounts are local users on a Qumulo cluster.
//
// The page lets a logged-in Filestash user change their own Qumulo password.
// It is strictly self-service and least-privilege: the plugin never stores or
// uses any admin/service credential. Instead it authenticates to Qumulo *as the
// user* (POST /v1/session/login) with the password they type in, which both
// verifies their current password and yields a short-lived bearer token scoped
// to that user. The change itself goes through POST /v1/session/change-password,
// so a user can only ever change their own password.
//
// Safety properties:
//   - HTTPS only (both the browser -> Filestash hop and Filestash -> Qumulo hop).
//   - Current password is re-verified before any change.
//   - Per-IP + per-user rate limiting on the change endpoint.
//   - No passwords or bearer tokens are ever written to logs or URLs.
//
// Disabled by default. Enable and point it at the cluster from the admin console
// under Configure -> features.qumulo_password.
package plg_handler_qumulo_password

import (
	"net/http"
	"strings"

	. "github.com/mickael-kerjean/filestash/server/common"
	. "github.com/mickael-kerjean/filestash/server/middleware"

	"github.com/gorilla/mux"
)

const (
	defaultAPIURL        = "https://your-qumulo-cluster:8000"
	defaultMaxAttempts   = 5
	defaultWindowMinutes = 15
	defaultMinLength     = 8
)

func init() {
	Hooks.Register.Onload(declareConfig)
	Hooks.Register.HttpEndpoint(func(r *mux.Router) error {
		// The route lives under /api/ on purpose: the Filestash auth cookie is
		// scoped to COOKIE_PATH (/api/), so a path outside it would receive no
		// cookie on a top-level navigation and SessionStart would reject it
		// ("Not authorised"). SessionStart + LoggedInOnly guarantee we have the
		// current user's SMB session, so the page is never reachable anonymously.
		//
		// GET renders the HTML form: no SecureOrigin, because a top-level
		// navigation does not send X-Requested-With and rendering a form is
		// safe. POST performs the state change: it keeps SecureOrigin (the page
		// fetch sends X-Requested-With) plus the re-auth check in the handler.
		pageChain := []Middleware{SessionStart, LoggedInOnly, PluginInjector}
		apiChain := []Middleware{ApiHeaders, SessionStart, LoggedInOnly, SecureOrigin, PluginInjector}
		r.HandleFunc(WithBase("/api/qumulo/password"), NewMiddlewareChain(handlePage, pageChain)).Methods("GET")
		r.HandleFunc(WithBase("/api/qumulo/password"), NewMiddlewareChain(handleChange, apiChain)).Methods("POST")
		return nil
	})
}

func declareConfig() {
	// NOTE: do not set f.Id. In the admin form builder a field carrying an "id"
	// is treated as a hidden toggle-target and is only rendered when a sibling
	// field references it via "target"; setting it makes the whole section
	// render empty. Leaving Id unset makes each field a normal visible input.
	schemaBool := func(key, name, desc string, def bool) {
		Config.Get(key).Schema(func(f *FormElement) *FormElement {
			if f == nil {
				f = &FormElement{}
			}
			f.Name, f.Type, f.Default = name, "boolean", def
			f.Description = desc
			return f
		})
	}
	schemaString := func(key, name, desc string, def string) {
		Config.Get(key).Schema(func(f *FormElement) *FormElement {
			if f == nil {
				f = &FormElement{}
			}
			f.Name, f.Type, f.Default = name, "text", def
			f.Description = desc
			return f
		})
	}
	schemaNumber := func(key, name, desc string, def int) {
		Config.Get(key).Schema(func(f *FormElement) *FormElement {
			if f == nil {
				f = &FormElement{}
			}
			f.Name, f.Type, f.Default = name, "number", def
			f.Description = desc
			return f
		})
	}

	schemaBool("features.qumulo_password.enable", "enable",
		"Self-service Qumulo password-change page at /password (local Qumulo users only)", false)
	schemaString("features.qumulo_password.api_url", "api_url",
		"Base URL of the Qumulo REST API, e.g. https://cluster.example.com:8000 (must be https)", defaultAPIURL)
	schemaBool("features.qumulo_password.tls_skip_verify", "tls_skip_verify",
		"Skip TLS certificate verification when talking to Qumulo (only for a self-signed cluster cert on a trusted network)", false)
	schemaNumber("features.qumulo_password.max_attempts", "max_attempts",
		"Password-change attempts allowed per client before a temporary lockout", defaultMaxAttempts)
	schemaNumber("features.qumulo_password.window_minutes", "window_minutes",
		"Lockout duration and failure window in minutes", defaultWindowMinutes)
	schemaNumber("features.qumulo_password.min_length", "min_length",
		"Minimum length accepted for the new password (Qumulo still enforces its own policy)", defaultMinLength)
}

func enabled() bool {
	return Config.Get("features.qumulo_password.enable").Bool()
}

func apiURL() string {
	u := strings.TrimSpace(Config.Get("features.qumulo_password.api_url").String())
	return strings.TrimRight(u, "/")
}

func tlsSkipVerify() bool {
	return Config.Get("features.qumulo_password.tls_skip_verify").Bool()
}

func maxAttempts() int {
	if n := Config.Get("features.qumulo_password.max_attempts").Int(); n > 0 {
		return n
	}
	return defaultMaxAttempts
}

func windowMinutes() int {
	if n := Config.Get("features.qumulo_password.window_minutes").Int(); n > 0 {
		return n
	}
	return defaultWindowMinutes
}

func minLength() int {
	if n := Config.Get("features.qumulo_password.min_length").Int(); n > 0 {
		return n
	}
	return defaultMinLength
}

// isHTTPS reports whether the inbound request reached us over TLS, either
// directly or via a reverse proxy that terminates TLS and sets
// X-Forwarded-Proto. We refuse to handle password material over plain HTTP.
func isHTTPS(req *http.Request) bool {
	if req.TLS != nil {
		return true
	}
	if proto := req.Header.Get("X-Forwarded-Proto"); proto != "" {
		// X-Forwarded-Proto can be a comma-separated list; the left-most is the
		// original client-facing scheme.
		first := proto
		if i := strings.IndexByte(proto, ','); i >= 0 {
			first = proto[:i]
		}
		return strings.EqualFold(strings.TrimSpace(first), "https")
	}
	return false
}
