---
name: monorepo-engineering-standard
description: Monorepo workspace topology, unidirectional app-to-package DAG, single lockfile, workspace protocol, no phantom dependencies, build pipeline caching, and monorepo audit gates.
---

# Monorepo Architecture & Workspace Standard

**Applies to:** Multi-package workspaces (pnpm, Turborepo, Nx, Bun, Yarn, Cargo/Go workspaces).
**Shared laws:** Agent workflow and code invariants (§13) live in `agentic-engineering-standard`. Server: `backend-engineering-standard`. UI: `frontend-engineering-standard`.
**Reference configs:** [references/configs.md](references/configs.md).

## Rules (Read All of Them Before the First Edit)

| Matters most when you touch | File in `rules/` | Covers |
| :--- | :--- | :--- |
| Packages, apps, imports, workspace boundaries | `mono-dag-topology.md` | §1, §2: apps and packages apart, apps import packages only, no cycles, allowed dependencies |
| Dependencies, lockfiles, `tsconfig`, lint presets | `mono-package-protocol.md` | §3, §5: one lockfile, workspace protocol, no undeclared imports, one version, shared configs |
| `turbo.json`, CI caching, `Dockerfile`, monorepo gates | `mono-pipelines-ci.md` | §4, §6, §7: `^build` order, cache inputs and outputs, env hashing, pruning, audit |
