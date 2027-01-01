## Outbound Timeouts, Circuit Breakers & Retries (§5.8)

- Set explicit connect and read timeouts on every outbound client (usual: `2–3s` and `5–10s`), never the library's own default or none. A call known to take longer (AI generation, large files) sets its own limit in typed config, runs in a job where possible, and is never unlimited.
- Trip circuit breakers OPEN after consecutive failures/timeouts (returning `502` fail-fast, probing HALF-OPEN after cooldown).
- Retry only idempotent methods (`GET`, `PUT`, `DELETE`, or `POST` guarded by upstream idempotency key) using exponential backoff with full jitter.
- **No clear answer to a call that changes something is an unknown result**, not a failure: save the attempt before the call and send its id as the idempotency key. Before anything new is sent, ask the provider for the state, or repeat with the same key while it still keeps it ([Stripe](https://docs.stripe.com/error-low-level)). A scheduled job settles what stays open, or hands it to a person.
