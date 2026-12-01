package plg_security_ratelimit

import (
	"sync"
	"time"
)

// limiter tracks failed login attempts per key (client IP) over a sliding
// window and locks a key out once it exceeds maxAttempts. A successful login
// clears the counter. It is the brute-force defense the global request rate
// limiter does not provide.
type limiter struct {
	mu      sync.Mutex
	entries map[string]*entry
}

type entry struct {
	failures    int
	windowStart time.Time
	lockedUntil time.Time
}

func newLimiter() *limiter { return &limiter{entries: map[string]*entry{}} }

func (l *limiter) isLocked(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	e := l.entries[key]
	return e != nil && now.Before(e.lockedUntil)
}

// fail records a failed attempt. It returns true if this attempt tripped a new
// lockout. Failures older than `window` are forgotten (sliding window).
func (l *limiter) fail(key string, now time.Time, window, lockout time.Duration, maxAttempts int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	e := l.entries[key]
	if e == nil {
		e = &entry{windowStart: now}
		l.entries[key] = e
	}
	if now.Sub(e.windowStart) > window {
		e.failures = 0
		e.windowStart = now
	}
	e.failures++
	if maxAttempts > 0 && e.failures >= maxAttempts {
		e.lockedUntil = now.Add(lockout)
		e.failures = 0
		e.windowStart = now
		return true
	}
	return false
}

// success clears a key's failure counter (an active lockout still stands).
func (l *limiter) success(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if e := l.entries[key]; e != nil {
		e.failures = 0
	}
}

// prune drops entries that are neither locked nor carrying failures.
func (l *limiter) prune(now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for k, e := range l.entries {
		if e.failures == 0 && now.After(e.lockedUntil) {
			delete(l.entries, k)
		}
	}
}
