// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
//
// Package headerquota captures quota state providers volunteer in response
// headers (concept ported from luqman-v1/9router-go e25eb40): the standard
// x-ratelimit-* family, Anthropic's anthropic-ratelimit-* family, and
// Retry-After. Snapshots are in-memory only, keyed by provider + account
// digest (never the credential), bounded, and reset on restart. A provider
// that sends no such headers produces no snapshot and no behavior change.
package headerquota

import (
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Snapshot is one account's last-seen header quota. Zero limit/remaining
// with the matching Has* false means the provider did not report it.
type Snapshot struct {
	Provider          string    `json:"provider"`
	RequestsLimit     int64     `json:"requestsLimit,omitempty"`
	RequestsRemaining int64     `json:"requestsRemaining,omitempty"`
	HasRequests       bool      `json:"hasRequests,omitempty"`
	RequestsResetAt   time.Time `json:"requestsResetAt,omitempty"`
	TokensLimit       int64     `json:"tokensLimit,omitempty"`
	TokensRemaining   int64     `json:"tokensRemaining,omitempty"`
	HasTokens         bool      `json:"hasTokens,omitempty"`
	TokensResetAt     time.Time `json:"tokensResetAt,omitempty"`
	RetryAfterSeconds int64     `json:"retryAfterSeconds,omitempty"`
	CapturedAt        time.Time `json:"capturedAt"`
}

// Exhausted reports a reported remaining of zero with a future reset: the
// next request to this account would be refused by the provider anyway, so
// cooling it down until the reset only saves the round trip.
func (s Snapshot) Exhausted(now time.Time) (time.Time, bool) {
	if s.HasRequests && s.RequestsRemaining <= 0 && s.RequestsResetAt.After(now) {
		return s.RequestsResetAt, true
	}
	if s.HasTokens && s.TokensRemaining <= 0 && s.TokensResetAt.After(now) {
		return s.TokensResetAt, true
	}
	return time.Time{}, false
}

// NearExhaustion reports remaining at or below pct of a reported limit.
// Surfaced in the dashboard; it does not by itself block traffic.
func (s Snapshot) NearExhaustion(pct float64) bool {
	near := func(limit, remaining int64, has bool) bool {
		return has && limit > 0 && float64(remaining) <= pct*float64(limit)
	}
	return near(s.RequestsLimit, s.RequestsRemaining, s.HasRequests) ||
		near(s.TokensLimit, s.TokensRemaining, s.HasTokens)
}

// Parse reads quota headers. ok is false when the response carried none of
// them, so callers store nothing and change nothing.
func Parse(provider string, h http.Header, now time.Time) (Snapshot, bool) {
	s := Snapshot{Provider: provider, CapturedAt: now}
	// OpenAI/Groq style, then Anthropic style as fallback per field.
	s.RequestsLimit, s.RequestsRemaining, s.HasRequests = pair(h,
		"x-ratelimit-limit-requests", "x-ratelimit-remaining-requests",
		"anthropic-ratelimit-requests-limit", "anthropic-ratelimit-requests-remaining")
	s.TokensLimit, s.TokensRemaining, s.HasTokens = pair(h,
		"x-ratelimit-limit-tokens", "x-ratelimit-remaining-tokens",
		"anthropic-ratelimit-tokens-limit", "anthropic-ratelimit-tokens-remaining")
	// Bare x-ratelimit-limit/remaining (some OpenAI-compatible gateways).
	if !s.HasRequests {
		s.RequestsLimit, s.RequestsRemaining, s.HasRequests = pair(h,
			"x-ratelimit-limit", "x-ratelimit-remaining", "", "")
	}
	s.RequestsResetAt = resetAt(h, now,
		"x-ratelimit-reset-requests", "anthropic-ratelimit-requests-reset", "x-ratelimit-reset")
	s.TokensResetAt = resetAt(h, now,
		"x-ratelimit-reset-tokens", "anthropic-ratelimit-tokens-reset")
	if ra := parseRetryAfter(h.Get("Retry-After"), now); ra > 0 {
		s.RetryAfterSeconds = int64(ra / time.Second)
	}
	ok := s.HasRequests || s.HasTokens || s.RetryAfterSeconds > 0
	return s, ok
}

func pair(h http.Header, limitKey, remainingKey, altLimitKey, altRemainingKey string) (int64, int64, bool) {
	limit, lok := headerInt(h, limitKey)
	remaining, rok := headerInt(h, remainingKey)
	if !lok && altLimitKey != "" {
		limit, lok = headerInt(h, altLimitKey)
	}
	if !rok && altRemainingKey != "" {
		remaining, rok = headerInt(h, altRemainingKey)
	}
	return limit, remaining, lok || rok
}

func headerInt(h http.Header, key string) (int64, bool) {
	if key == "" {
		return 0, false
	}
	v := strings.TrimSpace(h.Get(key))
	if v == "" {
		return 0, false
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		// Some providers send floats ("100.0"); accept and truncate.
		f, ferr := strconv.ParseFloat(v, 64)
		if ferr != nil {
			return 0, false
		}
		n = int64(f)
	}
	if n < 0 {
		n = 0
	}
	return n, true
}

// resetAt accepts the three shapes providers use: RFC3339 timestamp,
// epoch seconds, or a Go-ish duration ("6m0s", Groq) / plain seconds.
func resetAt(h http.Header, now time.Time, keys ...string) time.Time {
	for _, k := range keys {
		v := strings.TrimSpace(h.Get(k))
		if v == "" {
			continue
		}
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			return t
		}
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			if n > 1_000_000_000 { // epoch seconds
				return time.Unix(n, 0)
			}
			if n > 0 {
				return now.Add(time.Duration(n) * time.Second)
			}
			continue
		}
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			return now.Add(d)
		}
	}
	return time.Time{}
}

func parseRetryAfter(v string, now time.Time) time.Duration {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0
	}
	if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
		return time.Duration(n) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil && t.After(now) {
		return t.Sub(now)
	}
	return 0
}

// maxSnapshots bounds the store; accounts are operator-configured, so this
// is generous while still capping growth on a small box.
const maxSnapshots = 1024

// Store is the process-wide snapshot table.
type Store struct {
	mu   sync.RWMutex
	byID map[string]Snapshot
}

var defaultStore = &Store{byID: map[string]Snapshot{}}

// Default returns the process-wide store.
func Default() *Store { return defaultStore }

// Key builds the store key from the resolved provider and the account
// digest the resilience layer already derives (never a raw credential).
func Key(provider, accountDigest string) string { return provider + ":" + accountDigest }

// Put records a snapshot, evicting the oldest when full.
func (s *Store) Put(key string, snap Snapshot) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.byID[key]; !exists && len(s.byID) >= maxSnapshots {
		var oldestKey string
		var oldest time.Time
		for k, v := range s.byID {
			if oldestKey == "" || v.CapturedAt.Before(oldest) {
				oldestKey, oldest = k, v.CapturedAt
			}
		}
		delete(s.byID, oldestKey)
	}
	s.byID[key] = snap
}

// Get returns the snapshot for a key, if any.
func (s *Store) Get(key string) (Snapshot, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	snap, ok := s.byID[key]
	return snap, ok
}

// Capture parses and stores in one step; returns the snapshot and whether
// any quota headers were present.
func (s *Store) Capture(provider, accountDigest string, h http.Header, now time.Time) (Snapshot, bool) {
	snap, ok := Parse(provider, h, now)
	if !ok {
		return Snapshot{}, false
	}
	s.Put(Key(provider, accountDigest), snap)
	return snap, true
}
