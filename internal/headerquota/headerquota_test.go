// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package headerquota

import (
	"net/http"
	"testing"
	"time"
)

func TestParseHeaderFamilies(t *testing.T) {
	now := time.Date(2026, 12, 12, 8, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		headers map[string]string
		check   func(t *testing.T, s Snapshot)
	}{
		{
			name: "openai style",
			headers: map[string]string{
				"x-ratelimit-limit-requests": "100", "x-ratelimit-remaining-requests": "3",
				"x-ratelimit-limit-tokens": "10000", "x-ratelimit-remaining-tokens": "9000",
				"x-ratelimit-reset-requests": "60",
			},
			check: func(t *testing.T, s Snapshot) {
				if s.RequestsLimit != 100 || s.RequestsRemaining != 3 || s.TokensRemaining != 9000 {
					t.Errorf("snapshot = %+v", s)
				}
				if !s.RequestsResetAt.Equal(now.Add(time.Minute)) {
					t.Errorf("reset = %v", s.RequestsResetAt)
				}
				if !s.NearExhaustion(0.05) {
					t.Error("3/100 should be near exhaustion at 5%")
				}
			},
		},
		{
			name: "anthropic style with RFC3339 reset",
			headers: map[string]string{
				"anthropic-ratelimit-requests-limit": "50", "anthropic-ratelimit-requests-remaining": "0",
				"anthropic-ratelimit-requests-reset": "2026-12-12T09:00:00Z",
			},
			check: func(t *testing.T, s Snapshot) {
				reset, exhausted := s.Exhausted(now)
				if !exhausted || !reset.Equal(now.Add(time.Hour)) {
					t.Errorf("exhausted=%v reset=%v", exhausted, reset)
				}
			},
		},
		{
			name:    "groq duration reset and retry-after",
			headers: map[string]string{"x-ratelimit-remaining-requests": "10", "x-ratelimit-reset-requests": "6m0s", "Retry-After": "30"},
			check: func(t *testing.T, s Snapshot) {
				if !s.RequestsResetAt.Equal(now.Add(6*time.Minute)) || s.RetryAfterSeconds != 30 {
					t.Errorf("snapshot = %+v", s)
				}
			},
		},
		{
			name:    "epoch reset",
			headers: map[string]string{"x-ratelimit-remaining": "0", "x-ratelimit-reset": "1765526400"},
			check: func(t *testing.T, s Snapshot) {
				if s.RequestsResetAt.Unix() != 1765526400 {
					t.Errorf("reset = %v", s.RequestsResetAt)
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := http.Header{}
			for k, v := range tt.headers {
				h.Set(k, v)
			}
			s, ok := Parse("prov", h, now)
			if !ok {
				t.Fatal("Parse ok = false")
			}
			tt.check(t, s)
		})
	}
}

func TestParseNoHeadersNoSnapshot(t *testing.T) {
	if _, ok := Parse("prov", http.Header{}, time.Now()); ok {
		t.Error("empty headers must not produce a snapshot")
	}
	h := http.Header{"Content-Type": {"application/json"}}
	if _, ok := Parse("prov", h, time.Now()); ok {
		t.Error("unrelated headers must not produce a snapshot")
	}
}

func TestStoreBoundedAndGet(t *testing.T) {
	s := &Store{byID: map[string]Snapshot{}}
	now := time.Now()
	for i := 0; i < maxSnapshots+10; i++ {
		s.Put(Key("p", string(rune(i))), Snapshot{Provider: "p", CapturedAt: now.Add(time.Duration(i) * time.Second)})
	}
	if len(s.byID) != maxSnapshots {
		t.Errorf("store size = %d, want %d", len(s.byID), maxSnapshots)
	}
	if _, ok := s.Get(Key("p", string(rune(maxSnapshots+9)))); !ok {
		t.Error("newest snapshot missing")
	}
}
