---
name: backend-engineering-standard
description: Universal backend architecture, modular monolith with a schema for each module, hexagonal layering, domain errors, API envelopes, transactional outbox, PostgreSQL concurrency and set-based SQL, caching, logins and signed webhooks, monitoring and backups, security, and backend tests.
---

# Backend Engineering Standard

**Applies to:** Server applications across Node/TypeScript, Go, Rust, Python, JVM, PHP, .NET, Ruby, Dart.
**Shared laws:** Process, memory, and code invariants live in `agentic-engineering-standard`. UI: `frontend-engineering-standard`. Monorepo: `monorepo-engineering-standard`.
**Reference examples:** [references/examples.md](references/examples.md), module setup: [references/module-setup.md](references/module-setup.md).
**Applicability:** Apply rules matching the project's spec and stack; never introduce DB/queue/storage tech solely to satisfy an example. If unclear or conflicting with `SPEC.md`, stop and ask.

## Rules (Read All of Them Before the First Edit)

All 20 files together are about 10,000 tokens. Read them in three calls, because longer output is cut off: `rules/arch*.md`, `rules/{api,db}*.md` and `rules/{ops,sec,test}*.md`. The table says where each topic is.

| Matters most when you touch | File in `rules/` | Covers |
| :--- | :--- | :--- |
| New module, any import between layers | `arch-three-rings.md` | Transport / Domain / Infrastructure rings, the role of every folder, one import direction, zero cycles |
| Any controller, service, repository, job, port, DTO | `arch-file-roles.md` | What each file kind may do, `<= 1` service call per controller, DTOs stop at the controller |
| New files or folders, imports, exports | `arch-module-anatomy.md` | Names that show the kind of a file, checks that use them, no aliasing, minimal exports |
| A new app, modules, calls between them | `arch-module-borders.md` | Modular monolith as the standard setup, one direction, one module list, events, transactions and work over several modules |
| Anything another module imports | `arch-module-entry.md` | One public entry point (`index.ts`), private code, named exports, no cycles |
| Tables of a module, reads from another module | `arch-module-tables.md` | A schema for each module, only the owner writes and locks, published views, foreign keys |
| Constructors, interfaces, wiring, helpers, config, env vars | `arch-solid-di.md` | When to split and when an interface is needed, code stands with its user, one place connects everything, state outside memory, typed startup config |
| Endpoints, errors, status codes | `api-domain-exceptions.md` | Typed errors, one code catalogue, usual statuses, one error shape, redaction, no false success |
| Endpoints, uploads, webhooks, dates, amounts | `api-contracts-idempotency.md` | One answer shape, request id, versions and route groups, rate, size and cost limits, `Idempotency-Key`, uploads, time and money |
| Calls to other services | `api-outbound-resilience.md` | Timeouts, circuit breakers, safe retries, unknown results |
| Transactions, side effects, jobs | `db-transactions-outbox.md` | Short transactions, no network or second connection inside, append-only logs, outbox, several receivers and workers; for jobs and provider messages also `test-backend-matrix.md` §10.6 |
| Locks, counters, dynamic SQL | `db-concurrency-locks.md` | `version` checks, status changes, lock first and then check, one lock order, retry after a deadlock, advisory locks, identifier allowlist |
| Repositories, SQL queries | `db-set-based-queries.md` | No N+1, totals only when needed, `RETURNING`, constraints over pre-checks, batch caps, reports over several modules through views |
| Migrations, tables, pools | `db-migrations-lifecycle.md` | Forward-only expand/contract, columns by need, indexes, bounded pools, time limits, the app's database login |
| Customer data, rights, personal data, input mapping | `sec-boundary-isolation.md` | Boundary filter from auth context, `404` over `403`, refused by default, who checks the right, retention and deletion, mass-assignment |
| Logins, API keys, stored secrets, webhooks | `sec-logins-secrets.md` | Argon2id, hashed keys, sessions, requests from other sites, encryption with key versions, signatures in both directions |
| Logging, personal data, commands, file paths, external URLs | `sec-ssrf-egress.md` | JSON logger with redaction, no `console.*`, outside input never becomes code, blocked IP ranges |
| Health checks, startup, shutdown, caches, shared queues | `ops-boot-caching.md` | Reconciliation, live and ready checks, drain, fair sharing between customers, cache keys, `Cache-Control` |
| Metrics, alerts, backups | `ops-monitoring-backups.md` | Four signals, labels with few values, alerts people can act on, an alarm for silence, tested restores |
| Backend tests, test databases, boot smoke | `test-backend-matrix.md` | Vendor fixtures, 6 test dimensions, one container per run, stopped or repeated work, boot smoke |
