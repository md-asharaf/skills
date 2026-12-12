---
title: Boundary Data Isolation and Mass-Assignment Protection
impact: CRITICAL
sections: "§4.4, §9.1, §9.3"
enforced_by: cross-customer isolation integration tests + review
---

## Customer Data Isolation & Mass-Assignment Protection

### Isolation at the Repository Boundary (§9.1)
- Every query over customer-owned data must filter by the domain boundary column (`project_id`, `workspace_id`, `organisation_id` — never `tenant_id`) sourced from verified auth context, never untrusted body params.

### Resource Non-Disclosure (`404` Over `403`, §4.4)
- If an authenticated caller requests a resource owned by another customer/workspace/project, return **`404 Not Found`** (never `403`) to prevent resource existence disclosure. Use `403` only when the caller belongs to the boundary but lacks permission.

### Mass-Assignment Protection (§9.3)
- Controllers explicitly map validated DTO fields to domain inputs; never pass raw request bodies to queries or allow generic updates to `id`, `createdAt`, `version`, `role`, or boundary IDs.
