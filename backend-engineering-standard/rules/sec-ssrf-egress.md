---
title: Structured Logging, PII Redaction, and SSRF Egress Filtering
impact: CRITICAL
sections: "§1.1, §9.2"
enforced_by: redaction tests + no-console / ruff T20 / forbidigo + review
---

## Structured Logging & SSRF Egress Isolation

### Structured Logging & PII Redaction (§1.1)
- Zero `console.log`, `console.warn`, or `console.error` in committed code.
- Use a structured JSON logger (e.g. Pino, Winston, Zerolog) with automatic redaction of passwords, auth/refresh tokens, session cookies/IDs, API keys, card details, and PII.

### SSRF DNS Egress Filtering (§9.2)
- Resolve and validate external URLs/webhooks before opening sockets: block IPv4/IPv6 loopback (`127.0.0.0/8`, `::1`), RFC 1918 private ranges, link-local / cloud metadata (`169.254.169.254`, `fe80::/10`), and multicast/broadcast.
