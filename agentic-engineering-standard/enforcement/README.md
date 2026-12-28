# Enforcing the Standards on AI Agents

Rules only hold when enforced outside the model's choice. Install all five layers:

| Layer | Who Controls It | What It Stops |
| :--- | :--- | :--- |
| 1. Managed settings (`/etc/claude-code` or `/Library/Application Support/ClaudeCode`) | Owner (`sudo`) | Pushing, `--no-verify`, DB migrations, bypass mode; asks before edits to git hooks, agent hook wiring and permission files; injects concise owner rules |
| 2. Directory pointers & glob rules (`AGENTS.md`, `CLAUDE.md`, `.agents/rules/`, `.cursor/rules/`) | Owner (Claude lists changes to them) | Editing server/UI/DB code without matching rules in context |
| 3. Project gates (`scripts/gates.sh` + pre-commit/commit-msg + `PostToolUse`/`Stop` hooks) | Owner (Claude lists changes to them) | Detectable rule breaks (syntax, types, complexity, duplication, test quality, AST/Semgrep, secrets, jargon) |
| 4. Remote CI (`templates/ci/verify.yml`) | Owner | Anything bypassing local hooks, run on a clean runner the agent cannot touch |
| 5. Review & verification (`review-diff` / `standards-reviewer` / `runtime-qa-verifier` + owner push review via `REVIEW.md`) | Owner | Design/judgment flaws (wrong pattern, N+1 joins, missing view states, weak naming) and unverified runtime/boundary behavior |

## Quick Start

**Once per machine** (requires `git`, `go`, clone at `$SKILLS_SOURCE`, default `~/coding/skills`):

```bash
~/coding/skills/agentic-engineering-standard/scripts/install-machine.sh
```

Then run `scripts/managed-layer.sh install` (it asks for `sudo`) and `install-machine.sh` once more, so `/etc/claude-code` (or `/Library/Application Support/ClaudeCode`) gets `managed-settings.json` and one program, `bin/agent-standards`, built from `tools/`. Every hook, for every CLI, is a subcommand of that program. Afterwards run `/project-setup` in each project once: it switches the project's `.agents/hooks.json` and `.cursor/hooks.json` from the old Python hooks to the program, and only after checking that the installed guard refuses `git push`. `install-machine.sh` auto-detects installed CLIs (or accepts `--cli claude,antigravity,...` / `--cli all`), saves the choice to `~/.config/agentic-standards/clis`, and links/configures only those CLIs cleanly.

`managed-layer.sh rollback` restores the version before the last install and `managed-layer.sh remove` takes the global hooks out.

**Per repository:**

| Situation | Action |
| :--- | :--- |
| New or unconfigured repo | Run `/project-setup`; it suggests a level first |
| Script, library or prototype | `/project-setup --level light` |
| Skill/language/stack drift | Rerun `/project-setup` (adds only missing pieces) |
| Detection missed a subfolder | `/project-setup --backend <dir> --frontend <dir>` |
| External/client repo | `/project-setup --level client` (adds nothing git can see; propose gates/CI to owners) |
| Before pushing commits | Review `git diff origin/<default-branch>..HEAD`, then `! git push` |

## Setup Levels

Few things are required, and only for safety or continuity. Everything else is a recommendation chosen for what the project is.

| Level | For | Required | Recommended |
| :--- | :--- | :--- | :--- |
| `full` | The owner's products | Memory files, guides, secret scans, one check command at commit and in CI, commit format, an answer for every rule file that fits | Type, lint, architecture, migration and UI tools for the languages and parts found; spelling |
| `light` | Scripts, libraries, prototypes | `AGENTS.md`, agent links, secret scan before commit | Tools for what is there, tests, one check command |
| `client` | Other people's repositories | Agent links and a local secret scan, hidden through `.git/info/exclude` | Nothing |

* **Choosing:** without a level, `setup-project.sh` creates nothing; it suggests one with a reason (`client` when none of the recent commits are yours, `full` when there is a server or UI, otherwise `light`). `--check --level <level>` shows what a level would need. `--level` never changes a saved level or lowers a project already set up as `full`; the owner edits the file. A linked worktree of a client repository uses the main folder's level.
* **The project's own checks are its own:** setup never compares `scripts/gates.sh`, `semgrep.yml`, `cspell.json` or the rule check with the skills copies. `semgrep.yml` starts with only the rules that fit the languages and parts found. Only the agent hook files (`.agents/hooks.json`, `.cursor/hooks.json`) are compared, because they are copies of machine-wide wiring.
* **Same or different is never the goal:** setup asks what enforces each rule here. The starter check, the project's own tool, a test or review are all fine answers.
* **Starter semgrep rules prove themselves (`scripts/checks/semgrep-examples/<rule>.txt`):** at least one bad and one good example, each under a `--- bad: <file>` or `--- good: <file>` line; the file name decides which `paths` apply. The program in that folder runs the rules on them: a rule that misses its bad example or refuses its good one fails the gate, in CI and when a commit touches the semgrep files. A rule without a file there is left alone, so a project may prove its own rules another way. Setup adds the folder only together with its own `semgrep.yml`; a project with its own rules proves them its own way, and one with its own check command is told to add the examples to it. It proves only what the examples show; lint rules and scripts of the project need their own tests.
* **`agent-setup.json` (tracked):** `level`; `checks`, the project's own check command, used instead of `scripts/gates.sh` (setup confirms that the pre-commit hook and CI run it, not what is inside it); and `exceptions`, a name mapped to a reason. A code rule (`comment`, `fn-length`, `params`, ...) that is excepted is no longer checked while editing or at commit. Use `scripts/checks/rules-allow.txt` to except one path. Secret scans and agent links cannot be excepted. Agents propose; only the owner approves.
* **Existing code:** when `full` is added to a project with code, its existing rule problems are counted per file and rule in `scripts/checks/known-problems.json`, and only new ones are reported. The list holds counts, so two limits apply: a new problem stays hidden while the file has no more of that rule than recorded, and a renamed file shows its old problems again. Setup records by itself only when a project gets its first level. When a `light` or `client` project moves to `full`, setup asks the owner to approve it. After fixing old code, run `agent-standards check --record-known` with the owner's approval to lower the list. The commit check reads this list, the exceptions and `rules-allow.txt` from the staged files, so a change to them is always part of the reviewed diff.
* **Which rules this project enforces (`scripts/checks/rule-coverage.json`, tracked, `full` only):** one entry for each rule file that fits the project's parts, with its version and what enforces it here: a gate, review, a logged gap or a reason to skip. Setup checks that a named gate file, the name inside it and a backlog item exist; whether the answer is true is for the review. When a rule changes, its version changes, and setup asks about that file only. Session start mentions it too, for the parts already in the record; only setup sees a new part. Setup is not finished while a file has no answer or an answer does not hold; a rule that changed later is only recommended reading, and a missing answer never blocks a commit. Three files are left out because they guide the agent and not the project's code: `process-git-memory`, `process-inspection-verification` and `process-token-hygiene`.
* **Where rules run:** `post-edit` and `stop` run in `full` projects only. `claude-guard projects` shows every project's level, gaps, outdated hook copies and exceptions.

This follows common practice: requirements grow with maturity ([OpenSSF Baseline](https://baseline.openssf.org/)), few hard stops and optional paths ([Google Cloud](https://cloud.google.com/blog/products/application-modernization/platform-engineering-control-mechanisms)), exceptions with a reason ([OpenSSF Scorecard](https://github.com/ossf/scorecard/blob/main/config/README.md)), and new rules for new code ([ESLint](https://eslint.org/blog/2025/04/introducing-bulk-suppressions/)).

## Adding a Rule

A new rule needs a real mistake it would have caught, a test, and one place that enforces it, as close as possible to where the action happens (credentials and branch protection, then git hooks and CI, then agent hooks). Do not add another command pattern for something a stronger place already stops. Use `claude-guard report` to find rules that only get in the way, and remove them.

## Hook Responsibilities

* **`session-check` (`SessionStart`):** Reports missing `/project-setup` files, a managed layer that is older than `tools/` (Claude), unpushed skills commits, untracked or gitignored memory files, new or changed rule files that a project with a record has not answered, and `TASK.md > 40` lines. It creates nothing.
* **`guard` (`PreToolUse`):** Denies `git push`, `--no-verify`, `git commit -n`, `HUSKY=0`, `core.hooksPath`, history rewrites, DB migration runs, and bypass mode; asks before editing git hooks, agent hook wiring (`.claude/settings*.json`, `.cursor/hooks.json`, `.agents/hooks.json`), `tools/`, the reviewer instructions in `agentic-engineering-standard/agents/`, or `/etc/claude-code` (also through a link), `curl|sh`, `git reset --hard`/`rebase`/`clean -f`, recursive `rm`, `find -delete`, discarding checkouts, `git stash drop`/`clear`, DB CLI runs that are not clearly in a container on this machine, or adding dependencies. Sees through command wrappers (`sudo`, `timeout`, `xargs`), subshells, background jobs, `cd`, and heredocs fed to an interpreter; asks when the tool call cannot be read.
* **Guard switch:** `claude-guard on|off|status` turns the guard on or off for every project and CLI on this machine. The switch is the root-owned file `/etc/claude-code/guard.off`, so the `sudo` password is the real lock; the guard also refuses the plain commands that turn it off. Session start says when it is off. Permission deny rules and the other hooks stay on. `AGENT_GUARD_ALWAYS_ON=1` ignores the switch and can only make the guard stricter; tests and the setup check use it.
* **A hook that crashes or times out lets the command run** (checked in Claude Code on 2026-12-23), so the guard answers `ask` itself after 5 seconds or on any error.
* **`claude-guard test`** offers forbidden commands to the guard hooks installed for Claude, Cursor and Antigravity and fails when one is not refused; the commands never run. **`claude-guard report`** counts what the guard refused, from `~/.local/state/agent-guard/`; the log holds the reason and project name, never the command.
* **Claude hooks are global only:** they live in the managed settings, so Claude has no hooks from here until `managed-layer.sh install` has run. A project's `.claude/settings.json` holds only its own extra hooks; `setup-project.sh --check` lists a repeated global hook as an owner action because it would run twice.
* **`inspection-log` (`PreToolUse`):** Stops the first edit of server, UI, test or CI, or other code once per session when the session has not read a rule file for that kind of code, and names the files. It reads the tool calls in the transcript, not the chat; naming, listing or committing a rule file does not count. Documents, commits, scratch folders and files that a script only mentions never stop it.
* **`question-basis` (`PreToolUse` on `AskUserQuestion`; Claude only):** Sends a question back when an option marked "(Recommended)" has no `Basis:` with a link or `Basis: my judgment only` in its description (§12.4). It lets through a call it cannot read.
* **`post-edit` (`PostToolUse`):** Runs the rule check in-process immediately after each code/memory edit so comments, suppressions, type bypasses, complexity, and empty/skipped tests fail right on the edit. When the edit touches `docs/AUDIT_BACKLOG.md` or `TASK.md`, it first writes the open item counts from the table; `stop` does the same for uncommitted changes. They write only when the list is one `ID | Type` table that can be read in full; otherwise the files stay as they are and a wrong count is reported. The agent is not told about the write, so it may have to read the file again before its next edit, and stage it again if it was already staged.
* **`context-budget` (`PreInvocation`):** Emits a one-time reset notice per compaction cycle when a session transcript grows past threshold so quality does not decay in long turns.
* **Trusted checker only:** `post-edit` and `stop` use the rule check built into the installed program, never the project's copy; `scripts/checks/rules-allow.txt` is still read as data.
* **`rule-changes` (`PostToolUse` on `git commit`, `Stop`; Claude only):** Lists changed rule files that are not pushed yet (lint, type, test, CI, hook, dependency and agent files), with rules turned off and packages added or removed. It covers tracked and untracked files but not ignored ones, never blocks or asks, and shows the same list once until the next push. Without a remote it covers the last commit. It replaces prompts the owner always approved, so the owner reads the list before pushing.
* **`stop` (`Stop`):** Runs the rule check in-process across uncommitted dirty files so the agent cannot exit a turn with unresolved defects.

## Pointers, Gates, CI & Review

* **Pointers (`<=` budgets enforced by the rule check):** Root `AGENTS.md <= 12 KB`, `GEMINI.md <= 24 KB` (expanding only `@AGENTS.md` + `@.skills/agentic-engineering-standard/HARD-RULES.md`), Antigravity always-on rules `<= 18,000` tokens (`20,000` cap; `trigger: glob` rules excluded), `CLAUDE.md <= 40 KB`. Never `@`-expand full `SKILL.md` manuals inline.
* **Gates & CI:** Every rule checkable by tool lives in [GATES.md](GATES.md) and runs through `scripts/gates.sh` (`staged` and `ci`). Copy `templates/ci/verify.yml` and protect the default branch (requiring CI + owner review on `.github/`).
* **Subagents & review (`agents/`):** `install-machine.sh` links `standards-reviewer`, `codebase-researcher`, and `runtime-qa-verifier` into `~/.claude/agents/` and `~/.agents/agents/`. Run `.skills/agentic-engineering-standard/scripts/agent-standards review-diff` plus `standards-reviewer` against [REVIEW.md](REVIEW.md) before committing server, UI, gate, hook, test or CI changes; invoke `codebase-researcher` before unfamiliar/multi-file edits and `runtime-qa-verifier` for UI, auth/isolation, API, concurrency, or migration runtime verification. Any bug missed twice moves into Layer 3.
* **Skills repository changes:** the `pre-commit` and `pre-merge-commit` hooks from `install-machine.sh` first run the installed `agent-standards review-gate`, which refuses changes to `enforcement/`, `scripts/`, `tools/`, `agents/`, `.github/` or any `.md` file in a folder (skills and rules) until a clean review of each file's exact change is recorded. Stage the change, run `standards-reviewer`, save its report, then `scripts/agent-standards review-gate record --report <file>`. A clean review of a fix records the whole staged change; the gate cannot check that the full review came before it. Records stay in `.git/gate-reviews/`.

## Known Limits

* **Projects set up with the earlier Python hooks** have no guard in Cursor and Antigravity until the managed layer is installed and `/project-setup` has run there with those tools in its list. A hook file you edited yourself is never switched; setup names it. Claude Code is not affected.
* `review-gate` proves that a clean report was recorded for each file's change, not who wrote it, nor that files approved separately were reviewed together. A merge that combines two reviewed changes to one file needs a review of the result. Git runs no commit hook for cherry-pick, revert, rebase or fast-forward merges, CI cannot see the records, and a link to a file outside the reviewed folders hides later edits to that file. Review `git diff origin/<default-branch>..HEAD` and `.git/gate-reviews/` before pushing.
* Edits to rule files run without a prompt, so an agent can loosen a rule; the review, `rule-changes` and the owner's read before pushing are what catch it. Other CLIs have no such list. A file already listed is not announced again when it changes further.
* The guard matches command text statically, and scripts run without being inspected; what they change is caught at `Layer 3` (`pre-commit`) and `Layer 4` (CI).
* The guard does not ask when `psql`, `pg_restore`, `dropdb` or `redis-cli` runs through `docker`, `podman` or compose `exec` in a container on this machine; an option or address it does not know makes it ask. It cannot see a docker context chosen in an earlier command, a docker host or database server set by a sourced file or `eval`, a container that is itself set to connect elsewhere, or a connection opened inside the SQL. On a server, local containers hold live data: do not run agents there with this guard as the only protection.
* Root-owned `/etc/claude-code/managed-settings.json` locks Claude Code globally; Antigravity `.agents/hooks.json` workspace hooks fail open on error/timeout, and Antigravity `.agents/` auto-discovers rules, skills, plugins, hooks, and MCP configs rather than `.agents/agents/*.md` (pass `.skills/agentic-engineering-standard/agents/<role>.md` via `define_subagent`/`invoke_subagent`).
* `inspection-log` stops once and then lets the edit through, so that a late transcript cannot lock an agent out. An opened file does not prove that it was understood; the review looks at the diff. It does not see files that only a subagent opened, a target behind a shell variable it cannot resolve, or file names that a script keeps in one longer text. A transcript in a form other than that of Claude Code or Antigravity (Cursor is not checked) counts as nothing opened, so it stops once for each kind of code.
* `question-basis` proves that a basis was written, not that the link was opened, is right or fits the case. It does not see a recommendation written in chat or an option without the "(Recommended)" mark.
* In auto-approval modes, `ask` prompts may be handled by the mode's classifier; use default approval mode when modifying gate files.
