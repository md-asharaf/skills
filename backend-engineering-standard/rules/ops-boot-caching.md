---
title: Boot Reconciliation, Health Probes, Graceful Shutdown, and Caching
impact: MEDIUM-HIGH
sections: "§7.1, §7.2, §7.3, §7.4, §7.5, §8.1, §8.2, §8.3, §8.4"
enforced_by: runtime boot smoke test + integration tests + review
---

## Boot Health, Graceful Shutdown & Caching

### Startup Reconciliation & Drift Detection (§7.1, §7.2)
- Before serving traffic, verify DB/cache connectivity, pending migrations, catalog-vs-metadata schema drift, stuck `RUNNING` jobs from crashed workers, and stale local caches.
- A drift check compares the expected schema with the live database and names every difference.

### Health Checks (§7.3)
Two routes, such as `/health/live` and `/health/ready`:
- **Live:** `200` when process/event loop is responsive.
- **Ready:** `200` only when pools, caches, and reconciliation are healthy; `503` otherwise.

### Graceful Shutdown (§7.4)
- On `SIGTERM`/`SIGINT`: flip readiness to `503`, stop new connections, drain in-flight requests within a time limit (usual: `15–30s`, and shorter than the one of the platform), take no new jobs and let active steps finish, close pools, and exit `0` (or `1` on drain timeout).

### Fair Sharing Between Customers (§7.5)
- Limit how much of one customer's work runs at the same time in queues, webhooks, imports and heavy reads, so that the others keep moving. The limit is typed config, and a test shows that one customer's full queue does not delay another.
- Periodic work handles each customer in its own transaction; an error for one is recorded and the round goes on.

### Caching & HTTP `Cache-Control` (§8)
- **Versioned keys (§8.1):** a key names the version of its format, the customer, the version of the data and a hash of the query. Every entry has a time limit and a size limit.
- **Event-driven invalidation (§8.2):** Increment a monotonic boundary/entity version counter on mutation (via outbox/transaction) instead of `KEYS *` or `FLUSHDB`.
- **Short in-process caches (§8.3):** Keep ultra-short (`<= 5s` TTL) and purge immediately on `LISTEN/NOTIFY` or Redis pub/sub invalidation.
- **HTTP headers (§8.4):** Authenticated/visitor routes: `Cache-Control: private, no-store`. Public signed/cacheable routes: explicit `public, max-age=...` per spec.
