---
name: universal-enterprise-monorepo
description: Monorepo workspace topology, unidirectional app-to-package DAG, single lockfile, workspace protocol, no phantom dependencies, build pipeline caching, and monorepo audit gates.
---

# Monorepo Architecture & Workspace Standard

**Applies to:** Multi-package workspaces (pnpm, Turborepo, Nx, Bun, Yarn, Cargo/Go workspaces).
**Domain separation:** Process and shared code laws (§13) live in `agentic-engineering-standard`. Server rules: `backend-engineering-standard`. UI rules: `frontend-engineering-standard`.
**Reference templates:** [references/configs.md](references/configs.md).

---

## 1. Monorepo Topology

Partition strictly into deployable apps (`apps/*`, each with `src/` and isolated `tests/`) and reusable internal packages (`packages/*`, e.g. `types`, `database`, `ui`, `config-typescript`, `config-eslint`, `config-tailwind`, `shared-utils`), orchestrated by a single `scripts/gates.sh` (`staged` for pre-commit hook, `ci` for CI) and `scripts/checks/`.

---

## 2. Workspace Boundary Laws (DAG)

### 2.1 Unidirectional Apps → Packages Law
- `apps/*` consume `packages/*`. Packages in `packages/*` must **never** import from `apps/*`.

### 2.2 Acyclic Package Graph
- Dependencies among `packages/*` must form a strict DAG (`cycles = 0`). Circular workspace dependencies are forbidden.

### 2.3 Package Purity & Leaf Classifications
| Package Kind | Example | Allowed Deps | Prohibited Deps |
| :--- | :--- | :--- | :--- |
| **Contracts** | `packages/types` | Zero internal/runtime deps | DB drivers, HTTP/UI frameworks |
| **Tooling configs** | `packages/config-*` | Leaf packages (zero internal deps) | Domain or app packages |
| **Persistence** | `packages/database` | `packages/types`, DB drivers/ORMs | UI packages, HTTP frameworks |
| **Design system** | `packages/ui` | `packages/types`, styling/UI primitives | Backend/DB/server SDKs |
| **Deployable app** | `apps/api`, `apps/web` | Any required `packages/*` | Never imported by another package/app |

---

## 3. Package Manager & Protocol Discipline

### 3.1 Single Lockfile Authority
- Exactly one root lockfile (`pnpm-lock.yaml`, `yarn.lock`, `bun.lockb`, etc.); no nested lockfiles; never hand-edit lockfiles.

### 3.2 Explicit Workspace Protocol (`workspace:*`)
- Internal package dependencies must use the workspace protocol (`"workspace:*"`), never hardcoded semver ranges.

### 3.3 Anti-Phantom Dependency Law
- Every workspace must declare every package it imports in its own `package.json`. In pnpm, enforce strict isolation in `.npmrc` (`shamefully-hoist=false`, `strict-peer-dependencies=true`).

### 3.4 Single Version Policy
- Pin shared third-party libraries (`typescript`, `react`, `zod`, `eslint`, `vitest`) to one version across the monorepo via workspace `catalog:` or `syncpack`.

---

## 4. Task Orchestration Pipelines

### 4.1 Topological Task Dependencies
- `build`, `typecheck`, and `test` tasks depend on upstream package builds (`"dependsOn": ["^build"]` in `turbo.json`), while `lint` and independent packages run in parallel.

### 4.2 Explicit Cache Inputs & Outputs
- Declare explicit `inputs` and `outputs` (`dist/**`, `.next/**`, `!.next/cache/**`) on cacheable tasks; mark interactive/continuous tasks (`dev`, `watch`) with `"cache": false` and `"persistent": true`.

### 4.3 Env Var Dependency Hashing
- Declare every build/test-affecting env var in `env` or `globalEnv` so stale cached outputs are never served.

---

## 5. Shared Configuration Architecture

### 5.1 Shared TypeScript Configs
- Maintain shared strict bases (`strict: true`, `noImplicitAny: true`, `exactOptionalPropertyTypes: true` — `base`, `node`, `react`) in `packages/config-typescript`; apps/packages extend them rather than duplicating compiler flags.

### 5.2 Shared Linter & Formatter Presets
- Share one linter/formatter preset monorepo-wide; packages must not override rules to relax shared standards.

---

## 6. CI Caching & Container Pruning

### 6.1 Remote Caching in CI
- Enable remote task caching so PRs touching one app rebuild/test only affected workspaces and dependencies.

### 6.2 Docker Pruning
- Use `turbo prune --scope=<app> --docker` (copying `out/json/` before `out/full/`) so container images exclude unrelated workspaces and preserve install layer caches.

---

## 7. Monorepo Verification & Audit Gates

### 7.1 Workspace Orchestration Commands
Use the canonical workspace commands mapped in the project's `AGENTS.md` (e.g. `pnpm build`, `pnpm typecheck`, `pnpm lint`, `pnpm test`, and `./scripts/gates.sh ci` for full CI parity per `enforcement/GATES.md`).

### 7.2 Automated Monorepo Audit Checklist
CI and local gates must verify:
1. No undeclared/phantom workspace imports.
2. Zero circular dependencies across packages and modules (`dpdm` / `dependency-cruiser` cycles = 0).
3. No `packages/*` importing from `apps/*`.
4. Tests isolated outside `src/` (`agentic-engineering-standard` §10.4).
5. Root lockfile matches workspace manifests (`--frozen-lockfile` / `--immutable` / `--locked` exits `0`).
