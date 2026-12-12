---
title: Monorepo Topology and Package Boundary DAG
impact: CRITICAL
sections: "§1, §2"
enforced_by: "@nx/enforce-module-boundaries / dependency-cruiser / turbo boundaries / dpdm"
---

## Monorepo Topology & Boundary DAG (§1–§2)

### Topology (§1)
Partition strictly into deployable apps (`apps/*`, each with `src/` and isolated `tests/`) and reusable internal packages (`packages/*`: e.g. `types`, `database`, `ui`, `config-typescript`, `config-eslint`, `config-tailwind`, `shared-utils`), orchestrated by `scripts/gates.sh` (`staged` and `ci`) and `scripts/checks/`.

### Workspace Boundary Laws (§2)
- **Unidirectional Apps -> Packages (§2.1):** `apps/*` consume `packages/*`. `packages/*` must **never** import from `apps/*`.
- **Acyclic Graph (§2.2):** Dependencies among `packages/*` form a strict DAG (`cycles = 0`).

| Package Kind | Example | Allowed Deps | Prohibited Deps |
| :--- | :--- | :--- | :--- |
| **Contracts** | `packages/types` | Zero internal/runtime deps | DB drivers, HTTP/UI frameworks |
| **Tooling configs** | `packages/config-*` | Leaf packages (zero internal deps) | Domain or app packages |
| **Persistence** | `packages/database` | `packages/types`, DB drivers/ORMs | UI packages, HTTP frameworks |
| **Design system** | `packages/ui` | `packages/types`, styling/UI primitives | Backend/DB/server SDKs |
| **Deployable app** | `apps/api`, `apps/web` | Any required `packages/*` | Never imported by another package/app |
