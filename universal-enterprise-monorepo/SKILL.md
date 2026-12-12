---
name: universal-enterprise-monorepo
description: Monorepo workspace topology, unidirectional app-to-package DAG, single lockfile, workspace protocol, no phantom dependencies, build pipeline caching, and monorepo audit gates.
---

# Monorepo Architecture & Workspace Standard

**Applies to:** Multi-package workspaces (pnpm, Turborepo, Nx, Bun, Yarn, Cargo/Go workspaces).
**Shared laws:** Agent workflow and code invariants (§13) live in `agentic-engineering-standard`. Server: `backend-engineering-standard`. UI: `frontend-engineering-standard`.
**Reference configs:** [references/configs.md](references/configs.md).

## When to Apply (Read Matching Rules Before Editing)

| Task / File Kind | Read Rule File | Sections |
| :--- | :--- | :--- |
| Creating packages/apps, checking imports, workspace boundaries | `rules/mono-dag-topology.md` | §1, §2 |
| Adding dependencies, lockfiles, `tsconfig`, shared lint presets | `rules/mono-package-protocol.md` | §3, §5 |
| Editing `turbo.json`, CI caching, `Dockerfile`, monorepo gates | `rules/mono-pipelines-ci.md` | §4, §6, §7 |

## Rule Catalog

- `rules/mono-dag-topology.md` (`CRITICAL`) — `apps/*` vs `packages/*` layout, unidirectional Apps -> Packages, acyclic package DAG, package purity matrix
- `rules/mono-package-protocol.md` (`HIGH`) — Single lockfile, `workspace:*`, anti-phantom isolation, single version policy, shared strict `tsconfig` & lint presets
- `rules/mono-pipelines-ci.md` (`HIGH`) — Topological task deps (`^build`), explicit cache inputs/outputs, env hashing, remote caching, `turbo prune --docker`, audit gates
