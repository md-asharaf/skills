## Design-System Primitives & Strict Prop Contracts

### Design-System Primitives First (§1)
Use the project's shared UI primitives for interactive controls, forms, cards, badges, tables, dialogs, headings, and loaders. Keep native semantic HTML (`<main>`, `<nav>`, `<section>`, `<ul>`, `<header>`) for landmarks, lists, and layout structure; use raw controls only when no design-system primitive exists.

Examples; the names and props of the project's own primitives count:

| Raw HTML Pattern | Prefer Project Primitive | Props |
| :--- | :--- | :--- |
| `<button>` | `<Button variant="primary">` | `variant`, `size`, `isLoading`, `icon` |
| `<input>` / `<select>` / `<textarea>` | `<Input>`, `<Select>`, `<Textarea>` | `label`, `error`, `helperText`, `options` |
| Inline pill / border box / `<table>` | `<Badge>`, `<Card>`, `<DataTable>` | `variant`, `columns`, `data`, `pagination` |
| `<h1>` / muted `<p>` / placeholder `<div>` | `<Heading>`, `<Text>`, `<Skeleton>` | `level`, `variant` |

- **Centralized A11y & Token Consistency (§1.1):** Focus rings (`focus-visible`), keyboard handlers, `aria-disabled`, `aria-busy`, and built-in `isLoading`/`icon`/`error` states belong in shared primitives, not repeated Tailwind class strings in feature views.
- **Typed Variants — No Inline `className` Style Overrides (§1.2):** Select from the primitive's defined props (`variant`, `intent`/`tone`, `size`, `density`, `elevation`). Never override colors, borders, or paddings via ad-hoc `className` utilities on a primitive; add needed variants to the primitive itself with light/dark tokens.
- **Project Primitive Lookup (§1.3):** Follow the repository's `AGENTS.md` / directory `CLAUDE.md` component lookup table (e.g. `apps/web/CLAUDE.md`) before adding any UI element.

### Strict Component Prop Contracts (§2)
- **Through its own props:** set the icon, loading state and variant of a primitive in the way it offers (such as `<Button icon={<TrashIcon />} isLoading={isDeleting}>`), never build them by hand beside or inside it.
- **Navigation is a link:** use the link primitive (such as `<LinkButton href="/settings">`), never a button inside a link or a link inside a button.
- **Amounts and dates:** a field reads and shows the same unit, currency and time zone as the text around it (`backend-engineering-standard` §5.9).
- **Icon-only accessibility:** Every icon-only button requires an explicit `aria-label`.

### Safe Browser Code (§2.1)
- **No foreign HTML:** text from people or providers is shown as text. Formatted text is cleaned with a maintained sanitizer right before it is shown and not changed after that ([OWASP](https://cheatsheetseries.owasp.org/cheatsheets/Cross_Site_Scripting_Prevention_Cheat_Sheet.html)); nothing else goes into `dangerouslySetInnerHTML`, `v-html` or `innerHTML`.
- **No secrets:** anyone can read what a browser or app bundle contains, also settings such as `VITE_*` and `NEXT_PUBLIC_*` ([Vite](https://vite.dev/guide/env-and-mode)).
