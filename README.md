# Universal Engineering Standards & Agent Skills

Makes AI coding agents work like an experienced engineer, in any project:

- **How the work goes:** from a request to a proven result: understand, plan, build, run it, review ([quality-loop](./quality-loop/SKILL.md)).
- **How the work must be:** standards for backend, frontend, monorepos and code.
- **What holds it in place:** hooks, git hooks, CI and reviewers that stop an agent that forgets.

## Install

Works with Claude Code; Antigravity gets the same rules with fewer hooks. Tested on Linux; the scripts also handle macOS, but that is not tested here. Windows needs WSL.

You need `git`, [Go](https://go.dev/dl) 1.26 or newer and [gitleaks](https://github.com/gitleaks/gitleaks). `full` projects also use [cspell](https://cspell.org) 10 or newer (it stops only words the project bans, not unknown ones) and [semgrep](https://semgrep.dev).

```bash
git clone https://github.com/md-asharaf/skills.git ~/coding/skills
cd ~/coding/skills/agentic-engineering-standard/scripts
./install-machine.sh          # links the skills and reviewers, adds the hard rules to ~/.claude/CLAUDE.md
                              # and refusals and ask-first rules to your agent tools' settings
./managed-layer.sh install    # global hooks in /etc/claude-code (asks for sudo)
./install-machine.sh          # once more, for the git hooks of this folder
```

Then open your agent in a project and run `/project-setup`. It looks at the project, suggests a level (`full`, `light` or `client`) and asks before it creates anything. After that just ask for what you want; the agent follows the loop by itself.

**What will feel different:** the agent never pushes and never runs database migrations, you do. In `full` projects it also writes no code comments, keeps its state in `TASK.md` and `docs/`, and cannot commit while a check fails. An owner can except a single rule in `agent-setup.json`.

**Remove it:** `./install-machine.sh --remove` and `./managed-layer.sh remove`. The first one keeps those rules in the settings, because they may also be your own, and lists what is left for you.

**Languages:** the standards and the rule check cover many languages. The ready-made semgrep rules cover only TypeScript/JavaScript, Python and Go; elsewhere more depends on your own linters and on review.

## Directory Index

| Skill | Coverage | Entrypoint |
| :--- | :--- | :--- |
| **`agentic-engineering-standard`** | Agent workflow, token hygiene, verification, git/commits, `TASK.md`/`docs/` memory, TDD, decision standard, §13 code invariants, hooks & gates | [SKILL.md](./agentic-engineering-standard/SKILL.md) |
| **`backend-engineering-standard`** | Modular monolith with a schema for each module, hexagonal layering, 13 `DomainException` subclasses + `ConfigurationError`, error envelopes, outbox, PostgreSQL locks/set-based SQL, caching, SSRF, logins & signed webhooks, monitoring & backups, testing | [SKILL.md](./backend-engineering-standard/SKILL.md) |
| **`frontend-engineering-standard`** | Shared UI primitives, prop contracts, 5 async view states, semantic design tokens, UX rules, plain copy, WCAG 2.2 AA & visual/role tests | [SKILL.md](./frontend-engineering-standard/SKILL.md) |
| **`monorepo-engineering-standard`** | `apps/*` vs `packages/*` DAG, single lockfile, `workspace:*`, anti-phantom deps, pipeline caching & Docker pruning | [SKILL.md](./monorepo-engineering-standard/SKILL.md) |
| **`project-setup`** | One-command setup (`/project-setup`) scaffolding pointers, memory, glob rules, hooks, gates & CI audit | [SKILL.md](./project-setup/SKILL.md) |
| **`quality-loop`** | The way of working (`/quality-loop`): understand, plan, build, run it, review, close, with the three reviewer roles | [SKILL.md](./quality-loop/SKILL.md) |

## Structure & Enforcement

```text
<standard>/SKILL.md            index: which rule file to read when
<standard>/rules/              one topic per file
<standard>/references/         longer examples and templates

agentic-engineering-standard/
  HARD-RULES.md                the short list that is always loaded
  agents/                      instructions of the three reviewers
  enforcement/README.md        how the layers work, setup levels, known limits
  enforcement/GATES.md         which tool enforces which rule
  enforcement/REVIEW.md        the review checklist
  enforcement/managed-settings.json  Claude permissions and hooks for the whole machine
  enforcement/templates/       files that setup copies into projects:
    agent-hooks/ agent-rules/  hook wiring and rule pointers for Antigravity
    git-hooks/ checks/ ci/     git hooks, check files, and the CI workflow
  scripts/                     commands you run
  tools/                       the Go program behind them (start at tools/README.md)
```

| You want to | Run (in `agentic-engineering-standard/scripts/`; `claude-guard` works anywhere) |
| :--- | :--- |
| Set up or check a project | `setup-project.sh [--check] <folder>` |
| Install or undo the hooks | `managed-layer.sh install` / `rollback` / `remove` |
| Link skills and agents on this machine, or take them away | `install-machine.sh` / `--remove` |
| Switch, test or inspect the guard | `claude-guard on` / `off` / `test` / `report` / `projects` |
| Check this repository | `check-skills.sh`, and `check-first-use.sh` for a new user's first steps |

Each standard keeps a slim `SKILL.md` index paired with focused `rules/<id>.md` files (and `references/`). Machine enforcement is documented in [agentic-engineering-standard/enforcement/README.md](./agentic-engineering-standard/enforcement/README.md) (`PreToolUse`, `PostToolUse`, `Stop`, `SessionStart` hooks, `agent-standards check`, `semgrep.yml`, `cspell`, `gitleaks`, CI, and `REVIEW.md`).

## License

[MIT](./LICENSE)
