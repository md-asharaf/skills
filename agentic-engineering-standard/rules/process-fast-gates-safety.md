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
- **Tiered Gate Order (§4.5):** Static scans, lint, typecheck and unit tests -> integration/DB tests -> E2E/browser smoke. Run the checks of one step at the same time when they do not depend on each other; start the next step only when this one passes.
- **Background & Process Hygiene (§4.6):** Judge background runs strictly by exit status or a log truncated before launch; stop orphaned runners by PID (never `pkill -f`/`pgrep -f` matching your own shell); never edit UI source while a browser smoke is running; quote globs in `zsh`/POSIX shells.

### Fast Suites Without Losing Checks (§4.7)
- **Measure first:** find where a slow test or gate spends its time and fix that cause; a longer timeout alone is not a fix.
- **Check the load first:** before a heavy suite, look at the machine load and at suites already running; on a busy machine use fewer workers, never fewer tests.
- **Shard safely:** split slow suites into shards with separate data and confirm that every listed test ran and passed. Choose their number from the current load on a shared machine, and from measured run times in CI.
- **Run once, read many times:** save the output of a slow run to a file and search that file; never run a suite again only to see other lines of its output.
- **Clean up:** remove your own containers and servers when a run ends, also when it fails or is stopped (test databases: `backend-engineering-standard` §10.3).
- **Leave time to spare:** a test timeout plus the other steps stays below the job timeout, and allows at least twice the normal run time.
- **One version of each check tool:** linters, scanners, formatters and compilers have their version named in the repository (several where the project supports several), and the laptop and CI use what is named; the checks report a difference. Otherwise a new release changes a result without a change in the code.
- **Unstable means broken:** a check that passes only sometimes is a defect; never hide it with retries. Close it only after it passes, under the same load, many more times in a row than it used to take to fail.

### Stop and Ask Escalation Matrix (§5.1)
Pause, state the dilemma + options + trade-offs + one recommendation, and ask the user before acting when:
1. **Spec Ambiguity / Conflict**
2. **Rule Conflict**
3. **Public Contract / Auth / Tenant Change**
4. **Destructive Schema or Data Action**
5. **New Dependency or Env Var**
6. **Unsatisfiable Gates**

Ask with the agent's question dialog where it has one, each question clear on its own and with the recommended option first; a decision named only in a closing report gets missed. Until it is answered it stays in `TASK.md` §4 (where the project has one). Apart from these and the approvals that other rules ask for, technical choices are yours: decide on merit (§12.2) and name the choice in the report.

### Single-Concern Scope, Surgical Diffs & Teardown (§5.2, §5.4, §5.5, §5.6)
- Implement only what the task requires; fix pre-existing failures blocking your commit, but never do unrelated refactors, formatting sweeps, or speculative abstractions (YAGNI).
- Never modify gate scripts, hooks, lint/type rules, CI workflows, allowlists, or `.env` files unless explicitly instructed (show diff first).
- Check `git diff --stat` before committing; revert unrelated churn.
- Remove temporary worktrees (`git worktree remove --force`), test containers (`docker rm -f`), caches, and scratch files before finishing.
- Finish and commit one slice, or one small group of related items, per session. Then record the state in `TASK.md` (where the project has one), stop and write the context-reset line; start the next one in the same session only when the owner asks. Without a `TASK.md`, do not reset while acceptance lines are open: write `No reset yet: <open lines>`.

### Banned Destructive Actions (§5.3)
Never execute without explicit user instruction:
- Running migrations, `drizzle-kit migrate`/`push`, schema pushes, or destructive/mutating SQL against any real database. Write journaled migrations, verify on throwaway test DBs, and report pending migrations.
- `DROP TABLE`, `DROP SCHEMA`, `TRUNCATE`, or `DELETE` without a scoped `WHERE`.
- `git push`, `git push --force`, deleting branches, `git reset --hard`, `git clean -f`, or pushing directly to `main` in branch-based repos.
- Deleting backups, snapshots, or secret keys; disabling security linters, type checks, or test assertions.
