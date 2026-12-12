---
bump: patch
---

feat(ratelimit): luqman-v1 concepts — per-IP gate, header quota capture, least-busy routing

Ported as concepts from luqman-v1/9router-go (MIT), implemented natively.
Per-key rate ceilings (RPM/TPM/RPH/RPD + concurrency + FIFO queue +
Retry-After, configured in the API key policy modal) already existed and
were not duplicated.

- Per-IP gate: global `ipRateLimitRpm` setting (Admin → Spam & abuse),
  default 0 = off. Sliding minute per client IP on public LLM endpoints,
  429 + Retry-After past the ceiling; loopback exempt; applies regardless
  of per-key IP allowlists (pre-auth abuse ceiling). In-memory, resets on
  restart.
- Quota capture from upstream headers (`x-ratelimit-*`,
  `anthropic-ratelimit-*`, `Retry-After`): stored per account (credential
  digest key, bounded, in-memory), shown in provider account info as
  "Quota (headers)". Remaining=0 with a future reset cools the account
  gate down until the reset (capped 1h); near-exhaustion is surfaced
  only. No headers = no snapshot, no behavior change.
- Least-busy combo strategy (opt-in per combo): members ordered by
  ascending provider in-flight (running + queued account gates); idle
  gateway keeps stored order. Quota-weighted now also receives real
  in-flight counts instead of zeros.

Skipped from luqman: browser-cookie extraction (separate risky batch,
adapted as gemini-web renewal), Playground, IDR currency, usage export.
