package middleware

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

const (
	DefaultLoginMaxAttempts = 10
	DefaultLoginWindow      = 15 * time.Minute
)

type rateLimitEntry struct {
	failures []time.Time
}

// LoginRateLimiter is a thread-safe in-memory sliding-window rate limiter
// keyed by client IP + normalized username.
type LoginRateLimiter struct {
	mu          sync.Mutex
	maxAttempts int
	window      time.Duration
	entries     map[string]*rateLimitEntry
	nowFn       func() time.Time
	lastSweep   time.Time
}

// NewLoginRateLimiter constructs a LoginRateLimiter with the given threshold and window.
// Non-positive arguments fall back to DefaultLoginMaxAttempts (10) and DefaultLoginWindow (15m).
func NewLoginRateLimiter(maxAttempts int, window time.Duration) *LoginRateLimiter {
	if maxAttempts <= 0 {
		maxAttempts = DefaultLoginMaxAttempts
	}
	if window <= 0 {
		window = DefaultLoginWindow
	}
	now := time.Now().UTC()
	return &LoginRateLimiter{
		maxAttempts: maxAttempts,
		window:      window,
		entries:     make(map[string]*rateLimitEntry),
		nowFn:       func() time.Time { return time.Now().UTC() },
		lastSweep:   now,
	}
}

// LoginRateLimitKey builds a canonical key combining client IP and lowercase username.
func LoginRateLimitKey(ip, username string) string {
	return fmt.Sprintf("%s|%s", strings.TrimSpace(ip), strings.ToLower(strings.TrimSpace(username)))
}

// Allow checks whether the key is currently permitted to attempt login.
// When denied, retryAfter indicates how long until the oldest failure expires.
func (l *LoginRateLimiter) Allow(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.nowFn()
	l.lazySweepLocked(now)

	ent, ok := l.entries[key]
	if !ok {
		return true, 0
	}
	ent.failures = pruneExpired(ent.failures, now.Add(-l.window))
	if len(ent.failures) == 0 {
		delete(l.entries, key)
		return true, 0
	}
	if len(ent.failures) >= l.maxAttempts {
		retryAfter := ent.failures[0].Add(l.window).Sub(now)
		if retryAfter < time.Second {
			retryAfter = time.Second
		}
		return false, retryAfter
	}
	return true, 0
}

// RecordFailure records a failed login attempt for key.
func (l *LoginRateLimiter) RecordFailure(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.nowFn()
	l.lazySweepLocked(now)

	ent, ok := l.entries[key]
	if !ok {
		ent = &rateLimitEntry{}
		l.entries[key] = ent
	}
	ent.failures = pruneExpired(ent.failures, now.Add(-l.window))
	ent.failures = append(ent.failures, now)
}

// Reset clears failure history for key (called after a successful login).
func (l *LoginRateLimiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.entries, key)
}

func (l *LoginRateLimiter) lazySweepLocked(now time.Time) {
	if now.Sub(l.lastSweep) < l.window && len(l.entries) < 1024 {
		return
	}
	cutoff := now.Add(-l.window)
	for k, ent := range l.entries {
		ent.failures = pruneExpired(ent.failures, cutoff)
		if len(ent.failures) == 0 {
			delete(l.entries, k)
		}
	}
	l.lastSweep = now
}

func pruneExpired(timestamps []time.Time, cutoff time.Time) []time.Time {
	idx := 0
	for idx < len(timestamps) && !timestamps[idx].After(cutoff) {
		idx++
	}
	if idx == 0 {
		return timestamps
	}
	if idx >= len(timestamps) {
		return nil
	}
	remaining := make([]time.Time, len(timestamps)-idx)
	copy(remaining, timestamps[idx:])
	return remaining
}
