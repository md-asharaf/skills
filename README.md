# Universal Engineering Standards & Agent Skills

Framework-agnostic engineering standards, atomic rule packs, and multi-CLI enforcement for autonomous coding agents.

## Directory Index

| Skill | Coverage | Entrypoint |
| :--- | :--- | :--- |
| **`agentic-engineering-standard`** | Agent workflow, token hygiene, verification, git/commits, `TASK.md`/`docs/` memory, TDD, decision standard, §13 code invariants, hooks & gates | [SKILL.md](./agentic-engineering-standard/SKILL.md) |
| **`backend-engineering-standard`** | Hexagonal layering, 13 `DomainException` subclasses + `ConfigurationError`, error envelopes, outbox, PostgreSQL locks/set-based SQL, caching, SSRF & testing | [SKILL.md](./backend-engineering-standard/SKILL.md) |
| **`frontend-engineering-standard`** | Shared UI primitives, prop contracts, 5 async view states, semantic design tokens, UX rules, plain copy, WCAG 2.2 AA & visual/role tests | [SKILL.md](./frontend-engineering-standard/SKILL.md) |
| **`monorepo-engineering-standard`** | `apps/*` vs `packages/*` DAG, single lockfile, `workspace:*`, anti-phantom deps, pipeline caching & Docker pruning | [SKILL.md](./monorepo-engineering-standard/SKILL.md) |
| **`project-setup`** | One-command setup (`/project-setup`) scaffolding pointers, memory, glob rules, hooks, gates & CI audit | [SKILL.md](./project-setup/SKILL.md) |
| **`quality-loop`** | Cross-CLI 3-role quality loop (`/quality-loop`) dispatching codebase mapping, pre-commit standards review & runtime/UI verification | [SKILL.md](./quality-loop/SKILL.md) |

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
    agent-hooks/ agent-rules/  hook wiring and rule pointers for Cursor and Antigravity
    git-hooks/ checks/ ci/     git hooks, check files, and the CI workflow
  scripts/                     commands you run
  tools/                       the Go program behind them (start at tools/README.md)
```

| You want to | Run (in `agentic-engineering-standard/scripts/`; `claude-guard` works anywhere) |
| :--- | :--- |
| Set up or check a project | `setup-project.sh [--check] <folder>` |
| Install or undo the hooks | `managed-layer.sh install` / `rollback` / `remove` |
| Link skills and agents on this machine | `install-machine.sh` |
| Switch, test or inspect the guard | `claude-guard on` / `off` / `test` / `report` / `projects` |
| Check this repository | `check-skills.sh` |

Each standard keeps a slim `SKILL.md` index paired with focused `rules/<id>.md` files (and `references/`). Machine enforcement is documented in [agentic-engineering-standard/enforcement/README.md](./agentic-engineering-standard/enforcement/README.md) (`PreToolUse`, `PostToolUse`, `Stop`, `SessionStart` hooks, `agent-standards check`, `semgrep.yml`, `cspell`, `gitleaks`, CI, and `REVIEW.md`).
