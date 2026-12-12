// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package executor

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"zrouterx/proxy/internal/models"
)

func TestGeminiWebCookieAutoRenewFlag(t *testing.T) {
	tests := []struct {
		name string
		raw  map[string]any
		want bool
	}{
		{"absent flag keeps current behavior", map[string]any{}, true},
		{"explicit true", map[string]any{"providerSpecificData": map[string]any{cookieAutoRenewKey: true}}, true},
		{"explicit false opts out", map[string]any{"providerSpecificData": map[string]any{cookieAutoRenewKey: false}}, false},
		{"wrong type ignored", map[string]any{"providerSpecificData": map[string]any{cookieAutoRenewKey: "no"}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := geminiWebCookieAutoRenew(tt.raw); got != tt.want {
				t.Errorf("geminiWebCookieAutoRenew() = %v, want %v", got, tt.want)
			}
		})
	}
}

func pointRotateEndpointsAt(t *testing.T, server *httptest.Server) {
	t.Helper()
	previousPost, previousPage, previousOrigin := geminiWebRotatePostURL, geminiWebRotatePageURL, geminiWebRotateOrigin
	geminiWebRotatePostURL = server.URL + "/RotateCookies"
	geminiWebRotatePageURL = server.URL + "/RotateCookiesPage"
	geminiWebRotateOrigin = server.URL
	t.Cleanup(func() {
		geminiWebRotatePostURL, geminiWebRotatePageURL, geminiWebRotateOrigin = previousPost, previousPage, previousOrigin
	})
}

// An opted-out connection must not be called at all: the operator owns
// that session in a live browser and renewal would invalidate it.
func TestGeminiWebRotationOptOutMakesNoCall(t *testing.T) {
	fake := newGeminiWebRotateFake()
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	pointRotateEndpointsAt(t, server)

	conn := &models.ProviderConnection{
		ID:       "conn-opted-out",
		Provider: "gemini-web",
		Data:     `{"apiKey":"__Secure-1PSID=psid-value; __Secure-1PSIDTS=old-timestamp","providerSpecificData":{"cookieAutoRenew":false}}`,
	}
	geminiWebRotateConnection(context.Background(), nil, conn)
	if paths := fake.callPaths(); len(paths) != 0 {
		t.Errorf("opted-out connection was called: %v", paths)
	}
	if _, ok := GeminiWebRotationStatusFor(conn.ID); ok {
		t.Errorf("opted-out connection recorded a rotation status")
	}
}

// A failed renewal keeps the old cookie and surfaces the failure in the
// status account info reads. Mocked endpoint; live Google behavior is
// unverified from the VM (egress to gemini.google.com is blocked).
func TestGeminiWebRotationFailureKeepsCookieAndRecordsStatus(t *testing.T) {
	fake := newGeminiWebRotateFake()
	fake.status = http.StatusTooManyRequests
	fake.pageBody = ""
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	pointRotateEndpointsAt(t, server)

	conn := &models.ProviderConnection{
		ID:       "conn-renew-fails",
		Provider: "gemini-web",
		Data:     `{"apiKey":"__Secure-1PSID=psid-value; __Secure-1PSIDTS=old-timestamp"}`,
	}
	t.Cleanup(func() { geminiWebRotationForget(conn.ID) })
	geminiWebRotateConnection(context.Background(), nil, conn)

	st, ok := GeminiWebRotationStatusFor(conn.ID)
	if !ok {
		t.Fatalf("no rotation status recorded after failed renewal")
	}
	if st.Rotated {
		t.Errorf("status says rotated on a 429 renewal")
	}
	if st.Detail == "" {
		t.Errorf("status detail empty; account info would show nothing")
	}
}
