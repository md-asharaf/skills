# Agent Hard Rules (always loaded)

The full standards live in the repository's `.skills/` directory (or `$SKILLS_SOURCE`, default `~/coding/skills`): `agentic-engineering-standard/SKILL.md`, and when relevant `backend-engineering-standard/SKILL.md`, `frontend-engineering-standard/SKILL.md`, and `universal-enterprise-monorepo/SKILL.md`. Locate cited sections with `grep -n '^##'` and read that slice. Enforcement layers: `.skills/agentic-engineering-standard/enforcement/README.md`.

## Before writing
1. First action of a session: read `TASK.md`. A new request made mid-task goes into its Queued Tasks at once (§9).
2. Read the spec section and an existing pattern before coding, and read the code before recommending. Write the Primary Source Inspection Log (sections read, pattern files followed) in chat before the first code edit, not only in the final report (§2, §12.2).
3. Project rules (`AGENTS.md`, `CLAUDE.md`, area rules) outrank existing code. Code that breaks them is a defect to fix, never a pattern to copy (§11).
4. Stop and ask on: spec ambiguity, rule conflict, public contract change, destructive schema or data action, new dependency, gates that cannot both pass. State the dilemma, the options and one recommendation (§5.1).

## Verification
5. Never claim a check passed unless you ran it in this session and saw exit 0. Otherwise write "Not run (reason)" (§3).
6. Gates fastest first: lint, typecheck, unit, integration, end-to-end. Targeted specs while iterating; the full suite only for wide changes (§4).
7. Static checks are not proof. Exercise the change at runtime, or state why you could not (§7).
8. The same failure twice: stop repeating it and change the hypothesis. A third time: ask (§4.4).
9. Bugs get a failing regression test first; new behaviour gets a failing test first; keep tests under `tests/` (except ecosystems whose standard requires adjacent tests, e.g. Go `_test.go` / Rust `mod tests`, §10.4).

## Code
10. Zero comments (aside from `check-rules.py` allowed pragmas: shebangs, `/// <reference`, `//go:`, `// Code generated`, `SPDX-License-Identifier`, tool/bundler pragmas); zero type bypasses (`any` or its language's equivalent, ignore directives, double casts; `as never` only in tests to stub a third-party SDK); zero suppression directives in any language (`eslint-disable`, `biome-ignore`, `noqa`, `type: ignore`, `nolint`, `@SuppressWarnings`, `#[allow]`); plain names without jargon or migration tags (§13).
11. Touch only the lines the task needs: no drive-by refactors, no repository-wide formatting, no speculative code (§5.2, §5.4).
12. Behaviour and its documentation change in the same commit (§8).

## Area-specific code (when the project contains server or UI code)
13. Before server/DB code, read matching backend sections (§2.3, §5.8, §6.3, §6.5, §6.6, §6.12); route external side effects via jobs/outbox when the project uses async delivery, and keep queries set-based with deterministic lock ordering.
14. Before UI code, read matching frontend sections; reuse shared primitives and design tokens, cover async view states (`loading`, `empty`, `error`, `pending`, `success`), and verify changed screens across supported viewports and themes.

## Enforcement
15. Never edit, weaken or bypass gates, hooks, lint rules, CI workflows, allowlists or permission settings unless the user asked for that exact change; show the diff first.
16. Never push and never apply migrations: the user pushes after reviewing the diff.
17. When you miss a rule, say so plainly and propose the lint rule, check or test that would have caught it, in the same report.
18. Before each commit of server or UI code, run the reviewer agent on the staged diff (the project's own in `.claude/agents/` when it defines one, else `standards-reviewer`, or review against `.skills/agentic-engineering-standard/enforcement/REVIEW.md`) and fix every blocker first.

## Git
19. Single-line Conventional Commit messages: no body, no trailers, no AI attribution. Commit with explicit paths after checking `git diff --stat` (§6).
20. Never bypass hooks (`--no-verify`). Never force-push, delete branches, push to `main` where branches are used, or run migrations, schema pushes, or destructive/mutating SQL against any real database without explicit instruction (§4.3, §5.3).
21. Remove every temporary resource you created (containers, worktrees, scratch files) before finishing (§5.5).

## Tokens
22. Locate with grep, then read 50–150 line slices. Pipe long command output. Never paste files back into chat (§1).
23. Use subagents only for large jobs, and brief them with these rules (§1.5).

## Reporting and decisions
24. Argue before agreeing: say what is right, what is costly, and recommend one option (§12).
25. End finished work with what changed, a gate table (PASSED, FAILED, or NOT RUN with the reason), the runtime check and open risks. Open items follow the Universal Memory Architecture (§9): technical debt and code smells go into `docs/AUDIT_BACKLOG.md` (leaving only when fixed with commit hash or decided by the user), feature ideas into `docs/BACKLOG.md`, decisions into `docs/DECISIONS.md`, and completed tasks into `docs/archive/COMPLETED_YYYY_MM.md` (remove completed work from `TASK.md` and promote the next queued task). `TASK.md` remains strictly <= 40 lines (aim for 30) (Goal, Active Task, Queued, Blockers). After a milestone commit, start a fresh session or compact context (e.g. `"Run \`/clear\` now"`, `"Run \`/compact\` now"`, or `"No reset yet: <reason>"`) (§3.2, §9.3).
