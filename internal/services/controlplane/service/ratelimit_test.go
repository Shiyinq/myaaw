package service

import (
	"fmt"
	"testing"
	"time"
)

func TestBoundedRateLimiterPerIPAndWindowReset(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	rl := NewBoundedRateLimiter(3, 0, time.Minute, 100)
	rl.now = func() time.Time { return now }

	for i := 0; i < 3; i++ {
		ok, _ := rl.Allow("10.0.0.1")
		if !ok {
			t.Fatalf("attempt %d should be allowed", i+1)
		}
	}
	ok, retry := rl.Allow("10.0.0.1")
	if ok || retry <= 0 {
		t.Fatalf("4th attempt should be denied, got ok=%v retry=%v", ok, retry)
	}

	// Another IP is independent.
	if ok, _ := rl.Allow("10.0.0.2"); !ok {
		t.Fatal("second IP should be allowed")
	}

	// After window passes, first IP resets.
	now = now.Add(61 * time.Second)
	if ok, _ := rl.Allow("10.0.0.1"); !ok {
		t.Fatal("first IP should be allowed after window reset")
	}
}

func TestBoundedRateLimiterGlobalLimit(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	rl := NewBoundedRateLimiter(10, 4, time.Minute, 100)
	rl.now = func() time.Time { return now }

	for i := 0; i < 4; i++ {
		if ok, _ := rl.Allow(fmt.Sprintf("10.0.0.%d", i+1)); !ok {
			t.Fatalf("distinct IP %d should be allowed under global cap", i+1)
		}
	}
	if ok, retry := rl.Allow("10.0.0.99"); ok || retry <= 0 {
		t.Fatalf("5th global request should be denied, got ok=%v retry=%v", ok, retry)
	}
}

func TestBoundedRateLimiterEvictsWhenFull(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	rl := NewBoundedRateLimiter(5, 0, time.Minute, 4)
	rl.now = func() time.Time { return now }

	for i := 0; i < 20; i++ {
		now = now.Add(time.Second)
		rl.Allow(fmt.Sprintf("198.51.100.%d", i))
	}
	if rl.Len() > 4 {
		t.Fatalf("entries = %d, want <= 4", rl.Len())
	}
}
