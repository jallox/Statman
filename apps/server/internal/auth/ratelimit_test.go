package auth

import (
	"testing"
	"time"
)

func TestLoginLimiterBlocksAfterThreshold(t *testing.T) {
	limiter := newLoginLimiter(2, time.Minute)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	if !limiter.allow("1.2.3.4", now) {
		t.Fatal("first attempt should be allowed")
	}
	if !limiter.allow("1.2.3.4", now) {
		t.Fatal("second attempt should be allowed")
	}
	if limiter.allow("1.2.3.4", now) {
		t.Fatal("third attempt within the window should be blocked")
	}
}

func TestLoginLimiterIsPerKey(t *testing.T) {
	limiter := newLoginLimiter(1, time.Minute)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	if !limiter.allow("1.2.3.4", now) {
		t.Fatal("first IP first attempt should be allowed")
	}
	if limiter.allow("1.2.3.4", now) {
		t.Fatal("first IP second attempt should be blocked")
	}
	if !limiter.allow("5.6.7.8", now) {
		t.Fatal("second IP should have its own budget")
	}
}

func TestLoginLimiterResetsAfterWindow(t *testing.T) {
	limiter := newLoginLimiter(1, time.Minute)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	if !limiter.allow("1.2.3.4", now) {
		t.Fatal("first attempt should be allowed")
	}
	if limiter.allow("1.2.3.4", now.Add(30*time.Second)) {
		t.Fatal("attempt inside the window should still be blocked")
	}
	if !limiter.allow("1.2.3.4", now.Add(61*time.Second)) {
		t.Fatal("attempt after the window should be allowed again")
	}
}

func TestLoginLimiterDisabledWhenAttemptsNotPositive(t *testing.T) {
	limiter := newLoginLimiter(0, time.Minute)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	for i := 0; i < 10; i++ {
		if !limiter.allow("1.2.3.4", now) {
			t.Fatal("a non-positive limit must never block")
		}
	}
}
