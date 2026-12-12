# Enforcing the Standards on AI Agents

Rules only hold when enforced outside the model's choice. Install all five layers:

| Layer | Who Controls It | What It Stops |
| :--- | :--- | :--- |
| 1. Managed settings (`/etc/claude-code` or `/Library/Application Support/ClaudeCode`) | Owner (`sudo`) | Pushing, `--no-verify`, DB migrations, bypass mode; asks before gate/config edits; injects concise owner rules |
| 2. Directory pointers & glob rules (`AGENTS.md`, `CLAUDE.md`, `.agents/rules/`, `.cursor/rules/`) | Owner (protected by layer 1) | Editing server/UI/DB code without matching rules in context |
| 3. Project gates (`scripts/gates.sh` + pre-commit/commit-msg + `PostToolUse`/`Stop` hooks) | Owner (protected by layer 1) | Detectable rule breaks (syntax, types, complexity, duplication, test quality, AST/Semgrep, secrets, jargon) |
| 4. Remote CI (`ci/verify.yml` etc.) | Owner | Anything bypassing local hooks, run on a clean runner the agent cannot touch |
| 5. Review (`review-diff.py` / `standards-reviewer` + owner push review via `REVIEW.md`) | Owner | Design/judgment flaws (wrong pattern, N+1 joins, missing view states, weak naming) |

## Quick Start

**Once per machine** (requires `git`, `python3`, clone at `$SKILLS_SOURCE`, default `~/coding/skills`):

```bash
~/coding/skills/agentic-engineering-standard/scripts/install-machine.sh
```

Then run the `sudo` commands printed by `install-machine.sh` so `/etc/claude-code` (or `/Library/Application Support/ClaudeCode`) gets `managed-settings.json` and all 7 hook files (`hook_utils.py`, `guard.py`, `session-check.py`, `inspection-log.py`, `post-edit-check.py`, `stop-check.py`, `context-budget.py`). `install-machine.sh` also adds fail-closed `permissions.deny` rules to `~/.claude/settings.json` and `~/.gemini/antigravity-cli/settings.json`.

**Per repository:**

| Situation | Action |
| :--- | :--- |
| New or unconfigured repo | Run `/project-setup` (then write `SPEC.md` before features if new) |
| Skill/language/stack drift | Rerun `/project-setup` (adds only missing pieces) |
| Detection missed a subfolder | `/project-setup --backend <dir> --frontend <dir>` |
| External/client repo | `/project-setup` (keeps shims local; propose gates/CI to owners) |
| Before pushing commits | Review `git diff origin/<default-branch>..HEAD`, then `! git push` |

## Hook Responsibilities

* **`session-check.py` (`SessionStart`):** Detects missing `/project-setup` files, managed-layer staleness (Claude), unpushed skills commits, broken `.agents/skills` bridges, untracked/gitignored memory files, `check-rules.py` drift, and `TASK.md > 40` lines.
* **`guard.py` (`PreToolUse`):** Denies `git push`, `--no-verify`, `git commit -n`, `HUSKY=0`, `core.hooksPath`, history rewrites, DB migration runs, and bypass mode; asks before editing gate/hook/lint/CI/dependency/agent config files, executing `/tmp/` scripts or `curl|sh`, `git reset --hard`/`rebase`/`clean -f`, recursive `rm`, DB CLI runs, or adding dependencies.
* **`inspection-log.py` (`PreToolUse`):** Blocks the first code edit per session (and after compaction) once until a Primary Source Inspection Log appears, hinting the matching backend/frontend standard.
* **`post-edit-check.py` (`PostToolUse`):** Runs `check-rules.py` in-process immediately after each code/memory edit so comments, suppressions, type bypasses, complexity, and empty/skipped tests fail right on the edit.
* **`context-budget.py` (`PreInvocation`):** Emits a one-time reset notice per compaction cycle when a session transcript grows past threshold so quality does not decay in long turns.
* **`stop-check.py` (`Stop`):** Runs `check-rules.py` in-process across uncommitted dirty files so the agent cannot exit a turn with unresolved defects.

## Pointers, Gates, CI & Review

* **Pointers (`<=` budgets enforced by `check-rules.py`):** Root `AGENTS.md <= 12 KB` (`<= 32 KiB` Codex chain), `GEMINI.md <= 24 KB` (expanding only `@AGENTS.md` + `@.skills/agentic-engineering-standard/HARD-RULES.md`), Antigravity always-on rules `<= 18,000` tokens (`20,000` cap; `trigger: glob` rules excluded), `CLAUDE.md <= 40 KB`. Never `@`-expand full `SKILL.md` manuals inline.
* **Gates & CI:** Every rule checkable by tool lives in [GATES.md](GATES.md) and runs through `scripts/gates.sh` (`staged` and `ci`). Copy the matching template from `ci/` and protect the default branch (requiring CI + owner review on `.github/`).
* **Review:** Run `python3 .skills/agentic-engineering-standard/scripts/review-diff.py` (or `standards-reviewer` in `.claude/agents/` / `.agents/agents/`) against [REVIEW.md](REVIEW.md) before committing server/UI changes. Any bug missed twice moves into Layer 3.

## Known Limits

* `guard.py` matches command text statically; indirect scripts written outside protected dirs are caught at `Layer 3` (`pre-commit`) and `Layer 4` (CI).
* Root-owned `/etc/claude-code/managed-settings.json` locks Claude Code globally; Antigravity `.agents/hooks.json` workspace hooks fail open on error/timeout; Codex has native `AGENTS.md` + `.codex/skills` (plus `--cli=codex` hook adapters for custom wrappers).
* `inspection-log.py` reminds once per compaction boundary to avoid lockouts when transcript flushes lag.
* In auto-approval modes, `ask` prompts may be handled by the mode's classifier; use default approval mode when modifying gate files.
