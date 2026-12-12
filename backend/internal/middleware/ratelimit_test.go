package middleware

import (
	"sync"
	"testing"
	"time"
)

func TestLoginRateLimiter_BlocksAfterMaxAndResets(t *testing.T) {
	lim := NewLoginRateLimiter(3, 15*time.Minute)
	now := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)
	lim.nowFn = func() time.Time { return now }

	key := LoginRateLimitKey("10.0.0.5", "Admin_IT")
	if key != "10.0.0.5|admin_it" {
		t.Fatalf("unexpected key: %q", key)
	}

	for i := 0; i < 3; i++ {
		allowed, retryAfter := lim.Allow(key)
		if !allowed || retryAfter != 0 {
			t.Fatalf("attempt %d: expected allowed, got allowed=%v retryAfter=%v", i+1, allowed, retryAfter)
		}
		lim.RecordFailure(key)
		now = now.Add(10 * time.Second)
	}

	// 4th attempt should be blocked
	allowed, retryAfter := lim.Allow(key)
	if allowed {
		t.Fatal("expected 4th attempt to be blocked")
	}
	if retryAfter <= 0 || retryAfter > 15*time.Minute {
		t.Fatalf("unexpected retryAfter: %v", retryAfter)
	}

	// Different username from same IP is not blocked
	otherKey := LoginRateLimitKey("10.0.0.5", "koder_01")
	if ok, _ := lim.Allow(otherKey); !ok {
		t.Fatal("expected other username to remain allowed")
	}

	// Reset clears block immediately
	lim.Reset(key)
	if ok, _ := lim.Allow(key); !ok {
		t.Fatal("expected key to be allowed after Reset")
	}
}

func TestLoginRateLimiter_WindowExpiryAndConcurrency(t *testing.T) {
	lim := NewLoginRateLimiter(2, 5*time.Minute)
	now := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	lim.nowFn = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}

	key := LoginRateLimitKey("127.0.0.1", "user1")
	lim.RecordFailure(key)
	lim.RecordFailure(key)
	if ok, _ := lim.Allow(key); ok {
		t.Fatal("expected blocked after 2 failures")
	}

	// Advance past window
	mu.Lock()
	now = now.Add(6 * time.Minute)
	mu.Unlock()
	if ok, _ := lim.Allow(key); !ok {
		t.Fatal("expected allowed after window expiry")
	}

	// Concurrent safety under -race
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			k := LoginRateLimitKey("192.168.1.10", "concurrent")
			_, _ = lim.Allow(k)
			lim.RecordFailure(k)
			if idx%5 == 0 {
				lim.Reset(k)
			}
		}(i)
	}
	wg.Wait()
}
