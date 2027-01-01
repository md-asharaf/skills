---
title: Backend 6-Dimension Testing Matrix and Runtime Boot Smoke
impact: HIGH
sections: "§10.1, §10.2, §10.3, §10.4, §10.5, §10.6"
enforced_by: agent-standards check (--require-tests) + CI integration/boot suite + GATES.md
---

## Backend Testing & Verification Gates (§10)

Process rules live in `agentic-engineering-standard`.

### Raw Third-Party Fixtures (`tests/fixtures/`, §10.1)
- Unmarshal sanitized raw vendor payloads (`tests/fixtures/<provider>_<event>.json`) into domain parsers in integration tests; never rely solely on hand-crafted mocks.

### 6-Dimension Test Matrix (§10.2)
Cover each of these that the change touches; skip one only when the feature has no such part (no login, no customer data, no database):
1. Domain logic and state transitions
2. Authorization and role boundaries
3. Cross-customer data isolation (A cannot read/mutate B)
4. Dynamic SQL injection safety
5. Schema/migration integrity on a real DB when using relational storage
6. Deterministic error codes and HTTP statuses

### Test Isolation & Layout (§10.3)
- `tests/unit/` (pure, zero DB/network), `tests/integration/` (isolated DB/schema per run, order-independent), `tests/e2e/` (HTTP black-box). Where tests live: `agentic-engineering-standard` §10.4.
- **One container per run:** start one database container per test run, never one per test; migrate one template database per test process and give each test its own copy. Tests of the migrations start from an empty database, and tests that restart or reconfigure the server get their own container.
- **Throwaway databases in memory:** keep the data of a throwaway test database in memory (`tmpfs`); test disk speed and crash recovery on a real disk.
- **Clean up and stay quiet:** remove the run's own containers when it ends, also when it fails or is stopped. Poll a container's health quickly only until it is ready, then every 10 seconds or slower.

### Runtime Boot Smoke (§10.4)
- Automated smoke check boots the service on an ephemeral port and probes `/health/live`, `/health/ready`, `X-Request-Id`, and unauthenticated denial before completion.

### Failures That Green Tests Miss (§10.6)
- **Real shapes:** code that reads rows or messages has at least one integration test fed by a real row of the test database, the project's own sender or a recorded vendor payload (§10.1). Fakes in unit tests use the same field types: drivers may return dates, decimals and big numbers as text.
- **Both ends together:** when one part writes an event, setting or generated text that another part reads, one test runs both.
- **Stopped, repeated, late:** for each new job or provider message, test a worker stopped halfway, the same message twice, messages in the wrong order and an answer that never comes. Every "in progress" status has a time limit after which a scheduled job moves it to failed or retry and logs or alerts it.
- **One connection:** run integration tests that open transactions with a pool of one connection and a short wait limit (the test timeout where the driver has none), so that a query outside the open transaction fails. Concurrency tests keep a larger pool; queue and listener libraries get their own.

### Pre-Commit Gate Audit (§10.5)
- Follow `agentic-engineering-standard`, `monorepo-engineering-standard/rules/mono-pipelines-ci.md`, and `enforcement/GATES.md`. Server gates enforce: layer DAG & zero cycles, the borders and table owners of the modules (§3.2, §3.6, §3.7), no single-file layer folders, DB/SQL only in repositories & external I/O only in job/adapter boundaries, no awaited DB queries in loops, typed exceptions with catalogued codes, and boot smoke.
