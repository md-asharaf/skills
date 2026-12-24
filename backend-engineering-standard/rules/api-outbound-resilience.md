---
title: Outbound Timeouts, Circuit Breakers, and Retries
impact: HIGH
sections: "§5.8"
enforced_by: semgrep (py-http-missing-timeout, go-no-default-http-client) + Go noctx/bodyclose + review
---

## Outbound Timeouts, Circuit Breakers & Retries (§5.8)

- Set explicit connect (`2–3s`) and read (`5–10s`) timeouts on every outbound client (no default/60s/infinite timeouts). A call known to take longer (AI generation, large files) sets its own limit in typed config, runs in a job where possible, and is never unlimited.
- Trip circuit breakers OPEN after repeated consecutive failures/timeouts (returning `502` fail-fast, probing HALF-OPEN after cooldown).
- Retry only idempotent methods (`GET`, `PUT`, `DELETE`, or `POST` guarded by upstream idempotency key) using exponential backoff with full jitter.
