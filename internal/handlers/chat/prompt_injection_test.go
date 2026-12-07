// 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package chat

import (
	"context"
	"strings"
	"testing"

	"zrouterx/proxy/internal/db"
	"zrouterx/proxy/internal/middleware"
	"zrouterx/proxy/internal/models"
	"zrouterx/proxy/internal/translator"
)

// prompt_injection_test.go pins the request-path resolution of per-model /
// per-combo injections: matching spellings, combo-beats-model precedence,
// the global → key → target stack order, and fail-open when nothing matches.

func seedPromptInjection(t *testing.T, repo *db.Repo, inj *models.PromptInjection) {
	t.Helper()
	if inj.Enabled == false && inj.Kind == "" {
		// Caller sets Enabled explicitly; nothing to default here.
	}
	if _, err := repo.CreatePromptInjection(inj); err != nil {
		t.Fatalf("seed injection %+v: %v", inj, err)
	}
}

func TestResolveTargetInjection(t *testing.T) {
	h, cleanup := setupHandlerForForward(t)
	defer cleanup()
	repo := h.Repo
	seedPromptInjection(t, repo, &models.PromptInjection{TargetType: "model", Target: "openai/gpt-4o", Kind: "system", Position: "append", Content: "MODEL-PROVIDER-MARKER", Enabled: true})
	seedPromptInjection(t, repo, &models.PromptInjection{TargetType: "model", Target: "gpt-4o-mini", Kind: "system", Position: "append", Content: "MODEL-BARE-MARKER", Enabled: true})
	seedPromptInjection(t, repo, &models.PromptInjection{TargetType: "combo", Target: "Gretonger", Kind: "system", Position: "append", Content: "COMBO-MARKER", Enabled: true})
	seedPromptInjection(t, repo, &models.PromptInjection{TargetType: "model", Target: "dead-model", Kind: "system", Position: "append", Content: "DISABLED-MARKER", Enabled: false})

	ctx := context.Background()
	t.Run("provider_model_spelling_matches", func(t *testing.T) {
		inj, _ := ResolveTargetInjection(repo, ctx, "gpt-4o", "", "openai", "gpt-4o")
		if inj == nil || inj.Content != "MODEL-PROVIDER-MARKER" {
			t.Fatalf("inj = %+v, want the provider/model row", inj)
		}
	})
	t.Run("requested_alias_spelling_matches_first", func(t *testing.T) {
		// The client asked for the bare name; the row is stored bare too.
		inj, _ := ResolveTargetInjection(repo, ctx, "gpt-4o-mini", "", "openai", "gpt-4o-mini")
		if inj == nil || inj.Content != "MODEL-BARE-MARKER" {
			t.Fatalf("inj = %+v, want the bare-model row", inj)
		}
	})
	t.Run("combo_wins_over_member_model", func(t *testing.T) {
		// Request walks Gretonger; the member being tried has its own row,
		// but the combo row is the one that applies.
		inj, _ := ResolveTargetInjection(repo, ctx, "Gretonger", "Gretonger", "openai", "gpt-4o")
		if inj == nil || inj.Content != "COMBO-MARKER" {
			t.Fatalf("inj = %+v, want the combo row, not the member model row", inj)
		}
	})
	t.Run("combo_matches_case_insensitively", func(t *testing.T) {
		inj, _ := ResolveTargetInjection(repo, ctx, "gretonger", "", "openai", "gpt-4o")
		if inj == nil || inj.Content != "COMBO-MARKER" {
			t.Fatalf("inj = %+v, want the combo row via the requested name", inj)
		}
	})
	t.Run("disabled_row_never_matches", func(t *testing.T) {
		inj, _ := ResolveTargetInjection(repo, ctx, "dead-model", "", "openai", "dead-model")
		if inj != nil {
			t.Fatalf("inj = %+v, want nil for a disabled row", inj)
		}
	})
	t.Run("no_match_is_nil", func(t *testing.T) {
		inj, _ := ResolveTargetInjection(repo, ctx, "unknown", "", "openai", "unknown")
		if inj != nil {
			t.Fatalf("inj = %+v, want nil", inj)
		}
	})
	t.Run("nil_repo_is_nil", func(t *testing.T) {
		inj, _ := ResolveTargetInjection(nil, ctx, "gpt-4o", "", "openai", "gpt-4o")
		if inj != nil {
			t.Fatalf("inj = %+v, want nil for a nil repo", inj)
		}
	})
}

func TestApplyPromptInjectionStackOrder(t *testing.T) {
	h, cleanup := setupHandlerForForward(t)
	defer cleanup()
	seedPromptInjection(t, h.Repo, &models.PromptInjection{TargetType: "model", Target: "gpt-4o", Kind: "system", Position: "append", Content: "TARGET-MARKER", Enabled: true})
	h.TokenSaver.SetSystemPrompt(true, "GLOBAL-HEAD", "GLOBAL-TAIL")
	ctx := context.WithValue(context.Background(), middleware.ApiKeyContextKey,
		&models.APIKey{ID: "k1", SystemPrompt: "KEY-MARKER"})
	ctx = translator.WithRequestedModel(ctx, "gpt-4o")
	body := []byte(`{"messages":[{"role":"user","content":"hi"}]}`)
	piped, _, _, _ := h.applyTokenSavers(ctx, body, false, "openai")
	piped = h.applyPromptInjection(ctx, piped, false, "openai", "gpt-4o", "gpt-4o", "")
	s := string(piped)
	for _, marker := range []string{"GLOBAL-HEAD", "GLOBAL-TAIL", "KEY-MARKER", "TARGET-MARKER"} {
		if !strings.Contains(s, marker) {
			t.Fatalf("body = %s, missing %s", s, marker)
		}
	}
	if !(strings.Index(s, "GLOBAL-HEAD") < strings.Index(s, "GLOBAL-TAIL") &&
		strings.Index(s, "GLOBAL-TAIL") < strings.Index(s, "KEY-MARKER") &&
		strings.Index(s, "KEY-MARKER") < strings.Index(s, "TARGET-MARKER")) {
		t.Fatalf("body = %s, want global, key, then target order", s)
	}
	// Idempotency at the handler layer: applying the stack twice injects once.
	again := h.applyPromptInjection(ctx, piped, false, "openai", "gpt-4o", "gpt-4o", "")
	if string(again) != string(piped) {
		t.Fatalf("second apply changed the body: %s", again)
	}
}

func TestApplyPromptInjectionScript(t *testing.T) {
	h, cleanup := setupHandlerForForward(t)
	defer cleanup()
	seedPromptInjection(t, h.Repo, &models.PromptInjection{
		TargetType: "combo", Target: "Gretonger", Kind: "script",
		Turns: []models.PromptScriptTurn{
			{Role: "user", Content: "SCRIPT-USER"},
			{Role: "assistant", Content: "SCRIPT-ASSISTANT"},
		},
		Enabled: true,
	})
	ctx := translator.WithRequestedModel(context.Background(), "Gretonger")
	body := []byte(`{"messages":[{"role":"user","content":"hi"}]}`)
	out := h.applyPromptInjection(ctx, body, false, "openai", "gpt-4o", "Gretonger", "Gretonger")
	s := string(out)
	if !strings.Contains(s, "SCRIPT-USER") || !strings.Contains(s, "SCRIPT-ASSISTANT") {
		t.Fatalf("body = %s, want the script turns", s)
	}
	if strings.Index(s, "SCRIPT-USER") > strings.Index(s, `"hi"`) {
		t.Fatalf("body = %s, want the script before the real user turn", s)
	}
}
