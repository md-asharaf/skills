---
name: backend-engineering-standard
description: Universal backend architecture, hexagonal layering, domain errors, API envelopes, transactional outbox, PostgreSQL concurrency and set-based SQL, caching, security, and backend tests.
---

# Backend Engineering Standard

**Applies to:** Server applications across Node/TypeScript, Go, Rust, Python, JVM, PHP, .NET, Ruby, Dart.
**Shared laws:** Process, memory, and code invariants live in `agentic-engineering-standard`. UI: `frontend-engineering-standard`. Monorepo: `monorepo-engineering-standard`.
**Reference examples:** [references/examples.md](references/examples.md).
**Applicability:** Apply rules matching the project's spec and stack; never introduce DB/queue/storage tech solely to satisfy an example. If unclear or conflicting with `SPEC.md`, stop and ask.

## When to Apply (Read Matching Rules Before Editing)

| Task / File Kind | Read These Atomic Rule Files First |
| :--- | :--- |
| New module, controller, service, job, port, DTO, util | `arch-three-rings`, `arch-file-roles`, `arch-module-anatomy`, `arch-solid-di` |
| Error classes, status mapping, API endpoints, uploads, webhooks | `api-domain-exceptions`, `api-contracts-idempotency`, `api-outbound-resilience` |
| Repositories, SQL queries, locks, transactions, outbox, migrations | `db-transactions-outbox`, `db-concurrency-locks`, `db-set-based-queries`, `db-migrations-lifecycle` |
| Auth scoping, logging, external URLs, PII, input mapping | `sec-boundary-isolation`, `sec-ssrf-egress` |
| Health checks, startup reconciliation, shutdown, Redis/in-memory cache | `ops-boot-caching` |
| Backend unit/integration/e2e tests & boot smoke probes | `test-backend-matrix` |

## Rule Catalog by Priority

### 1. Architecture & Boundaries (`CRITICAL`)
- `rules/arch-three-rings.md` — Transport / Domain / Infrastructure rings, Layer DAG, zero cycles
- `rules/arch-file-roles.md` — File responsibilities (Controller `<=1` service call, Services, Repositories, Job Handlers, DTO termination, 1 class/file)
- `rules/arch-solid-di.md` — SOLID services, constructor DI, zero mutable singletons, typed startup config & `.env.example` lockstep
- `rules/arch-module-anatomy.md` — Single-file vs `2+` layer folders, anti-barrel direct imports, DTO boundary, zero aliasing, minimal exports

### 2. Database, Concurrency & Migrations (`CRITICAL`)
- `rules/db-transactions-outbox.md` — Short `<100ms` UoW transactions, zero network I/O in tx, append-only logs, transactional outbox & jobs
- `rules/db-concurrency-locks.md` — OCC (`version`), PCC (`ORDER BY id FOR UPDATE`), `pg_advisory_xact_lock`, allowlisted dynamic SQL
- `rules/db-set-based-queries.md` — `O(1)` batching (`unnest`/`ANY`), CTE page+total, correlated `json_agg`, `UPDATE ... RETURNING`, `23505` EAFP, `UNION ALL EXISTS`, `100`/`500` caps, CQRS single-statement reads
- `rules/db-migrations-lifecycle.md` — Journaled immutable migrations, Expand/Contract (`CONCURRENTLY`, `NOT VALID`), standard columns, `snake_case`/`camelCase`, partial unique indexes, bounded pools

### 3. Security & Isolation (`CRITICAL`)
- `rules/sec-boundary-isolation.md` — Auth-context boundary filtering (`project_id`/`workspace_id`/`organisation_id`), `404` over `403`, mass-assignment mapping
- `rules/sec-ssrf-egress.md` — Structured JSON logger with PII redaction, zero `console.*`, SSRF DNS private/loopback/metadata IP blocking

### 4. Errors, API Contracts & Resiliency (`HIGH`)
- `rules/api-domain-exceptions.md` — 13 HTTP `DomainException` subclasses + `ConfigurationError`, 1:1 `ERROR_CODES`, uniform JSON error envelope, stack/SQL redaction
- `rules/api-contracts-idempotency.md` — Success envelopes, `req_...` `X-Request-Id`, `/api/v1` surface routes, rate limits, `413` caps, `Idempotency-Key`, presigned uploads
- `rules/api-outbound-resilience.md` — Connect `2–3s` / read `5–10s` timeouts, circuit breakers (`502`), idempotent retries with jitter

### 5. Operations, Caching & Testing (`MEDIUM-HIGH`)
- `rules/ops-boot-caching.md` — Startup reconciliation, drift detection, `/health/live`, `/health/ready`, graceful drain, versioned cache keys & invalidation, `Cache-Control`
- `rules/test-backend-matrix.md` — Raw vendor fixtures, 6-dimension test matrix, `tests/{unit,integration,e2e}`, one test container per run, template databases, runtime boot smoke, pre-commit gates
