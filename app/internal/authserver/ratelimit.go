package authserver

import (
	"container/list"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

const (
	defaultMaxRateLimitKeys = 10000
	defaultPruneInterval    = 5 * time.Minute
	maxRateLimitKeyBytes    = 300
)

// RateLimitRule defines a sliding-window limit (MaxRequests per Window).
type RateLimitRule struct {
	MaxRequests int
	Window      time.Duration
}

// RateLimitConfig configures per-IP and per-email limits for sensitive auth routes.
type RateLimitConfig struct {
	RegisterIP          RateLimitRule
	RegisterEmail       RateLimitRule
	LoginIP             RateLimitRule
	LoginEmail          RateLimitRule
	ForgotPasswordIP    RateLimitRule
	ForgotPasswordEmail RateLimitRule
	ResetPasswordIP     RateLimitRule
	ResetPasswordEmail  RateLimitRule
	MaxKeys             int
	PruneInterval       time.Duration
}

// DefaultRateLimitConfig returns production sliding-window limits.
func DefaultRateLimitConfig() RateLimitConfig {
	return RateLimitConfig{
		RegisterIP:          RateLimitRule{MaxRequests: 10, Window: 15 * time.Minute},
		RegisterEmail:       RateLimitRule{MaxRequests: 5, Window: 15 * time.Minute},
		LoginIP:             RateLimitRule{MaxRequests: 30, Window: 15 * time.Minute},
		LoginEmail:          RateLimitRule{MaxRequests: 10, Window: 15 * time.Minute},
		ForgotPasswordIP:    RateLimitRule{MaxRequests: 10, Window: 15 * time.Minute},
		ForgotPasswordEmail: RateLimitRule{MaxRequests: 5, Window: 15 * time.Minute},
		ResetPasswordIP:     RateLimitRule{MaxRequests: 15, Window: 15 * time.Minute},
		ResetPasswordEmail:  RateLimitRule{MaxRequests: 10, Window: 15 * time.Minute},
		MaxKeys:             defaultMaxRateLimitKeys,
		PruneInterval:       defaultPruneInterval,
	}
}

type rateBucket struct {
	key      string
	hits     []time.Time
	lastSeen time.Time
	window   time.Duration
	elem     *list.Element
}

// RateLimiter enforces bounded sliding-window rate limits with O(1) LRU eviction
// and periodic stale-key pruning.
type RateLimiter struct {
	mu            sync.Mutex
	buckets       map[string]*rateBucket
	lru           *list.List
	maxKeys       int
	pruneInterval time.Duration
	lastPrune     time.Time
	nowFunc       func() time.Time
}

// NewRateLimiter creates a bounded sliding-window RateLimiter.
func NewRateLimiter(maxKeys int, pruneInterval time.Duration, nowFunc func() time.Time) *RateLimiter {
	if maxKeys <= 0 {
		maxKeys = defaultMaxRateLimitKeys
	}
	if pruneInterval <= 0 {
		pruneInterval = defaultPruneInterval
	}
	if nowFunc == nil {
		nowFunc = time.Now
	}
	return &RateLimiter{
		buckets:       make(map[string]*rateBucket),
		lru:           list.New(),
		maxKeys:       maxKeys,
		pruneInterval: pruneInterval,
		lastPrune:     nowFunc().UTC(),
		nowFunc:       nowFunc,
	}
}

func normalizeRateLimitKey(raw string) string {
	if len(raw) <= maxRateLimitKeyBytes {
		return raw
	}
	return raw[:64] + ":sha256:" + HashToken(raw)
}

// Allow records an attempt for key under rule if within budget, or returns
// allowed=false with the suggested retryAfter duration.
func (l *RateLimiter) Allow(key string, rule RateLimitRule) (allowed bool, retryAfter time.Duration) {
	if l == nil || key == "" || rule.MaxRequests <= 0 || rule.Window <= 0 {
		return true, 0
	}

	key = normalizeRateLimitKey(key)
	now := l.nowFunc().UTC()
	cutoff := now.Add(-rule.Window)

	l.mu.Lock()
	defer l.mu.Unlock()

	if now.Sub(l.lastPrune) >= l.pruneInterval {
		l.pruneStaleLocked(now)
	}

	b, ok := l.buckets[key]
	if !ok {
		for len(l.buckets) >= l.maxKeys {
			l.evictLRULocked()
		}
		b = &rateBucket{
			key:      key,
			hits:     make([]time.Time, 0, min(rule.MaxRequests, 32)),
			lastSeen: now,
			window:   rule.Window,
		}
		b.elem = l.lru.PushFront(b)
		l.buckets[key] = b
	} else {
		l.lru.MoveToFront(b.elem)
	}

	// Trim timestamps older than the sliding window.
	keep := 0
	for _, ts := range b.hits {
		if ts.After(cutoff) {
			b.hits[keep] = ts
			keep++
		}
	}
	b.hits = b.hits[:keep]
	b.lastSeen = now
	b.window = rule.Window

	if len(b.hits) >= rule.MaxRequests {
		wait := b.hits[0].Add(rule.Window).Sub(now)
		if wait < time.Second {
			wait = time.Second
		}
		return false, wait
	}

	b.hits = append(b.hits, now)
	return true, 0
}

// BucketCount returns the current number of tracked rate-limit keys (useful for tests/metrics).
func (l *RateLimiter) BucketCount() int {
	if l == nil {
		return 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.buckets)
}

func (l *RateLimiter) pruneStaleLocked(now time.Time) {
	for e := l.lru.Back(); e != nil; {
		prev := e.Prev()
		b := e.Value.(*rateBucket)
		cutoff := now.Add(-b.window)
		keep := 0
		for _, ts := range b.hits {
			if ts.After(cutoff) {
				b.hits[keep] = ts
				keep++
			}
		}
		if keep == 0 {
			delete(l.buckets, b.key)
			l.lru.Remove(e)
		} else {
			b.hits = b.hits[:keep]
		}
		e = prev
	}
	l.lastPrune = now
}

func (l *RateLimiter) evictLRULocked() {
	back := l.lru.Back()
	if back == nil {
		return
	}
	b := back.Value.(*rateBucket)
	delete(l.buckets, b.key)
	l.lru.Remove(back)
}

// ExtractClientIP determines the client IP for rate limiting, trusting X-Real-IP
// or X-Forwarded-For only when the immediate peer is loopback or private/Docker bridge.
// When X-Forwarded-For is used, entries are walked right-to-left to select the rightmost
// valid non-private/non-loopback IP so client-spoofed leftmost entries cannot bypass limits.
func ExtractClientIP(r *http.Request) string {
	remoteIP := parseRemoteIP(r.RemoteAddr)
	if remoteIP.IsValid() && isTrustedProxyAddr(remoteIP) {
		if realIP := strings.TrimSpace(r.Header.Get("X-Real-IP")); realIP != "" {
			if addr, err := netip.ParseAddr(realIP); err == nil {
				return addr.Unmap().String()
			}
		}
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			parts := strings.Split(xff, ",")
			var fallback netip.Addr
			for i := len(parts) - 1; i >= 0; i-- {
				candidate := strings.TrimSpace(parts[i])
				addr, err := netip.ParseAddr(candidate)
				if err != nil {
					continue
				}
				unmapped := addr.Unmap()
				if !fallback.IsValid() {
					fallback = unmapped
				}
				if !isTrustedProxyAddr(unmapped) {
					return unmapped.String()
				}
			}
			if fallback.IsValid() {
				return fallback.String()
			}
		}
	}
	if remoteIP.IsValid() {
		return remoteIP.Unmap().String()
	}
	return "unknown"
}

func parseRemoteIP(remoteAddr string) netip.Addr {
	trimmed := strings.TrimSpace(remoteAddr)
	if trimmed == "" {
		return netip.Addr{}
	}
	if host, _, err := net.SplitHostPort(trimmed); err == nil {
		trimmed = host
	}
	if addr, err := netip.ParseAddr(trimmed); err == nil {
		return addr.Unmap()
	}
	return netip.Addr{}
}

func isTrustedProxyAddr(addr netip.Addr) bool {
	return addr.IsLoopback() || addr.IsPrivate()
}
