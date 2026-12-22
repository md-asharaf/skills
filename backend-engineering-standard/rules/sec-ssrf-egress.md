---
title: Structured Logging, PII Redaction, and SSRF Egress Filtering
impact: CRITICAL
sections: "§1.1, §9.2"
enforced_by: semgrep (ts-no-raw-fetch-of-supplied-url) + redaction tests + no-console / ruff T20 / forbidigo + review
---

## Structured Logging & SSRF Egress Isolation

### Structured Logging & PII Redaction (§1.1)
- Zero `console.log`, `console.warn`, or `console.error` in committed code.
- Use one structured JSON logger (e.g. Pino, Winston, Zerolog) consistently across every runtime process (HTTP servers, background workers, job runners, cron processes) with automatic redaction of passwords, auth/refresh tokens, session cookies/IDs, API keys, storage/signing secrets, and PII.
- Emit structured metadata fields (`requestId`, boundary ID, `jobId`, `deliveryId`, `errorCode`, `err`) rather than interpolating IDs into prose log messages, so log pipelines can filter and aggregate reliably.

### SSRF DNS Egress Filtering (§9.2)
- Allow only `http`/`https`. Resolve external URLs/webhooks before opening sockets and reject the request if any resolved address is blocked.
- **Connect to the checked IP:** Open the socket to the exact address that passed (keep the original hostname for `Host` and TLS verification); a second DNS lookup lets DNS rebinding swap in a private address.
- **Redirects:** Disable them, or repeat the full check on every hop.
- **Blocked ranges:** Prefer allowing only public global unicast addresses. At minimum block unspecified (`0.0.0.0/8`, `::`), loopback (`127.0.0.0/8`, `::1`), RFC 1918 private, shared address space (`100.64.0.0/10`), IPv6 unique local (`fc00::/7`), link-local / cloud metadata (`169.254.0.0/16`, `fe80::/10`), multicast (`224.0.0.0/4`, `ff00::/8`), special-purpose (`192.0.0.0/24`, `198.18.0.0/15`), and reserved/broadcast (`240.0.0.0/4`). Unwrap IPv4-mapped (`::ffff:0:0/96`), NAT64 (`64:ff9b::/96`, `64:ff9b:1::/48`), and 6to4 (`2002::/16`) addresses and check the inner IPv4 address.
