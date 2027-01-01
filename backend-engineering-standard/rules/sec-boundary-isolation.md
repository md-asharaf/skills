---
title: Boundary Data Isolation, Rights, and Mass-Assignment Protection
impact: CRITICAL
sections: "§4.4, §9.1, §9.3, §9.6"
enforced_by: cross-customer isolation integration tests + review
---

## Customer Data Isolation & Mass-Assignment Protection

### Isolation at the Repository Boundary (§9.1)
- Every query over customer-owned data must filter by the domain boundary column (such as `project_id`, `workspace_id`, `organisation_id`) sourced from verified auth context, never untrusted body params.

### Resource Non-Disclosure (`404` Over `403`, §4.4)
- If an authenticated caller requests a resource owned by another customer/workspace/project, return **`404 Not Found`** (never `403`) to prevent resource existence disclosure. Use `403` only when the caller belongs to the boundary but lacks permission.

### Who Checks the Right (§9.6)
- The route guard or the use case that receives the request checks whether this person may do this to this object, before anything is returned or changed ([OWASP](https://api-security.owasp.org/editions/2023/en/0xa1-broken-object-level-authorization)). A module that it calls does not check the right again, but it filters by customer like every query (§9.1).
- A job has no session: the payload of a job for one customer names that customer. Where the right of a person must still hold when it runs, the payload names the person too, and the job checks that right again before it changes anything.

### Mass-Assignment Protection (§9.3)
- Controllers explicitly map validated DTO fields to domain inputs; never pass raw request bodies to queries or allow generic updates to `id`, `createdAt`, `version`, `role`, or boundary IDs.
