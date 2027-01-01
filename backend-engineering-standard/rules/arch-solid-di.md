---
title: SOLID, Dependency Injection, and Typed Startup Config
impact: HIGH
sections: "§2.4, §2.5, §2.6, §2.8"
enforced_by: semgrep (ts-no-new-collaborator, ts-no-process-env-outside-config, py-no-os-environ-outside-config) + gitleaks + review
---

## SOLID, DI & Typed Startup Config

### SOLID Laws for Services (§2.4)
- Split classes serving distinct business actors (SRP by reason to change, not line count).
- Use Registry or Strategy owned by the core module for open variations (providers, channels, triggers); exhaustive matching is valid for closed specified unions (OCP).
- Adapters must preserve port invariants when swapped (LSP); keep ports small and role-specific (ISP); depend on abstractions, never concrete infrastructure (DIP).

### DRY, KISS, YAGNI & Separation of Concerns (§2.5)
- One implementation per helper/concept (`common/` or `helpers/` for generic, owning module for domain); declare shared types once in the lowest shared layer.
- **A helper with one user stays with that user**, in its private folder, and moves to the common one when a second module needs it. In a modular monolith add a test that counts the modules and programs importing each helper package and refuses one with a single user.
- No speculative options, unused parameters, hypothetical hooks, or abstractions without a current spec need. Keep cross-cutting concerns (logging, auth, error mapping, tracing) in interceptors/guards/filters.

### Dependency Injection & Zero Global State (§2.6)
- Receive all collaborators via constructor/factory DI; never `new Service()` / `new Repository()` inside collaborators.
- No mutable module singletons. Read `process.env` / OS env only in bootstrap and typed config loaders; services receive typed config objects.

### Typed Startup Config & `.env.example` Lockstep (§2.8)
- Validate all env vars at startup and stop the start with a clear error on missing/invalid values.
- Update `.env.example` (and `docker-compose.yml` if applicable) in the **same commit** whenever env vars change.
- Zero hardcoded production secrets, private keys, peppers, or DB passwords in committed code.
