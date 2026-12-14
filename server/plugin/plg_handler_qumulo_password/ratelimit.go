package plg_handler_qumulo_password

import (
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// limiter is a tiny in-memory per-key (IP + username) failure counter used to
// throttle brute-force attempts against the change-password endpoint. A
// successful change clears the key, so a legitimate user is never penalised.
type ratelimiter struct {
	mu      sync.Mutex
	entries map[string]*entry
}

type entry struct {
	count       int
	windowStart time.Time
	lockedUntil time.Time
}

func newLimiter() *ratelimiter {
	return &ratelimiter{entries: make(map[string]*entry)}
}

func (l *ratelimiter) isLocked(key string) (bool, string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.pruneLocked()
	e := l.entries[key]
	if e == nil {
		return false, ""
	}
	if now := time.Now(); e.lockedUntil.After(now) {
		return true, strconv.Itoa(int(time.Until(e.lockedUntil).Seconds()) + 1)
	}
	return false, ""
}

func (l *ratelimiter) fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	window := time.Duration(windowMinutes()) * time.Minute
	e := l.entries[key]
	if e == nil || now.Sub(e.windowStart) > window {
		e = &entry{windowStart: now}
		l.entries[key] = e
	}
	e.count++
	if e.count >= maxAttempts() {
		e.lockedUntil = now.Add(window)
	}
}

func (l *ratelimiter) success(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.entries, key)
}

// pruneLocked drops entries whose window and lockout have both expired. Caller
// must hold the lock.
func (l *ratelimiter) pruneLocked() {
	now := time.Now()
	window := time.Duration(windowMinutes()) * time.Minute
	for k, e := range l.entries {
		if e.lockedUntil.Before(now) && now.Sub(e.windowStart) > window {
			delete(l.entries, k)
		}
	}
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
