// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package chat

import (
	"strings"
	"testing"
)

func TestDetectAudioInputCapability(t *testing.T) {
	body := []byte(`{"model":"mix","messages":[{"role":"user","content":[{"type":"text","text":"transcribe"},{"type":"input_audio","input_audio":{"data":"AAAA","format":"wav"}}]}]}`)
	if !DetectRequiredCapabilities(body)["audioInput"] {
		t.Error("input_audio part must require audioInput")
	}
	text := []byte(`{"model":"mix","messages":[{"role":"user","content":"halo, ini soal audio"}]}`)
	if DetectRequiredCapabilities(text)["audioInput"] {
		t.Error("plain text mentioning audio must not require audioInput")
	}
}

func TestComboAudioPinRouting(t *testing.T) {
	h := visionRoutingHandler(t, map[string]any{
		"mix":  map[string]any{"audioModel": "gemini/gemini-2.5-flash"},
		"keep": map[string]any{},
	})
	caps := DetectRequiredCapabilities([]byte(`{"messages":[{"role":"user","content":[{"type":"input_audio","input_audio":{"data":"AAAA","format":"mp3"}}]}]}`))
	models, strategy, injected := h.applyCapacityAdapter(
		[]string{"deepseek/deepseek-chat"}, caps, "round-robin", "mix", "")
	if len(models) != 2 || models[0] != "gemini/gemini-2.5-flash" || len(injected) != 1 || strategy != "fallback" {
		t.Fatalf("audio request models=%v injected=%v strategy=%q, want pin first", models, injected, strategy)
	}
	// Text request: pin must not engage.
	models, _, _ = h.applyCapacityAdapter(
		[]string{"deepseek/deepseek-chat"}, map[string]bool{}, "fallback", "mix", "")
	if len(models) != 1 || models[0] != "deepseek/deepseek-chat" {
		t.Fatalf("text request models = %v, want unchanged", models)
	}
	// Combo without audioModel: no pin (capacity adapter may still act on
	// its own pools, but never with this combo's pin).
	if pin := h.comboAudioPin("keep"); pin != "" {
		t.Errorf("comboAudioPin(keep) = %q, want empty", pin)
	}
}

func TestComboStripAudioOptIn(t *testing.T) {
	h := visionRoutingHandler(t, map[string]any{
		"mix":  map[string]any{"stripAudioForTextOnly": true},
		"keep": map[string]any{},
	})
	if !h.comboStripAudio("mix", []string{"deepseek/deepseek-chat"}) {
		t.Error("opt-in combo with text-only member must strip audio")
	}
	if h.comboStripAudio("keep", []string{"deepseek/deepseek-chat"}) {
		t.Error("combo without opt-in must not strip audio")
	}
	body := []byte(`{"model":"mix","messages":[{"role":"user","content":[{"type":"text","text":"dengar"},{"type":"input_audio","input_audio":{"data":"AAAA","format":"wav"}}]}]}`)
	out := stripInlineAudioBytes(body)
	if strings.Contains(string(out), "AAAA") || !strings.Contains(string(out), "audio removed") {
		t.Errorf("stripInlineAudioBytes = %s, want placeholder, no audio data", out)
	}
	if !strings.Contains(string(out), "dengar") {
		t.Errorf("text content lost: %s", out)
	}
}
