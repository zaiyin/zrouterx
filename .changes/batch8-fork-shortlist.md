### Fork shortlist (batch 8): WARP sidecars, vision routing, key groups, backup coverage, dedup

Ports and gap-fills from the VansRouter / MIBP / serenhope / 9capn /
thunderkex forks. Several shortlist items already shipped in earlier
versions (WARP container lane, capacity-adapter vision pool, empty-200
fall-through, CodeBuddy 14018 + LRU/backoff gate, Qoder executor); this
batch fills what was missing. Risky items are opt-in, default OFF, with
warnings — the operator bears the risk.

- **WARP sidecar endpoints** (VansRouter): the OpenCode free lane can now
  rotate across operator-run WARP sidecar proxies (`socks5://`/`http://`,
  max 8, health-probed) instead of recreating a local Docker container —
  the only shape that works when ZRouterX itself runs in Docker. Optional
  fall-back-to-direct when every endpoint is down; otherwise fail-closed.
  Dashboard card gains the endpoint editor, the fallback toggle, and a
  rate-limit-evasion warning (also in README).
- **Vision routing per combo** (MIBP): `visionModel` pins the model that
  serves image-bearing requests to a combo; `stripImagesForTextOnly`
  redacts inline images to a placeholder when the chain may land on a
  text-only member. Both opt-in per combo, edited on the combo card.
- **Key groups with a shared cap** (serenhope): a billing team's
  `max_budget_usd` window is now enforced as a shared pool — a key is
  refused (429 `quota_exceeded`, group named) once the group's spend
  reaches the cap, even if its own budget has room. Previously the ceiling
  only raised a notification.
- **Backup coverage** (serenhope): exports now carry every kv scope
  (autoBackup remote credentials redacted), `plans`, `teams`,
  `apiKeyBillingTeams`, the key's `billingTeamId`, and the log tables
  (`auditLog`, `securityLog`, `guardrail_logs`, newest 10k rows each).
  Restore is presence-gated per section, so older backups restore exactly
  as before; import validation is unchanged. The usage ledger is not
  exported — the SQLite auto-backup is its backup.
- **Key-access case-variant audit** (MIBP): combo/provider ACL membership
  is now case-insensitive like the model allowlist, and the gate resolves
  combo names case-insensitively, so the two gates cannot disagree.
  `/v1/systemone` already passed the same gate; video poll is a stub that
  never dials upstream.
- **Paragraph dedup** (thunderkex): opt-in Token Saver toggle collapsing a
  large paragraph repeated inside one request to a marker after its first
  occurrence. System prompts and tool results are never rewritten.
- Credit/billing exhaustion stays account-scoped (VansRouter), pinned by
  regression tests alongside the existing empty-200 fall-through.
