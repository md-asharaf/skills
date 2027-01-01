---
title: Visual Screenshot Verification and Frontend Testing Contracts
impact: HIGH
sections: "§8, §9, §9.1, §9.2, §9.3"
enforced_by: Playwright / Flutter golden tests + Testing Library role/keyboard tests + agent-standards check (--require-tests)
---

## Visual Verification & Frontend Testing

### Visual Verification Gate (§8)
Static checks do not prove layout or contrast. Visually inspect screenshots of changed views across:
1. **Viewports:** Desktop (`1280px+`) and mobile (`320px–375px`, zero horizontal overflow) when responsive layout is supported.
2. **Themes:** Supported color modes (light and dark when the application themes both).
3. **States:** Loading skeleton, populated success, empty, and error recovery states.

### Frontend Testing (§9)
Test behaviors and accessible contracts, never CSS utility classes.
- **Five-State Component Test Contract (§9.1):** Automated component/screen tests verify all 5 states: loading (skeletons + disabled actions), success (expected data/variants), empty (heading + icon + CTA), pending (loading state + double-submit disabled), and error (fallback/inline error + working `[Retry]`).
- **Accessible Role & Keyboard Testing (§9.2):** Query via `getByRole` / `getByLabelText`, never CSS class selectors. Verify icon-only buttons have accessible names, modals/drawers dismiss on `Escape`, and forms submit on `Enter`.
- **Real User Journeys (§9.3):** Every new action, and every changed one that saves or sends something, has one end-to-end test (browser or device) that presses the real control and checks the visible result, plus the request and the state after a reload where they exist. Cover each place that offers the action, such as a list and a detail page. Without an end-to-end tool in the project, do this run by hand, report it as the proof, and propose the tool (`agentic-engineering-standard` §5.1).
