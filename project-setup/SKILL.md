---
name: project-setup
description: Set up, repair or audit any new or existing project, in any language and of any shape (backend, frontend, both, monorepo, or a folder of separate repositories), so the owner's standards and their enforcement apply to every rule and feature. Use when the owner says "setup project", "/project-setup", "apply my rules here", "check my setup", or when the session-start check says the project is not set up.
---

# Project Setup

Brings any repository to the level of the owner's standard that fits it, without relaxing that level to save tokens. Follow `$SKILLS_SOURCE/agentic-engineering-standard/HARD-RULES.md` (default `~/coding/skills`) and consult `enforcement/README.md` + `enforcement/GATES.md` before step 4.

## Steps

0. **Choose the level:** Suggest one and ask the owner: `full` for the owner's products (default), `light` for scripts, libraries and prototypes, `client` for other people's repositories. Pass it once as `--level <level>`; see `enforcement/README.md` "Setup Levels". If the project already has one command that runs its checks, record it as `checks` in `agent-setup.json` instead of adding `scripts/gates.sh`. When a required check does not fit, propose an exception with a reason; only the owner approves it.
1. **Report first:** Run `$SKILLS_SOURCE/agentic-engineering-standard/scripts/setup-project.sh --check` and display the report. Pass `--cli <list>` (comma-separated or `all`, defaults to saved/detected CLIs on this machine) and `--backend <dir>` / `--frontend <dir>` (repeatable) if auto-detection misses a custom part. Non-web repos do not fail for lacking server/UI frameworks.
2. **Scaffold missing files:** Run `setup-project.sh` (without `--check`). `light` creates only the guides, agent links and a secret scan; `client` creates only local files hidden through `.git/info/exclude`. `full` creates universal entrypoints (`AGENTS.md`), memory files (`TASK.md`, `SPEC.md`, `docs/*`), `.skills`, `.agents/{skills,agents}` bridges, starter `scripts/gates.sh`, `cspell.json`, `.git/hooks/{pre-commit,commit-msg}` (when no `.husky`/`lefthook` exists), `scripts/checks/{check-rules.py,semgrep.yml}`, and **only active CLIs'** files/shims (`CLAUDE.md` + `.claude/` links, never copies of the global hooks, `GEMINI.md` + `.agents/{hooks.json,rules}`, `.cursor/`, `.codex/`, `.github/copilot-instructions.md`), recording active CLIs in `.agents/clis` and gitignoring all vendor/harness dotfiles. When a new CLI (`claude`/`antigravity`) later starts on the repo, `session-check.py` lazily adds its gitignored shims via `--shims-only`. Never overwrites existing `SPEC.md`, `AGENTS.md`, or `CLAUDE.md`.
3. **Migrate existing knowledge losslessly:** Slice-inspect legacy notes, TODOs, `.cursorrules`, `.windsurfrules`, or `GEMINI.md`. Move rules into `AGENTS.md` and remaining items into `docs/` schemas (`agentic-engineering-standard/rules/process-git-memory.md`). Verify every rule, commit hash, ID, migration number, and decision survived; get owner approval before modifying or deleting existing files.
4. **Fill placeholders with facts only:**
   - **Commands:** Read manifests (`package.json`, `pyproject.toml`, `go.mod`, `Cargo.toml`, etc.), run each command, and record only verified commands in `AGENTS.md`.
   - **Patterns to copy:** Search for existing job/queue, sender, HTTP client, repository, transaction, list-with-total, error, and UI primitive patterns; list real paths in root/directory `AGENTS.md` (omit unused rows).
   - **Spec:** Author `SPEC.md` with the owner if missing; never overwrite an existing spec.
5. **Wire remaining gates (one at a time with owner approval):**
   - Keep `AGENTS.md <= 12 KB` (no inline `SKILL.md` expansion). Annotate project rules in `AGENTS.md` with `Enforced by:` (`GATES.md` tool or `review`).
   - Replace `fill_in` stubs in `scripts/gates.sh` (`staged` and `ci` modes, calling `check-rules.py`, `cspell`, `semgrep`, `gitleaks`, and tests/linters), verify `.git/hooks/{pre-commit,commit-msg}` (or `.husky/`), and wire CI (`enforcement/ci/`) without `REPLACE_WITH_TOOLCHAIN`.
   - Before enabling a new lint/check, report existing violation counts and either fix them or record allowlist entries in `docs/AUDIT_BACKLOG.md`. Guard asks before editing gate, hook, lint, CI, dependency, or permission files — show the diff first.
6. **External/client repos:** Use `--level client`. Follow the repository's own style, commit format and checks. Keep vendor/harness dotfiles (`.skills`, `.agents/`, `.claude/`, `.codex/`, `.cursor/`, `.github/copilot-instructions.md`) and local memory (`TASK.md`, `docs/`) gitignored unless tracked by maintainers; propose gates/CI to owners without altering branch settings.
7. **Review, commit & report:** Review staged diff via `review-diff.py` / `standards-reviewer` (`REVIEW.md`), commit with explicit paths (`git diff --stat`, never push), and output created/moved items, remaining gaps, gate table, `review`-only rules, and owner actions verbatim.

Rerun `/project-setup` anytime to audit drift or pick up new apps, languages, or skill updates.
