---
title: Five Mandatory View Lifecycle States
impact: CRITICAL
sections: "§3, §3.1, §3.2, §3.3, §3.4, §3.5, §3.6"
enforced_by: 5-state component tests (Testing Library / Storybook / Flutter widget) + visual screenshot checks + review
---

## Five Mandatory View Lifecycle States (§3)

Every async data view, page, table, drawer, modal, and widget must explicitly handle all applicable lifecycle states (`Loading`, `Success`, `Empty`, `Pending`, `Error`):

| State | Trigger | Mandatory Behavior |
| :--- | :--- | :--- |
| **1. Loading** | Initial fetch / route change | Structured `<Skeleton>` matching final layout dimensions (zero CLS) |
| **2. Success** | Data resolves | Populated view using design-system primitives |
| **3. Empty** | Zero items / search results | Semantic icon + plain explanation + primary CTA (or clear-filters CTA) |
| **4. Pending** | Mutation in flight | Immediate (`<100ms`) loading state + disabled trigger to block double-submit |
| **5. Error** | Request or render failure | Plain human explanation (no raw JSON/codes) + actionable `[Retry]` |

- **Loading & Skeletons (§3.1):** Mirror target dimensions to prevent layout shift (CLS); never show blank screens, lonely full-page spinners, or fake placeholder text inside skeletons.
- **Pending & Optimistic Updates (§3.2):** Disable mutation triggers immediately while pending. Optimistic UI is allowed only for low-risk, reversible actions (toggles, list reordering, starring) — **never** for destructive deletes, payments, or auth/permission changes. Always snapshot pre-mutation state and automatically roll back on server failure, with a message that offers to try again.
- **Success Feedback & Cache Sync (§3.3):** Confirm mutations by the updated status or a short message that blocks nothing, and invalidate affected queries so badges/counts refresh immediately.
- **Empty States (§3.4):** Never render an empty table or blank collapsed card; include (1) semantic icon, (2) plain explanation, and (3) primary CTA or filter-reset action.
- **Resilient Error States & Boundaries (§3.5):** Wrap independent widgets/sections in Error Boundaries so one widget failure never crashes the shell; always show plain text + `[Retry]`. A failed load never looks like an empty list, "not found" or a zero, and typed text stays in the form when saving fails.
- **Lost Answers (§3.6):** When a change was sent and no clear answer came back (timeout, dropped connection, `502`/`504`), say that it is not known whether the change was made, never that it failed or worked. Read the current state again and show it. Offer to send the change again only when that cannot make it twice (the same `Idempotency-Key`). Keep the warning until the state is known; a later refused try does not remove it. Every result text claims only what the answer proves: queued is not sent, and sent is not delivered.
