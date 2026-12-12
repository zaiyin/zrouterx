// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package chat

import (
	"strings"
	"testing"

	"zrouterx/proxy/internal/db"
)

// Batch 8 (MIBP vision routing): per-combo vision pin + image redaction.

func visionRoutingHandler(t *testing.T, strategies map[string]any) *ChatHandler {
	t.Helper()
	database, cleanup := setupChatTestDB(t)
	t.Cleanup(cleanup)
	repo := db.NewRepo(database)
	if err := repo.UpdateSettingsRaw(map[string]any{"comboStrategies": strategies}); err != nil {
		t.Fatalf("UpdateSettingsRaw: %v", err)
	}
	return NewChatHandler(repo)
}

func TestComboVisionPinFloatsToFront(t *testing.T) {
	h := visionRoutingHandler(t, map[string]any{
		"mix": map[string]any{"visionModel": "ag/gemini-3.8-flash-high"},
	})
	models, strategy, injected := h.applyCapacityAdapter(
		[]string{"deepseek/deepseek-chat", "ag/gemini-3.8-flash-high"},
		map[string]bool{"vision": true}, "round-robin", "mix", "")
	if len(models) != 2 || models[0] != "ag/gemini-3.8-flash-high" {
		t.Fatalf("models = %v, want pin first", models)
	}
	if strategy != "fallback" {
		t.Errorf("strategy = %q, want fallback", strategy)
	}
	if len(injected) != 0 {
		t.Errorf("injected = %v, want none (pin is a member)", injected)
	}
}

func TestComboVisionPinPrependsNonMember(t *testing.T) {
	h := visionRoutingHandler(t, map[string]any{
		"mix": map[string]any{"visionModel": "ag/gemini-3.8-flash-high"},
	})
	models, _, injected := h.applyCapacityAdapter(
		[]string{"deepseek/deepseek-chat"},
		map[string]bool{"vision": true}, "fallback", "mix", "")
	if len(models) != 2 || models[0] != "ag/gemini-3.8-flash-high" || len(injected) != 1 {
		t.Fatalf("models=%v injected=%v, want pin prepended+injected", models, injected)
	}
	// Text-only request: pin must not engage.
	models, _, _ = h.applyCapacityAdapter(
		[]string{"deepseek/deepseek-chat"},
		map[string]bool{}, "fallback", "mix", "")
	if len(models) != 1 {
		t.Fatalf("text request models = %v, want unchanged", models)
	}
}

func TestComboStripImagesOptIn(t *testing.T) {
	h := visionRoutingHandler(t, map[string]any{
		"mix":  map[string]any{"stripImagesForTextOnly": true},
		"keep": map[string]any{},
	})
	if !h.comboStripImages("mix", []string{"deepseek/deepseek-chat"}) {
		t.Error("opt-in combo with text-only member must strip")
	}
	if h.comboStripImages("keep", []string{"deepseek/deepseek-chat"}) {
		t.Error("combo without opt-in must not strip")
	}
	body := []byte(`{"model":"mix","messages":[{"role":"user","content":[{"type":"text","text":"look"},{"type":"image_url","image_url":{"url":"data:image/png;base64,AAAA"}}]}]}`)
	out := stripInlineImagesBytes(body)
	if strings.Contains(string(out), "base64") || !strings.Contains(string(out), "image removed") {
		t.Errorf("stripInlineImagesBytes = %s, want placeholder, no image data", out)
	}
	if !strings.Contains(string(out), "look") {
		t.Errorf("text content lost: %s", out)
	}
}
