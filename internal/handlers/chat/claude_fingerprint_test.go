// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package chat

import (
	"reflect"
	"strings"
	"testing"

	"zrouterx/proxy/internal/providers"
)

func TestClaudeFingerprintAlignEnabled(t *testing.T) {
	tests := []struct {
		name string
		conn *ConnectionData
		want bool
	}{
		{"nil connection", nil, false},
		{"no provider data", &ConnectionData{}, false},
		{"flag absent", &ConnectionData{ProviderSpecificData: map[string]any{}}, false},
		{"flag false", &ConnectionData{ProviderSpecificData: map[string]any{claudeFingerprintAlignKey: false}}, false},
		{"flag wrong type", &ConnectionData{ProviderSpecificData: map[string]any{claudeFingerprintAlignKey: "yes"}}, false},
		{"flag true", &ConnectionData{ProviderSpecificData: map[string]any{claudeFingerprintAlignKey: true}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := claudeFingerprintAlignEnabled(tt.conn); got != tt.want {
				t.Errorf("claudeFingerprintAlignEnabled() = %v, want %v", got, tt.want)
			}
		})
	}
}

// Toggle OFF must leave the header set byte-identical: the gate in
// fallback.go only calls applyClaudeFingerprintHeaders behind the flag, so
// this pins that a disabled connection's config is never mutated by the
// decision path.
func TestClaudeFingerprintToggleOffLeavesHeadersIdentical(t *testing.T) {
	cfg := &providers.ProviderConfig{StaticHeaders: map[string]string{
		"Anthropic-Beta": "prompt-caching-scope-2026-01-05",
	}}
	before := map[string]string{"Anthropic-Beta": "prompt-caching-scope-2026-01-05"}
	conn := &ConnectionData{ProviderSpecificData: map[string]any{}}
	if claudeFingerprintAlignEnabled(conn) {
		applyClaudeFingerprintHeaders(cfg)
	}
	if !reflect.DeepEqual(cfg.StaticHeaders, before) {
		t.Errorf("headers mutated with toggle off: %v, want %v", cfg.StaticHeaders, before)
	}
}

func TestApplyClaudeFingerprintHeaders(t *testing.T) {
	cfg := &providers.ProviderConfig{StaticHeaders: map[string]string{
		"Anthropic-Beta": "prompt-caching-scope-2026-01-05",
		"User-Agent":     "zrouterx",
	}}
	applyClaudeFingerprintHeaders(cfg)
	h := cfg.StaticHeaders
	if want := "claude-cli/" + ClaudeCLIVersion() + " (external, cli)"; h["User-Agent"] != want {
		t.Errorf("User-Agent = %q, want %q", h["User-Agent"], want)
	}
	if h["x-app"] != "cli" {
		t.Errorf("x-app = %q, want cli", h["x-app"])
	}
	if h["anthropic-version"] != "2023-06-01" {
		t.Errorf("anthropic-version = %q, want 2023-06-01", h["anthropic-version"])
	}
	if !strings.Contains(h["Anthropic-Beta"], claudeOAuthBetaFlag) ||
		!strings.Contains(h["Anthropic-Beta"], "prompt-caching-scope-2026-01-05") {
		t.Errorf("Anthropic-Beta = %q, want merged oauth + existing flag", h["Anthropic-Beta"])
	}
}

func TestApplyClaudeFingerprintHeadersKeepsOperatorVersion(t *testing.T) {
	cfg := &providers.ProviderConfig{StaticHeaders: map[string]string{
		"anthropic-version": "2024-01-01",
	}}
	applyClaudeFingerprintHeaders(cfg)
	if cfg.StaticHeaders["anthropic-version"] != "2024-01-01" {
		t.Errorf("operator anthropic-version overwritten: %q", cfg.StaticHeaders["anthropic-version"])
	}
	// Idempotent: a second application must not duplicate the beta flag.
	applyClaudeFingerprintHeaders(cfg)
	if n := strings.Count(cfg.StaticHeaders["Anthropic-Beta"], claudeOAuthBetaFlag); n != 1 {
		t.Errorf("oauth beta flag appears %d times, want 1", n)
	}
}
