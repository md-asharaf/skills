## Logins, Keys & Signed Webhooks

Use what the framework or a proven library offers; never write your own cryptography.

### Logins, Keys & Stored Secrets (§9.4)
- **Passwords:** hash with Argon2id, at least 19 MiB memory, 2 iterations and 1 lane, and hash again at the next login after the settings were raised ([OWASP](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html)).
- **Values that are only compared** (session ids, API keys, links to reset a password or accept an invitation): random with at least 128 bits, stored only as a hash such as SHA-256, and shown once. Each can be revoked; links work once and expire.
- **Sessions:** the cookie is `HttpOnly`, `Secure` and `SameSite`, never in `localStorage`. A login or a change of rights gives a new session id. Logout, a new password and a blocked account end sessions on the server ([OWASP](https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html)).
- **Requests from other sites:** where a cookie is the login, every change checks where the request comes from (`Sec-Fetch-Site` with `Origin` as fallback, or the token of the framework). `SameSite` is only an extra guard, and `GET` changes nothing ([OWASP](https://cheatsheetseries.owasp.org/cheatsheets/Cross-Site_Request_Forgery_Prevention_Cheat_Sheet.html)). CORS with logins names each allowed origin, never `*` or whatever was sent.
- **Secrets that must be read again** (provider keys, webhook secrets): encrypted with a method that also detects changes (AES-256-GCM), the key outside the database and its version beside the value, so that a key can be replaced while the app runs ([OWASP](https://cheatsheetseries.owasp.org/cheatsheets/Cryptographic_Storage_Cheat_Sheet.html)). After saving, the API shows only whether one is set.

### Signed Webhooks (§9.5)
- **Received:** check the signature over the raw bytes of the body before parsing it, with a comparison in constant time. Where the provider signs a time, refuse messages older than about 5 minutes. Save the provider's event id under a unique constraint, so that a repeat changes nothing.
- **Sent:** sign id, time and body together (HMAC-SHA256) with a secret of its own for each receiver. While a secret is replaced, sign with both ([Standard Webhooks](https://github.com/standard-webhooks/standard-webhooks/blob/main/spec/standard-webhooks.md)). Addresses follow §9.2.
