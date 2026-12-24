---
name: project-setup
description: Set up, repair or audit any new or existing project, in any language and of any shape (backend, frontend, both, monorepo, or a folder of separate repositories), with the level, checks and recommendations that fit what the project is. Use when the owner says "setup project", "/project-setup", "apply my rules here", "check my setup", or when the session-start check says the project is not set up.
---

# Project Setup

Brings any repository to the level of the owner's standard that fits it, without relaxing that level to save tokens. Follow `$SKILLS_SOURCE/agentic-engineering-standard/HARD-RULES.md` (default `~/coding/skills`) and consult `enforcement/README.md` + `enforcement/GATES.md` before step 4.

## Steps

0. **Understand the project, then choose the level:** Read its README, manifests, CI and existing checks. Run `setup-project.sh --check`: for a project without a level it suggests one with a reason. Ask the owner to confirm, then pass `--level <level>` once (`enforcement/README.md` "Setup Levels"). If the project already has a command that runs its checks, record it as `checks` in `agent-setup.json`. Steps 3 to 5 are for `full`; in `light` only fill in the commands, in `client` go to step 6.
1. **Report first:** Run `$SKILLS_SOURCE/agentic-engineering-standard/scripts/setup-project.sh --check` and display the report.
   - Pass `--cli <list>` (comma-separated or `all`, defaults to saved/detected CLIs on this machine) and `--backend <dir>` / `--frontend <dir>` (repeatable) if auto-detection misses a custom part; name every part then, because these flags replace the detection.
   - Present `Still missing` as needed and `Recommended` as a choice: name the few that would help this project most and why, and leave out the rest. The rule files that changed since they were answered are different: read each again and renew its answer.
   - Report checks that run twice and guards that overlap (listed under `Owner actions`); the owner decides which to keep.
   - Never report a difference between the project's own checks and the skills templates as a problem.
2. **Scaffold missing files:** Run `setup-project.sh` (without `--check`). It never overwrites existing `SPEC.md`, `AGENTS.md`, or `CLAUDE.md`.
   - `light` creates only the guides, agent links and a secret scan.
   - `client` creates only local files hidden through `.git/info/exclude`.
   - `full` creates universal entrypoints (`AGENTS.md`), memory files (`TASK.md`, `SPEC.md`, `docs/*`), one `.skills` link, starter `scripts/gates.sh`, `cspell.json`, `.git/hooks/{pre-commit,commit-msg}` (when no `.husky`/`lefthook` exists), `scripts/checks/{rules/,semgrep.yml,semgrep-examples/}` with only the rules that fit, and **only active CLIs'** files/shims (`CLAUDE.md`, never copies of the global hooks, `GEMINI.md` + `.agents/{hooks.json,rules}`, `.cursor/`, `.github/copilot-instructions.md`), recording active CLIs in `.agents/clis` and gitignoring only the files it adds.
   - To add a tool later, run it again with `--cli` and every tool in use, such as `--cli claude,cursor`; the list replaces the saved one. Links and folders of earlier setups are listed as leftovers and never removed.
3. **Migrate existing knowledge losslessly:** Slice-inspect legacy notes, TODOs, `.cursorrules`, `.windsurfrules`, or `GEMINI.md`. Move rules into `AGENTS.md` and remaining items into `docs/` schemas (`agentic-engineering-standard/rules/process-git-memory.md`). Verify every rule, commit hash, ID, migration number, and decision survived; get owner approval before modifying or deleting existing files.
4. **Fill placeholders with facts only:**
   - **Commands:** Read manifests (`package.json`, `pyproject.toml`, `go.mod`, `Cargo.toml`, etc.), run each command, and record only verified commands in `AGENTS.md`.
   - **Patterns to copy:** Search for existing job/queue, sender, HTTP client, repository, transaction, list-with-total, error, and UI primitive patterns; list real paths in root/directory `AGENTS.md` (omit unused rows).
   - **Spec:** Author `SPEC.md` with the owner if missing; never overwrite an existing spec.
5. **Give this project the rules and gates it needs (`full` only, one at a time with owner approval):** every need gets an answer; how it is met is this project's choice. Keep a starting file or check that does the job as it is, change or replace one that does not, and add only what is missing. Being the same as the template, or different from it, is never a goal.
   - **Find what can go wrong here:** read `SPEC.md`, the decisions, the open items, the bug fixes in `git log`, and the riskiest code (money, access, data that cannot be rebuilt, outside services). What the shared standards do not already cover goes in `AGENTS.md` under "This project's own rules", with where it comes from; when there is nothing to add, add nothing.
   - **Give each rule the cheapest check that really catches it, in this project's language and tools:** a type, a lint rule, a test, then a small script; `review` only when no machine can judge it. Show that the check fails on a bad example before you count it, and keep that proof in the project in the way that suits it. The starter semgrep rules come with one: `scripts/checks/semgrep-examples/<rule>.txt` (`--- bad: <file>` and `--- good: <file>`).
   - **Look at the starting files once:** when a semgrep rule misses this project's folders or libraries, correct it; remove one only when it can never apply to this stack. Take a word out of `flagWords` when it is a real term of this domain.
   - Keep `AGENTS.md <= 12 KB` (no inline `SKILL.md` expansion). Annotate project rules in `AGENTS.md` with `Enforced by:` (`GATES.md` tool or `review`).
   - Replace `fill_in` stubs in `scripts/gates.sh` with this project's real commands and the checks of its own rules (`staged` for the fast ones, `ci` for all), verify `.git/hooks/{pre-commit,commit-msg}` (or `.husky/`), and wire CI (`enforcement/templates/ci/`) without `REPLACE_WITH_TOOLCHAIN`.
   - Prefer a tool the project already uses that catches the same mistake. When a check does not fit, propose an exception with a reason.
   - Before enabling a new lint/check, report existing violation counts and record them (ESLint `--suppress-all`, `go run -C scripts/checks/rules . --record-known ../../..`, or the tool's own baseline) so that only new problems fail. The guard no longer asks before edits to gate, lint, CI or dependency files, so ask the owner yourself — show the diff first.
   - **Answer every rule file (`scripts/checks/rule-coverage.json`):** setup is not finished until every rule file that fits this project has an answer; it lists them with their versions, and later only new or changed ones. Read each listed file, look for what really enforces it here, and write one entry:
     `"<rule file>": {"version": "<version>", "gate": ["<file>: <rule or test name in it>"], "review": "<what only a person can judge>", "gap": "<item in docs/AUDIT_BACKLOG.md>", "skip": "<why it does not apply>"}`
     The entry must account for every rule in the file: use each field that is true, and name the rules without a gate in `review` or `gap`. When the code has a database, queue or listener that setup did not detect, name every server folder with `--backend` and every UI folder with `--frontend`, because these flags replace the detection. A gate counts only after you saw it fail on a bad example, or read the rule or test that would. Log a missing gate or test as one backlog item and name it in `gap`; build it as its own task. Never copy a version without reading the rule again.
6. **External/client repos:** Use `--level client`. Follow the repository's own style, commit format and checks; everything setup adds is hidden through `.git/info/exclude`, and no memory files are created. Propose gates/CI to owners without altering branch settings.
7. **Review, commit & report:** Review staged diff via `.skills/agentic-engineering-standard/scripts/agent-standards review-diff` / `standards-reviewer` (`REVIEW.md`), commit with explicit paths (`git diff --stat`, never push), and output created/moved items, remaining gaps, gate table, `review`-only rules, and owner actions verbatim.

Rerun `/project-setup` anytime to pick up new apps, languages, parts or changed rules.
