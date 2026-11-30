package auth

import (
	"sync"
	"time"
)

// loginLimiter caps login attempts per key (the client IP) inside a sliding
// window, protecting the login endpoint from credential-stuffing and brute
// force attempts. A limiter with maxAttempts <= 0 never blocks.
type loginLimiter struct {
	maxAttempts int
	window      time.Duration

	mu       sync.Mutex
	attempts map[string][]time.Time
}

func newLoginLimiter(maxAttempts int, window time.Duration) *loginLimiter {
	return &loginLimiter{maxAttempts: maxAttempts, window: window, attempts: make(map[string][]time.Time)}
}

// allow records an attempt for key at now and reports whether it is still within the limit.
func (l *loginLimiter) allow(key string, now time.Time) bool {
	if l == nil || l.maxAttempts <= 0 {
		return true
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	cutoff := now.Add(-l.window)
	kept := l.attempts[key][:0]
	for _, at := range l.attempts[key] {
		if at.After(cutoff) {
			kept = append(kept, at)
		}
	}
	if len(kept) >= l.maxAttempts {
		l.attempts[key] = kept
		return false
	}
	l.attempts[key] = append(kept, now)
	return true
}
