---
title: UI/UX Golden Rules
impact: HIGH
sections: "§5.1, §5.2, §5.3, §5.4, §5.5, §5.6, §5.7, §5.8, §5.9, §5.10, §5.12, §5.13"
enforced_by: review
---

## UI/UX Golden Rules (§5)

- **Settings Live With What They Change (§5.1):** Edit an item's settings on that item's own view/settings tab; never scatter the same setting across two pages or make an overview dashboard the only editor.
- **Group by Dependency (§5.2):** Dependent sub-features live inside their parent feature (tabs/sub-panels), never as equal top-level nav peers.
- **Recognition Over Recall (§5.3):** Display human labels, never raw UUIDs, DB column names, or internal slugs; offer searchable pickers/selects instead of typed foreign keys.
- **One Primary Action per View (§5.4):** One solid primary CTA per view/card/modal; secondary actions use outline/ghost; destructive actions are visually separated, named by exact effect (*"Delete Project"*), and guarded by a confirmation dialog.
- **Say Each Fact Once (§5.5):** Avoid repeating headings/badges in adjacent descriptions; keep copy tight and scannable.
- **User Control & Error Prevention (§5.6):** Close modals/drawers on overlay click and `Escape`; warn on navigation with unsaved form changes; validate inline on blur/change; confirm irreversible actions.
- **One Name per Concept (§5.7):** Use one canonical label for each feature/object across nav, headings, buttons, breadcrumbs, toasts, and docs from shared constants.
- **Fewest Steps (§5.8):** Never add unnecessary intermediary pages or pickers; confirm destructive actions with dialogs rather than extra pre-step pages.
- **Consistent Patterns Across Views (§5.9):** Reuse identical card geometry, footer button placement (`[Reset]` left, `[Save]`/`[Review Changes]` right), field ordering, and state boundaries.
- **Help in Context (§5.10):** Place required format rules, warnings, and short field explanations inline via `helperText`; never hide essential instructions inside hover-only tooltips.
- **URL-As-State for Data Views (§5.12):** Mirror table/filter/sort/pagination state in URL query params (`?page=2&q=...&sort=...`) so links are shareable and Back/Forward works; omit default values (`page=1`, empty `q`).
- **Floating Bulk Action Bar (§5.13):** Keep headers clean; show a docked bottom selection bar when `>= 1` rows are selected (`"N items selected"`, batch actions, `[Deselect All]` / `Escape`).
