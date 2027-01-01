---
title: SOLID, Dependency Injection, State, and Typed Startup Config
impact: HIGH
sections: "§2.4, §2.5, §2.6, §2.8"
enforced_by: semgrep (ts-no-new-collaborator, ts-no-process-env-outside-config, py-no-os-environ-outside-config) + gitleaks + review
---

## SOLID, DI & Typed Startup Config

### SOLID Laws for Services (§2.4)
- Split classes serving distinct business actors (SRP by reason to change, not line count).
- Use Registry or Strategy owned by the core module for open variations (providers, channels, triggers); exhaustive matching is valid for closed specified unions (OCP).
- Adapters must preserve port invariants when swapped (LSP).
- **An interface only where it is needed:** for an outside system, a second implementation, a call against the module order, or a fake in tests where the language needs one. The side that calls it defines it, with only the methods it uses ([Go](https://go.dev/wiki/CodeReviewComments#interfaces)); the one of a connection that many modules share, such as mail, stands beside that connection. A service uses the repository of its own module without an extra interface; only where adapters live outside the domain (§2.2) does the domain define one.

### DRY, KISS, YAGNI & Separation of Concerns (§2.5)
- One implementation per helper/concept, and each shared type declared once, in the place of its role (`arch-three-rings` §2.2).
- **Code stands with its user:** what only one part uses (helper, type, constant) stays in that part and moves to a common place when a second one needs it. Shared contracts, technical connections and files that a tool expects in one place (such as table definitions) are not meant. In a modular monolith add a test that counts the modules and programs importing each helper package and refuses one with a single user.
- No speculative options, unused parameters, hypothetical hooks, or abstractions without a current spec need. Keep cross-cutting concerns (logging, auth, error mapping, tracing) in interceptors/guards/filters.

### Dependency Injection, One Place That Connects & State (§2.6)
- Receive all collaborators via constructor/factory DI; never `new Service()` / `new Repository()` inside collaborators.
- **One place connects everything:** each program (API, worker, command line) has one place at its start that creates its parts and joins them ([Composition Root](https://blog.ploeh.dk/2011/07/28/CompositionRoot/)). What several programs share is joined once and used by all of them. A new provider, channel or job type registers there or in the registration of its module; one that is missing or registered twice stops the start instead of failing at the first request.
- **State that matters is never only in memory:** what must survive a restart, or what another process must see, lives in the database (SQLite counts) or a shared store, never only in the memory or in loose files of one instance ([Twelve-Factor](https://12factor.net/processes)). A cache that can be built again may.
- No mutable module singletons. Read `process.env` / OS env only in bootstrap and typed config loaders; services receive typed config objects.

### Typed Startup Config & `.env.example` Lockstep (§2.8)
- Validate all env vars at startup and stop the start with a clear error on missing/invalid values.
- Update `.env.example` (and `docker-compose.yml` if applicable) in the **same commit** whenever env vars change.
- Zero hardcoded production secrets, private keys, peppers, or DB passwords in committed code.
