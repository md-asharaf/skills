---
name: backend-engineering-standard
description: Universal backend architecture, hexagonal layering, domain errors, API envelopes, transactional outbox, PostgreSQL concurrency and set-based SQL, caching, security, and backend tests.
---

# Backend Engineering Standard

**Applies to:** Server applications across Node/TypeScript, Go, Rust, Python.
**Domain separation:** Process, verification, memory, and shared code laws (§13) live in `agentic-engineering-standard`. UI: `frontend-engineering-standard`. Monorepo: `universal-enterprise-monorepo`.
**Reference examples:** [references/examples.md](references/examples.md).

### Applicability
Apply rules matching the project's spec and stack. Database/queue/storage rules are conditional; do not introduce technologies solely to satisfy an example. If unclear or conflicting with `SPEC.md`, stop and ask.

---

## 1. Backend Code Invariants

Shared code rules (zero comments, strict types, zero suppressions, plain naming) live in `agentic-engineering-standard` §13.

### 1.1 Structured Logging & PII Redaction
- Zero `console.log`, `console.warn`, or `console.error` in committed code.
- Use a structured JSON logger (e.g. Pino, Winston, Zerolog) with automatic redaction of passwords, auth/refresh tokens, session cookies/IDs, API keys, card details, and PII.

---

## 2. Hexagonal Architecture: Transports, Ports & Adapters

### 2.1 Three Architectural Rings
- **Transport (Inbound):** Controllers, route handlers, middlewares, event subscribers, DTO validation. Imports downward into domain services only; never imports repositories, DB clients, or external SDKs.
- **Domain (Core):** Services, entities, use cases, state machines, ports. Pure business logic; decoupled from HTTP frameworks, DBs, filesystems, and external SDKs; reaches outside world strictly via Ports.
- **Infrastructure (Outbound Adapters):** Repositories, DB pools, storage, email/SMS/payment/HTTP adapters. Implements domain ports via DI.

### 2.2 Infrastructure vs. Domain Modules (DAG)
- **Layer DAG:** `common` ← `infrastructure` (`@infra`) ← `core-domain` ← `feature-modules` (`@modules`).
- Zero import cycles (`cycles = 0`). Technical adapters in `@infra` must never import business modules.

### 2.3 One Responsibility per File Kind
- **Controller:** Protocol handling, DTO validation, status mapping. Makes **at most one domain service call** per route handler (auth/guard middleware excluded). Never touches repositories or DB.
- **Domain Service:** Use cases, rules, state transitions, port calls. Never contains SQL text, DB clients, HTTP SDKs, or filesystem I/O. A method that forwards to its own repository is expected (controllers never reach repositories). A method that only passes its arguments to another service is a pass-through: delete it and let the caller inject that service, except at a module's public entry point that other modules call (Facade) or in a port implementation (Adapter).
- **Repository:** Sole persistence boundary (one per aggregate root). Maps DB `snake_case` rows to `camelCase` domain models. Never decides authorization or leaks query builders.
- **Port (`<module>.ports.ts`):** Pure interface/DI contract, zero implementation.
- **Adapter:** Concrete port implementation in `@infra` or adapter folder.
- **Job Handler:** Runs one queued job type: parses its versioned payload, calls domain services, and returns a result. Registered with the job registry; never contains SQL or business rules; the only place a provider call runs (through an adapter).
- **DTO (`dto/<name>.dto.ts`):** Wire shape & input validation. **Terminates at the Controller** — never imported, accepted, or returned by services, repositories, interfaces, or utilities.
- **Constants (`<module>.constants.ts`):** Plain literals/maps only; zero functions or schema/validator builders.
- **Pure Util (`utils/<name>.util.ts`):** Deterministic helpers with zero DB, network, or filesystem I/O.
- **One Class per Class File:** Module, controller, service, repository, and guard files declare at most one class and zero top-level functions outside it (helpers become private methods or move to a `utils/` file; plain constants allowed).

### 2.4 SOLID Laws for Services
- Split classes serving distinct business actors (SRP by reason to change, not line count).
- Use Registry or Strategy owned by the core module for open variations (providers, channels, triggers); exhaustive matching is valid for closed specified unions (OCP).
- Adapters must preserve port invariants when swapped (LSP); keep ports small and role-specific (ISP); depend on abstractions, never concrete infrastructure (DIP).

### 2.5 DRY, KISS, YAGNI & Separation of Concerns
- One implementation per helper/concept (`common/` for generic, owning module for domain); declare shared types once in the lowest shared layer.
- No speculative options, unused parameters, hypothetical hooks, or abstractions without a current spec need. Keep cross-cutting concerns (logging, auth, error mapping, tracing) in interceptors/guards/filters.

### 2.6 Dependency Injection & Zero Global State
- Receive all collaborators via constructor/factory DI; never `new Service()` / `new Repository()` inside collaborators.
- No mutable module singletons. Read `process.env` / OS env only in bootstrap and typed config loaders; services receive typed config objects.

### 2.7 CQRS Cross-Domain Reads
- High-throughput composite reads (dashboards, exports, search grids) may execute a single read-only SQL join/subquery in the reading repository instead of N+1 service calls, provided it: (1) never writes another module's tables, (2) returns an owned read-model shape, (3) reads only stable/public columns, and (4) runs in **one SQL statement**.

### 2.8 Typed Startup Config & `.env.example` Lockstep
- Validate all env vars at startup and fail fast (`ConfigurationError`) on missing/invalid values.
- Update `.env.example` (and `docker-compose.yml` if applicable) in the **same commit** whenever env vars change.
- Zero hardcoded production secrets, private keys, peppers, or DB passwords in committed code.

---

## 3. Module Anatomy & Boundary Hygiene

### 3.1 Single-File vs. Layer Folder Rule
- Allowed module root files: `index.ts`, `<module>.{module,controller,service,repository,interface,ports,errors,constants}.ts`. DTOs live in `dto/`, pure helpers in `utils/`, and job handlers in `jobs/`, even when there is only one file.
- Exactly 1 controller, service, or repository lives at the module root (`<module>.<kind>.ts`). Use `controllers/`, `services/`, or `repositories/` **only when 2+ files of that kind exist**. A layer subfolder with only 1 file is a defect. Multi-file names are kebab-case matching their class.

### 3.2 Direct Contract Imports (Anti-Barrel Law)
- Never import a sibling module's `index.ts` barrel for types, constants, ports, errors, or utils — `index.ts` barrels are reserved strictly for composition roots and integration test harnesses.
- Import directly from the target contract file (`<module>.interface`, `.ports`, `.constants`, `.errors`, `.util`). Elevate contracts shared by multiple domains downward into shared packages/layers (`packages/types`, `@infra/ports`) keeping a strict DAG.

### 3.3 DTO Boundary
- Controllers validate DTOs and map to pure domain types from `<module>.interface.ts` before calling services.

### 3.4 No Import/Export Aliasing
- Never alias imports or exports (`import { A as B }`, `export { A as B }`). Name symbols cleanly at their declaration.

### 3.5 Minimal Export Surface
- Keep symbols file-private by default; `export` only what another file actively imports. Never keep backward-compatibility aliases or speculative exports.

---

## 4. Error Architecture & Contracts

Never throw raw strings, generic `Error(...)`, or framework HTTP exceptions from domain services.

### 4.1 Base `DomainException` (13 HTTP Subclasses) + `ConfigurationError`
| Class | HTTP | When to Use |
| :--- | :---: | :--- |
| `BadRequestDomainException` | 400 | Malformed semantics, illegal query/params |
| `UnauthorizedDomainException` | 401 | Missing, invalid, or expired auth credentials/session |
| `ForbiddenDomainException` | 403 | Authenticated workspace/project member lacks role permission |
| `NotFoundDomainException` | 404 | Missing resource, or cross-customer non-disclosure (§4.4) |
| `ConflictDomainException` | 409 | Unique conflict, OCC version mismatch, in-flight idempotency, full slot |
| `GoneDomainException` | 410 | Permanently purged or expired resource |
| `PayloadTooLargeDomainException` | 413 | Body, field, or bulk item cap exceeded |
| `ValidationDomainException` | 422 | Syntactically valid input fails domain constraints |
| `TooManyRequestsDomainException` | 429 | Rate limit exceeded |
| `InternalDomainException` | 500 | Unexpected server failure (sanitized for client) |
| `InvariantViolationException` | 500 | Assertion failure (client message strictly redacted) |
| `BadGatewayDomainException` | 502 | Upstream provider failure or open circuit breaker |
| `ServiceUnavailableDomainException` | 503 | Pool exhausted, worker saturated, or draining |
| `ConfigurationError` | Boot | Missing/invalid startup config (halts process boot) |

### 4.2 Stable Error Codes (1:1 HTTP Status)
- Every exception carries an uppercase code from `ERROR_CODES` mapped 1:1 to a single HTTP status. Clients branch strictly on `code`, never `message`.

### 4.3 Uniform JSON Error Envelope
Return `{ statusCode, code, message, details?, requestId, timestamp, path }` on every error response (example in [references/examples.md](references/examples.md)).

### 4.4 Resource Non-Disclosure (`404` Over `403`)
- If an authenticated caller requests a resource owned by another customer/workspace/project, return **`404 Not Found`** (never `403`) to prevent resource existence disclosure. Use `403` only when the caller belongs to the boundary but lacks permission.

### 4.5 Internal Query & Stack Redaction
- Never expose SQL queries, table/column names, credentials, file paths, or stack traces in HTTP responses. Log full context internally with `requestId` and return a sanitized `INTERNAL_SERVER_ERROR` envelope.

---

## 5. API Contracts, Tracing & Resiliency

### 5.1 Standard Success Envelopes
- Single resource: `{ data }`. Collection: `{ data, pagination: { page, pageSize, total, totalPages } }`. Async queued (`202`): `{ data: { jobId, status } }`.

### 5.2 Request Correlation (`req_...` & `X-Request-Id`)
- Assign a unique `req_...` `requestId` per request via async context (`AsyncLocalStorage`), attach `X-Request-Id` on all responses, and include it in all logs, error envelopes, and audit rows.

### 5.3 Versioned Routing Namespaces
- Prefix versioned APIs (e.g. `/api/v1`) and partition by surface (`/public`, `/app` or `/me`, `/admin`, `/webhooks`). Breaking contract changes require a new version prefix, not silent in-place mutation.

### 5.4 Tiered Rate Limiting
- Enforce Redis-backed rate limits per surface: strict burst/sliding limits on auth routes, site-key/IP quotas on public routes (refunding cache hits where specified), and caps on uploads/bulk mutations.

### 5.5 Payload Caps (`413`)
- Enforce explicit body, rich-text, and bulk-array caps before full parsing, rejecting oversized payloads immediately with `413 PAYLOAD_TOO_LARGE`.

### 5.6 Distributed Idempotency (`Idempotency-Key`)
- Non-idempotent mutating `POST` endpoints (orders, charges, transfers) must support `Idempotency-Key` with atomic check-and-set in Redis/PostgreSQL: return `409` while in-flight, replay the stored response once completed, and reject key reuse with a mismatched payload. Background jobs enforce idempotency via `(jobId, targetVersion)`.

### 5.7 Direct Presigned Uploads
- Never buffer uploaded file bytes in API memory or local disk. Flow: `presign` (validate MIME/size) → direct client PUT to object storage → `confirm`.

### 5.8 Outbound Timeouts, Circuit Breakers & Retries
- Set explicit connect (`2–3s`) and read (`5–10s`) timeouts on every outbound client (no default/60s/infinite timeouts).
- Trip circuit breakers OPEN after repeated consecutive failures/timeouts (returning `502` fail-fast, probing HALF-OPEN after cooldown).
- Retry only idempotent methods (`GET`, `PUT`, `DELETE`, or `POST` guarded by upstream idempotency key) using exponential backoff with full jitter.

---

## 6. Database & Persistence Hygiene

### 6.1 Managed Migrations & Relational Modeling
- Schema changes use journaled migrations only (never ad-hoc production `ALTER TABLE`). Model queryable/relational data in typed columns with indexes, not opaque JSON blobs.

### 6.2 Standard Lifecycle Columns
- Core tables carry `id`, `version` (OCC), `status`, `created_at`, `updated_at`, and nullable `deleted_at` (`TIMESTAMPTZ`) where soft-deletable.

### 6.3 Short Transactions & Unit of Work
- Multi-table mutations run via the repository's `transaction(tx => ...)` runner and stay `<100ms`.
- **Zero network I/O inside transactions** (no HTTP, email, SMS, storage, or webhook calls).

### 6.4 Append-Only Logs
- Audit trails, outbox events, and ledgers are append-only, written inside the mutating transaction, and never updated/deleted in place (retention policies aside).

### 6.5 Jobs & Transactional Outbox
- Trigger external side effects (email, SMS, chat, webhooks, provider calls, cache/search sync) **only** by inserting a job or outbox record inside the same DB transaction as the state change; asynchronous workers dispatch with backoff. Never fire-and-forget and never call providers directly from controllers/services.

### 6.6 Race-Safe Concurrency (`OCC` vs `PCC` vs Advisory Locks)
- **OCC:** `UPDATE ... SET version = version + 1 WHERE id = $1 AND version = $expected`; 0 rows → `409 ConflictDomainException`.
- **PCC (`FOR UPDATE`):** For high contention (balances, stock). Always lock multi-row targets in deterministic `ORDER BY id` order to prevent deadlocks.
- **Advisory locks (`pg_advisory_xact_lock`):** For sequential counters/invoice numbers or single-flight jobs without locking whole tables.

### 6.7 Dynamic SQL Safety
- Quote all dynamic identifiers (table/column names) via a single strict allowlist/quoting helper; bind all values as parameters (`$1, $2`). Never interpolate untrusted strings into SQL.

### 6.8 Case Mapping
- DB columns are strictly `snake_case`; domain models and DTOs are `camelCase`. Repositories map deterministically in both directions.

### 6.9 Soft Deletes & Partial Unique Indexes
- Unique constraints on soft-deletable tables must use partial indexes (`WHERE deleted_at IS NULL`) so deleted rows never block re-creation.

### 6.10 Forward-Only Zero-Downtime Migrations (Expand / Contract)
- Applied migrations are immutable — fix forward with new migrations.
- Use Expand (nullable/default columns, `CREATE INDEX CONCURRENTLY` outside transactions with `IF NOT EXISTS`, `NOT VALID` FKs) → Dual-write/backfill → Contract (drop obsolete columns later). Never run locking `ADD COLUMN ... NOT NULL` without default or non-concurrent index builds on large tables.

### 6.11 Connection Pooling
- Always use a bounded connection pool (never per-request connections) and expose pool metrics (active, idle, waiting, errors).

### 6.12 Set-Based Queries (Zero N+1 / Statement Minimization)
SQL templates in [references/examples.md](references/examples.md). Mandatory rules:
1. **Batch in `O(1)` statements:** Never await DB queries in a loop over items; use `unnest(...)`, `ANY($1::uuid[])`, or multi-row `VALUES`.
2. **Deterministic lock order:** Multi-row updates/locks select `ORDER BY id FOR UPDATE`.
3. **One query for page + total:** Use a `WITH __page AS MATERIALIZED (...), __page_count AS (...)` + `LEFT JOIN` instead of two roundtrips.
4. **One query for aggregate trees:** Use correlated `json_agg` / `json_build_object` subqueries instead of N+1 fetches or Cartesian flat joins.
5. **Atomic before/after state:** Capture pre- and post-update rows in one `UPDATE ... FROM (SELECT ... FOR UPDATE) ... RETURNING row_to_json(...)` statement (never a separate pre-read `SELECT`).
6. **Constraints over pre-checks (EAFP):** Never run `SELECT count(*)` before insert/update; rely on unique constraints and catch `23505` → `409 ConflictDomainException`.
7. **Multi-table reference checks:** Use one `UNION ALL` + `WHERE EXISTS` query instead of looping across tables.
8. **Batch caps:** Cap bulk API payloads at `<= 100` items in DTO validation and chunk SQL inserts at `<= 500` rows (well below Postgres's 65,535 parameter limit).

---

## 7. Boot Reconciliation, Drift & Health Probes

### 7.1 Startup Reconciliation
Before serving traffic, verify DB/cache connectivity, pending migrations, catalog-vs-metadata schema drift, stuck `RUNNING` jobs from crashed workers, and stale local caches.

### 7.2 Schema Drift Detection
Drift checks compare expected metadata/migrations against live DB catalogs and emit actionable `MATCHED` / `DRIFT_DETECTED` diffs.

### 7.3 Canonical Health Probes
- `GET /health/live`: `200` when process/event loop is responsive.
- `GET /health/ready`: `200` only when pools, caches, and reconciliation are healthy; `503` otherwise.

### 7.4 Graceful Shutdown
On `SIGTERM`/`SIGINT`: flip readiness to `503`, stop new connections, drain in-flight requests (`15–30s` bounded window), pause job pickup until active steps finish, close pools (`pool.end()`), and exit `0` (or `1` on drain timeout).

---

## 8. Caching & HTTP Cache-Control

### 8.1 Versioned Cache Keys
- Use deterministic keys (`cache:v1:<boundaryId>:<dataVersion>:<querySha256>`) with explicit TTLs (e.g. `600s`) and max object size caps (e.g. `512 KB`).

### 8.2 Event-Driven Version Invalidation
- Increment a monotonic boundary/entity version counter on mutation (via outbox/transaction) instead of `KEYS *` or `FLUSHDB`.

### 8.3 Short-Lived In-Process Caches
- Any in-memory cache must stay ultra-short (`<= 5s` TTL) and purge immediately on `LISTEN/NOTIFY` or Redis pub/sub invalidation.

### 8.4 HTTP `Cache-Control`
- Authenticated/visitor routes: `Cache-Control: private, no-store`. Public signed/cacheable routes: explicit `public, max-age=...` per spec.

---

## 9. Security & Multi-Tenant Egress Isolation

### 9.1 Isolation at the Repository Boundary
- Every query over customer-owned data must filter by the domain boundary column (`project_id`, `workspace_id`, `organisation_id` — never `tenant_id`) sourced from verified auth context, never untrusted body params.

### 9.2 SSRF DNS Egress Filtering
- Resolve and validate external URLs/webhooks before opening sockets: block IPv4/IPv6 loopback (`127.0.0.0/8`, `::1`), RFC 1918 private ranges, link-local / cloud metadata (`169.254.169.254`, `fe80::/10`), and multicast/broadcast.

### 9.3 Mass-Assignment Protection
- Controllers explicitly map validated DTO fields to domain inputs; never pass raw request bodies to queries or allow generic updates to `id`, `createdAt`, `version`, `role`, or boundary IDs.

---

## 10. Backend Testing & Verification Gates

Process rules live in `agentic-engineering-standard` §10.

### 10.1 Raw Third-Party Fixtures (`tests/fixtures/`)
- Unmarshal sanitized raw vendor payloads (`tests/fixtures/<provider>_<event>.json`) into domain parsers in integration tests; never rely solely on hand-crafted mocks.

### 10.2 Mandatory 6-Dimension Test Matrix
Every backend feature must cover: (1) domain logic/state transitions, (2) authorization/role boundaries, (3) cross-customer data isolation (A cannot read/mutate B), (4) dynamic SQL injection safety, (5) schema/migration integrity on a real DB when using relational storage, and (6) deterministic error codes/HTTP statuses.

### 10.3 Test Isolation & Layout
- `tests/unit/` (pure, zero DB/network), `tests/integration/` (isolated DB/schema per run, order-independent), `tests/e2e/` (HTTP black-box). Keep tests under `tests/` rather than `src/` (except Go `_test.go` / Rust inline `mod tests`).

### 10.4 Runtime Boot Smoke
- Automated smoke check boots the service on an ephemeral port and probes `/health/live`, `/health/ready`, `X-Request-Id`, and unauthenticated denial before completion.

### 10.5 Pre-Commit Gate Audit
Follow `agentic-engineering-standard` §4, `universal-enterprise-monorepo` §7, and `enforcement/GATES.md`. Server gates additionally enforce: layer DAG & zero cycles (§2), no single-file layer folders (§3.1), DB/SQL only in repositories & external I/O only in job/adapter boundaries (§2.3, §6.5), no awaited DB queries in loops (§6.12), typed exceptions with catalogued codes (§4), and boot smoke (§10.4).
