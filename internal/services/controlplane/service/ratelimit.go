package service

import (
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultLoginPerIPMax     = 15
	defaultLoginGlobalMax    = 60
	defaultRefreshPerIPMax   = 60
	defaultRateWindow        = time.Minute
	defaultMaxRateLimitKeys  = 4096
)

type fixedWindowCounter struct {
	count    int
	resetAt  time.Time
	lastSeen time.Time
}

// BoundedRateLimiter enforces a fixed-window rate limit per key with a strict
// upper bound on stored keys (evicting expired and oldest entries to prevent OOM DoS),
// plus an optional global cap across all keys.
type BoundedRateLimiter struct {
	mu         sync.Mutex
	perKeyMax  int
	globalMax  int
	window     time.Duration
	maxEntries int
	now        func() time.Time

	entries map[string]*fixedWindowCounter
	global  fixedWindowCounter
}

// NewBoundedRateLimiter creates a bounded rate limiter.
// globalMax <= 0 disables the global cap.
func NewBoundedRateLimiter(perKeyMax, globalMax int, window time.Duration, maxEntries int) *BoundedRateLimiter {
	if perKeyMax <= 0 {
		perKeyMax = defaultLoginPerIPMax
	}
	if window <= 0 {
		window = defaultRateWindow
	}
	if maxEntries <= 0 {
		maxEntries = defaultMaxRateLimitKeys
	}
	return &BoundedRateLimiter{
		perKeyMax:  perKeyMax,
		globalMax:  globalMax,
		window:     window,
		maxEntries: maxEntries,
		now:        time.Now,
		entries:    make(map[string]*fixedWindowCounter),
	}
}

// NewLoginRateLimiter returns the default bounded per-IP + global limiter for POST /auth/login.
func NewLoginRateLimiter() *BoundedRateLimiter {
	perIP := envPositiveInt("MYAAW_AUTH_LOGIN_RPM", defaultLoginPerIPMax)
	global := envPositiveInt("MYAAW_AUTH_LOGIN_GLOBAL_RPM", defaultLoginGlobalMax)
	return NewBoundedRateLimiter(perIP, global, defaultRateWindow, defaultMaxRateLimitKeys)
}

// NewRefreshRateLimiter returns the default looser bounded per-IP limiter for POST /auth/refresh.
func NewRefreshRateLimiter() *BoundedRateLimiter {
	perIP := envPositiveInt("MYAAW_AUTH_REFRESH_RPM", defaultRefreshPerIPMax)
	return NewBoundedRateLimiter(perIP, 0, defaultRateWindow, defaultMaxRateLimitKeys)
}

func envPositiveInt(name string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v <= 0 {
		return fallback
	}
	return v
}

// Allow checks and consumes one request quota for key.
// When denied, retryAfter indicates how long the caller should wait.
func (rl *BoundedRateLimiter) Allow(key string) (bool, time.Duration) {
	if rl == nil {
		return true, 0
	}
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := rl.now()

	// Check global limit first if enabled.
	if rl.globalMax > 0 {
		if now.After(rl.global.resetAt) || rl.global.resetAt.IsZero() {
			rl.global.count = 0
			rl.global.resetAt = now.Add(rl.window)
		}
		if rl.global.count >= rl.globalMax {
			retry := rl.global.resetAt.Sub(now)
			if retry < time.Second {
				retry = time.Second
			}
			return false, retry
		}
	}

	if key == "" {
		key = "_unknown"
	}
	entry, ok := rl.entries[key]
	if !ok {
		if len(rl.entries) >= rl.maxEntries {
			rl.evictLocked(now)
		}
		entry = &fixedWindowCounter{
			resetAt:  now.Add(rl.window),
			lastSeen: now,
		}
		rl.entries[key] = entry
	}

	if now.After(entry.resetAt) {
		entry.count = 0
		entry.resetAt = now.Add(rl.window)
	}
	entry.lastSeen = now

	if entry.count >= rl.perKeyMax {
		retry := entry.resetAt.Sub(now)
		if retry < time.Second {
			retry = time.Second
		}
		return false, retry
	}

	entry.count++
	if rl.globalMax > 0 {
		rl.global.count++
	}
	return true, 0
}

func (rl *BoundedRateLimiter) evictLocked(now time.Time) {
	for k, v := range rl.entries {
		if now.After(v.resetAt) {
			delete(rl.entries, k)
		}
	}
	if len(rl.entries) < rl.maxEntries {
		return
	}
	// Still at capacity: evict the least-recently-seen entry.
	var oldestKey string
	var oldestTime time.Time
	first := true
	for k, v := range rl.entries {
		if first || v.lastSeen.Before(oldestTime) {
			oldestKey = k
			oldestTime = v.lastSeen
			first = false
		}
	}
	if oldestKey != "" {
		delete(rl.entries, oldestKey)
	}
}

// Len returns the current number of tracked keys (for tests/metrics).
func (rl *BoundedRateLimiter) Len() int {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	return len(rl.entries)
}
