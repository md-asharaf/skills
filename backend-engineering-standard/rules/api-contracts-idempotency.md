---
title: API Envelopes, Correlation, Rate Limits, and Idempotency
impact: HIGH
sections: "§5.1, §5.2, §5.3, §5.4, §5.5, §5.6, §5.7, §5.9"
enforced_by: semgrep (idempotency-key-needs-boundary) + integration tests + boot smoke probe + review
---

## API Contracts, Tracing & Idempotency (§5.1–§5.7, §5.9)

### Standard Success Envelopes (§5.1)
- Single resource: `{ data }`. Collection: `{ data, nextCursor }` for cursor/keyset pagination (preferred for large or append-heavy tables) or `{ data, pagination: { page, pageSize, total, totalPages } }` for offset pagination. Async queued (`201`/`202`): `{ data: { id/jobId, status } }`. Non-JSON media or probe streams (`m3u8`, `vtt`, binary downloads) follow their explicit protocol contract.

### Request Correlation (`req_...` & `X-Request-Id`, §5.2)
- Assign a fresh server-generated `req_...` `requestId` per HTTP request via async context (`AsyncLocalStorage` or equivalent), ignoring caller-supplied IDs, attach `X-Request-Id` on all responses, bind authenticated boundary IDs (`projectId`/`workspaceId`/`organisationId`) to the log context, and propagate correlation/entity IDs (`requestId`, `jobId`, `deliveryId`) across logs, error envelopes, background jobs, and audit rows.

### Versioned Routing Namespaces (§5.3)
- Prefix versioned APIs (e.g. `/api/v1`) and partition by surface (`/public`, `/app` or `/me`, `/admin`, `/webhooks`). Breaking contract changes require a new version prefix, not silent in-place mutation.

### Tiered Rate Limiting (§5.4)
- Rate-limit the surfaces that need it (login, public, upload and bulk routes), with a shared store such as Redis only when more than one instance runs: strict burst/sliding limits on auth routes, site-key/IP quotas on public routes (refunding cache hits where specified), and caps on uploads/bulk mutations.

### Payload Caps (`413`, §5.5)
- Enforce explicit body, rich-text, and bulk-array caps before full parsing, rejecting oversized payloads immediately with `413 PAYLOAD_TOO_LARGE`.

### Distributed Idempotency (`Idempotency-Key`, §5.6)
- Non-idempotent mutating `POST` endpoints (orders, charges, transfers) must support `Idempotency-Key` with atomic check-and-set in Redis/PostgreSQL: return `409` while in-flight, replay the stored response once completed, and reject key reuse with a mismatched payload. Scope every key by verified boundary ID and route (unique on `(project_id, route, idempotency_key)`) so one customer can never collide with or receive another's stored response. Background jobs enforce idempotency via `(jobId, targetVersion)`.

### Direct Presigned Uploads (§5.7)
- Never buffer uploaded file bytes in API memory or local disk. Flow: `presign` (validate MIME/size) -> direct client PUT to object storage -> `confirm`.

### Time & Money (§5.9)
- **Time:** store moments as `TIMESTAMPTZ`, and pure calendar dates (birthday, invoice date) as `DATE`. Work out days, months, financial years, opening hours and printed times in the time zone the spec names (the business or the person), and test one moment just before and one just after midnight there.
- **Money:** store whole numbers of the smallest unit (or exact decimals) with a currency, never floats. A form field reads and shows the same unit as the rest of the screen; convert once, at the edge.
