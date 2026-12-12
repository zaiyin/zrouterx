### Dashboard: custom providers show their name, not the synthetic id

- A custom compatible node persists under `openai-compatible-chat-<suffix>`
  (likewise `anthropic-compatible-…`, `custom-embedding-…`), and several
  dashboard surfaces rendered that raw id as the provider label: Monitoring
  top/fastest providers and models, Quota Tracker, combo member chips and
  the Model Arena, usage breakdown and node health, combo flow, compression
  and cache analytics, proxy-pool bindings, free-tier/health rows, savings
  ledger, jailbreak bindings, media combo models, and API-key model
  allowlist chips.
- New shared helper `web/src/lib/providerDisplay.ts`:
  `providerDisplayName` resolves a stored id to the node's configured name
  with its model-id prefix as a secondary hint (`Nara AI · nara`), catalog
  name for registry providers, and the chosen suffix — never the raw
  synthetic id — when the node row is not at hand. `modelRefDisplayName`
  swaps a raw node-id segment in a stored model reference for the prefix
  (`prefix/model`). Analytics' existing helper now re-exports this one.
- Views that name providers fetch the node list alongside their existing
  data; the raw id remains available as a tooltip where the label changed.
  Stored ids, routing, combo/ACL values and API contracts are unchanged —
  display only. Raw JSON ACL editors and click-to-edit model fields still
  show the stored value, by design.
- The providers overview no longer shows a duplicate card when a custom
  node's prefix collides with a registry provider id/alias and that
  registry entry holds no connections of its own; a registry entry with
  its own connections is never hidden.

### Registry: same-endpoint duplicates removed (406 → 396 providers)

- Auditing every registry BaseURL found ten entries that were the same
  service ported twice from different registries. Removed, with the
  surviving entry inheriting the merged static model list:
  `nara` → `nararoute` (identical `router.bynara.id` endpoint; nararoute
  kept because it holds the live connection), `featherless-ai` →
  `featherless`, `xiaomi-mimo-token-plan` → `xiaomi-tokenplan`,
  `alibaba` + `alims-intl` → `qwen-cloud`, `alitp-intl` →
  `qwen-cloud-token-plan`, `doubao` → `volcengine`, `volcengine-ark` →
  `volcengine-coding-plan`, `kimi-coding` → `kimi`, `amazon-q` → `kiro`.
- Every removed id resolves to its survivor through the alias map, and
  the connection lookup consults legacy ids, so model references
  (`nara/<model>`, …) and connections stored under a removed id keep
  working. A custom node whose prefix matches a removed id still wins
  resolution, as before.
- Same-endpoint pairs that are genuinely different lanes stay:
  llama-cpp/llamafile (different local software), anthropic/claude
  (API-key vs OAuth), cline/clinepass (distinct plans), ghe-copilot/
  github (enterprise vs github.com), openference/openference-api
  (OAuth vs API-key), ovh/ovhcloud (keyless vs API-key), ollama/
  ollama-cloud (local vs cloud).

### Provider page: Import from /models on every API-key provider

- `nararoute` showed Available Models (0) with only Add Model and Sync
  Catalog: it is a passthrough provider with no static catalog, no
  hand-registered models URL, and the Import button was gated by a
  hand-copied 12-provider list.
- The backend now derives the OpenAI-style `GET /models` sibling from
  any registry provider's chat-completions BaseURL
  (`DerivedModelsListURL`, web-cookie lanes excluded), so the capability
  flag, Check Latest Models, Sync Models and Import from /models work
  on every API-key provider page, authenticated with the connection's
  own key. Upstream failures surface the HTTP status and response body
  instead of a bare code. The Import button now reads the same backend
  capability flag as its neighbours. `nararoute` also inherits the
  static model seed from the removed `nara` entry, so its list is not
  empty before the first import.

### Export Keys: `name|key` format

- Copy per item and Copy All in Export Keys now produce `name|key`
  (no spaces), matching the share-provider keys block, instead of
  `name: key` / bare key.

- Verified: frontend suite 1216 pass (1 pre-existing LoginView failure;
  one precompress timeout under parallel load passes standalone),
  `make build`, `make vet-svelte` at baseline (0 unresolved, 63),
  `go test ./...` with only the two known pre-existing failures
  (handlers/media SSRF, tunnel DNS environment), runtime root 200 +
  `/api/version` 1.5.87 on the VM gateway, stopped afterwards.
