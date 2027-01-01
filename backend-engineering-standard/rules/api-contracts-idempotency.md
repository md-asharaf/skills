## API Contracts, Tracing & Idempotency (§5.1–§5.7, §5.9)

### One Shape for Answers (§5.1)
- An API answers in one shape everywhere, written in its spec. Example: `{ data }` for one resource, `{ data, nextCursor }` for a list. Page lists by cursor when the table is large or grows at the end, else by page number. Queued work answers with an id and its status. Files and streams follow their own protocol.

### Request Correlation (§5.2)
- The server gives every HTTP request a fresh `requestId`, never one from the caller, and returns it with every answer (such as in `X-Request-Id`). It and the ids of the customer, job and delivery go through logs, errors, background jobs and audit rows, by async context (`AsyncLocalStorage` or equivalent).

### Versions and Route Groups (§5.3)
- An API has a version (such as `/api/v1`) when clients may still run older code: installed apps, other systems, and pages that stay open during a release. A breaking change needs a new version. Public, signed-in, admin and webhook routes differ in their path, so that each group has its own guard.

### Tiered Rate Limiting (§5.4)
- Rate-limit the surfaces that need it (login, public, upload and bulk routes), with a shared store such as Redis only when more than one instance runs: strict burst/sliding limits on auth routes, quotas on public routes, and caps on uploads/bulk mutations.

### Size and Cost Limits (§5.5)
- Cap the body before parsing it (`413`), and rich text and the length of lists in validation (`422`).
- Limit also what a small request can cost: depth of nesting, rows read, unpacked size of archives, pixels of images, run time of search patterns ([OWASP](https://api-security.owasp.org/editions/2023/en/0xa4-unrestricted-resource-consumption)).

### Distributed Idempotency (`Idempotency-Key`, §5.6)
- Non-idempotent mutating `POST` endpoints (orders, charges, transfers) must support `Idempotency-Key`: a unique row in the database claims the key, and the response is saved in the transaction of the change (with Redis, a crash between the two charges twice). Return `409` while in-flight, replay the stored response once completed, and reject key reuse with a mismatched payload; an unfinished claim ends as in §6.5. Scope every key by verified boundary ID and route (such as unique on `(project_id, route, idempotency_key)`) so one customer can never collide with or receive another's stored response. A background job is safe to run twice: it claims a unique key for its work in one atomic step (such as the job and the version of its target), saves the result together with the change, and gives calls to providers an idempotency key.

### Uploads (§5.7)
- Files go directly from the client to object storage: `presign` (type and size signed where the storage can) -> upload -> `confirm` (checks both again). Small ones may pass through the server under a hard size limit.
- After `confirm` the client can no longer replace the file. Check its content, not only its name and stated type, store it under a name of your own, keep it private by default and hand it out with links that expire ([OWASP](https://cheatsheetseries.owasp.org/cheatsheets/File_Upload_Cheat_Sheet.html)).

### Time & Money (§5.9)
- **Time:** store moments as `TIMESTAMPTZ`, and pure calendar dates (birthday, invoice date) as `DATE`. Work out days, months, financial years, opening hours and printed times in the time zone the spec names (the business or the person), and test one moment just before and one just after midnight there.
- **Money:** store whole numbers of the smallest unit (or exact decimals) with a currency, never floats. A form field reads and shows the same unit as the rest of the screen; convert once, at the edge.
