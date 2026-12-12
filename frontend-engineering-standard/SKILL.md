---
name: frontend-engineering-standard
description: UI component reuse, strict prop contracts, 5 view lifecycle states, design tokens, UX golden rules, plain language UI copy, WCAG 2.2 AA accessibility, screenshot proof, and UI tests.
---

# Frontend Engineering Standard

**Applies to:** Web and mobile UIs (React, Next.js, Vue, Svelte, Vite, React Native, Tailwind, Flutter).
**Shared laws:** Agent workflow and shared code invariants (§13) live in `agentic-engineering-standard`. Server: `backend-engineering-standard`. Monorepo: `universal-enterprise-monorepo`.

## When to Apply (Read Matching Rules Before Editing)

| Task / File Kind | Read These Atomic Rule Files First |
| :--- | :--- |
| Components, buttons, forms, tables, modals, styling | `ui-primitives-props`, `ui-design-tokens` |
| Pages, async views, data tables, mutations, empty/error UI | `ui-five-view-states`, `ui-ux-golden-rules`, `ui-plain-copy` |
| Layouts, responsive styling, SSR/RSC, navigation, contrast | `ui-a11y-rendering` |
| Component tests, Playwright/golden checks, UI review | `ui-visual-testing` |

## Rule Catalog by Priority

### 1. Design System, Tokens & Accessibility (`CRITICAL`)
- `rules/ui-primitives-props.md` — Shared primitives over raw HTML controls, centralized a11y, typed variants (no inline `className` overrides), strict prop contracts (`icon`, `isLoading`, `LinkButton`, `aria-label`)
- `rules/ui-design-tokens.md` — Semantic CSS/theme tokens only, zero raw hex/RGB or Tailwind arbitrary bracket values
- `rules/ui-five-view-states.md` — Mandatory `Loading` (`Skeleton`, zero CLS), `Success`, `Empty`, `Pending` (`<100ms`, safe optimistic rules), `Error` (plain text + `[Retry]`, Error Boundaries)
- `rules/ui-a11y-rendering.md` — WCAG 2.2 AA contrast (`4.5:1` / `3:1`), non-color cues, keyboard nav, touch targets, landmarks, server-first RSC, `>= 320px` responsive integrity

### 2. UX & Copy (`HIGH`)
- `rules/ui-ux-golden-rules.md` — Settings locality, grouping by dependency, recognition over recall, 1 primary CTA, escape/unsaved guard, canonical names, inline help, URL-as-state, floating bulk bar
- `rules/ui-plain-copy.md` — Plain human language and banned developer jargon (`UUID`, `Slug`, `Database`, `Tenant`, `500 Internal Server Error`)

### 3. Visual & Automated Verification (`HIGH`)
- `rules/ui-visual-testing.md` — Desktop/mobile + light/dark + state screenshots, 5-state component tests, `getByRole`/`getByLabelText` keyboard assertions
