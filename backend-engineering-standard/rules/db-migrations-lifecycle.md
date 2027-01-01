---
title: Migrations, Lifecycle Columns, and Connection Pooling
impact: HIGH
sections: "§6.1, §6.2, §6.8, §6.9, §6.10, §6.11"
enforced_by: migration drift check (drizzle-kit/prisma/alembic/sqlx) + squawk / strong_migrations + review
---

## Migrations, Schema Lifecycle & Pooling

### Managed Migrations & Relational Modeling (§6.1)
- Schema changes use journaled migrations only (never ad-hoc production `ALTER TABLE`). Model queryable/relational data in typed columns with indexes, not opaque JSON blobs.

### Standard Lifecycle Columns (§6.2)
- Every table has a primary key, and rows that change carry `created_at` and `updated_at` (`TIMESTAMPTZ`). Add the rest by need: `version` where two may change the same row at once (§6.6), a status where the row has a life cycle, `deleted_at` where it is soft-deleted.

### Case Mapping (§6.8)
- The database has one naming style (`snake_case` in PostgreSQL, which turns unquoted names into lower case), and the code has that of its language. Repositories translate in both directions.

### Soft Deletes & Partial Unique Indexes (§6.9)
- Unique constraints on soft-deletable tables must use partial indexes (`WHERE deleted_at IS NULL`) so deleted rows never block re-creation.

### Forward-Only Zero-Downtime Migrations / Expand-Contract (§6.10)
- Applied migrations are immutable — fix forward with new migrations.
- Use Expand (nullable/default columns, `CREATE INDEX CONCURRENTLY` outside transactions, `NOT VALID` FKs) -> Dual-write/backfill -> Contract (drop obsolete columns later). Never run locking `ADD COLUMN ... NOT NULL` without default or non-concurrent index builds on large tables.
- **Failed concurrent builds:** A failed `CREATE INDEX CONCURRENTLY` leaves an invalid index that `IF NOT EXISTS` silently accepts on retry. Before retrying, `DROP INDEX CONCURRENTLY` the leftover; after building, verify `pg_index.indisvalid` is true. If the migration linter requires `IF NOT EXISTS`, keep it and still do both checks.

### Connection Pooling (§6.11)
- Always use a bounded connection pool (never per-request connections) and expose pool metrics (active, idle, waiting, errors).
