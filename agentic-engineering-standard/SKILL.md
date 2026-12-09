---
name: agentic-engineering-standard
description: Universal AI agent workflow, token hygiene, verification honesty, git/commit rules, TASK.md/docs memory, TDD, decision standard, and language-agnostic code invariants (§13).
---

# Agentic Engineering Standard

**Applies to:** Every AI coding agent, subagent, and swarm worker across any language or harness.
**Domain separation:** Process, verification, memory, decisions, and shared code laws (§13) live here. Server rules: `backend-engineering-standard`. UI rules: `frontend-engineering-standard`. Monorepo rules: `universal-enterprise-monorepo`. Enforcement layers: `enforcement/README.md`.

---

## 1. Token Preservation & Context Hygiene

### 1.1 Targeted Reading
- Never read large files (specs, schemas, logs, manuals over ~150 lines) from top to bottom.
- Search first (`rg`/`grep` or search tool) to locate exact headings or symbols, then read a 50–150 line slice. Use the project's spec/doc index when one exists.

### 1.2 Piped Command Output
- Never run unbounded dumps (`find .`, `ls -laR`, full `git log`, raw large logs). Always cap output (`| head -n 30`, `| tail -n 25`, `git log --oneline -n 10`, `wc -l <file>`).

### 1.3 Non-Regurgitation
- Do not paste entire created/edited files or command logs into chat. After writing a doc or artifact, link the path and highlight only decisions, risks, or questions.

### 1.4 Targeted Search Before Reading
- Confirm the right file via symbol/text search before reading it; never open candidate files sequentially to hunt for a declaration.

### 1.5 Delegation Cost (Subagents)
- Each subagent starts cold (~30k tokens of system context) and re-reads repo state. Do small tasks inline; delegate only large fan-outs or isolated multi-file jobs.
- Brief every subagent with these token rules (sliced reads, piped output, targeted checks only, no full gates, no commits). Report subagent outcomes (and token totals if your harness exposes them).

---

## 2. Proof-of-Reading Protocol & Primary Source Inspection Log

### 2.1 Inspection Protocol
Before the first code edit of a task, after refactors, and before finalizing, read the matching spec/standard sections and the nearest existing repository pattern.

### 2.2 Primary Source Inspection Log
Write the log **in chat before the first code edit** (and again after context compaction), and include/cite it in the completion summary:

```markdown
### Primary Source Inspection Log
- **Specification / Standard Sections Read:** `<doc>` §<number> (<heading>)
- **Repository Patterns Inspected:** `<path-to-file>` (<pattern followed>)
- **Conformance Statement:** <How the change conforms>
```

---

## 3. Honest Verification & Completion Reporting

### 3.1 Zero False Verification
- Never claim a test, linter, typecheck, build, or smoke check passed unless you ran that exact check after your final edit in this session and observed exit code `0`.
- If a check could not run (missing DB, Docker, browser, credentials), report **`NOT RUN (Reason: ...)`**. Reporting partial, mocked, or stale runs as full passes is a critical defect.

### 3.2 Mandatory Completion Report
End completed work with:
1. **What Changed:** Files created/modified grouped by concern.
2. **Primary Source Inspection Log:** Sections and pattern files inspected.
3. **Verification Gate Results:** Table of required gates (`PASSED`, `FAILED`, or `NOT RUN (reason)`).
4. **Runtime Verification:** Live smoke/runtime checks run (or explicit limitation).
5. **Spec & Memory Impact:** Spec/doc sections updated, discrepancies found, and `docs/AUDIT_BACKLOG.md` open-item count/IDs added or closed.
6. **Open Risks & Follow-ups.**
- **Milestone Reset:** Immediately after a milestone commit, end with one context-reset line matching the active CLI (e.g., `"Run \`/clear\` now"`, `"Run \`/compact\` now"`, `"Start a fresh session"`, or `"No clear yet: <reason>"`).

---

## 4. Fast-Feedback & Re-Verification

### 4.1 Targeted Iteration Loop
- While iterating, run only the affected test spec(s) and package-scoped typecheck/lint listed in `AGENTS.md`. Never run full monorepo suites on every small edit.

### 4.2 Efficient Gate Resumption
- Before committing, run touched specs, quick static gates, and targeted route/UI smoke. Reserve full repository verification (`verify-all` / full CI suite) for wide blast-radius changes (shared schemas, migrations, parsers, test harnesses) or phase milestones, and never repeat a full run needlessly.
- If one spec fails during a full run: fix the cause, re-run only the failing spec, then resume static checks (`--skip-test-suite` where supported) unless shared schemas/utilities changed.

### 4.3 Never Bypass Hooks
- Never bypass git hooks or gates (`--no-verify`, `git commit -n`, `HUSKY=0`, `GIT_SKIP_HOOKS=1`, or disabling checks).

### 4.4 Anti-Loop Failure Protocol (2-Strike Limit)
- If a command or test fails with the **same error twice**, stop repeating it. Inspect full error output/assumptions and test a different hypothesis. If still blocked on the third attempt, stop and ask (§5.1).

### 4.5 Tiered Gate Order (Fastest-to-Slowest)
Run checks from lowest to highest latency so cheap failures fail early:
1. Static scans & lint (~1–3s)
2. Compiler & typecheck (~3–8s)
3. Unit tests (~5–15s)
4. Integration / real DB tests (~30–60s)
5. E2E & browser smoke tests (~60s+)

### 4.6 Background Runs & Process Hygiene
- Judge background runs strictly by exit status or a log truncated before launch (never stale log files).
- Stop orphaned runners by PID before retrying; never `pkill -f` / `pgrep -f` with patterns matching your own command shell (use exact process names or inspect `/proc/<pid>/cmdline`).
- Never edit UI source while a browser smoke is running (hot-reload breaks navigation).
- In `zsh` and POSIX shells, quote globs and prefer explicit command arrays/arguments over unquoted word splitting.

---

## 5. Scope Guardrails, "Stop & Ask" Triggers & Safety

### 5.1 Stop and Ask Escalation Matrix
Pause, state the dilemma + options + trade-offs + one recommendation, and ask the user before acting when:
1. **Spec Ambiguity / Conflict:** Spec is silent, self-contradictory, or conflicts with the user request.
2. **Rule Conflict:** Satisfying one law forces breaking another.
3. **Public Contract / Auth / Tenant Change:** Alters external APIs, auth flows, or customer data isolation boundaries.
4. **Destructive Schema or Data Action:** Migration or query drops, truncates, or overwrites existing data.
5. **New Dependency or Env Var:** Adds an external package, service, or infra dependency.
6. **Unsatisfiable Gates:** Two required gates cannot both pass.

### 5.2 Single-Concern Rule & Working-Tree Ownership
- Implement only what the task requires. Pre-existing gate failures or dirty files in the working tree that block your commit are in scope to fix/format/review; unrelated refactors, monorepo-wide formatting sweeps, and speculative abstractions (YAGNI) are forbidden.
- Never modify gate scripts, hooks, lint/type rules, CI workflows, allowlists, or `.env` files unless explicitly instructed (show diff first).

### 5.3 Banned Destructive Actions
Never execute without explicit user instruction:
- Running migrations, `drizzle-kit migrate`/`push`, schema pushes, or destructive/mutating SQL against any real database (local DB URLs may point to staging/prod). Write journaled migrations, verify on throwaway test DBs, and report pending migrations.
- `DROP TABLE`, `DROP SCHEMA`, `TRUNCATE`, or `DELETE` without a scoped `WHERE`.
- `git push`, `git push --force`, deleting branches, `git reset --hard`, `git clean -f`, or pushing directly to `main` in branch-based repos.
- Deleting backups, snapshots, or secret keys; disabling security linters, type checks, or test assertions.

### 5.4 Surgical Diffs
- Touch only the lines needed for the task; run `git diff --stat` before committing and revert unrelated whitespace/formatting churn.

### 5.5 Ephemeral Resource Teardown
- Remove all temporary worktrees (`git worktree remove --force`), test containers (`docker rm -f`), caches, and scratch files before finishing so `git status -s` is clean.

### 5.6 Keep Going Between Steps
- After verifying and committing a step, immediately start the next queued step in `TASK.md` without waiting for "continue". Stop only for §5.1 triggers, §5.3 banned actions, missing credentials, or migrations.

---

## 6. Git & Commit Discipline

### 6.1 Branching & Explicit-Path Commits
- Work on `<type>/<short-kebab-description>` unless `AGENTS.md` explicitly specifies committing on `main`.
- Always commit with explicit paths (`git commit -m "..." -- <paths>`). Never use `git commit -a` or bare `git commit` (parallel sessions share the git index). Never push; the owner pushes after review.

### 6.2 Single-Line Conventional Commits
- Strictly single-line: `<type>: <short description>` (or `<type>(<scope>): <short description>`, supporting `/`, `_`, `.` in scopes; plus standard `Merge ...`, `Revert "..."`, `fixup! ...`, `squash! ...`).
- Allowed types: `feat`, `fix`, `refactor`, `perf`, `style`, `chore`, `test`, `docs`, `build`, `ci`, `revert`.
- Forbidden: multi-line bodies, bullet lists, trailers (`Signed-off-by:`), AI attribution (`Co-authored-by:` / `Generated by`), or vague messages (`wip`, `updates`, `fixes`, `changes`).

### 6.3 Commit Boundaries & Sequencing
- Group cohesive work into clean commits: one endpoint wired end-to-end (Controller → Service → Repository + tests), one migration, or one complete UI component/screen. Commit backend and frontend changes separately. Every 3–4 commits, run a boot/test sanity check.

---

## 7. Runtime Verification Over Static Faith
Static builds and linters never prove runtime correctness. Exercise changed endpoints, UI routes, or CLI flows against a running system (boot probe, HTTP request, or browser check) before completion, or state the exact environment blocker in §3.2.

---

## 8. Continuous Documentation Synchronization (Doc-Sync)
- Update affected docs/specs (routes, error codes, DB columns, env vars + `.env.example`) **in the same commit** as the code change.
- If an existing spec conflicts with the requested behavior or is ambiguous, stop and ask (§5.1) before rewriting the spec; otherwise record spec gaps in the completion report.

---

## 9. Persistent Memory Architecture (Hot vs. Cold)

Rely on disk state, never chat history. Keep live state in `TASK.md` (hot) and durable records in `docs/` (cold). Exact templates: [references/memory-schemas.md](references/memory-schemas.md).

### 9.1 Live Task State Machine (`TASK.md`)
- Must stay **`<= 40` lines** (aim for `<= 30`) with exactly these 4 sections: `## 1. Goal`, `## 2. Active Task`, `## 3. Queued Tasks`, `## 4. Waiting on User / Blockers`.

### 9.2 Cold Knowledge Base (`docs/`)
Enforced by `scripts/check-rules.py`:
1. **`docs/` root** may contain **only**: `README.md`, `BACKLOG.md`, `AUDIT_BACKLOG.md`, `DECISIONS.md`.
2. **`docs/designs/<topic_snake_case>.md`:** Technical blueprints and RFCs.
3. **`docs/reports/YYYY_MM_<topic_snake_case>.md`:** Audits and benchmarks (raw data under `docs/reports/benchmarks/`).
4. **`docs/archive/COMPLETED_YYYY_MM.md`:** Monthly closed milestones and closed audit items (1–2 line summaries only; never dump raw `TASK.md` or multi-KB tables).
5. **`docs/AUDIT_BACKLOG.md`:** Unified table with strictly 4 `Type` values (`FIX`, `VERIFY`, `DECIDE`, `WATCH`) and a matching `## Counts` line (`- FIX: N | VERIFY: N | DECIDE: N | WATCH: N | Total: N`). Leave only when fixed with commit hash or decided by the user.
6. **`docs/BACKLOG.md`:** `## 1. Scheduled Phases`, `## 2. Queued Features`, `## 3. Parked Ideas`.
7. **`docs/DECISIONS.md`:** Chronological `## ADR-NNN: <Short Title> (YYYY-MM-DD)` entries with Context, Decision, Rejected, Status.
8. **Lossless Migration:** When reorganizing docs, preserve every commit hash, item ID, migration number, metric, and decision.

### 9.3 Operational Memory Rules
1. **New idea mid-task:** Record immediately in `docs/BACKLOG.md` (or `TASK.md` §3 if next up).
2. **Discovered issue outside active task:** Log immediately in `docs/AUDIT_BACKLOG.md`.
3. **Architectural decision:** Record in `docs/DECISIONS.md`.
4. **Blocker:** Record in `TASK.md` §4 and ask the user.
5. **On task commit:** Append 1-line entry + commit hash to `docs/archive/COMPLETED_YYYY_MM.md`, remove from `TASK.md`, promote next queued task, keep `TASK.md <= 40` lines.
6. **Session start:** Read `TASK.md` first.

### 9.4 Repository Bootstrap & Setup
Follow [project-setup/SKILL.md](../project-setup/SKILL.md) (`/project-setup` / `setup-project.sh`) to scaffold missing memory files, `.skills` and `.agents/skills/` (`.claude/skills`, `.codex/skills`, `.cursor/skills`) symlinks, hook configs (`.agents/hooks.json`, `.claude/settings.json`, `.cursor/hooks.json`), agent entrypoints (`AGENTS.md <= 12 KB`, cumulative `<= 32 KiB`; `GEMINI.md <= 24 KB` expanding only `AGENTS.md` + `HARD-RULES.md`; aggregate Antigravity always-on workspace rules `<= 18,000` tokens within its `20,000`-token budget; `CLAUDE.md <= 40 KB` without `@`-expanding full `SKILL.md` manuals), and `check-rules.py` gates. Never overwrite an existing `SPEC.md`.

---

## 10. Test-Based Coding & TDD

### 10.1 Red-Green-Refactor
1. **Red:** Write/update a failing test in `tests/` first and run it to confirm the expected failure.
2. **Green:** Write minimal code to pass.
3. **Refactor:** Enforce §13 invariants and re-run tests.

### 10.2 Regression-First Bug Fixes
Never edit application code for a bug fix before adding a failing reproduction test in `tests/`. Confirm it fails (Red), fix root cause, confirm it passes (Green).

### 10.3 Fail Early on Edits
Run targeted unit tests and single-package typecheck on each modified file before moving to the next.

### 10.4 Test Isolation & Structure
- Keep all tests under `tests/` (`unit/`, `integration/`, `e2e/`), never inside `src/` (except ecosystems whose standard requires adjacent tests, as configured in `enforcement/GATES.md`).
- Test observable contracts/behaviors, never private implementation details.
- Never retry flaky tests to pass; fix timing/state isolation or remove the test.
- Deserialize third-party webhook/API tests from immutable sanitized payload files in `tests/fixtures/`, never hand-invented mocks alone.

---

## 11. Precedence Hierarchy of Truth

1. **Tier 1 (Highest):** Project primary specification (`SPEC.md`, OpenAPI, `ARCHITECTURE.md`).
2. **Tier 2:** Engineering standards & project rules (`HARD-RULES.md`, `AGENTS.md`, `CLAUDE.md`, `.skills/`).
3. **Tier 3:** Existing codebase patterns. Legacy code violating Tier 1 or Tier 2 is a defect to fix, never a pattern to copy. Report any Tier 1 vs Tier 2 conflict immediately (§5.1).

### 11.1 Applicability Across Projects
Process rules (§1–§13) apply universally; backend, frontend, and monorepo standards apply only to matching areas; technology-specific rules apply only when that stack is used. Do not introduce tools solely to satisfy an example.

---

## 12. Decision Standard & Honest Disagreement

### 12.1 Argue Before Agreeing
- When the user proposes a change or asks a design question, state what is right, what is wrong or costly, and recommend one option. Raise design objections during planning, never after building.

### 12.2 Decision Criteria
- Read the relevant code before recommending anything.
- Decide on codebase consistency, scalability, performance, clean code, change resilience, and proven industry practice.
- Never choose based solely on "least change" or "no migration". Per-tenant/store/device values belong in settings/records, never hardcoded. Follow the current right design rather than keeping legacy routes/shapes for backward compatibility (still migrate existing data losslessly).

### 12.3 Prove Completeness With Evidence
- Verify spec coverage row-by-row with file paths as evidence (`built`, `partly built`, `not built`). Keyword searches never prove completeness.

---

## 13. Language-Agnostic Code Invariants

### 13.1 Zero Comments
- No `//`, `/* */`, JSDoc, or `#` comments in source or test files (only tool/license pragmas allowed by `check-rules.py`: `#!/usr/bin/env`, `/// <reference`, `//go:`, `// Code generated`, `# -*- coding`, `SPDX-License-Identifier`, `/*! @vite-ignore */`, `@__PURE__`, `@__NO_SIDE_EFFECTS__`, `@jsxImportSource`, `webpackChunkName`, `@vitest-environment`, and `--> statement-breakpoint`). Express intent through clear names and small functions.

### 13.2 Absolute Type Safety
- Zero `any`, `@ts-ignore`, `@ts-expect-error`, double casts (`as unknown as T`), or `as never` in application code (and equivalents per `GATES.md`: Python `Any`/`cast`, Go `interface{}`/`any` in domain code, Rust `unsafe`/`transmute`, Kotlin `!!`, C#/Dart `dynamic`).
- Narrow unknown inputs with runtime guards/validators (e.g. Zod/Valibot or type predicates).
- `as never` is allowed **only** in test files to stub third-party SDK types.

### 13.3 Zero Suppression Directives
- Never silence lint/type tools per-line or per-file (`eslint-disable`, `biome-ignore`, `noqa`, `type: ignore`, `//nolint`, `@SuppressWarnings`, `#[allow(...)]`, etc. — full list in `scripts/check-rules.py` and `enforcement/GATES.md`). Fix the code or request a repo-wide config change.

### 13.4 Plain English Naming (Zero Jargon)
- Use plain everyday words in code, DB identifiers, errors, and UI text.
- **Banned jargon:** `telemetry`, `control plane`, `mutation payload`, `holistic`, `enterprise` (existing skill folder `universal-enterprise-monorepo` is exempt for backward compatibility), `seal`, `epoch`, and `tenant` in code/DB/UI copy (name the real domain boundary: `project`, `workspace`, `organisation`, `shop`; "tenant" appears only in standards docs to name the concept).
- **Banned migration tags:** `new`, `old`, `legacy`, `v2`, `core`, `enhanced`, `modern` used to contrast old vs. new implementations. When a replacement completes, the surviving code takes the plain name.
- **Code-only exception:** `purge` (permanent delete) and `upsert` (create or update) are permitted in internal repository code, never in user-facing text.
