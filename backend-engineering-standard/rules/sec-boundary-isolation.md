## Customer Data Isolation & Mass-Assignment Protection

### Isolation at the Repository Boundary (§9.1)
- Every query over customer-owned data must filter by the domain boundary column (such as `project_id`, `workspace_id`, `organisation_id`) sourced from verified auth context, never untrusted body params.
- Foreign keys between customer-owned rows contain the customer's id, so that none can point at a row of another customer. Another guard is fine when a test proves it.

### Resource Non-Disclosure (`404` Over `403`, §4.4)
- If an authenticated caller requests a resource owned by another customer/workspace/project, return **`404 Not Found`** (never `403`) to prevent resource existence disclosure. Use `403` only when the caller belongs to the boundary but lacks permission.

### Who Checks the Right (§9.6)
- **Refused by default:** every route states who may call it, and one that states nothing is refused. A test walks over all routes ([OWASP](https://top10.owasp.org/2025/A01_2025-Broken_Access_Control)).
- The route guard or the use case that receives the request checks whether this person may do this to this object, before anything is returned or changed ([OWASP](https://api-security.owasp.org/editions/2023/en/0xa1-broken-object-level-authorization)). A module that it calls does not check the right again, but it filters by customer like every query (§9.1).
- A job has no session: the payload of a job for one customer names that customer. Where the right of a person must still hold when it runs, the payload names the person too, and the job checks that right again before it reads data for this person or changes anything.

### Personal Data (§9.7)
- The spec says how long personal data is kept, and a scheduled job deletes it in small batches. Deleting a person also covers files, search indexes, logs and providers, leaves only what the law says to keep, and is repeated after a restored backup.

### Mass-Assignment Protection (§9.3)
- Controllers explicitly map validated DTO fields to domain inputs; never pass raw request bodies to queries or allow generic updates to `id`, `createdAt`, `version`, `role`, or boundary IDs.
