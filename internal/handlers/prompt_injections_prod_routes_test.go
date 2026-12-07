// 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"zrouterx/proxy/internal/auth"
	"zrouterx/proxy/internal/db"
	"zrouterx/proxy/internal/models"

	"github.com/go-chi/chi/v5"
)

// TestSetupServerRouter_PromptInjectionsRoutesAreLive pins the prompt
// injection endpoints to the router the server actually mounts
// (SetupServerRouter), not the tests-only dashboard.RegisterRoutes table.
//
// A route registered in the dashboard table alone answers 200 in a unit test
// and "404 page not found" on the real server — the N14 trap this guard
// exists for.
func TestSetupServerRouter_PromptInjectionsRoutesAreLive(t *testing.T) {
	t.Setenv("JWT_SECRET", "prompt-injections-router-test-secret")
	database, cleanup := setupTestDB(t)
	defer cleanup()
	repo := db.NewRepo(database)

	if _, err := repo.CreatePromptInjection(&models.PromptInjection{
		TargetType: "model", Target: "gpt-4o", Kind: "system",
		Position: "append", Content: "GUARD-MARKER", Enabled: true,
	}); err != nil {
		t.Fatalf("seed injection: %v", err)
	}

	r := chi.NewRouter()
	SetupServerRouter(r, repo, nil)

	token, err := auth.Sign("prompt-injections-router-test-secret", time.Now())
	if err != nil {
		t.Fatalf("sign session token: %v", err)
	}
	authed := func(method, path, body string) *httptest.ResponseRecorder {
		var req *http.Request
		if body != "" {
			req = httptest.NewRequest(method, path, strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
		} else {
			req = httptest.NewRequest(method, path, nil)
		}
		req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: token})
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}

	rec := authed(http.MethodGet, "/api/prompt-injections", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET list: status %d, body %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "GUARD-MARKER") {
		t.Errorf("GET list body does not mention the seeded injection: %s", rec.Body.String())
	}

	rec = authed(http.MethodPost, "/api/prompt-injections/preview", `{"model":"openai/gpt-4o"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST preview: status %d, body %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "GUARD-MARKER") {
		t.Errorf("POST preview body does not mention the target layer: %s", rec.Body.String())
	}
}
