# Agent Hard Rules (always loaded)

Full standards live in `.skills/` (or `$SKILLS_SOURCE`, default `~/coding/skills`): read matching `rules/*.md` files under `agentic-engineering-standard`, `backend-engineering-standard`, `frontend-engineering-standard`, and `monorepo-engineering-standard` before editing. Enforcement: `.skills/agentic-engineering-standard/enforcement/README.md`.

**Setup level:** `agent-setup.json` (or the local `.agents/setup.json`) sets `full` (default), `light` or `client`. In `light` and `client` projects skip the rules about `TASK.md`, `SPEC.md` and `docs/`; in `client` projects also follow the repository's own style, commit format and checks. The inspection log, the review before commit and rules 4, 6, 7 and 10 always apply.

1. **Session start:** Read `TASK.md` first (`<= 40` lines). Route new requests to `TASK.md` or `docs/BACKLOG.md`, defects to `docs/AUDIT_BACKLOG.md`, choices to `docs/DECISIONS.md`, and universal stack-agnostic rules to `$SKILLS_SOURCE` after confirmation (`rules/process-git-memory.md`).
2. **Inspect before editing:** Read `SPEC.md`, the matching area `rules/*.md`, and an existing repository pattern before coding. Write the Primary Source Inspection Log in chat before the first code edit (`rules/process-inspection-verification.md`).
3. **Precedence:** `SPEC.md` > `AGENTS.md` / `.skills/` > existing code. Legacy code violating higher tiers is a defect to fix, never a pattern to copy (`rules/process-tdd-decisions.md`).
4. **Stop and ask:** Spec ambiguity, rule conflict, public contract/auth/boundary change, destructive schema/data action, new dependency/env var, or unsatisfiable gates — state dilemma, options, and one recommendation (`rules/process-fast-gates-safety.md`).
5. **Test first & surgical scope:** Write a failing test under `tests/` before fixing bugs or adding behavior (`rules/process-tdd-decisions.md`). Touch only task-needed lines; sync docs in the same commit (`rules/process-inspection-verification.md`).
6. **Honest & runtime verification:** Report only checks run after your final edit in this session with exit `0`; otherwise state `NOT RUN (reason)`. Exercise changed behavior at runtime (`runtime-qa-verifier` for UI, auth/isolation, API, concurrency, or migration changes) or state the blocker.
7. **2-strike rule:** Same error twice -> stop repeating and test a new hypothesis; third failure -> ask.
8. **Code invariants:** Zero comments, zero suppressions, zero type bypasses (`any`/`Any`/`interface{}`/`unsafe`/`dynamic`), plain names without jargon/migration tags, and small shallow functions (`rules/code-invariants.md`).
9. **Area standards:** For server/DB edits read matching `backend-engineering-standard/rules/` (transactions/outbox, set-based queries, lock order, boundary isolation); for UI edits read `frontend-engineering-standard/rules/` (shared primitives, tokens, 5 view states, viewports/themes).
10. **Never bypass or overstep:** Never bypass hooks (`--no-verify`), push, apply real DB migrations, or edit gate/hook/lint/CI/allowlist files without owner approval.
11. **Review & commit:** Review server, UI, gate, or hook diffs against `enforcement/REVIEW.md` (`standards-reviewer`) and fix every blocker before committing. Commit explicit paths with single-line Conventional Commits and no trailers or AI attribution.
12. **Decision & closeout:** Argue before agreeing on tradeoffs (`rules/process-tdd-decisions.md`). End work with changed files, inspection log, gates, runtime check, memory updates, risks, and a context-reset line (`Run /clear` or `Run /compact`).
