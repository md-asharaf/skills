---
name: frontend-engineering-standard
description: UI component reuse, strict prop contracts, 5 view lifecycle states, design tokens, UX golden rules, plain language UI copy, WCAG 2.2 AA accessibility, screenshot proof, and UI tests.
---

# Frontend Engineering Standard

**Applies to:** Web and mobile UIs (React, Next.js, Vue, Svelte, Vite, React Native, Tailwind, Flutter).
**Shared laws:** Agent workflow and code invariants live in `agentic-engineering-standard`. Server: `backend-engineering-standard`. Monorepo: `monorepo-engineering-standard`.

## Rules (Read All of Them Before the First Edit)

All 7 files together are about 3,000 tokens: `rules/*.md`. The table says where each topic is.

| Matters most when you touch | File in `rules/` | Covers |
| :--- | :--- | :--- |
| Components, buttons, forms, tables, modals | `ui-primitives-props.md` | Shared primitives used through their own props, typed variants, `aria-label`, units of amounts and dates, no foreign HTML or secrets in the bundle |
| Styling, colours, spacing | `ui-design-tokens.md` | Semantic tokens only, no raw hex/RGB or arbitrary Tailwind values |
| Pages, async views, data tables, mutations, empty or error UI | `ui-five-view-states.md` | Loading, Success, Empty, Pending, Error; optimistic updates; lost and late answers |
| Pages, forms, settings, navigation, dialogs | `ui-ux-golden-rules.md` | Settings locality, one primary action, unsaved guard, URL as state |
| Any text people read | `ui-plain-copy.md` | Plain language, banned developer words |
| Layouts, responsive styling, SSR/RSC, navigation, contrast | `ui-a11y-rendering.md` | WCAG 2.2 AA, keyboard, focus and announced messages, touch targets, `>= 320px`, server-first rendering |
| UI tests, screenshots, UI review | `ui-visual-testing.md` | Viewports, themes, 5-state tests, role and keyboard queries, real user journeys |
