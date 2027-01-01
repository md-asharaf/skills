---
title: Hexagonal Three Rings and Layer DAG
impact: CRITICAL
sections: "§2.1, §2.2"
enforced_by: dependency-cruiser / eslint-plugin-boundaries / import-linter / ArchUnit / deptrac / NetArchTest
---

## Hexagonal Three Rings & Layer DAG

### Three Architectural Rings (§2.1)
- **Transport (Inbound):** Controllers, route handlers, middlewares, event subscribers, DTO validation. Imports downward into domain services only; never imports repositories, DB clients, or external SDKs.
- **Domain (Core):** Services, entities, use cases, state machines, ports. Pure business logic; decoupled from HTTP frameworks, DBs, filesystems, and external SDKs; reaches the outside world strictly via Ports.
- **Infrastructure (Outbound Adapters):** Repositories, DB pools, storage, email/SMS/payment/HTTP adapters. Implements domain ports via DI.

### Infrastructure vs. Domain DAG (§2.2)
- **Layer DAG:** `common` <- `infrastructure` (`@infra`) <- `core-domain` <- `feature-modules` (`@modules`).
- Zero import cycles (`cycles = 0`). `@infra` holds technical capabilities (mail, storage, database pool) together with their own ports, and never imports business modules. An adapter or repository for a port that a module owns lives in that module's folder. Exception: when a lower module opens the port for higher ones (`arch-module-borders` §3.6), the adapter lives in the module that registers it. Where all adapters live outside the domain (usual in Go), they live in an outer package that imports the domain and that no domain code imports.

**Incorrect:**
```typescript
import { OrdersRepository } from './orders.repository';
export class OrdersController {
  constructor(private readonly repo: OrdersRepository) {}
}
```

**Correct:**
```typescript
import { OrdersService } from './orders.service';
export class OrdersController {
  constructor(private readonly service: OrdersService) {}
}
```
