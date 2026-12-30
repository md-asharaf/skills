---
title: Typed Domain Exceptions and Error Envelopes
impact: HIGH
sections: "§4.1, §4.2, §4.3, §4.5, §4.6"
enforced_by: semgrep (ts-no-generic-error-throw-in-service) + contract tests + review
---

## Error Architecture & Contracts (§4)

Never throw raw strings, generic `Error(...)`, or framework HTTP exceptions from domain services.

### Base `DomainException` (13 HTTP Subclasses) + `ConfigurationError` (§4.1)
| Class | HTTP | When to Use |
| :--- | :---: | :--- |
| `BadRequestDomainException` | 400 | Malformed semantics, illegal query/params |
| `UnauthorizedDomainException` | 401 | Missing, invalid, or expired auth credentials/session |
| `ForbiddenDomainException` | 403 | Authenticated workspace/project member lacks role permission |
| `NotFoundDomainException` | 404 | Missing resource, or cross-customer non-disclosure (§4.4) |
| `ConflictDomainException` | 409 | Unique conflict, OCC version mismatch, in-flight idempotency, full slot |
| `GoneDomainException` | 410 | Permanently purged or expired resource |
| `PayloadTooLargeDomainException` | 413 | Body, field, or bulk item cap exceeded |
| `ValidationDomainException` | 422 | Syntactically valid input fails domain constraints |
| `TooManyRequestsDomainException` | 429 | Rate limit exceeded |
| `InternalDomainException` | 500 | Unexpected server failure (sanitized for client) |
| `InvariantViolationException` | 500 | Assertion failure (client message strictly redacted) |
| `BadGatewayDomainException` | 502 | Upstream provider failure or open circuit breaker |
| `ServiceUnavailableDomainException` | 503 | Pool exhausted, worker saturated, or draining |
| `ConfigurationError` | Boot | Missing/invalid startup config (halts process boot) |

### Stable Error Codes (1:1 HTTP Status, §4.2)
- Every exception carries an uppercase code from `ERROR_CODES` mapped 1:1 to a single HTTP status. Clients branch strictly on `code`, never `message`.

### Uniform JSON Error Envelope (§4.3)
Return `{ statusCode, code, message, details?, requestId, timestamp, path }` on every error response (example in [../references/examples.md](../references/examples.md)).

### Internal Query & Stack Redaction (§4.5)
- Never expose SQL queries, table/column names, credentials, file paths, or stack traces in HTTP responses. Log full context internally with `requestId` and return a sanitized `INTERNAL_SERVER_ERROR` envelope.

### No False Success (§4.6)
- Answer success only when the requested change took effect; queued work answers as queued (`api-contracts-idempotency` §5.1), and its failure is visible later. A safe repeat (the same `PUT`, `DELETE` or `Idempotency-Key`) counts as success.
- Refuse unknown or unusable values from API clients by name instead of ignoring them. Webhook receivers instead acknowledge and log verified events and fields they do not handle, so that the provider does not keep retrying.
