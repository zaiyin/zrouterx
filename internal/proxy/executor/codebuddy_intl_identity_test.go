// 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id
package executor

import (
	"testing"

	"zrouterx/proxy/internal/providers"
)

// TestCodebuddyIntlIdentityUnified pins the ZRouterX intl identity: chat and
// registry surfaces keep the real IDE 4.12.1 identity (9capn port), while
// the upstream CLI constants remain distinct for surfaces that reference
// them. This deliberately diverges from upstream's CLI unification.
func TestCodebuddyIntlIdentityUnified(t *testing.T) {
	wantUA := codebuddyIntlUserAgent

	// Surface 1: chat lane (codebuddyHeaders intl branch)
	intlReq := &Request{
		Provider: "codebuddy-intl",
		Body:     []byte(`{"messages":[{"role":"user","content":"hi"}]}`),
	}
	intlCfg := &providers.ProviderConfig{BaseURL: "https://www.codebuddy.ai/v2/chat/completions"}
	chatH := codebuddyHeaders(intlReq, intlCfg, intlReq.Body)
	if chatH["User-Agent"] != wantUA {
		t.Errorf("chat lane UA = %q, want %q", chatH["User-Agent"], wantUA)
	}
	if chatH["X-IDE-Version"] != codebuddyIntlPlatformVersion {
		t.Errorf("chat lane X-IDE-Version = %q, want %q", chatH["X-IDE-Version"], codebuddyIntlPlatformVersion)
	}
	if chatH["X-IDE-Type"] != codebuddyIntlPlatform || chatH["X-IDE-Name"] != codebuddyIntlPlatform {
		t.Errorf("chat lane X-IDE-Type/Name = %q/%q, want %q", chatH["X-IDE-Type"], chatH["X-IDE-Name"], codebuddyIntlPlatform)
	}

	// Surface 2: registry entry (providers.KnownProviders)
	reg := providers.KnownProviders["codebuddy-intl"]
	if reg.StaticHeaders["User-Agent"] != wantUA {
		t.Errorf("registry UA = %q, want %q", reg.StaticHeaders["User-Agent"], wantUA)
	}
	if reg.StaticHeaders["X-IDE-Version"] != codebuddyIntlPlatformVersion {
		t.Errorf("registry X-IDE-Version = %q, want %q", reg.StaticHeaders["X-IDE-Version"], codebuddyIntlPlatformVersion)
	}
	if providers.CodebuddyIntlVersion == codebuddyCLIVersion {
		t.Errorf("upstream intl CLI version (%q) must differ from CN version (%q)", providers.CodebuddyIntlVersion, codebuddyCLIVersion)
	}
}

// TestCodebuddyIntlAgentHeaders pins the two missing agent headers on the intl
// chat lane: X-Agent-Type=main (purpose=conversation → main) and
// X-Agent-Runtime=other (hosted SaaS agent, not local).
func TestCodebuddyIntlAgentHeaders(t *testing.T) {
	intlReq := &Request{
		Provider: "codebuddy-intl",
		Body:     []byte(`{"messages":[{"role":"user","content":"hi"}]}`),
	}
	intlCfg := &providers.ProviderConfig{BaseURL: "https://www.codebuddy.ai/v2/chat/completions"}
	h := codebuddyHeaders(intlReq, intlCfg, intlReq.Body)
	if h["X-Agent-Type"] != "main" {
		t.Errorf("X-Agent-Type = %q, want main", h["X-Agent-Type"])
	}
	if h["X-Agent-Runtime"] != "other" {
		t.Errorf("X-Agent-Runtime = %q, want other", h["X-Agent-Runtime"])
	}
}

// TestCodebuddyCNIdentityUntouched pins that the CN lane keeps its own
// version (codebuddyCLIVersion = 2.133.1) and does NOT pick up the intl bump.
func TestCodebuddyCNIdentityUntouched(t *testing.T) {
	cnReq := &Request{
		Provider: "codebuddy-cn",
		Body:     []byte(`{"messages":[{"role":"user","content":"hi"}]}`),
	}
	cnCfg := &providers.ProviderConfig{BaseURL: "https://copilot.tencent.com/v2/chat/completions"}
	h := codebuddyHeaders(cnReq, cnCfg, cnReq.Body)
	wantCN := "CLI/" + codebuddyCLIVersion + " CodeBuddy/" + codebuddyCLIVersion
	if h["User-Agent"] != wantCN {
		t.Errorf("CN UA = %q, want %q (must stay on CN constant)", h["User-Agent"], wantCN)
	}
	if h["X-Agent-Type"] == "main" {
		t.Error("CN lane must not gain X-Agent-Type=main (intl-only)")
	}
}
