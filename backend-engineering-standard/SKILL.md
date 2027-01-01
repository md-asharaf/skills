---
name: backend-engineering-standard
description: Universal backend architecture, hexagonal layering, domain errors, API envelopes, transactional outbox, PostgreSQL concurrency and set-based SQL, caching, security, and backend tests.
---

# Backend Engineering Standard

**Applies to:** Server applications across Node/TypeScript, Go, Rust, Python, JVM, PHP, .NET, Ruby, Dart.
**Shared laws:** Process, memory, and code invariants live in `agentic-engineering-standard`. UI: `frontend-engineering-standard`. Monorepo: `monorepo-engineering-standard`.
**Reference examples:** [references/examples.md](references/examples.md).
**Applicability:** Apply rules matching the project's spec and stack; never introduce DB/queue/storage tech solely to satisfy an example. If unclear or conflicting with `SPEC.md`, stop and ask.

## Rules (Read All of Them Before the First Edit)

All 16 files together are about 8,000 tokens. Read them in two calls, because longer output is cut off: `rules/a*.md`, then `rules/{d,o,s,t}*.md`. The table says where each topic is.

| Matters most when you touch | File in `rules/` | Covers |
| :--- | :--- | :--- |
| New module, any import between layers | `arch-three-rings.md` | Transport / Domain / Infrastructure rings, layer DAG, zero cycles |
| Any controller, service, repository, job, port, DTO | `arch-file-roles.md` | What each file kind may do, `<= 1` service call per controller, DTOs stop at the controller |
| New files or folders, imports, exports | `arch-module-anatomy.md` | Root files vs layer folders, no aliasing, minimal exports |
| Anything another module uses, modular monolith | `arch-module-borders.md` | One public entry point (`index.ts`), private code, own tables, one direction |
| Constructors, collaborators, config, env vars | `arch-solid-di.md` | Constructor DI, no mutable singletons, typed startup config, `.env.example` |
| Endpoints, error classes, status mapping | `api-domain-exceptions.md` | `DomainException` classes, `ERROR_CODES`, error envelope, redaction, no false success |
| Endpoints, uploads, webhooks, dates, amounts | `api-contracts-idempotency.md` | Success envelopes, `X-Request-Id`, versioned routes, rate limits, `413` caps, `Idempotency-Key`, presigned uploads, time and money |
| Calls to other services | `api-outbound-resilience.md` | Timeouts, circuit breakers, safe retries |
| Transactions, side effects, jobs | `db-transactions-outbox.md` | Short transactions, no network or second connection inside, append-only logs, outbox; for jobs and provider messages also `test-backend-matrix.md` §10.6 |
| Locks, counters, dynamic SQL | `db-concurrency-locks.md` | `version` checks, `ORDER BY id FOR UPDATE`, advisory locks, identifier allowlist |
| Repositories, SQL queries | `db-set-based-queries.md` | No N+1, page and total in one query, `RETURNING`, constraints over pre-checks, batch caps, reports over several modules through views |
| Migrations, tables, pools | `db-migrations-lifecycle.md` | Forward-only expand/contract, standard columns, partial unique indexes, bounded pools |
| Customer data, auth scoping, input mapping | `sec-boundary-isolation.md` | Boundary filter from auth context, `404` over `403`, mass-assignment |
| Logging, personal data, external URLs | `sec-ssrf-egress.md` | JSON logger with redaction, no `console.*`, blocked IP ranges |
| Health checks, startup, shutdown, caches, shared queues | `ops-boot-caching.md` | Reconciliation, `/health/live`, `/health/ready`, drain, fair sharing between customers, cache keys, `Cache-Control` |
| Backend tests, test databases, boot smoke | `test-backend-matrix.md` | Vendor fixtures, 6 test dimensions, one container per run, stopped or repeated work, boot smoke |
