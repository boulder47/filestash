package plg_security_ratelimit

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIsAuthPost(t *testing.T) {
	mk := func(method, path string) *http.Request { return httptest.NewRequest(method, "http://x"+path, nil) }
	if !isAuthPost(mk("POST", "/api/session")) {
		t.Error("user session POST should match")
	}
	if !isAuthPost(mk("POST", "/admin/api/session")) {
		t.Error("admin session POST should match")
	}
	if isAuthPost(mk("GET", "/api/session")) {
		t.Error("GET should not match")
	}
	if isAuthPost(mk("POST", "/api/files/ls")) {
		t.Error("non-session POST should not match")
	}
}

func TestClientIP(t *testing.T) {
	r := httptest.NewRequest("POST", "http://x/api/session", nil)
	r.RemoteAddr = "203.0.113.5:54321"
	if got := clientIP(r); got != "203.0.113.5" {
		t.Errorf("from RemoteAddr = %q, want 203.0.113.5", got)
	}
	r.Header.Set("X-Forwarded-For", "198.51.100.7, 10.0.0.1")
	if got := clientIP(r); got != "198.51.100.7" {
		t.Errorf("from XFF = %q, want 198.51.100.7 (left-most hop)", got)
	}
}

type statusRW struct {
	http.ResponseWriter
	s int
}

func (w statusRW) Status() int { return w.s }

func TestStatusOf(t *testing.T) {
	if statusOf(httptest.NewRecorder()) != http.StatusOK {
		t.Error("a writer without Status() should default to 200")
	}
	if statusOf(statusRW{httptest.NewRecorder(), http.StatusForbidden}) != http.StatusForbidden {
		t.Error("Status() should be read through")
	}
}
