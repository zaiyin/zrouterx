### Added

- **Claude OAuth fingerprint alignment (opt-in, default OFF).** Per-connection
  `providerSpecificData.claudeFingerprintAlign` presents the official Claude
  Code client's header identity (`User-Agent: claude-cli/…`, `x-app: cli`,
  `anthropic-version`, `oauth-2025-04-20` beta) on OAuth accounts
  (decolua/9router `85e9243`). The Edit Connection modal and README carry the
  warning: detection can ban the account; the operator bears the risk.
  TLS ClientHello replay (`e7b88b3`) is deliberately deferred — the pinned
  tls-client ships browser profiles only, and a Chrome handshake under a
  `claude-cli` User-Agent is a more detectable inconsistency than Go's own.
- **Gemini-web cookie renewal control + status.** The pre-existing rotation
  loop gains a per-connection opt-out (`cookieAutoRenew: false`; absent keeps
  current on-behavior, `GEMINI_WEB_ROTATION=off` stays the global kill-switch)
  and the last renewal outcome now surfaces in account info
  (`cookieRenewStatus`). Failed renewal keeps the old cookie. Warning in the
  modal and README: a cookie still live in a browser can be invalidated by
  the two rotations; import from a closed Incognito window.
- **Doc counts regenerated** via `make readme-count`: providers 344 → 407
  (API-key 265 → 323, OAuth 34, free 34 → 36, web-cookie 11 → 13) across
  README and wiki.

### Not in this change

- OpenCode fingerprint pin: already present (`opencode_stealth.go`,
  Bun/BoringSSL ClientHelloSpec + header order) and not a toggle — the
  upstream gate rejects other handshakes outright.
- Autoclaw account farming: refused, not implemented.
