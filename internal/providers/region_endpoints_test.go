package providers

import (
	"strings"
	"testing"
)

func TestRegionBaseURL(t *testing.T) {
	tests := []struct {
		name     string
		provider string
		psd      map[string]any
		want     string
		wantOK   bool
	}{
		{"intl chosen", "bigmodel", map[string]any{"region": "intl"}, "https://api.z.ai/api/paas/v4/chat/completions", true},
		{"cn chosen", "bigmodel", map[string]any{"region": "cn"}, "https://open.bigmodel.cn/api/paas/v4/chat/completions", true},
		{"no region keeps default", "bigmodel", map[string]any{}, "", false},
		{"nil psd keeps default", "stepfun", nil, "", false},
		{"unknown region keeps default", "stepfun", map[string]any{"region": "moon"}, "", false},
		{"provider without regions", "openai", map[string]any{"region": "intl"}, "", false},
		{"cn-only provider has no intl", "internlm", map[string]any{"region": "intl"}, "", false},
		{"case and space tolerant", "minimax-cn", map[string]any{"region": " Intl "}, "https://api.minimax.io/v1/chat/completions", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := RegionBaseURL(tt.provider, tt.psd)
			if ok != tt.wantOK || got != tt.want {
				t.Errorf("RegionBaseURL(%q) = %q,%v want %q,%v", tt.provider, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

// Every provider with a region choice must advertise it in the catalog with
// intl as the new-connection default, and its cn endpoint must be the
// registry default so existing connections (no stored region) do not move.
func TestRegionProvidersRegistryConsistency(t *testing.T) {
	for provider, byRegion := range regionEndpoints {
		meta, ok := ProviderRegistry[provider]
		if !ok {
			t.Errorf("%s: not in registry", provider)
			continue
		}
		if meta.DefaultRegion != "intl" {
			t.Errorf("%s: DefaultRegion = %q, want intl", provider, meta.DefaultRegion)
		}
		seen := map[string]bool{}
		for _, r := range meta.Regions {
			seen[r.ID] = true
		}
		if !seen["intl"] || !seen["cn"] {
			t.Errorf("%s: registry Regions = %v, want intl+cn", provider, meta.Regions)
		}
		cfg, ok := KnownProviders[provider]
		if !ok {
			t.Errorf("%s: not in KnownProviders", provider)
			continue
		}
		if cfg.BaseURL != byRegion["cn"] {
			t.Errorf("%s: registry BaseURL %q != cn region endpoint %q (existing connections would move)", provider, cfg.BaseURL, byRegion["cn"])
		}
	}
}

func TestCNOnlyProvidersHaveNotice(t *testing.T) {
	for provider := range cnOnlyProviders {
		meta, ok := ProviderRegistry[provider]
		if !ok {
			t.Errorf("%s: not in registry", provider)
			continue
		}
		if meta.Notice == nil || !strings.Contains(meta.Notice.Text, "China-domain endpoint only") {
			t.Errorf("%s: missing CN-only notice hint", provider)
		}
		if HasRegionEndpoints(provider) {
			t.Errorf("%s: CN-only but has region endpoints", provider)
		}
	}
}

func TestDerivedModelsListURLForRegion(t *testing.T) {
	if got := DerivedModelsListURLForRegion("stepfun", map[string]any{"region": "intl"}); got != "https://api.stepfun.ai/v1/models" {
		t.Errorf("intl models URL = %q", got)
	}
	if got := DerivedModelsListURLForRegion("stepfun", nil); got != "https://api.stepfun.com/v1/models" {
		t.Errorf("default models URL = %q", got)
	}
}
