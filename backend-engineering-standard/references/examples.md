# Backend Reference Examples (`backend-engineering-standard`)

Reference wire envelopes, unit-of-work, outbox, and PostgreSQL set-based query patterns.

## Error & Response Envelopes (`api-domain-exceptions.md`, `api-contracts-idempotency.md`)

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
UPDATE orders SET status = 'PAID' WHERE id = 'ord_123';
INSERT INTO audit_logs (entity_type, entity_id, action) VALUES ('order', 'ord_123', 'PAID');
INSERT INTO outbox_events (event_name, payload) VALUES ('order.paid', '{"orderId":"ord_123"}');
COMMIT;
```

## Partial Unique Index for Soft Deletes (`db-migrations-lifecycle.md`)

```sql
CREATE UNIQUE INDEX idx_users_email_active ON users(email) WHERE deleted_at IS NULL;
```

## Set-Based PostgreSQL Patterns (`db-set-based-queries.md`)

Batch update with `unnest` and deterministic `ORDER BY id FOR UPDATE`:
```sql
UPDATE target_table AS t
   SET status = 'ACTIVE', version = t.version + 1, updated_at = CURRENT_TIMESTAMP
  FROM (SELECT id FROM target_table WHERE id = ANY($1::uuid[]) ORDER BY id FOR UPDATE) AS locked
 WHERE t.id = locked.id;
```

CTE page-with-total:
```sql
WITH __page AS MATERIALIZED (
  SELECT id, status, updated_at, row_number() OVER (ORDER BY id) AS __position
    FROM target_table
   WHERE deleted_at IS NULL
   ORDER BY id
   LIMIT $1 OFFSET $2
), __page_count AS (
  SELECT count(*)::int AS total FROM target_table WHERE deleted_at IS NULL
)
SELECT __page.id, __page.status, __page.updated_at, __page_count.total
  FROM __page_count LEFT JOIN __page ON true
 ORDER BY __page.__position;
```

Correlated JSON aggregation:
```sql
SELECT o.*,
  COALESCE((
    SELECT json_agg(json_build_object('id', l.id, 'sku', l.sku, 'quantity', l.quantity))
    FROM order_lines l WHERE l.order_id = o.id
  ), '[]'::json) AS lines
FROM orders o WHERE o.id = $1;
```

Atomic before/after state capture (`UPDATE ... RETURNING`):
```sql
UPDATE target_table AS t
   SET status = $2, version = t.version + 1, updated_at = CURRENT_TIMESTAMP
  FROM (SELECT * FROM target_table WHERE id = $1 FOR UPDATE) AS before
 WHERE t.id = before.id
RETURNING t.*, row_to_json(before.*) AS __before, row_to_json(t.*) AS __after;
```

Sparse multi-table reference check (`UNION ALL EXISTS`):
```sql
SELECT 0 AS position WHERE EXISTS (SELECT 1 FROM table_a WHERE media_id = $1)
UNION ALL
SELECT 1 AS position WHERE EXISTS (SELECT 1 FROM table_b WHERE media_id = $1);
```
