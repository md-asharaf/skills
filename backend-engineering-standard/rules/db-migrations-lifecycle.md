## Migrations, Schema Lifecycle & Pooling

### Managed Migrations & Relational Modeling (§6.1)
- Schema changes use journaled migrations only (never ad-hoc production `ALTER TABLE`). Model queryable/relational data in typed columns with indexes, not opaque JSON blobs. Index a foreign key where the other table's rows are deleted or a query uses it; PostgreSQL does not do it by itself ([PostgreSQL](https://www.postgresql.org/docs/current/ddl-constraints.html#DDL-CONSTRAINTS-FK)).

### Lifecycle Columns (§6.2)
- Every table has a primary key, and rows that change carry `created_at` and `updated_at` (`TIMESTAMPTZ`). Add the rest by need: `version` where two may change the same row at once (§6.6), a status where the row has a life cycle, `deleted_at` where it is soft-deleted.

### Case Mapping (§6.8)
- The database has one naming style (`snake_case` in PostgreSQL, which turns unquoted names into lower case), and the code has that of its language. Repositories translate in both directions.

### Soft Deletes & Partial Unique Indexes (§6.9)
- Unique constraints on soft-deletable tables must use partial indexes (`WHERE deleted_at IS NULL`) so deleted rows never block re-creation.

### Forward-Only Zero-Downtime Migrations / Expand-Contract (§6.10)
- Applied migrations are immutable — fix forward with new migrations.
- Use Expand (nullable/default columns, `CREATE INDEX CONCURRENTLY` outside transactions, `NOT VALID` FKs) -> Dual-write/backfill -> Contract (drop obsolete columns later). Never run locking `ADD COLUMN ... NOT NULL` without default or non-concurrent index builds on large tables.
- **Failed concurrent builds** leave an invalid index that `IF NOT EXISTS` silently accepts on retry (keep the clause where the linter asks for it). Before retrying, `DROP INDEX CONCURRENTLY` the leftover; after building, verify `pg_index.indisvalid` is true.

### Connection Pools & Time Limits (§6.11)
- Always use a bounded connection pool (never per-request connections) and expose pool metrics (active, idle, waiting, errors). The pools of all processes together stay below the connection limit of the database.
- The app's connections have a time limit for a statement, for waiting on a lock and for an idle open transaction (PostgreSQL `statement_timeout`, `lock_timeout`, `idle_in_transaction_session_timeout`). Migrations and reports have their own; never set one for the whole server ([PostgreSQL](https://www.postgresql.org/docs/current/runtime-config-client.html)).

### Database Logins (§6.13)
- Where the database has logins, the app's one owns neither the database nor its tables and has only the rights it needs; migrations use another. It cannot change or delete rows of append-only tables (§6.4); the jobs for retention and deletion have a login of their own ([OWASP](https://cheatsheetseries.owasp.org/cheatsheets/Database_Security_Cheat_Sheet.html)).
