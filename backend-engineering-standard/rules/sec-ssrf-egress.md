## Structured Logging, Outside Input & SSRF Egress Isolation

### Structured Logging & PII Redaction (§1.1)
- Zero `console.log`, `console.warn`, or `console.error` in committed code.
- Use one structured JSON logger (e.g. Pino, Winston, Zerolog) consistently across every runtime process (HTTP servers, background workers, job runners, cron processes) with automatic redaction of passwords, auth/refresh tokens, session cookies/IDs, API keys, storage/signing secrets, and PII.
- Emit structured metadata fields (`requestId`, boundary ID, `jobId`, `deliveryId`, `errorCode`, `err`) rather than interpolating IDs into prose log messages, so log pipelines can filter and aggregate reliably.

### Input That Becomes Code (§9.8)
- A value from outside never becomes part of a shell command or template. Use a library instead of a command, else pass arguments as a list without a shell ([OWASP](https://cheatsheetseries.owasp.org/cheatsheets/OS_Command_Injection_Defense_Cheat_Sheet.html)). Find files by an id; where a name is needed, resolve the path and check that it is still inside its folder.

### SSRF DNS Egress Filtering (§9.2)
- Allow only `http`/`https`. Resolve external URLs/webhooks before opening sockets and reject the request if any resolved address is blocked.
- **Connect to the checked IP:** Open the socket to the exact address that passed (keep the original hostname for `Host` and TLS verification); a second DNS lookup lets DNS rebinding swap in a private address.
- **Redirects:** Disable them, or repeat the full check on every hop.
- **Blocked ranges:** Prefer allowing only public global unicast addresses. At minimum block every range of the list in [../references/examples.md](../references/examples.md), among them loopback, private, link-local and cloud metadata addresses, and check the IPv4 address inside an IPv6 one.
