## Accessibility, Responsive Layout & Rendering

### Responsive Integrity (`>= 320px`, §5.11)
- Render cleanly with zero clipping, overlap, or horizontal scroll down to `320px` width.

### Accessibility (WCAG 2.2 AA) & Rendering (§7)
1. **Contrast:** `>= 4.5:1` for body text, `>= 3:1` for large text (18pt+) and UI controls.
2. **Non-color cues:** Pair error/status colors with icons or descriptive text.
3. **Keyboard:** Full `Tab` reachability, `Enter`/`Space` activation, and visible focus outlines.
4. **Touch targets:** At least `24x24px` (prefer `44x44px` on touch) with spacing.
5. **Focus and messages:** a closed dialog gives the focus back to what opened it, and after a deletion the focus goes to the next sensible place. Messages that appear without a page change are announced to screen readers ([W3C](https://www.w3.org/WAI/WCAG22/Understanding/status-messages.html)).
6. **Landmarks:** Proper `<main>`, `<header>`, `<nav>`, `<aside>`, `<section>`, `<article>`.
7. **Server-first rendering:** In SSR/RSC frameworks (e.g. Next.js), default to Server Components and mark `"use client"` only for components using hooks, state, effects, or browser APIs.
