---
title: Modular Monolith and Module Borders
impact: HIGH
sections: "§3.6"
enforced_by: dependency-cruiser / eslint-plugin-boundaries / Go depguard + review
---

## Module Borders (§3.6)
**The standard setup of a server app is a modular monolith:** one code base, one database, and borders between business modules that checks hold. It may run as several processes (API, worker). Start with it when the spec names about four or more business areas with tables of their own (the number is our judgment). A smaller app starts with folders by business area, without borders, entry points (§3.2) and schemas (§3.7); all other rules count from the first day. Make a separate service only for a need that was measured. Example, sources and the way for an existing app: [../references/module-setup.md](../references/module-setup.md).

- **By business area:** a module covers one part of the business (orders, media, members), not a technical layer. What must change together in one transaction belongs in one module. Its inner areas have no cycles between them, and none imports the repository of another.
- **Folders, not packages:** the modules are folders of one app. Make a package only of what a second app uses too.
- **One direction:** calls go to lower modules, with zero cycles. A lower module that must reach a higher one owns a port or registry, and the higher one registers. What may happen later is an event through the outbox (§6.5).
- **Events are a contract:** only the module that sends an event changes it, and only by adding to it. Its type stands in the public part of that module, or in the shared layer when a lower module receives it.
- **One list:** one file (`module-map.json`, or the format the check reads) names the modules in their order, the readers of each view (§3.7) and the exceptions. Guides link to it instead of repeating it.
- **Transactions** change one module, plus audit, event, job and idempotency rows. What cannot stay in one module and must commit together (a payment settles its order) runs in the caller's transaction: it passes the transaction to the service of a lower module, or a higher module has registered a handler. The project's decisions list each case. Locks follow one written order (§6.6).
- **Work over all modules** (deleting a customer, export, restore): each module registers its own part with one leader, which knows no table of another. It runs as a job in steps that can be repeated, or in one transaction that the decisions list. A test goes through all tables with customer data and fails for one that nobody handles.
- **Shared contracts** that no single module owns move down into the shared layer, never into the helpers (`arch-three-rings` §2.2).
- **Existing code:** put today's violations on a list that may only shrink, and move one module at a time. Never mix moving files with changing behavior.
