---
title: One Public Entry Point for Each Module
impact: HIGH
sections: "§3.2"
enforced_by: dependency-cruiser / eslint-plugin-boundaries / Go internal + cycle check + review
---

## Public Entry Point (§3.2)
For an app with module borders (`arch-module-borders` §3.6).

- **One file shows the public part of a module:** `index.ts` in TypeScript, elsewhere what the language offers (Go: the rest in `internal/`; Rust: `pub use` in `mod.rs`; Python: `__all__` in `__init__.py`). It names only what code outside the module imports, such as the framework's module class, services, contract types, errors, guards and ports. Everyone else imports from it (`@modules/orders`), and a check refuses any other path. Only the module's own tests may import its private files.
- **Named exports only:** `export { OrdersService } from './orders.service'`, never `export *`, which opens private files unnoticed. A name that nothing outside imports is taken out.
- **Inside a module**, also between its inner areas, import the file directly, never through an entry point of the same module: that causes import cycles. Run a check for cycles on every commit.
- **Inner areas:** a large module has one entry point for each area (`orders/refunds`) instead of one for the whole module, when a single one would cause a cycle. An area is a folder that follows §3.1 like a module.
- **No other barrels:** none in layer folders (`services/`, `utils/`), and none in an app without module borders. The entry point of a workspace package stays.
- **Only with the cycle check and the direct imports inside a module.** Without them use no entry point: barrel files then cause cycles. Sources for and against: [../references/module-setup.md](../references/module-setup.md).
