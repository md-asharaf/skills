---
title: Set-Based Queries and Zero N+1
impact: CRITICAL
sections: "§2.7, §6.12"
enforced_by: semgrep (ts-no-await-db-in-loop) + query-count tests + no-await-in-loop + review
---

## Set-Based Queries (Zero N+1 / Statement Minimization)

Full SQL templates: [../references/examples.md](../references/examples.md).

### Mandatory Rules (§6.12)
1. **Batch in `O(1)` statements:** Never await DB queries in a loop over items; use `unnest(...)`, `ANY($1::uuid[])`, or multi-row `VALUES`.
2. **Deterministic lock order:** Multi-row updates/locks select `ORDER BY id FOR UPDATE`.
3. **One query for page + total:** Use a `WITH __page AS MATERIALIZED (...), __page_count AS (...)` + `LEFT JOIN` instead of two roundtrips.
4. **One query for aggregate trees:** Use correlated `json_agg` / `json_build_object` subqueries instead of N+1 fetches or Cartesian flat joins.
5. **Atomic before/after state:** Capture pre- and post-update rows in one `UPDATE ... FROM (SELECT ... FOR UPDATE) ... RETURNING row_to_json(...)` statement (never a separate pre-read `SELECT`).
6. **Constraints over pre-checks (EAFP):** Never run `SELECT count(*)` before insert/update; rely on unique constraints and catch `23505` -> `409 ConflictDomainException`.
7. **Multi-table reference checks:** Use one `UNION ALL` + `WHERE EXISTS` query instead of looping across tables; over tables of other modules, use their published views (§3.7) or ask each owner once with all ids.
8. **Batch caps:** Cap bulk API payloads at `<= 100` items in DTO validation and chunk SQL inserts at `<= 500` rows (well below Postgres's 65,535 parameter limit).

### CQRS Cross-Domain Reads (§2.7)
- Composite reads and reference checks (dashboards, exports, search grids, "is it still used") may execute a single read-only SQL join/subquery in the reading repository instead of N+1 service calls, provided it: (1) never writes another module's tables, (2) returns an owned read-model shape, (3) reads other modules only through the read-only views they publish (`arch-module-tables` §3.7), never their tables, and (4) runs in **one SQL statement**. Without module borders (§3.6) it may read the tables.
- When a report gets slow or a module leaves the database, a copy kept current by events replaces the view.
