// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package providers

import (
	"slices"
	"testing"
)

// Registry duplicates removed 2026-12-12: same endpoint, same service,
// ported twice from different registries. The surviving entry keeps the
// catalog; the removed id resolves to it so old model references and
// connections stored under the old id keep working.
var dedupedProviders = map[string]string{
	"nara":                   "nararoute",
	"featherless-ai":         "featherless",
	"xiaomi-mimo-token-plan": "xiaomi-tokenplan",
	"alibaba":                "qwen-cloud",
	"alims-intl":             "qwen-cloud",
	"alitp-intl":             "qwen-cloud-token-plan",
	"doubao":                 "volcengine",
	"volcengine-ark":         "volcengine-coding-plan",
	"kimi-coding":            "kimi",
	"amazon-q":               "kiro",
}

func TestDedupedProvidersRemovedAndAliased(t *testing.T) {
	for removed, keeper := range dedupedProviders {
		if _, ok := ProviderRegistry[removed]; ok {
			t.Errorf("ProviderRegistry still contains duplicate %q", removed)
		}
		if _, ok := KnownProviders[removed]; ok {
			t.Errorf("KnownProviders still contains duplicate %q", removed)
		}
		if _, ok := ProviderRegistry[keeper]; !ok {
			t.Errorf("keeper %q missing from ProviderRegistry", keeper)
		}
		if got := ResolveAlias(removed); got != keeper {
			t.Errorf("ResolveAlias(%q) = %q, want %q", removed, got, keeper)
		}
		if !slices.Contains(LegacyProviderIDs(keeper), removed) {
			t.Errorf("LegacyProviderIDs(%q) does not contain %q", keeper, removed)
		}
	}
}

func TestNaraModelsSurviveUnderNararoute(t *testing.T) {
	models := ProviderModels["nararoute"]
	for _, want := range []string{"agnes-2.0-flash", "minimax-m3-free", "qwen3.8-27b"} {
		if !slices.Contains(models, want) {
			t.Errorf("ProviderModels[nararoute] missing %q (have %v)", want, models)
		}
	}
}
