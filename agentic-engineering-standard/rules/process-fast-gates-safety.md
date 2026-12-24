---
title: Fast Feedback, Scope Guardrails, Stop-and-Ask, and Safety
impact: CRITICAL
sections: "§4, §5"
enforced_by: agent-standards guard, post-edit and stop + managed-settings.json
---

## Fast-Feedback, Scope Guardrails & Safety

### Targeted Iteration & Gate Order (§4.1–§4.6)
- While iterating, run only the affected test spec(s) and package-scoped typecheck/lint listed in `AGENTS.md`. Reserve full repository verification for wide blast-radius changes or phase milestones.
- If one spec fails during a full run: fix the cause, re-run only the failing spec, then resume static checks (`--skip-test-suite` where supported) unless shared schemas/utilities changed.
- **Never bypass hooks** (`--no-verify`, `git commit -n`, `HUSKY=0`, `GIT_SKIP_HOOKS=1`, or disabling checks).
- **2-Strike Limit (§4.4):** If a command or test fails with the **same error twice**, stop repeating it. Inspect full output/assumptions and test a different hypothesis. If still blocked on the third attempt, stop and ask.
- **Tiered Gate Order (§4.5):** Static scans & lint (~1–3s) -> Compiler & typecheck (~3–8s) -> Unit tests (~5–15s) -> Integration/DB tests (~30–60s) -> E2E/browser smoke (~60s+).
- **Background & Process Hygiene (§4.6):** Judge background runs strictly by exit status or a log truncated before launch; stop orphaned runners by PID (never `pkill -f`/`pgrep -f` matching your own shell); never edit UI source while a browser smoke is running; quote globs in `zsh`/POSIX shells.

### Fast Suites Without Losing Checks (§4.7)
- **Measure first:** find where a slow test or gate spends its time and fix that cause; a longer timeout alone is not a fix.
- **Shard safely:** split slow suites into shards with separate data, choose their number from the current machine load, and confirm that every listed test ran and passed.
- **Leave time to spare:** a test timeout plus the other steps stays below the job timeout, and allows at least twice the normal run time.
- **Unstable means broken:** a check that passes only sometimes is a defect; never hide it with retries or close it after a single pass.

### Stop and Ask Escalation Matrix (§5.1)
Pause, state the dilemma + options + trade-offs + one recommendation, and ask the user before acting when:
1. **Spec Ambiguity / Conflict**
2. **Rule Conflict**
3. **Public Contract / Auth / Tenant Change**
4. **Destructive Schema or Data Action**
5. **New Dependency or Env Var**
6. **Unsatisfiable Gates**

### Single-Concern Scope, Surgical Diffs & Teardown (§5.2, §5.4, §5.5, §5.6)
- Implement only what the task requires; fix pre-existing failures blocking your commit, but never do unrelated refactors, formatting sweeps, or speculative abstractions (YAGNI).
- Never modify gate scripts, hooks, lint/type rules, CI workflows, allowlists, or `.env` files unless explicitly instructed (show diff first).
- Check `git diff --stat` before committing; revert unrelated churn.
- Remove temporary worktrees (`git worktree remove --force`), test containers (`docker rm -f`), caches, and scratch files before finishing.
- After verifying and committing a step, immediately start the next queued step in `TASK.md` unless blocked by §5.1, §5.3, credentials, or migrations. Write the context-reset line only when you stop.

### Banned Destructive Actions (§5.3)
Never execute without explicit user instruction:
- Running migrations, `drizzle-kit migrate`/`push`, schema pushes, or destructive/mutating SQL against any real database. Write journaled migrations, verify on throwaway test DBs, and report pending migrations.
- `DROP TABLE`, `DROP SCHEMA`, `TRUNCATE`, or `DELETE` without a scoped `WHERE`.
- `git push`, `git push --force`, deleting branches, `git reset --hard`, `git clean -f`, or pushing directly to `main` in branch-based repos.
- Deleting backups, snapshots, or secret keys; disabling security linters, type checks, or test assertions.
