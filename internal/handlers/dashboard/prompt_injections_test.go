// 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	json "encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"zrouterx/proxy/internal/handlers/shared"
	"zrouterx/proxy/internal/models"
)

// prompt_injections_test.go pins the Prompt Injection dashboard surface:
// CRUD validation (duplicate target → 409, bad kind/role → 400), the
// preview stack (global → key → target, no request sent), and the route
// table the SPA calls.

func callPromptInjection(t *testing.T, router interface {
	ServeHTTP(http.ResponseWriter, *http.Request)
}, method, path, body string) (int, map[string]any) {
	t.Helper()
	var req *http.Request
	if body != "" {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	var decoded map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &decoded)
	return rec.Code, decoded
}

func TestPromptInjectionCRUD(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	h := NewDashboardHandler(repo)
	router := setupTestRouterWith(repo, h)

	code, res := callPromptInjection(t, router, http.MethodPost, "/api/prompt-injections",
		`{"targetType":"model","target":"OpenAI/GPT-4o","kind":"system","position":"prepend","content":"Be terse."}`)
	if code != http.StatusCreated {
		t.Fatalf("create status = %d, want 201 (body %v)", code, res)
	}
	inj, _ := res["injection"].(map[string]any)
	if inj == nil {
		t.Fatalf("create body = %v, want an injection", res)
	}
	if inj["target"] != "openai/gpt-4o" {
		t.Errorf("target = %v, want normalized openai/gpt-4o", inj["target"])
	}
	id, _ := inj["id"].(string)
	if id == "" {
		t.Fatalf("created injection has no id: %v", inj)
	}

	// Same target again (other case) → 409.
	code, _ = callPromptInjection(t, router, http.MethodPost, "/api/prompt-injections",
		`{"targetType":"model","target":"openai/gpt-4o","kind":"system","content":"Other."}`)
	if code != http.StatusConflict {
		t.Fatalf("duplicate status = %d, want 409", code)
	}

	// Bad kind → 400.
	code, _ = callPromptInjection(t, router, http.MethodPost, "/api/prompt-injections",
		`{"targetType":"model","target":"x","kind":"voice","content":"Hi."}`)
	if code != http.StatusBadRequest {
		t.Fatalf("bad kind status = %d, want 400", code)
	}

	// Chat script with a bad role → 400; with good roles → 201.
	code, _ = callPromptInjection(t, router, http.MethodPost, "/api/prompt-injections",
		`{"targetType":"combo","target":"Gretonger","kind":"script","turns":[{"role":"tool","content":"x"}]}`)
	if code != http.StatusBadRequest {
		t.Fatalf("bad role status = %d, want 400", code)
	}
	code, res = callPromptInjection(t, router, http.MethodPost, "/api/prompt-injections",
		`{"targetType":"combo","target":"Gretonger","kind":"script","turns":[{"role":"user","content":"Hi"},{"role":"assistant","content":"Hello"}]}`)
	if code != http.StatusCreated {
		t.Fatalf("script create status = %d, want 201 (body %v)", code, res)
	}
	scriptInj, _ := res["injection"].(map[string]any)
	scriptID, _ := scriptInj["id"].(string)

	// List shows both.
	code, res = callPromptInjection(t, router, http.MethodGet, "/api/prompt-injections", "")
	if code != http.StatusOK {
		t.Fatalf("list status = %d, want 200", code)
	}
	list, _ := res["injections"].([]any)
	if len(list) != 2 {
		t.Fatalf("list = %d injections, want 2", len(list))
	}

	// Update the system row to append + disabled.
	code, res = callPromptInjection(t, router, http.MethodPut, "/api/prompt-injections/"+id,
		`{"position":"append","enabled":false}`)
	if code != http.StatusOK {
		t.Fatalf("update status = %d, want 200 (body %v)", code, res)
	}
	updated, _ := res["injection"].(map[string]any)
	if updated["position"] != "append" || updated["enabled"] != false {
		t.Fatalf("updated = %v, want append + disabled", updated)
	}
	if updated["content"] != "Be terse." {
		t.Fatalf("updated content = %v, want the stored content kept", updated["content"])
	}

	// Retargeting onto the combo's target → 409.
	code, _ = callPromptInjection(t, router, http.MethodPut, "/api/prompt-injections/"+id,
		`{"targetType":"combo","target":"Gretonger"}`)
	if code != http.StatusConflict {
		t.Fatalf("retarget status = %d, want 409", code)
	}

	// Delete both; list empties.
	for _, delID := range []string{id, scriptID} {
		code, _ = callPromptInjection(t, router, http.MethodDelete, "/api/prompt-injections/"+delID, "")
		if code != http.StatusOK {
			t.Fatalf("delete %s status = %d, want 200", delID, code)
		}
	}
	code, res = callPromptInjection(t, router, http.MethodGet, "/api/prompt-injections", "")
	if list, _ := res["injections"].([]any); len(list) != 0 {
		t.Fatalf("list after delete = %d, want 0", len(list))
	}

	// Unknown id update → 404.
	code, _ = callPromptInjection(t, router, http.MethodPut, "/api/prompt-injections/nope",
		`{"content":"x"}`)
	if code != http.StatusNotFound {
		t.Fatalf("missing update status = %d, want 404", code)
	}
}

func TestPromptInjectionPreview(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	h := NewDashboardHandler(repo, shared.NewTokenSaverConfig(false, false, false))
	h.TokenSaver.SetSystemPrompt(true, "GLOBAL-HEAD", "GLOBAL-TAIL")
	router := setupTestRouterWith(repo, h)

	if _, err := repo.CreatePromptInjection(&models.PromptInjection{
		TargetType: "model", Target: "gpt-4o", Kind: "system",
		Position: "append", Content: "TARGET-MARKER", Enabled: true,
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := repo.CreateApiKey("key-preview", "sk-test-preview", "Preview Key", "m"); err != nil {
		t.Fatalf("CreateApiKey: %v", err)
	}
	if err := repo.SetApiKeySystemPrompt("key-preview", "KEY-MARKER"); err != nil {
		t.Fatalf("SetApiKeySystemPrompt: %v", err)
	}

	code, res := callPromptInjection(t, router, http.MethodPost, "/api/prompt-injections/preview",
		`{"model":"openai/gpt-4o","keyId":"key-preview"}`)
	if code != http.StatusOK {
		t.Fatalf("preview status = %d, want 200 (body %v)", code, res)
	}
	layers, _ := res["layers"].([]any)
	if len(layers) != 4 {
		t.Fatalf("layers = %d, want 4 (global prefix, global suffix, key, target): %v", len(layers), res)
	}
	sources := []string{}
	for _, l := range layers {
		m, _ := l.(map[string]any)
		sources = append(sources, m["source"].(string))
	}
	want := []string{"global", "global", "key", "target"}
	for i, s := range want {
		if sources[i] != s {
			t.Fatalf("sources = %v, want %v", sources, want)
		}
	}
	targetLayer, _ := layers[3].(map[string]any)
	if targetLayer["content"] != "TARGET-MARKER" {
		t.Fatalf("target layer = %v, want TARGET-MARKER", targetLayer)
	}

	// No key, unknown model: only the two global layers.
	code, res = callPromptInjection(t, router, http.MethodPost, "/api/prompt-injections/preview",
		`{"model":"unknown-model"}`)
	if code != http.StatusOK {
		t.Fatalf("preview status = %d, want 200", code)
	}
	layers, _ = res["layers"].([]any)
	if len(layers) != 2 {
		t.Fatalf("layers = %d, want 2 (globals only)", len(layers))
	}

	// Missing model → 400.
	code, _ = callPromptInjection(t, router, http.MethodPost, "/api/prompt-injections/preview", `{}`)
	if code != http.StatusBadRequest {
		t.Fatalf("empty preview status = %d, want 400", code)
	}
}
