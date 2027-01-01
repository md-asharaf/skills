# Gate Catalogue

Prefer automated gates over review checklists. Every project rule in `AGENTS.md` states `Enforced by: <gate>` or `review`; any rule missed twice moves to a gate. Custom checks use AST/tokenizer walks, never raw regex over unparsed source.

## Gate Runner & CI Wiring

* **`scripts/gates.sh`** (`templates/checks/gates.sh`): single entrypoint supporting `staged` (`gitleaks`, the rule check with `--staged --require-tests`, `cspell`, `semgrep`, `fast_gates`) and `ci` (the rule check, `cspell`, `semgrep`, `all_gates` — or `static` + `runtime`). Existing runners (`verify-all.mts`, `make check`, `nox`, `mage`) are wrapped here. Semgrep skips `.mts` and `.cts` files in a folder, so `run_semgrep` names them in a second run with `--scan-unknown-extensions`.
* **Standalone scripts:** `scripts/checks/rules/` (the Go rule check, run with `go run -C scripts/checks/rules . ../../..`) and `scripts/checks/semgrep.yml` copy into each repo so CI needs no `.skills` symlink. They belong to the project after that and are never compared with the skills copies. Projects set up earlier keep `scripts/checks/check-rules.py` until they move. Exceptions for one path go in `scripts/checks/rules-allow.txt` (`<glob> [rule] [# reason]`).
* **CI toolchains:** `templates/ci/verify.yml` pins checkout commits/checksums and requires replacing `REPLACE_WITH_TOOLCHAIN` with language setups (`setup-node`+`pnpm`, `setup-uv`, `setup-go`, `setup-java`, `rust-toolchain`, `setup-php`, `setup-dotnet`, `flutter-action`, `setup-ruby`) plus needed services (`postgres`, `redis`).
* **Fast CI:** cache dependencies by lockfile, move slow suites into parallel jobs, and require every one of those jobs before a merge. Affected-only runs are for quick feedback; the full suite always runs before a merge.
* **Names of the project:** the starter semgrep rules find files by name (`**/*.service.*`, `**/repositories/**`). A project that names its files otherwise changes the paths in its own copy and its examples, so that each rule still refuses the bad one.
* **Adding a new gate:** Measure existing violations first; fix or log counted items in `docs/AUDIT_BACKLOG.md` (or use a named allowlist / non-increasing per-file baseline, never blanket excludes).

## Code Invariants (`agentic-engineering-standard/rules/code-invariants.md`)

| Rule | Gate by Ecosystem |
| :--- | :--- |
| Zero comments & suppressions | `agent-standards check` across TS/JS/SFC, Python, Go, Rust, JVM, PHP, C#, Dart, Swift, Ruby, SQL, Shell |
| Strict types / no bypasses | `agent-standards check` (`type-bypass`) + TS `strict`/`no-explicit-any`, Python `mypy --strict`/`pyright`/`ANN401`, Go `forbidigo`, Rust `#![forbid(unsafe_code)]`/clippy `pedantic`, JVM `allWarningsAsErrors`, PHPStan/Psalm max, C# `<Nullable>enable</Nullable>`, Dart `strict-casts` |
| Complexity, size & params | `agent-standards check` (nesting `<=4`, `<=5` params, `<=800` file lines; functions over `80` lines are a warning, never a failure) + ESLint/Ruff/golangci/clippy/Detekt/Roslyn |
| Duplication & dead code | `agent-standards check` (`duplication`: 10+ normalized lines across files), `jscpd`/`dupl`/`cpd`; `knip`/`vulture`/`unused` |
| Test quality & paths | `agent-standards check` (`test-quality`, `test-path` for tests inside `src/`, `--require-tests`; Go, Rust and JVM adjacent tests allowed, others with the exception `test-path`) |
| Plain names & no debug logs | `cspell` (`templates/checks/cspell.json` `flagWords`) for single banned words, review for phrases; `no-console` / Ruff `T20` / `forbidigo` / `System.out` / `avoid_print` |

## Backend (`backend-engineering-standard/rules/`)

| Rule | Gate |
| :--- | :--- |
| Layer DAG, zero cycles & file roles (`arch-*`) | `dependency-cruiser` / `eslint-plugin-boundaries` / `dpdm` (TS), `import-linter` (Py), `depguard`/`go-arch-lint` (Go), `ArchUnit` (JVM), `deptrac` (PHP), `NetArchTest` (C#), Cargo workspaces |
| Module borders, one direction (`arch-module-entry`, `arch-module-borders`) | The same arch linters with the modules and their order; Go `internal/` for private code; `dpdm` or the compiler for cycles |
| Table owners, views and their readers (`arch-module-tables`) | A test or script of the project that compares the module list with the table definitions, imports and SQL of the code, plus a database test that every table and view stands in the schema of its owner and that the app cannot write through a view. No shared tool does this |
| Every table with customer data is handled (`arch-module-borders`) | A test of the project that lists the tables with customer data, also those reached only through a parent row, and compares them with the parts that the modules registered |
| Side effects only in jobs/adapters | Forbidden-import rules in the arch linter + `semgrep` (`ts-no-direct-provider-call`, `ts-no-new-collaborator`, `ts-no-process-env-outside-config`, `py-no-os-environ-outside-config`) |
| No fire-and-forget | TS `no-floating-promises` (`ignoreVoid: false`), Python Ruff `RUF006`, Go `errcheck`, Rust `unused_must_use`, JVM `FutureReturnValueIgnored`, C# `CS4014`, Dart `unawaited_futures` |
| Transactions & N+1 (`db-*`) | `semgrep` (`ts-no-network-in-transaction`, `ts-no-await-db-in-loop`, `ts-no-sql-string-interpolation`, `py-sql-fstring-injection`) + ESLint `no-await-in-loop` + per-route query-count tests / `assertNumQueries` / `bullet` |
| Second connection inside a transaction | Integration tests with a pool of one connection and a short wait limit (`test-backend-matrix` §10.6) |
| Stopped, repeated and late work | Integration tests that stop the worker, send a message twice and swap the order |
| SQL text without input (Go) | `semgrep` (`go-no-sql-sprintf`): `fmt.Sprintf` and joined parameters in the same function; values that pass through other calls, decoded bodies or builders, and one-argument calls on a receiver not named like a db, tx, conn or pool, need review |
| Idempotency keys scoped to a customer | `semgrep` (`idempotency-key-needs-boundary`) + replay tests across two customers |
| Lock order & constraints | Concurrency integration tests; review |
| Outbound timeouts (`api-*`) | `semgrep` (`py-http-missing-timeout`, `go-no-default-http-client`), Go `noctx`/`bodyclose` |
| SSRF filtering (`sec-ssrf-egress`) | `semgrep` (`ts-no-raw-fetch-of-supplied-url`); integration tests for blocked ranges, redirects and DNS rebinding; review |
| Forward-only migrations (`db-migrations-*`) | `drizzle-kit check`, `prisma migrate diff`, `alembic check`, `manage.py makemigrations --check`, `sqlx migrate info`, `squawk`, `strong_migrations` |
| Typed errors & tenant isolation (`api-*`, `sec-*`) | `semgrep` (`ts-no-generic-error-throw-in-service`), error-contract tests, cross-customer isolation integration tests |
| Access refused by default (`sec-boundary-isolation` §9.6) | A test that lists all routes and fails for one that does not state its caller |
| Database limits and rights (`db-migrations-lifecycle`) | Integration tests with the app's own login: a slow statement is stopped, and changing an append-only row is refused |
| Logins, keys & webhooks (`sec-logins-secrets`) | Integration tests: a changed body, signature or old time is refused, a repeated event changes nothing, a closed session and a revoked key stop working, values stay readable while the key is replaced |
| Monitoring & backups (`ops-monitoring-backups`) | A test that reads the metrics endpoint, `promtool check rules`, and a scheduled job that restores the latest backup |
| Secrets, deps & boot (`arch-solid-di` §2.8, `process-fast-gates-safety` §4.7, `ops-*`) | `gitleaks`, `osv-scanner` / ecosystem audit, boot smoke probe, log PII redaction tests; `review-diff` reminds of `.env.example` |
| Requests from other sites (`sec-logins-secrets`) | An integration test: a change with a valid cookie and a foreign origin is refused |

## Frontend (`frontend-engineering-standard/rules/`)

| Rule | Gate |
| :--- | :--- |
| Shared UI primitives (`ui-primitives-props`) | `semgrep` (`ui-prefer-shared-controls`) + review |
| Safe browser code (`ui-primitives-props` §2.1) | ESLint `react/no-danger`, `vue/no-v-html`, `svelte/no-at-html-tags`; a search of the built bundle for secret names; review |
| Five view states (`ui-five-view-states`) | Component tests covering loading, empty, error, pending, success (Testing Library / Storybook / Flutter widget tests) |
| Acceptance lines say how they fail, and ticked ones name a proof | `agent-standards check` (`acceptance`) in `TASK.md` and `docs/designs/`; whether the proof is true is for the review |
| Real user journeys (`ui-visual-testing` §9.3) | Playwright / Flutter integration tests against the running server |
| Design tokens (`ui-design-tokens`) | `stylelint` (`declaration-strict-value`, `color-no-hex`), Tailwind `no-arbitrary-value`, Flutter literal-value check |
| Accessibility & `320px` layout (`ui-a11y-*`) | `eslint-plugin-jsx-a11y` / `vuejs-accessibility`, `axe-core`, `meetsGuideline`, `320px` horizontal-overflow browser check |
| Visual proof & copy (`ui-visual-*`, `ui-plain-*`) | Playwright / Flutter golden screenshots across light/dark + mobile/desktop; `cspell` `flagWords` for "tenant"; review for other UI words |

## Monorepo (`monorepo-engineering-standard/rules/`)

| Rule | Gate |
| :--- | :--- |
| App -> Package DAG (`mono-dag-topology`) | `@nx/enforce-module-boundaries`, `dependency-cruiser`, `turbo` boundaries, `dpdm`, Cargo/Go workspace layout |
| Single lockfile & workspace deps (`mono-package-protocol`) | `--frozen-lockfile`, `knip`/`depcheck`, `syncpack` |
| Cached pipeline graph (`mono-pipelines-ci`) | Orchestrator CI graph + cache input/key review |

## Agentic Lifecycle (`agentic-engineering-standard/rules/`)

| Rule | Gate |
| :--- | :--- |
| Hook safety, no push, no migrations | `agent-standards guard` + `managed-settings.json` (`permissions.deny` / `ask`) |
| Single-line Conventional Commits | `commit-msg` hook (`templates/git-hooks/commit-msg` / `commitlint`) |
| Memory schemas & pointer token budgets | `agent-standards check` (`TASK.md <=40`, `AGENTS.md <=12KB` / `32KiB` chain, `GEMINI.md <=24KB`, `CLAUDE.md <=40KB`, Antigravity `<=18k` tokens, `docs/` schemas) |
| Rules opened before editing, instant edit check & stop gate | `agent-standards inspection-log`, `post-edit`, `stop`, `context-budget` |
| Recommended options name their basis (Claude only) | `agent-standards question-basis` |
| Changed rule files listed before a push | `agent-standards rule-changes` |
| Setup level and exceptions | `agent-standards setup` (`agent-setup.json`), shown by `setup-project.sh --check` |
| Starter semgrep rules catch their bad examples and accept the good ones | `scripts/checks/semgrep-examples/` in `scripts/gates.sh` |
| Every rule file has an answer in the project | `setup-project.sh --check` (`scripts/checks/rule-coverage.json`) |
| Only new problems in existing code | `agent-standards check` (`scripts/checks/known-problems.json`) |
| Installed guards really refuse | `claude-guard test` |
| Gate, hook, skill and rule changes reviewed (skills repository) | `agent-standards review-gate` in the `pre-commit` and `pre-merge-commit` hooks from `install-machine.sh` |
| Session setup & cross-CLI parity | `agent-standards session-check`, `setup --check`, `review-diff` + `REVIEW.md` (`standards-reviewer`, `codebase-researcher`, `runtime-qa-verifier`) |
