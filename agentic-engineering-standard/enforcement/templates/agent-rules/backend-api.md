---
trigger: glob
globs: "**/*controller*,**/*route*,**/*handler*,**/*service*,**/*job*,**/*adapter*"
---
Backend transport, service & resiliency rules (see `.skills/backend-engineering-standard/rules/arch-*.md` and `api-*.md`):
- Controllers handle protocol/DTO validation, make at most 1 domain service call, and never touch repositories/DB. DTOs stop at controllers.
- In a modular monolith import another module only through its entry point (`index.ts`) and only when it is lower in the order (`arch-module-borders`, `arch-module-entry`).
- Services declare pure domain logic via constructor DI and ports; delete pass-through methods (except module Facades/Adapters); external I/O runs only in job handlers/adapters.
- Throw `DomainException` subclasses mapped 1:1 to `ERROR_CODES`; return `{ data }` / `{ statusCode, code, message, requestId, timestamp, path }`.
- Enforce `Idempotency-Key` on non-idempotent `POST` mutations, explicit `2-3s` connect / `5-10s` read timeouts on outbound clients (longer calls write down their own limit), and SSRF IP filtering on external URLs.
