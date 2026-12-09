---
name: project-setup
description: Set up, repair or audit any new or existing project, in any language and of any shape (backend, frontend, both, monorepo, or a folder of separate repositories), so the owner's standards and their enforcement apply to every rule and feature. Use when the owner says "setup project", "/project-setup", "apply my rules here", "check my setup", or when the session-start check says the project is not set up.
---

# Project setup

Brings a repository to the owner's standard and keeps it there. Every step follows `$SKILLS_SOURCE/agentic-engineering-standard/HARD-RULES.md` (default `~/coding/skills`); nothing here relaxes a rule to save tokens. Read `$SKILLS_SOURCE/agentic-engineering-standard/enforcement/README.md` and `GATES.md` before step 4.

## Steps

1. **Report first.** In the repository root run `$SKILLS_SOURCE/agentic-engineering-standard/scripts/setup-project.sh --check` and show the report. In a folder of separate repositories the script reports each one (propagating `--backend` / `--frontend`); set each up on its own. When detection misses or mislabels a part, rerun with `--backend <dir>` and `--frontend <dir>` (repeatable). Non-web repos (CLIs, libraries, docs, Ruby, Swift) do not fail for lacking server/UI frameworks.
2. **Scaffold what is missing.** Run the script without `--check`. It creates only missing root entrypoints (`AGENTS.md`, `CLAUDE.md`, `TASK.md`, `SPEC.md`, `docs/*`) and inserts missing concise pointers into directory `AGENTS.md` and `CLAUDE.md` files (never `@`-expanding full `SKILL.md` manuals); it never overwrites `SPEC.md`, `AGENTS.md`, `CLAUDE.md`, or any existing file. It links `.skills -> $SKILLS_SOURCE`, bridges `.agents/skills/<skill> -> ../../.skills/<skill>` with `.claude/skills`, `.codex/skills`, and `.cursor/skills` symlinks (respecting parent `.gitignore` rules via `git check-ignore`), generates `.agents/hooks.json` (top-level named hook key; `PreToolUse` with `matcher` + `hooks`, `SessionStart` flat handler array), `.claude/settings.json`, and `.cursor/hooks.json` (`version: 1`) with safe `.skills` presence guards, creates concise pointer files (`GEMINI.md`, `.github/copilot-instructions.md`, `.cursor/rules/standards.mdc`) including backend/frontend links only when relevant, and copies `scripts/checks/check-rules.py` (enforcing rule-file byte budgets and Antigravity's `18,000`-token safe workspace cap under its `20,000`-token budget).
3. **Move existing knowledge, losing nothing** (existing repositories). Per agentic standard §9.2: TODO lists, notes, audit lists, long task files, and other agents' instruction files (`.cursorrules`, `.cursor/rules/`, `.github/copilot-instructions.md`, `GEMINI.md`, `.windsurfrules`, existing `AGENTS.md`) are inspected in `50–150` line slices via grep. Rules go into `AGENTS.md`, the rest into their `docs/` homes in the mandatory schemas. Check afterwards that every rule, commit hash, item id, migration number and decision appears in its new home. Show the moves as a diff and wait for the owner's yes before deleting or rewriting any existing file.
4. **Fill the placeholders with facts, never guesses.**
   - **Commands:** read the manifests (`package.json`, `Makefile`, `pyproject.toml`, `go.mod`, `Cargo.toml`, `composer.json`, `pubspec.yaml`, build files) and the README, run each command, and record only those that work.
   - **Patterns to copy:** search the code for the existing job or queue, email or message sender, HTTP client, repository or data access, transaction, list-with-total, error, and UI component patterns. List the file to copy for each in `AGENTS.md` and in the directory `AGENTS.md` / `CLAUDE.md` of the part it belongs to. Leave a row out when the project has no such pattern yet, and say so.
   - **Spec:** a new project without a real `SPEC.md` gets one written with the owner before any feature work; an existing spec is read, never rewritten.
5. **Gates for every rule.** Keep root `AGENTS.md` as a concise project router (`<= 12 KB` and within Antigravity's token budget): do **not** copy full `.skills` manuals into `AGENTS.md`. For project-specific rules in root `AGENTS.md`, note their gate from `GATES.md` via `Enforced by:` (`review` where no machine check exists yet). Then close each "Still missing" item with the owner, one at a time:
   - `scripts/gates.sh` from `enforcement/templates/gates.sh`, with `staged` and `ci` (or split `static` + `runtime`) modes, wrapping the project's existing gate runner if it has one and calling `scripts/checks/check-rules.py` (with `--skip-code` when the project's own gate already checks comments and suppressions).
   - Pre-commit and commit-msg hooks from `enforcement/templates/` (or Husky, lefthook or pre-commit equivalents) that call it.
   - CI from `enforcement/ci/` (GitHub, GitLab, Bitbucket or Jenkins) with the real toolchain in place of `REPLACE_WITH_TOOLCHAIN`.
   - Lint rules and custom checks: before turning one on, run it and tell the owner how many existing violations it reports; fix them or record each in `docs/AUDIT_BACKLOG.md` with the gate's allowlist naming them.
   - Gate, hook, lint, CI, dependency and permission files are protected: the guard asks the owner before each change. Show the diff first.
6. **Repositories the owner does not control** (a client's or a team's): keep agent/vendor shims and core memory local (gitignored) unless the repository already tracks them, propose gates and CI as a change for the repository's owners, and never change their branch rules.
7. **Review:** run the `standards-reviewer` agent on the staged setup diff before committing.
8. **Commit** the project files with explicit paths after `git diff --stat`, in the project's commit format. Never push.
9. **Report:** what was created or moved, what is still missing and why, the gate table, the rules still enforced only by review, and the owner actions from the script, word for word.

## Running it again

Run `/project-setup` again after changing the skills repository, adding a new app or package, or switching a language: it only reports and adds what is missing, so it doubles as a drift check.
