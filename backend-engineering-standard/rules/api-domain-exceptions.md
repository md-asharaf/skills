---
title: Typed Errors and Error Answers
impact: HIGH
sections: "§4.1, §4.2, §4.3, §4.5, §4.6"
enforced_by: semgrep (ts-no-generic-error-throw-in-service) + contract tests + review
---

## Error Architecture & Contracts (§4)

### Typed Errors (§4.1)
- Domain services never throw or return raw strings, generic errors or the HTTP exceptions of a framework. They use the project's own error types, and one place turns these into HTTP answers.
- **Usual statuses:** `400` malformed request, `401` no valid login, `403` a member without the right, `404` missing or owned by another customer (§4.4), `409` duplicate, outdated version or the same request still running, `410` gone for good, `413` too large, `422` well formed but refused by a rule, `429` too many requests, `500` our own fault, `502` a provider failed, `503` overloaded or stopping.

### Stable Error Codes (§4.2)
- Every error carries a code from one catalogue, and a code always has the same HTTP status. Clients decide by the code, never by the message.

### One Shape for Errors (§4.3)
- Every error answer of an API has the same shape: the code, a message for people, the request id and, for refused input, the fields. An API that has no shape yet may take the standard one ([RFC 9457](https://www.rfc-editor.org/rfc/rfc9457), with the code as an extra field) or the example in [../references/examples.md](../references/examples.md).

### Internal Query & Stack Redaction (§4.5)
- Never expose SQL queries, table/column names, credentials, file paths, or stack traces in HTTP responses. Log full context internally with `requestId` and return a general error without details.

### No False Success (§4.6)
- Answer success only when the requested change took effect; queued work answers as queued (`api-contracts-idempotency` §5.1), and its failure is visible later. A safe repeat (the same `PUT`, `DELETE` or `Idempotency-Key`) counts as success.
- Refuse unknown or unusable values from API clients by name instead of ignoring them. Webhook receivers instead acknowledge and log verified events and fields they do not handle, so that the provider does not keep retrying.
