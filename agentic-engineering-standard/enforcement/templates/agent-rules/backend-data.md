---
trigger: glob
globs: "**/*repositor*,**/*migration*,**/*.sql,**/db/**,**/database/**"
---
Backend persistence & migration rules (see `.skills/backend-engineering-standard/rules/db-*.md` and `sec-boundary-isolation.md`):
- Query customer-owned data with the verified boundary column (`project_id`, `workspace_id`, `organisation_id`) and return `404` on cross-boundary mismatch.
- In a modular monolith each module has its own schema and alone writes, locks and reads its tables; others ask its service or read its `published_<table>` view (`arch-module-tables` §3.7).
- Batch queries in `O(1)` (`unnest`, `ANY($1)`, multi-row `VALUES`); never `await` DB calls in loops.
- Lock multi-row targets with `ORDER BY id FOR UPDATE`; prefer constraints + `23505` -> `409` over pre-read `count(*)`.
- Zero HTTP/network/external calls inside `transaction(...)`; enqueue external side effects via transactional outbox/job tables (except synchronous calls allowed by `db-transactions-outbox` §6.5).
- Migrations are journaled and forward-only (`CONCURRENTLY`, `NOT VALID` FKs); use partial unique indexes (`WHERE deleted_at IS NULL`) and `snake_case` DB columns.
