---
title: API Envelopes, Correlation, Rate Limits, and Idempotency
impact: HIGH
sections: "§5.1, §5.2, §5.3, §5.4, §5.5, §5.6, §5.7, §5.9"
enforced_by: semgrep (idempotency-key-needs-boundary) + integration tests + boot smoke probe + review
---

## API Contracts, Tracing & Idempotency (§5.1–§5.7, §5.9)

### One Shape for Answers (§5.1)
- An API answers in one shape everywhere, written in its spec. Example: `{ data }` for one resource, `{ data, nextCursor }` for a list. Page lists by cursor when the table is large or grows at the end, else by page number. Queued work answers with an id and its status. Files and streams follow their own protocol.

### Request Correlation (§5.2)
- Assign a fresh server-generated `requestId` per HTTP request via async context (`AsyncLocalStorage` or equivalent), ignoring caller-supplied IDs, send it with all responses (such as in `X-Request-Id`), bind authenticated boundary IDs (`projectId`/`workspaceId`/`organisationId`) to the log context, and propagate correlation/entity IDs (`requestId`, `jobId`, `deliveryId`) across logs, error envelopes, background jobs, and audit rows.

### Versions and Route Groups (§5.3)
- An API has a version (such as `/api/v1`) when clients may still run older code: installed apps, other systems, and pages that stay open during a release. A breaking change needs a new version. Public, signed-in, admin and webhook routes differ in their path, so that each group has its own guard.

### Tiered Rate Limiting (§5.4)
- Rate-limit the surfaces that need it (login, public, upload and bulk routes), with a shared store such as Redis only when more than one instance runs: strict burst/sliding limits on auth routes, quotas on public routes, and caps on uploads/bulk mutations.

### Payload Caps (`413`, §5.5)
- Enforce explicit body, rich-text, and bulk-array caps before full parsing, rejecting oversized payloads immediately with `413`.

### Distributed Idempotency (`Idempotency-Key`, §5.6)
- Non-idempotent mutating `POST` endpoints (orders, charges, transfers) must support `Idempotency-Key` with atomic check-and-set in Redis/PostgreSQL: return `409` while in-flight, replay the stored response once completed, and reject key reuse with a mismatched payload. Scope every key by verified boundary ID and route (such as unique on `(project_id, route, idempotency_key)`) so one customer can never collide with or receive another's stored response. A background job is safe to run twice: it claims a unique key for its work in one atomic step (such as the job and the version of its target), saves the result together with the change, and gives calls to providers an idempotency key.

### Direct Presigned Uploads (§5.7)
- Never buffer uploaded file bytes in API memory or local disk. Flow: `presign` (validate MIME/size) -> direct client PUT to object storage -> `confirm`.

### Time & Money (§5.9)
- **Time:** store moments as `TIMESTAMPTZ`, and pure calendar dates (birthday, invoice date) as `DATE`. Work out days, months, financial years, opening hours and printed times in the time zone the spec names (the business or the person), and test one moment just before and one just after midnight there.
- **Money:** store whole numbers of the smallest unit (or exact decimals) with a currency, never floats. A form field reads and shows the same unit as the rest of the screen; convert once, at the edge.
