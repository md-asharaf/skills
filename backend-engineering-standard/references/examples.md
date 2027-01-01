# Backend Reference Examples (`backend-engineering-standard`)

Examples of answers, unit of work, outbox and set-based PostgreSQL queries. Their names and shapes are one possible choice; a project that already has other ones stays with those.

## Error & Success Answers (`api-domain-exceptions.md`, `api-contracts-idempotency.md`)

```json
{
  "statusCode": 400,
  "code": "FIELD_VALIDATION_FAILED",
  "message": "The provided fields failed validation checks.",
  "details": {
    "email": ["Email address is invalid"],
    "slug": ["Slug must contain only lowercase letters and hyphens"]
  },
  "requestId": "req_01JABC123DEF456",
  "timestamp": "2026-11-11T12:00:00.000Z",
  "path": "/api/v1/admin/records"
}
```

Single resource:
```json
{ "data": { "id": "rec_01JABC", "title": "Universal Architecture", "slug": "universal-architecture", "version": 1 } }
```

Paginated collection (keyset/cursor):
```json
{
  "data": [{ "id": "rec_01JABC", "title": "First Item" }],
  "nextCursor": "eyJpZCI6InJlY18wMUpBQkMifQ"
}
```

Paginated collection (offset):
```json
{
  "data": [{ "id": "rec_01JABC", "title": "First Item" }],
  "pagination": { "page": 1, "pageSize": 25, "total": 100, "totalPages": 4 }
}
```

Async queued (HTTP 202):
```json
{ "data": { "jobId": "job_01JXYZ", "status": "PENDING" } }
```

## Unit of Work & Transactional Outbox (`db-transactions-outbox.md`)

```typescript
await repository.transaction(async (tx) => {
  await orderRepo.updateStatus(tx, orderId, 'PAID');
  await auditRepo.record(tx, auditEvent);
  await outboxRepo.insert(tx, outboxEvent);
});
```

```sql
BEGIN;
UPDATE orders SET status = 'PAID', version = version + 1
 WHERE id = 'ord_123' AND project_id = 'prj_123' AND version = 3;
INSERT INTO audit_logs (project_id, entity_type, entity_id, action) VALUES ('prj_123', 'order', 'ord_123', 'PAID');
INSERT INTO outbox_events (project_id, event_name, payload) VALUES ('prj_123', 'order.paid', '{"orderId":"ord_123"}');
COMMIT;
```

If the `UPDATE` changes 0 rows, roll back instead of writing the audit and outbox rows.

## Partial Unique Index for Soft Deletes (`db-migrations-lifecycle.md`)

```sql
CREATE UNIQUE INDEX idx_users_email_active ON users(email) WHERE deleted_at IS NULL;
```

## Blocked Address Ranges (`sec-ssrf-egress.md`)

| Kind | Ranges |
| :--- | :--- |
| Unspecified | `0.0.0.0/8`, `::` |
| Loopback | `127.0.0.0/8`, `::1` |
| Private (RFC 1918) | `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16` |
| Shared address space | `100.64.0.0/10` |
| IPv6 unique local | `fc00::/7` |
| Link-local, cloud metadata | `169.254.0.0/16`, `fe80::/10` |
| Multicast | `224.0.0.0/4`, `ff00::/8` |
| Special purpose | `192.0.0.0/24`, `198.18.0.0/15` |
| Reserved, broadcast | `240.0.0.0/4` |
| IPv4 inside IPv6: unwrap and check the inner address | `::ffff:0:0/96`, `64:ff9b::/96`, `64:ff9b:1::/48`, `2002::/16` |

## Set-Based PostgreSQL Patterns (`db-set-based-queries.md`)

Every query filters by the boundary column (`project_id` here) from verified auth context (`sec-boundary-isolation.md`).

Batch update with `unnest` and deterministic `ORDER BY id FOR UPDATE`:
```sql
UPDATE target_table AS t
   SET status = 'ACTIVE', version = t.version + 1, updated_at = CURRENT_TIMESTAMP
  FROM (SELECT id FROM target_table WHERE project_id = $1 AND id = ANY($2::uuid[]) ORDER BY id FOR UPDATE) AS locked
 WHERE t.id = locked.id;
```

CTE page-with-total:
```sql
WITH page AS MATERIALIZED (
  SELECT id, status, updated_at, row_number() OVER (ORDER BY id) AS position
    FROM target_table
   WHERE project_id = $1 AND deleted_at IS NULL
   ORDER BY id
   LIMIT $2 OFFSET $3
), counted AS (
  SELECT count(*)::int AS total FROM target_table WHERE project_id = $1 AND deleted_at IS NULL
)
SELECT page.id, page.status, page.updated_at, counted.total
  FROM counted LEFT JOIN page ON true
 ORDER BY page.position;
```

Correlated JSON aggregation:
```sql
SELECT o.*,
  COALESCE((
    SELECT json_agg(json_build_object('id', l.id, 'sku', l.sku, 'quantity', l.quantity))
    FROM order_lines l WHERE l.order_id = o.id AND l.project_id = o.project_id
  ), '[]'::json) AS lines
FROM orders o WHERE o.project_id = $1 AND o.id = $2;
```

Atomic before/after state capture (`UPDATE ... RETURNING`):
```sql
UPDATE target_table AS t
   SET status = $3, version = t.version + 1, updated_at = CURRENT_TIMESTAMP
  FROM (SELECT * FROM target_table WHERE project_id = $1 AND id = $2 FOR UPDATE) AS before
 WHERE t.id = before.id
RETURNING t.*, row_to_json(before.*) AS before_change, row_to_json(t.*) AS after_change;
```

Sparse multi-table reference check (`UNION ALL EXISTS`):
```sql
SELECT 0 AS position WHERE EXISTS (SELECT 1 FROM table_a WHERE project_id = $1 AND media_id = $2)
UNION ALL
SELECT 1 AS position WHERE EXISTS (SELECT 1 FROM table_b WHERE project_id = $1 AND media_id = $2);
```
