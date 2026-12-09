# Enforcing the standards on AI agents

Written rules alone are not enough: an agent can skip a rule it has not loaded, follow the nearest code instead, or edit a gate until it passes. This folder holds the layers that do not depend on the agent choosing to comply. Install all of them; each one covers gaps in the others.

| Layer | Who can change it | What it stops |
| :--- | :--- | :--- |
| 1. Managed settings (`/etc/claude-code` on Linux, `/Library/Application Support/ClaudeCode` on macOS) | Only the owner, with sudo | Pushing, `--no-verify`, applying migrations, bypass mode; asks the owner before any edit to a gate, hook, lint, CI or permission file; injects concise owner rules into every session |
| 2. Directory `AGENTS.md` / `CLAUDE.md` pointers | Owner (protected by layer 1) | Backend or UI work without the matching standard in context |
| 3. Project gates (lint, typecheck, custom checks, pre-commit hook) | Owner (protected by layer 1) | Every rule a machine can detect, before the commit exists |
| 4. CI on the remote | Owner | Anything that slipped past the local hook, on a machine the agent never touches |
| 5. Review: the reviewer agent (the project's own, else `standards-reviewer`) before each commit, the owner before each push, both with `REVIEW.md` | Owner | Judgement rules no check can detect (wrong pattern, needless reads, unclear names) |

## Quick start

**Once per machine** (needs `git`, `python3`, and your skills clone at `$SKILLS_SOURCE`, default `~/coding/skills`):

```bash
git clone <skills-repo-url> ~/coding/skills   # or set SKILLS_SOURCE to an existing clone
~/coding/skills/agentic-engineering-standard/scripts/install-machine.sh
```

Then run the sudo lines the installer prints (the managed layer for `/etc/claude-code` on Linux or `/Library/Application Support/ClaudeCode` on macOS), and start a new session. Note: when the managed layer is active, `install-machine.sh` removes duplicate hook entries from `~/.claude/settings.json`.

**In any project, what to type:**

| Situation | Type |
| :--- | :--- |
| New, empty folder | `/project-setup`, then describe the product so the agent writes `SPEC.md` with you before any feature work |
| Existing project, never set up (the session-start check says so) | `/project-setup` |
| Existing project, set up before; after changing the skills repository, adding an app, or a new language | `/project-setup` (it reports drift and adds only what is missing) |
| Folder holding several separate repositories | `/project-setup` in the folder (each repository is set up on its own) |
| Detection got a part wrong | `/project-setup --backend <dir> --frontend <dir>` |
| Someone else's repository (client or team) | `/project-setup`; agent files stay local, gates and CI are proposed to the repository's owners |
| Daily work after setup | Ask for the task in plain words. The rules, pointers, hooks and gates apply on their own |
| After the agent commits | Read `git diff origin/<default-branch>..HEAD`, then `! git push` |

The skills folder is shared across projects via `.skills` and bridged into `.agents/skills/<skill>`, `.claude/skills`, `.codex/skills`, and `.cursor/skills` (plus global `~/.claude/skills`, `~/.agents/skills`, `~/.gemini/config/skills`, `~/.codex/skills`, and `~/.cursor/skills` via `install-machine.sh`); rerun the managed-layer sudo lines when `managed-settings.json` or a hook changes (`setup-project.sh` and `install-machine.sh` tell you).

## 1. Install the managed layer (once per machine)

Run these yourself. The agent has no sudo, so it cannot change them afterwards.

```bash
sudo install -d -m 755 /etc/claude-code/hooks
sudo install -m 755 ~/coding/skills/agentic-engineering-standard/enforcement/hooks/guard.py ~/coding/skills/agentic-engineering-standard/enforcement/hooks/session-check.py ~/coding/skills/agentic-engineering-standard/enforcement/hooks/inspection-log.py /etc/claude-code/hooks/
sudo install -m 644 ~/coding/skills/agentic-engineering-standard/enforcement/managed-settings.json /etc/claude-code/managed-settings.json
```

Start a new Claude Code session and check with `/permissions` and `/hooks` that the managed rules and the three hooks are listed. When you change a file in this folder, run the same commands again: the copies in `/etc/claude-code` are what counts. `setup-project.sh` tells you when they are out of date. After any change to `guard.py`, run `hooks/guard_test.py`; every case must pass.

The session-start check (`hooks/session-check.py --cli=<claude|antigravity|codex|cursor>`) runs in every repository: when `.skills`, `TASK.md`, `AGENTS.md` or `docs/AUDIT_BACKLOG.md` is missing, it tells the agent to say so and offer `/project-setup` before any other work; when configured, it emits the `TASK.md` and `docs/` memory bootstrap reminder and reports drift (a managed layer older than this folder for `--cli=claude`, unpushed skills commits, missing `.agents/skills`, untracked or gitignored core project memory files `AGENTS.md`, `TASK.md`, `SPEC.md`, and `docs/*`, a stale `check-rules.py`, and `TASK.md` over 40 lines; optional vendor shims like `CLAUDE.md`, `GEMINI.md`, `.cursor/`, `.claude/`, and `.agents/hooks.json` stay allowed as local-only). Run `hooks/session_check_test.py` after changing it.

The inspection-log check (`hooks/inspection-log.py --cli=<claude|antigravity|codex|cursor>`) runs before every code edit: the first edit of a code file in a session, and the first after each compaction, is refused once with the rule text unless the conversation already holds a Primary Source Inspection Log naming a file (reading Claude `transcript_path` and Antigravity `PLANNER_RESPONSE` / `transcript_full.jsonl` entries, or per-session markers when no transcript file is passed). The retry goes through, so it can never lock the agent out; it puts the rule in front of the agent at the moment it matters. Run `hooks/inspection_log_test.py` after changing it.

What the guard does (`hooks/guard.py --cli=<claude|antigravity|codex|cursor>`, run before every shell command and file edit; read-only tools like `Read`, `read_file`, and `view_file` are always allowed):

- **Denies:** `git push`, `--no-verify`, `git commit -n`, `HUSKY=0`, `core.hooksPath`, history rewrites (`filter-branch`, `filter-repo`), `drizzle-kit migrate` or `push`, bypass mode.
- **Asks you:** any write to a gate, hook, lint, CI or permission file or to an agent config/instruction path (`.agents/`, `.claude/`, `.codex/`, `.cursor/`, `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `.cursorrules`, `.windsurfrules`), by file edit or by shell, `git reset --hard`, `rebase`, `clean -f`, discarding changes, deleting branches, recursive `rm`, `psql`.

You push yourself after reading the diff: type `! git push` in the session, or push from your own terminal.

## 2. Load the standards by directory (once per project, done by `/project-setup`)

Agents read a folder's `CLAUDE.md` and `AGENTS.md` when working in that folder. Because the backend and frontend manuals are `10–21 KB` each, keep directory files concise pointers with `grep -n '^##'` instead of `@`-expanding full `SKILL.md` files inline:

```markdown
<!-- apps/api/CLAUDE.md and apps/api/AGENTS.md -->
Read matching sections of `../../.skills/backend-engineering-standard/SKILL.md` (locate with `grep -n '^##'`) before the first edit.

<!-- apps/web/CLAUDE.md and apps/web/AGENTS.md -->
Read matching sections of `../../.skills/frontend-engineering-standard/SKILL.md` (locate with `grep -n '^##'`) before the first edit.
```

`.skills` is a gitignored symlink to `$SKILLS_SOURCE`. Keep root `AGENTS.md` as a thin router (`<= 12 KB`): project facts, commands, keyword-only `SPEC.md` topic map (no line numbers, no decision summaries), and `Patterns to copy`. Keep `CLAUDE.md` importing `@AGENTS.md` (`<= 40 KB`), and keep `GEMINI.md` (`<= 24 KB`) expanding only `@AGENTS.md` and `@.skills/agentic-engineering-standard/HARD-RULES.md` (with aggregate Antigravity always-on workspace rules `<= 18,000` tokens under the `20,000`-token budget) using plain pointers to full `SKILL.md` files. Every rule that a machine can check belongs in layer 3, not in prose.

## 3. Project gates (checklist)

A rule that a machine can check is a gate; a rule written only in a document is a request. Each project needs, in its pre-commit hook and in CI:

- Formatter and linter with zero warnings, typecheck of source and tests.
- *When using TypeScript:* type-aware lint for promises (`@typescript-eslint/no-floating-promises` with `ignoreVoid: false` and `no-misused-promises`).
- Architecture checks: layer direction, no import cycles, responsibilities per file kind (when server/UI apps exist).
- *When sending async external side effects:* email, SMS, webhook and provider senders are called only from job handlers or adapters.
- *When using a database:* no awaited database call inside a loop in services and repositories, except entries in a reviewed allowlist file that is itself a gate file.
- The rules of the agentic standard §13 (no comments, no `any`, no suppressions).
- Commit message check.

Allowlists and gate configuration are gate files: the guard asks you before the agent changes them.

## 4. CI

Copy `ci/verify.yml` to `.github/workflows/verify.yml` (or `ci/gitlab-ci.yml`, `ci/bitbucket-pipelines.yml`, `ci/Jenkinsfile`), replace the `Toolchain` step with the project's languages, and run `./scripts/gates.sh ci` (or split `static` and `runtime` modes, `GATES.md`). Protect the default branch so the check must pass, and require your review for changes under `.github/`.

## 5. Owner review

Before each commit of server or UI code the agent runs the reviewer agent on the staged diff: the project's own in `.claude/agents/` when it defines one (it must follow `REVIEW.md` and only add project rules), else `standards-reviewer` (linked into `~/.claude/agents` by `install-machine.sh`) and fixes its blockers. Before every push, read `git diff origin/<default-branch>..HEAD` (or the pull request) against the same `REVIEW.md`. Every problem found twice becomes a check in layer 3.

## Limits

- The guard matches command text. A determined command can hide a write (a script file it writes and runs later); layer 3 and layer 4 still run on whatever gets committed, and layer 5 reads it.
- `/etc/claude-code/managed-settings.json` (or `/Library/Application Support/ClaudeCode/managed-settings.json` on macOS) binds Claude Code at the root-owned machine layer; project `.claude/settings.json` (`--cli=claude`), `.agents/hooks.json` (`--cli=antigravity`), and `.cursor/hooks.json` (`--cli=cursor`) wire `guard.py`, `inspection-log.py`, and `session-check.py` per workspace (guarded softly if `.skills` is absent). Codex CLI loads `AGENTS.md` + `.codex/skills` directly (`guard.py`/`inspection-log.py`/`session-check.py` also expose `--cli=codex` adapters for custom wrappers), while Layers 3–5 hold all agents identically.
- The inspection-log check reads the session transcript, which does not always keep the text written just before a tool call; that is why it reminds once instead of blocking every edit. It proves the reminder was shown, not that the log is good: review checks that.
- In auto mode, an "ask" from the guard may be approved by the mode's classifier instead of by you; use the default mode when gate files are being changed.
- No layer judges design. Review stays the owner's job.
