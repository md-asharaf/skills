---
title: Short Transactions, Unit of Work, and Transactional Outbox
impact: CRITICAL
sections: "§6.3, §6.4, §6.5"
enforced_by: semgrep (ts-no-network-in-transaction, ts-no-direct-provider-call) + forbidden-import architecture check + review
---

## Transactions, Append-Only Logs & Outbox

### Short Transactions & Unit of Work (§6.3)
- Multi-table mutations run via the repository's `transaction(tx => ...)` runner and stay short (default below `100ms`).
- **Zero network I/O inside transactions** (no HTTP, email, SMS, storage, or webhook calls).
- **One connection per transaction:** every query inside runs on the transaction's own connection, also in the helpers it calls. Taking a second connection from the pool while holding one stops the whole service when enough requests do it together.

### Append-Only Logs (§6.4)
- Audit trails, outbox events, and ledgers are append-only, written inside the mutating transaction, and never updated/deleted in place (retention policies aside).

### Jobs & Transactional Outbox (§6.5)
- Trigger external side effects (email, SMS, chat, webhooks, provider calls, cache/search sync) **only** by inserting a job or outbox record inside the same DB transaction as the state change; asynchronous workers dispatch with backoff.
- **Synchronous exception:** When the response itself needs the provider's result (OAuth token exchange, presigned URL, payment authorization the caller waits for), the service calls it through a port, outside any transaction, with §5.8 timeouts and an upstream idempotency key if it changes state.
- Never fire-and-forget, and never call provider SDKs or HTTP clients directly from controllers/services. Example: [../references/examples.md](../references/examples.md).
- **Several receivers of one event:** delivery is recorded for each receiver, apart from the event (such as one job for each), so that one that fails neither stops nor repeats the others. A receiver saves the id of the event together with its change, so that a second delivery changes nothing ([Microsoft](https://learn.microsoft.com/en-us/azure/architecture/patterns/idempotent-consumer)).
- **Several workers:** a worker claims a job in one statement (such as `FOR UPDATE SKIP LOCKED`), so that two never take the same one. An unfinished claim ends after a time limit, because the worker may have died. A worker that needs longer renews its claim, and saves its result only while the claim is still its own. A job can still start twice, so each one is safe to repeat (§5.6).
