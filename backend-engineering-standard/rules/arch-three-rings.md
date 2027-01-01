---
title: Three Rings, Roles, and Import Direction
impact: CRITICAL
sections: "§2.1, §2.2"
enforced_by: dependency-cruiser / eslint-plugin-boundaries / import-linter / ArchUnit / deptrac / NetArchTest
---

## Three Rings & Import Direction

### Three Architectural Rings (§2.1)
- **Transport (Inbound):** Controllers, route handlers, middlewares, event subscribers, DTO validation. Imports domain services only; never repositories, DB clients, or external SDKs.
- **Domain (Core):** Services, entities, use cases, state machines, ports. Pure business logic without HTTP frameworks, SQL, filesystems or external SDKs. It reaches its data through its repositories, and outside systems only through ports.
- **Infrastructure (Outbound Adapters):** Repositories, DB pools, storage, email/SMS/payment/HTTP adapters. Adapters implement the ports of the domain.

### Roles and Import Direction (§2.2)
Every part of a server app has one of these roles, lowest first. A lower one never imports a higher one, and there are no cycles:
1. **Helpers:** small tools that know no table and no business word.
2. **Shared layer and technical connections:** what all business modules agree on (events, audit entries, base types), and the database, queue, storage and mail with their own ports. The project writes down which of the two may import the other.
3. **Business modules** in their own order (`arch-module-borders` §3.6), with their controllers, repositories and job handlers.
4. **Start code,** which connects everything (`arch-solid-di` §2.6).

- **One place for each role:** the names are free, but a newcomer can tell the places apart (such as `helpers/`, `shared/`, `infrastructure/`, `modules/`; not `shared/` beside `common/`).
- **Adapters:** the adapter of a port that a module owns lives in that module. When a lower module opens the port for higher ones, it lives in the module that registers it. Where all adapters live outside the domain (usual in Go), they form an outer package that imports the domain and that no domain code imports.
