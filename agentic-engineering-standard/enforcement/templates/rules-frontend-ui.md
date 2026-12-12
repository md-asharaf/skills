---
trigger: glob
globs: "**/*.tsx,**/*.jsx,**/*.vue,**/*.svelte,**/*.astro,**/*.css,**/*.scss"
---
Frontend UI & accessibility rules (see `.skills/frontend-engineering-standard/rules/ui-*.md`):
- Use shared design-system primitives (`Button`, `Input`, `Select`, `Card`, `DataTable`, `Badge`, `Skeleton`) and strict props (`icon`, `isLoading`, `LinkButton`, `aria-label`), never inline `className` overrides.
- Use semantic theme tokens only; zero raw hex/RGB or Tailwind arbitrary bracket values (`p-[...]`).
- Cover all 5 lifecycle states (`Loading`, `Success`, `Empty`, `Pending`, `Error`) with Error Boundaries and `<100ms` double-submit disable.
- Plain user-facing copy (ban `UUID`, `Slug`, `Database`, `Tenant`, `500 Internal Server Error`), `>= 320px` responsive, WCAG 2.2 AA contrast/keyboard, and screenshot + role-query tests.
