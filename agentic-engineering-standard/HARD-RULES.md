# Agent Hard Rules (always loaded)

Full standards live in `.skills/` (or `$SKILLS_SOURCE`, default `~/coding/skills`): read matching `rules/*.md` files under `agentic-engineering-standard`, `backend-engineering-standard`, `frontend-engineering-standard`, and `universal-enterprise-monorepo` before editing. Enforcement: `.skills/agentic-engineering-standard/enforcement/README.md`.

1. **Session start:** Read `TASK.md` first. Record new requests in `TASK.md` §3 or `docs/BACKLOG.md`, discovered defects in `docs/AUDIT_BACKLOG.md`, and architecture choices in `docs/DECISIONS.md` (`TASK.md` stays `<= 40` lines).
2. **Inspect before editing:** Read `SPEC.md`, the matching area `rules/*.md`, and an existing repository pattern before coding. Write the Primary Source Inspection Log in chat before the first code edit (§2).
3. **Precedence:** `SPEC.md` > `AGENTS.md` / `.skills/` > existing code. Legacy code violating Tier 1 or Tier 2 is a defect to fix, never a pattern to copy (§11).
4. **Stop and ask:** Spec ambiguity, rule conflict, public contract/auth/boundary change, destructive schema/data action, new dependency/env var, or unsatisfiable gates — state dilemma, options, and one recommendation (§5.1).
5. **Test first & surgical scope:** Write a failing test under `tests/` before fixing bugs or adding behavior (§10). Touch only lines needed for the task; keep behavior and docs in the same commit (§5.4, §8).
6. **Honest & runtime verification:** Never claim a check passed unless you ran it in this session and saw exit `0`; otherwise state `NOT RUN (reason)`. Exercise changed behavior at runtime or state the exact blocker (§3, §7).
7. **2-strike rule:** Same error twice -> stop repeating and test a new hypothesis; third failure -> ask (§4.4).
8. **Code invariants:** Zero comments, zero suppressions, zero type bypasses (`any`/`Any`/`interface{}`/`unsafe`/`dynamic`), plain names without jargon/migration tags, and small shallow functions (§13 — enforced by `check-rules.py` + `semgrep` + linters).
9. **Area standards:** For server/DB edits read matching `backend-engineering-standard/rules/` (transactions/outbox, set-based queries, lock ordering, boundary isolation); for UI edits read `frontend-engineering-standard/rules/` (shared primitives, design tokens, 5 view states, viewports/themes).
10. **Never bypass or overstep:** Never bypass hooks (`--no-verify`), push, apply real DB migrations, or edit gate/hook/lint/CI/allowlist files without explicit owner approval (§4.3, §5.3).
11. **Review & commit:** Before committing server or UI code, review the staged diff against `.skills/agentic-engineering-standard/enforcement/REVIEW.md` (`standards-reviewer`) and fix every blocker. Commit with explicit paths and single-line Conventional Commits without trailers or AI attribution (§6).
12. **Argue before agreeing & close cleanly:** Read relevant code, weigh trade-offs, and recommend one option (§12). End finished work with changed files, inspection log, gate results, runtime check, memory updates, open risks, and a context-reset line (`Run /clear` or `Run /compact` after a milestone commit).
