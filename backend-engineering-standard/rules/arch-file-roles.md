---
title: One Responsibility per File Kind
impact: CRITICAL
sections: "§2.3"
enforced_by: review + eslint/dependency-cruiser boundaries + semgrep (ts-no-generic-error-throw-in-service)
---

## One Responsibility per File Kind (§2.3)

These are the usual kinds. A project may add one (such as a policy or a mapper) and writes down what it may do; no file does the work of two.

- **Controller:** Protocol handling, DTO validation, status mapping. Makes **at most one domain service call** per route handler (auth/guard middleware excluded). Never touches repositories or DB.
- **Domain Service:** Use cases, rules, state transitions, port calls. Never contains SQL text, DB clients, HTTP SDKs, or filesystem I/O. A method that forwards to its own repository is expected (controllers never reach repositories). A method that only passes its arguments to another service is a pass-through: delete it and let the caller inject that service, except in a service made for other modules to call (Facade) or in a port implementation (Adapter).
- **Repository:** Sole persistence boundary (one per aggregate root). Maps rows to domain models. Never decides authorization or leaks query builders.
- **Port:** Pure interface/DI contract, zero implementation.
- **Adapter:** Concrete port implementation, placed as `arch-three-rings` §2.2 says.
- **Job Handler:** Runs one queued job type: parses its versioned payload, calls domain services, and returns a result. Registered with the job registry; never contains SQL or business rules. Provider calls run here (through an adapter), except the synchronous calls allowed by §6.5.
- **DTO:** Wire shape & input validation. **Terminates at the Controller** — never imported, accepted, or returned by services, repositories, interfaces, or utilities.
- **Constants:** Plain literals/maps only; zero functions or schema/validator builders.
- **Pure Helper:** Deterministic helpers with zero DB, network, or filesystem I/O.
- **One per file:** a file holds at most one controller, service, repository or guard. A helper that only this file uses stays private in it; one that others use gets its own file.
