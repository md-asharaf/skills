# Universal Engineering Standards & Agent Skills

Framework-agnostic engineering standards, atomic rule packs, and multi-CLI enforcement for autonomous coding agents.

## Directory Index

| Skill | Coverage | Entrypoint |
| :--- | :--- | :--- |
| **`agentic-engineering-standard`** | Agent workflow, token hygiene, verification, git/commits, `TASK.md`/`docs/` memory, TDD, decision standard, §13 code invariants, hooks, gates & evals | [SKILL.md](./agentic-engineering-standard/SKILL.md) |
| **`backend-engineering-standard`** | Hexagonal layering, 13 `DomainException` subclasses + `ConfigurationError`, error envelopes, outbox, PostgreSQL locks/set-based SQL, caching, SSRF & testing | [SKILL.md](./backend-engineering-standard/SKILL.md) |
| **`frontend-engineering-standard`** | Shared UI primitives, prop contracts, 5 async view states, semantic design tokens, UX rules, plain copy, WCAG 2.2 AA & visual/role tests | [SKILL.md](./frontend-engineering-standard/SKILL.md) |
| **`monorepo-engineering-standard`** | `apps/*` vs `packages/*` DAG, single lockfile, `workspace:*`, anti-phantom deps, pipeline caching & Docker pruning | [SKILL.md](./monorepo-engineering-standard/SKILL.md) |
| **`project-setup`** | One-command setup (`/project-setup`) scaffolding pointers, memory, glob rules, hooks, gates & CI audit | [SKILL.md](./project-setup/SKILL.md) |
| **`quality-loop`** | Cross-CLI 3-role quality loop (`/quality-loop`) dispatching codebase mapping, pre-commit standards review & runtime/UI verification | [SKILL.md](./quality-loop/SKILL.md) |

## Structure & Enforcement

Each standard keeps a slim `SKILL.md` index paired with focused `rules/<id>.md` files (and `references/`). Machine enforcement is documented in [agentic-engineering-standard/enforcement/README.md](./agentic-engineering-standard/enforcement/README.md) (`PreToolUse`, `PostToolUse`, `Stop`, `SessionStart` hooks, `check-rules.py`, `semgrep.yml`, `cspell`, `gitleaks`, CI, and `REVIEW.md`).
