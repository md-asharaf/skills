---
title: Monorepo Topology and Package Boundary DAG
impact: CRITICAL
sections: "§1, §2"
enforced_by: "@nx/enforce-module-boundaries / dependency-cruiser / turbo boundaries / dpdm"
---

## Monorepo Topology & Boundary DAG (§1–§2)

### Topology (§1)
Keep deployable apps and reusable internal packages apart, each in a folder of its own (here `apps/*` and `packages/*`; other names are fine when the checks use them). `scripts/gates.sh` runs the checks of all of them.

### Workspace Boundary Laws (§2)
- **Unidirectional Apps -> Packages (§2.1):** apps import packages. A package **never** imports an app, and an app never imports another app.
- **Acyclic Graph (§2.2):** Dependencies among packages form a strict DAG (`cycles = 0`).

| Package Kind | Example | Allowed Deps | Prohibited Deps |
| :--- | :--- | :--- | :--- |
| **Contracts** | `packages/types` | Zero internal/runtime deps | DB drivers, HTTP/UI frameworks |
| **Tooling configs** | `packages/config-*` | Leaf packages (zero internal deps) | Domain or app packages |
| **Persistence** | `packages/database` | `packages/types`, DB drivers/ORMs | UI packages, HTTP frameworks |
| **Design system** | `packages/ui` | `packages/types`, styling/UI primitives | Backend/DB/server SDKs |
| **Deployable app** | `apps/api`, `apps/web` | Any required `packages/*` | Never imported by another package/app |
