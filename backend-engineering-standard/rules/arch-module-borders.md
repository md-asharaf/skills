---
title: Public Entry Point and Module Borders
impact: HIGH
sections: "§3.2, §3.6"
enforced_by: dependency-cruiser / eslint-plugin-boundaries + review
---

## Public Entry Point & Module Borders (§3.2, §3.6)
For an app with several business modules (a modular monolith). A small service with one concern needs only "No other barrels".

### Public Entry Point (§3.2)
- **One file shows the public part of a module:** `index.ts` in TypeScript, elsewhere what the language offers (Go: the rest in `internal/`; Rust: `pub use` in `mod.rs`; Python: `__all__` in `__init__.py`). It names only what code outside the module imports, such as the framework's module class, services, contract types, errors, guards and ports. Everyone else imports from it (`@modules/orders`), and a check refuses any other path. Only the module's own tests may import its private files.
- **Named exports only:** `export { OrdersService } from './orders.service'`, never `export *`, which opens private files unnoticed. A name that nothing outside imports is taken out.
- **Inside a module**, also between its inner areas, import the file directly, never through an entry point of the same module: that causes import cycles. Run a check for cycles on every commit.
- **Inner areas:** a large module has one entry point for each area (`orders/refunds`) instead of one for the whole module, when a single one would cause a cycle. An area is a folder that follows §3.1 like a module.
- **No other barrels:** none in layer folders (`services/`, `utils/`), and none in an app without module borders. The entry point of a workspace package stays.
- **Proven in:** the [lint rule of Nx](https://github.com/nrwl/nx/blob/master/packages/eslint-plugin/src/rules/enforce-module-boundaries.ts), [Feature-Sliced Design](https://feature-sliced.design/docs/reference/public-api) and [Backstage](https://backstage.io/docs/architecture-decisions/adrs-adr004), which also uses index files inside a package.
- **Against it:** [NestJS](https://docs.nestjs.com/fundamentals/circular-dependency) advises against barrel files for module and provider classes, because of cycles. Without the cycle check and the direct imports inside a module, follow NestJS.

### Module Borders (§3.6)
- **By business area:** a module covers one part of the business (orders, media, members), not a technical layer. What must change together in one transaction belongs in one module. Its inner areas have no cycles between them, and none imports the repository of another.
- **Own tables:** one module alone reads and writes a table. Others ask its service with a list of ids, or read a view it publishes (§2.7).
- **One direction:** calls go to lower modules, with zero cycles. A lower module that must reach a higher one owns a port or registry, and the higher one registers. What may happen later is an event through the outbox (§6.5).
- **Transactions** change one module, plus audit, event, job and idempotency rows. A case that cannot stay in one module and must commit together (a payment settles its order) runs as a registered handler in the caller's transaction and is listed in the project's decisions.
- **Shared contracts** that no single module owns move down into a shared layer (such as `packages/types`).
- **Helpers are not the shared layer:** the shared layer holds what all modules agree on (events, audit entries, base types), helpers know no table and no business word. Give both a folder and names that a newcomer can tell apart (`shared/` and `helpers/`, not `shared/` and `common/`). Proven in: [shared kernel](https://milanjovanovic.tech/blog/shared-kernel-pattern-modular-monolith), [go-kit](https://pkg.go.dev/github.com/go-kit/kit@v0.13.0/util).
- **Existing code:** put today's violations on a list that may only shrink, and move one module at a time. Never mix moving files with changing behavior.
- **Each project decides** about a schema or package per module and foreign keys between modules, because known systems differ.
- **Proven in:** [Shopify](https://shopify.engineering/deconstructing-monolith-designing-software-maximizes-developer-productivity), [Spring Modulith](https://docs.spring.io/spring-modulith/reference/verification.html), [Medusa](https://docs.medusajs.com/learn/fundamentals/modules/isolation).
