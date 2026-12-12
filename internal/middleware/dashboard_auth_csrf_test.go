// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIsSafeCSRFOrigin(t *testing.T) {
	tests := []struct {
		name     string
		host     string
		origin   string
		secFetch string
		wantSafe bool
	}{
		{
			name:     "LAN dashboard IP and port same origin",
			host:     "10.0.0.1:20128",
			origin:   "http://10.0.0.1:20128",
			wantSafe: true,
		},
		{
			name:     "cross origin rejected",
			host:     "10.0.0.1:20128",
			origin:   "http://evil.example",
			wantSafe: false,
		},
		{
			name:     "same host different port rejected",
			host:     "10.0.0.1:20128",
			origin:   "http://10.0.0.1:20129",
			wantSafe: false,
		},
		{
			name:     "absent origin allowed for API clients",
			host:     "10.0.0.1:20128",
			wantSafe: true,
		},
		{
			name:     "sec fetch same origin allowed",
			host:     "10.0.0.1:20128",
			origin:   "http://evil.example",
			secFetch: "same-origin",
			wantSafe: true,
		},
		{
			name:     "sec fetch same site rejected",
			host:     "10.0.0.1:20128",
			origin:   "http://10.0.0.1:20128",
			secFetch: "same-site",
			wantSafe: false,
		},
		{
			name:     "sec fetch cross site rejected",
			host:     "10.0.0.1:20128",
			secFetch: "cross-site",
			wantSafe: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "http://"+tt.host+"/api/settings", nil)
			req.Host = tt.host
			if tt.origin != "" {
				req.Header.Set("Origin", tt.origin)
			}
			if tt.secFetch != "" {
				req.Header.Set("Sec-Fetch-Site", tt.secFetch)
			}
			if got := isSafeCSRFOrigin(req); got != tt.wantSafe {
				t.Fatalf("isSafeCSRFOrigin() = %v, want %v", got, tt.wantSafe)
			}
		})
	}
}

func TestRequireSafeCSRFOriginOnlyChecksStateChangingMethods(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "http://10.0.0.1:20128/api/settings", nil)
	req.Host = "10.0.0.1:20128"
	req.Header.Set("Origin", "http://evil.example")
	rec := httptest.NewRecorder()
	if !requireSafeCSRFOrigin(rec, req) {
		t.Fatal("GET must not be blocked by the CSRF origin check")
	}
}
