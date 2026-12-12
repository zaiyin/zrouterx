// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package chat

import (
	"strings"

	"zrouterx/proxy/internal/providers"
)

// Claude OAuth fingerprint alignment — opt-in per connection, default OFF.
//
// The body cloaking in claude_cloaking.go is always on for OAuth accounts
// because Anthropic 429s subscription tokens without it. This file is the
// next layer (decolua/9router 85e9243): presenting the official Claude Code
// client's header identity — User-Agent, x-app, anthropic-version and the
// oauth beta flag — instead of the gateway's own.
//
// WARNING: aligning a request fingerprint with the official client is a
// Terms-of-Service risk. If Anthropic detects the reshaping, the account
// can be banned. The operator who enables this per connection bears that
// risk; the dashboard edit modal and the README carry the same warning,
// and nothing here activates without the explicit per-connection flag.
//
// TLS ClientHello replay (decolua e7b88b3) is deliberately NOT implemented:
// the pinned tls-client (bogdanfinn/tls-client v1.16.0) ships browser
// profiles only — no Node/OpenSSL profile matching the official CLI — and
// presenting a Chrome ClientHello under a claude-cli User-Agent is a more
// detectable inconsistency than Go's own handshake. A custom uTLS
// ClientHelloSpec would need a captured spec of the real client, which is
// not available in this repo; inventing an unverified spec risks worse
// detection than doing nothing. Revisit when a captured spec exists.

// claudeFingerprintAlignKey is the providerSpecificData flag. Absent or
// false means the request leaves exactly as it did before this feature.
const claudeFingerprintAlignKey = "claudeFingerprintAlign"

// claudeOAuthBetaFlag is the beta the official client sends on OAuth
// requests (same value the usage endpoint requires, usage_claude.go).
const claudeOAuthBetaFlag = "oauth-2025-04-20"

// claudeFingerprintAlignEnabled reports the per-connection opt-in.
func claudeFingerprintAlignEnabled(connData *ConnectionData) bool {
	if connData == nil || connData.ProviderSpecificData == nil {
		return false
	}
	on, _ := connData.ProviderSpecificData[claudeFingerprintAlignKey].(bool)
	return on
}

// applyClaudeFingerprintHeaders rewrites cfg's static headers to the
// official client's identity. It only ever runs behind the opt-in above
// and an OAuth credential; the caller gates both. Operator-set values for
// anthropic-version win (a pinned version is a deliberate choice), while
// User-Agent and x-app are the identity being aligned, so they are set
// unconditionally. The beta flag merges with whatever is already there.
func applyClaudeFingerprintHeaders(cfg *providers.ProviderConfig) {
	if cfg == nil {
		return
	}
	headers := providers.WithHeader(cfg.StaticHeaders,
		"User-Agent", "claude-cli/"+ClaudeCLIVersion()+" (external, cli)")
	headers = providers.WithHeader(headers, "x-app", "cli")
	if strings.TrimSpace(headers["anthropic-version"]) == "" {
		headers = providers.WithHeader(headers, "anthropic-version", "2023-06-01")
	}
	merged := providers.MergeAnthropicBeta(headers["Anthropic-Beta"], claudeOAuthBetaFlag)
	headers = providers.WithHeader(headers, "Anthropic-Beta", merged)
	cfg.StaticHeaders = headers
}
