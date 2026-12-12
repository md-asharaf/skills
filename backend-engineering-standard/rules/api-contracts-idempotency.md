---
title: API Envelopes, Correlation, Rate Limits, and Idempotency
impact: HIGH
sections: "§5.1, §5.2, §5.3, §5.4, §5.5, §5.6, §5.7"
enforced_by: integration tests + boot smoke probe + review
---

## API Contracts, Tracing & Idempotency (§5.1–§5.7)

### Standard Success Envelopes (§5.1)
- Single resource: `{ data }`. Collection: `{ data, pagination: { page, pageSize, total, totalPages } }`. Async queued (`202`): `{ data: { jobId, status } }`.

### Request Correlation (`req_...` & `X-Request-Id`, §5.2)
- Assign a unique `req_...` `requestId` per request via async context (`AsyncLocalStorage`), attach `X-Request-Id` on all responses, and include it in all logs, error envelopes, and audit rows.

### Versioned Routing Namespaces (§5.3)
- Prefix versioned APIs (e.g. `/api/v1`) and partition by surface (`/public`, `/app` or `/me`, `/admin`, `/webhooks`). Breaking contract changes require a new version prefix, not silent in-place mutation.

### Tiered Rate Limiting (§5.4)
- Enforce Redis-backed rate limits per surface: strict burst/sliding limits on auth routes, site-key/IP quotas on public routes (refunding cache hits where specified), and caps on uploads/bulk mutations.

### Payload Caps (`413`, §5.5)
- Enforce explicit body, rich-text, and bulk-array caps before full parsing, rejecting oversized payloads immediately with `413 PAYLOAD_TOO_LARGE`.

### Distributed Idempotency (`Idempotency-Key`, §5.6)
- Non-idempotent mutating `POST` endpoints (orders, charges, transfers) must support `Idempotency-Key` with atomic check-and-set in Redis/PostgreSQL: return `409` while in-flight, replay the stored response once completed, and reject key reuse with a mismatched payload. Background jobs enforce idempotency via `(jobId, targetVersion)`.

### Direct Presigned Uploads (§5.7)
- Never buffer uploaded file bytes in API memory or local disk. Flow: `presign` (validate MIME/size) -> direct client PUT to object storage -> `confirm`.
