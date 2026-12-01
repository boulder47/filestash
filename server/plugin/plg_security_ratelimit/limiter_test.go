package plg_security_ratelimit

import (
	"testing"
	"time"
)

func TestLockoutAfterMaxFailures(t *testing.T) {
	l := newLimiter()
	now := time.Now()
	window, lock := 5*time.Minute, 15*time.Minute
	for i := 0; i < 9; i++ {
		if l.fail("ip", now, window, lock, 10) {
			t.Fatalf("locked too early at attempt %d", i+1)
		}
	}
	if l.isLocked("ip", now) {
		t.Fatal("should not be locked before the max")
	}
	if !l.fail("ip", now, window, lock, 10) {
		t.Fatal("the 10th failure should trip a lockout")
	}
	if !l.isLocked("ip", now) {
		t.Fatal("should be locked now")
	}
	if l.isLocked("ip", now.Add(16*time.Minute)) {
		t.Error("lockout should expire after its duration")
	}
}

func TestSuccessResetsCounter(t *testing.T) {
	l := newLimiter()
	now := time.Now()
	for i := 0; i < 5; i++ {
		l.fail("ip", now, time.Minute, time.Minute, 10)
	}
	l.success("ip")
	for i := 0; i < 9; i++ {
		if l.fail("ip", now, time.Minute, time.Minute, 10) {
			t.Fatalf("locked too early after a successful login at attempt %d", i+1)
		}
	}
}

func TestSlidingWindowForgetsOldFailures(t *testing.T) {
	l := newLimiter()
	now := time.Now()
	window := time.Minute
	for i := 0; i < 9; i++ {
		l.fail("ip", now, window, time.Minute, 10)
	}
	if l.fail("ip", now.Add(2*time.Minute), window, time.Minute, 10) {
		t.Error("failures older than the window should be forgotten")
	}
}

func TestKeysAreIsolated(t *testing.T) {
	l := newLimiter()
	now := time.Now()
	for i := 0; i < 10; i++ {
		l.fail("a", now, time.Minute, time.Minute, 10)
	}
	if !l.isLocked("a", now) {
		t.Fatal("a should be locked")
	}
	if l.isLocked("b", now) {
		t.Error("b must be unaffected by a's failures")
	}
}
