### Added

- Per-key limit refusals now carry decolua/9router error codes (upstream
  decolua/9router@8c6fb55 parity): an expired key answers `401` with code
  `key_expired`, and a key that spent its configured USD/token period
  budget answers `429` with code `quota_exceeded` (was a generic `402`),
  keeping the `Retry-After` period reset and `X-Budget-*` headers. The
  budget columns, period windows (daily/weekly/monthly/total), expiry and
  the key-editor UI already existed; unconfigured keys are unchanged.
- A usage read that shows quota available again releases a 429-limited
  account's cooldown and per-model locks immediately (upstream
  decolua/9router@d70dace parity), instead of waiting out the stored
  deadline after an external reset. A 429 stamped after the read began
  still wins; 401/403 state is never released this way.
- Responses-API SSE streams now stall after 120s without data by default
  (decolua parity), surfacing as a routable `504` so combos can fail over.
  Per-provider `stallTimeoutMs` still wins;
  `ZROUTERX_RESPONSES_STALL_TIMEOUT_MS` overrides the default. Other
  streams keep the existing 6-minute budget.

### Changed

- Billing-exhausted `402` accounts get a 24-hour hold-out instead of a
  permanent park (giienew/9router-pro pro.33): no auto-prune eviction and
  no disabled-reason stamp, an upstream-named shorter reset is honoured,
  and the account returns on expiry or as soon as a usage read proves a
  top-up landed.
- The dashboard session cookie's `Secure` flag now follows the transport:
  direct TLS counts as HTTPS (previously only `X-Forwarded-Proto` or
  `AUTH_COOKIE_SECURE=true` did), plain HTTP on a LAN IP:port still omits
  it so login keeps working, and logout mirrors the same decision.
