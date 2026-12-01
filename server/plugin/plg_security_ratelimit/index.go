// Package plg_security_ratelimit adds per-IP brute-force protection on the login
// endpoints (SEC-3): after too many failed logins from one client IP, that IP is
// temporarily locked out. This complements Filestash's existing global request
// rate limiter (which is not per-IP) and the authlock kill-switch.
//
// It only acts on failed POSTs to the session endpoints; a successful login
// clears the counter, so ordinary users are never affected. Enabled by default
// with generous limits; tune or disable via features.protection.auth_lockout*.
package plg_security_ratelimit

import (
	"net"
	"net/http"
	"strings"
	"time"

	. "github.com/mickael-kerjean/filestash/server/common"
)

const (
	defaultMaxAttempts    = 10
	defaultLockoutMinutes = 15
)

var lim = newLimiter()

func init() {
	Hooks.Register.Onload(declareConfig)
	Hooks.Register.Middleware(func(next HandlerFunc) HandlerFunc {
		return func(app *App, res http.ResponseWriter, req *http.Request) {
			if !enabled() || !isAuthPost(req) {
				next(app, res, req)
				return
			}
			now := time.Now()
			key := clientIP(req)
			if lim.isLocked(key, now) {
				Log.Warning("plg_security_ratelimit: locked out ip=%s path=%s", key, req.URL.Path)
				SendErrorResult(res, NewError("too many failed login attempts, try again later", http.StatusTooManyRequests))
				return
			}
			next(app, res, req)

			status := statusOf(res)
			switch {
			case status >= 200 && status < 300:
				lim.success(key)
			case status >= 400:
				d := lockout()
				if lim.fail(key, now, d, d, maxAttempts()) {
					Log.Warning("plg_security_ratelimit: ip=%s locked for %s after %d failed logins", key, d, maxAttempts())
				}
			}
			if now.Second()%30 == 0 {
				lim.prune(now)
			}
		}
	})
}

// isAuthPost matches credential POSTs to the user and admin session endpoints.
func isAuthPost(req *http.Request) bool {
	return req.Method == http.MethodPost && strings.HasSuffix(req.URL.Path, "/api/session")
}

func statusOf(res http.ResponseWriter) int {
	if sw, ok := res.(interface{ Status() int }); ok {
		return sw.Status()
	}
	return http.StatusOK
}

// clientIP prefers the left-most X-Forwarded-For hop, else the peer address.
func clientIP(req *http.Request) string {
	if xff := req.Header.Get("X-Forwarded-For"); xff != "" {
		if i := strings.IndexByte(xff, ','); i >= 0 {
			return strings.TrimSpace(xff[:i])
		}
		return strings.TrimSpace(xff)
	}
	if host, _, err := net.SplitHostPort(req.RemoteAddr); err == nil {
		return host
	}
	return req.RemoteAddr
}

func declareConfig() {
	Config.Get("features.protection.auth_lockout").Schema(func(f *FormElement) *FormElement {
		if f == nil {
			f = &FormElement{}
		}
		f.Id, f.Name, f.Type, f.Default = "auth_lockout", "auth_lockout", "boolean", true
		f.Description = "Lock out a client IP after repeated failed logins (brute-force protection)"
		return f
	})
	Config.Get("features.protection.auth_lockout_max").Schema(func(f *FormElement) *FormElement {
		if f == nil {
			f = &FormElement{}
		}
		f.Id, f.Name, f.Type, f.Default = "auth_lockout_max", "auth_lockout_max", "number", defaultMaxAttempts
		f.Description = "Failed logins from one IP before lockout"
		return f
	})
	Config.Get("features.protection.auth_lockout_minutes").Schema(func(f *FormElement) *FormElement {
		if f == nil {
			f = &FormElement{}
		}
		f.Id, f.Name, f.Type, f.Default = "auth_lockout_minutes", "auth_lockout_minutes", "number", defaultLockoutMinutes
		f.Description = "Lockout duration (and failure window) in minutes"
		return f
	})
}

func enabled() bool {
	if b, ok := Config.Get("features.protection.auth_lockout").Interface().(bool); ok {
		return b
	}
	return true // default on
}

func maxAttempts() int {
	if v := Config.Get("features.protection.auth_lockout_max").Int(); v > 0 {
		return v
	}
	return defaultMaxAttempts
}

func lockout() time.Duration {
	m := Config.Get("features.protection.auth_lockout_minutes").Int()
	if m <= 0 {
		m = defaultLockoutMinutes
	}
	return time.Duration(m) * time.Minute
}
