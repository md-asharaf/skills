---
title: Outbound Timeouts, Circuit Breakers, and Retries
impact: HIGH
sections: "§5.8"
enforced_by: semgrep (py-http-missing-timeout, go-no-default-http-client) + Go noctx/bodyclose + review
---

## Outbound Timeouts, Circuit Breakers & Retries (§5.8)

- Set explicit connect and read timeouts on every outbound client (usual: `2–3s` and `5–10s`), never the library's own default or none. A call known to take longer (AI generation, large files) sets its own limit in typed config, runs in a job where possible, and is never unlimited.
- Trip circuit breakers OPEN after repeated consecutive failures/timeouts (returning `502` fail-fast, probing HALF-OPEN after cooldown).
- Retry only idempotent methods (`GET`, `PUT`, `DELETE`, or `POST` guarded by upstream idempotency key) using exponential backoff with full jitter.
