## Race-Safe Concurrency & Dynamic SQL Safety

### OCC vs. PCC vs. Advisory Locks, Lock Order (§6.6)
- **OCC:** `UPDATE ... SET version = version + 1 WHERE id = $1 AND version = $expected`; 0 rows -> `409`.
- **Status changes:** the allowed ones stand in one place, and the update names the former status (`... SET status = 'paid' WHERE id = $1 AND status = 'open'`); 0 rows -> read again and answer what is true now.
- **PCC (`FOR UPDATE`):** For high contention (balances, stock). Lock multi-row targets `ORDER BY id` to prevent deadlocks.
- **Lock first, then check:** a check that reads other rows (a sum, a count) is a second statement after the lock. In one statement it still sees them as they were before the wait ([PostgreSQL](https://www.postgresql.org/docs/current/transaction-iso.html)).
- **Advisory locks (`pg_advisory_xact_lock`):** For sequential counters/invoice numbers or single-flight jobs without locking whole tables.
- **One order for the whole app:** the project writes down in which order tables are locked, and every transaction that locks more than one follows it, whichever module starts it. After a deadlock (PostgreSQL `40P01`) the whole transaction runs again, a few times at most ([PostgreSQL](https://www.postgresql.org/docs/current/explicit-locking.html#LOCKING-DEADLOCKS)).

### Dynamic SQL Safety (§6.7)
- Quote all dynamic identifiers (table/column names) via a single strict allowlist/quoting helper; bind all values as parameters (`$1, $2`). Never interpolate untrusted strings into SQL.
