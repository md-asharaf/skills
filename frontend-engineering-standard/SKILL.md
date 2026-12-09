---
name: frontend-engineering-standard
description: UI component reuse, strict prop contracts, 5 view lifecycle states, design tokens, UX golden rules, plain language UI copy, WCAG 2.2 AA accessibility, screenshot proof, and UI tests.
---

# Frontend Engineering Standard

**Applies to:** Web and mobile UIs (React, Next.js, Vue, Svelte, Vite, React Native, Tailwind).
**Domain separation:** Agent workflow and shared code laws (§13) live in `agentic-engineering-standard`. Server rules: `backend-engineering-standard`. Monorepo: `universal-enterprise-monorepo`.

---

## 1. Design-System Primitives First

Use the project's shared UI primitives for interactive controls, forms, cards, badges, tables, dialogs, headings, and loaders. Keep native semantic HTML (`<main>`, `<nav>`, `<section>`, `<ul>`, `<header>`) for landmarks, lists, and layout structure; do not wrap semantic HTML unnecessarily, and use raw controls only when no design-system primitive exists.

| Raw HTML Pattern | Prefer Project Primitive | Standard Props |
| :--- | :--- | :--- |
| `<button>` | `<Button variant="primary">` | `variant`, `size`, `isLoading`, `icon` |
| `<input>` / `<select>` / `<textarea>` | `<Input>`, `<Select>`, `<Textarea>` | `label`, `error`, `helperText`, `options` |
| Inline pill / border box / `<table>` | `<Badge>`, `<Card>`, `<DataTable>` | `variant`, `columns`, `data`, `pagination` |
| `<h1>` / muted `<p>` / placeholder `<div>` | `<Heading>`, `<Text>`, `<Skeleton>` | `level`, `variant` |

### 1.1 Centralized A11y & Token Consistency
- Focus rings (`focus-visible`), keyboard handlers, `aria-disabled`, `aria-busy`, and built-in `isLoading`/`icon`/`error` states belong in shared primitives, not repeated Tailwind class strings in feature views.

### 1.2 Typed Variants (No Inline `className` Style Overrides)
- Select from the primitive's defined props (`variant`, `intent`/`tone`, `size`, `density`, `elevation`). Never override colors, borders, or paddings via ad-hoc `className` utilities on a primitive; if a new visual variant is needed, add it to the primitive itself with light/dark tokens.

### 1.3 Project Primitive Lookup
Follow the repository's `AGENTS.md` / directory `CLAUDE.md` component lookup table (e.g. `apps/web/CLAUDE.md`) for exact primitive paths before adding any new UI element.

---

## 2. Strict Component Prop Contracts

Never bypass primitive ergonomics with ad-hoc children:
- **Icons via prop:** `<Button icon={<TrashIcon />} variant="destructive">Delete</Button>` (never `<Button><TrashIcon /> Delete</Button>`).
- **Loading via prop:** `<Button isLoading={isSubmitting}>Save</Button>` (never inline conditional `<Spinner />` children).
- **Navigation via link primitive:** `<LinkButton href="/settings">` (never `<Link><Button>` or `<button>` inside `<a>`).
- **Icon-only accessibility:** Every icon-only button requires an explicit `aria-label`.

---

## 3. Five Mandatory View Lifecycle States

Every async data view, page, table, drawer, modal, and widget must explicitly handle all applicable lifecycle states (`Loading`, `Success`, `Empty`, `Pending`, `Error`):

| State | Trigger | Mandatory Behavior |
| :--- | :--- | :--- |
| **1. Loading** | Initial fetch / route change | Structured `<Skeleton>` matching final layout dimensions (zero CLS) |
| **2. Success** | Data resolves | Populated view using design-system primitives |
| **3. Empty** | Zero items / search results | Semantic icon + plain explanation + primary CTA (or clear-filters CTA) |
| **4. Pending** | Mutation in flight | Immediate (<100ms) `isLoading={true}` + disabled trigger to block double-submit |
| **5. Error** | Request or render failure | Plain human explanation (no raw JSON/codes) + actionable `[Retry]` |

### 3.1 Loading & Skeletons
- Mirror target dimensions to prevent layout shift (CLS); never show blank screens, lonely full-page spinners, or fake placeholder text inside skeletons.

### 3.2 Pending & Optimistic Updates
- Disable mutation triggers immediately while pending.
- Optimistic UI is allowed only for low-risk, reversible actions (toggles, list reordering, starring) — **never** for destructive deletes, payments, or auth/permission changes. Always snapshot pre-mutation state and automatically roll back with an actionable retry toast on server failure.

### 3.3 Success Feedback & Cache Sync
- Confirm mutations via non-intrusive Toast (concise, <= 2 lines) or updated status, and invalidate affected queries so badges/counts refresh immediately.

### 3.4 Empty States
- Never render an empty table or blank collapsed card; include (1) semantic icon, (2) plain explanation, and (3) primary CTA or filter-reset action.

### 3.5 Resilient Error States & Boundaries
- Wrap independent widgets/sections in Error Boundaries so one widget failure never crashes the shell; always show plain text + `[Retry]`.

---

## 4. Design Token Exclusivity

### 4.1 No Arbitrary Magic Visual Values
- Use semantic CSS/theme tokens (`globals.css` / theme config) exclusively.
- **Forbidden:** raw hex (`#1a2b3c`), hardcoded RGB/HSL, arbitrary Tailwind bracket values (`p-[13px]`, `w-[327px]`), or ad-hoc opacity hacks (`bg-white/40`) when semantic tokens exist. Add missing roles as light + dark variables in the central token file first.

---

## 5. UI/UX Golden Rules

### 5.1 Settings Live With What They Change
Edit an item's settings on that item's own view/settings tab; never scatter the same setting across two pages or make an overview dashboard the only editor.

### 5.2 Group by Dependency
Dependent sub-features live inside their parent feature (tabs/sub-panels), never as equal top-level nav peers.

### 5.3 Recognition Over Recall
Display human labels, never raw UUIDs, DB column names, or internal slugs; offer searchable pickers/selects instead of typed foreign keys.

### 5.4 One Primary Action per View
One solid primary CTA per view/card/modal; secondary actions use outline/ghost; destructive actions are visually separated, named by exact effect (*"Delete Project"*), and guarded by a confirmation dialog.

### 5.5 Say Each Fact Once
Avoid repeating headings/badges in adjacent descriptions; keep copy tight and scannable.

### 5.6 User Control & Error Prevention
Close modals/drawers on overlay click and `Escape`; warn on navigation with unsaved form changes; validate inline on blur/change; confirm irreversible actions.

### 5.7 One Name per Concept
Use one canonical label for each feature/object across nav, headings, buttons, breadcrumbs, toasts, and docs from shared constants.

### 5.8 Fewest Steps (Click Count)
Never add unnecessary intermediary pages or pickers; confirm destructive actions with dialogs rather than extra pre-step pages.

### 5.9 Consistent Patterns Across Views
Reuse identical card geometry, footer button placement (`[Reset]` left, `[Save]`/`[Review Changes]` right), field ordering, and state boundaries.

### 5.10 Help in Context (No Tooltip-Only Critical Info)
Place required format rules, warnings, and short field explanations inline via `helperText`; never hide essential instructions inside hover-only tooltips.

### 5.11 Responsive Integrity (`>= 320px`)
Render cleanly with zero clipping, overlap, or horizontal scroll down to `320px` width.

### 5.12 URL-As-State for Data Views
Mirror table/filter/sort/pagination state in URL query params (`?page=2&q=...&sort=...`) so links are shareable and Back/Forward works; omit default values (`page=1`, empty `q`).

### 5.13 Floating Bulk Action Bar
Keep headers clean; show a docked bottom selection bar when `>= 1` rows are selected (`"N items selected"`, batch actions, `[Deselect All]` / `Escape`).

---

## 6. Plain Human Language & Zero Developer Jargon

### 6.1 Plain Language Copy
Navigation, labels, empty states, helper text, and error messages must read cleanly to a non-technical user.

### 6.2 Developer Jargon Ban
- **Banned in user-facing UI text:** `UUID`, internal record `ID` (use *"Order #"*, *"Reference"*; standard domain labels like *"Tax ID"* are allowed when specified), `Slug` (use *"Web address"*), `Database`, `Entity`, `Null`, `Undefined`, `Payload`, `Mutation`, `Tenant`, `Control Plane`, `API endpoint`, `Failed to fetch`, `500 Internal Server Error`.

---

## 7. Accessibility (WCAG 2.2 AA) & Rendering

1. **Contrast:** `>= 4.5:1` for body text, `>= 3:1` for large text (18pt+) and UI controls.
2. **Non-color cues:** Pair error/status colors with icons or descriptive text.
3. **Keyboard:** Full `Tab` reachability, `Enter`/`Space` activation, and visible focus outlines.
4. **Touch targets:** At least `24x24px` (prefer `44x44px` on touch) with spacing.
5. **Landmarks:** Proper `<main>`, `<header>`, `<nav>`, `<aside>`, `<section>`, `<article>`.
6. **Server-first rendering:** In SSR/RSC frameworks (e.g. Next.js), default to Server Components and mark `"use client"` only for components using hooks, state, effects, or browser APIs.

---

## 8. Visual Verification Gate

Static checks do not prove layout or contrast. Visually inspect screenshots of changed views across:
1. **Viewports:** Desktop (`1280px+`) and mobile (`320px–375px`, zero horizontal overflow) when responsive layout is supported.
2. **Themes:** Supported color modes (light and dark when the application themes both).
3. **States:** Loading skeleton, populated success, empty, and error recovery states.

---

## 9. Frontend Testing

Test behaviors and accessible contracts, never CSS utility classes.

### 9.1 Five-State Component Test Contract
Automated component/screen tests verify all 5 states: loading (skeletons + disabled actions), success (expected data/variants), empty (heading + icon + CTA), pending (`isLoading` + double-submit disabled), and error (fallback/inline error + working `[Retry]`).

### 9.2 Accessible Role & Keyboard Testing
- Query via `getByRole` / `getByLabelText`, never CSS class selectors.
- Verify icon-only buttons have accessible names, modals/drawers dismiss on `Escape`, and forms submit on `Enter`.
