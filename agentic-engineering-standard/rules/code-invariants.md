---
title: Language-Agnostic Code Invariants
impact: CRITICAL
sections: "§13, §13.1, §13.2, §13.3, §13.4"
enforced_by: agent-standards check + cspell (flagWords, single words) + language typecheckers/linters + review (phrases)
---

## Language-Agnostic Code Invariants (§13)

### Zero Comments (§13.1)
- No `//`, `/* */`, JSDoc, or `#` comments in source or test files (only tool/license pragmas allowed by `agent-standards check`: `#!/usr/bin/env`, `/// <reference`, `//go:`, `// Code generated`, `# -*- coding`, `SPDX-License-Identifier`, `/*! @vite-ignore */`, `@__PURE__`, `@__NO_SIDE_EFFECTS__`, `@jsxImportSource`, `webpackChunkName`, `@vitest-environment`, and `--> statement-breakpoint`). Express intent through clear names and small functions.

### Absolute Type Safety (§13.2)
- Zero `any`, `@ts-ignore`, `@ts-expect-error`, double casts (`as unknown as T`), `: Function`, `: Object`, `: {}`, or `as never` in application code (and equivalents per `GATES.md`: Python `Any`/`cast`, Go `interface{}`/`any` in domain code (variadic `...any` required by drivers and loggers is allowed), Rust `unsafe`/`transmute`, Kotlin `!!`, C#/Dart `dynamic`).
- Narrow unknown inputs with runtime guards/validators (e.g. Zod/Valibot or type predicates).
- `as never` is allowed **only** in test files to stub third-party SDK types.

### Zero Suppression Directives (§13.3)
- Never silence lint/type tools per-line or per-file (`eslint-disable`, `biome-ignore`, `noqa`, `type: ignore`, `//nolint`, `@SuppressWarnings`, `#[allow(...)]`, etc. — full list in `agent-standards check` and `enforcement/GATES.md`). Fix the code or request a repo-wide config change.

### Structural Complexity & Function Size
- Keep functions focused and shallow: defaults enforced by `agent-standards check` are nesting depth `<= 4`, `<= 5` parameters, and `<= 800` lines per file (alongside linter complexity rules in `GATES.md`). A function over 80 lines is reported as a warning: split it when it does more than one job; a flat list of steps such as startup wiring may stay.

### Plain English Naming — Zero Jargon (§13.4)
- Use plain everyday words in code, DB identifiers, errors, and UI text.
- **Banned jargon:** `telemetry`, `control plane`, `mutation payload`, `holistic`, and `tenant` in text that people read (say what it is: `project`, `workspace`, `organisation`, `shop`).
- **Default, not law:** a project whose domain really uses one of these words (a monitoring product and `telemetry`) takes it out of its own `flagWords` and says so in `AGENTS.md`. So does one whose code says `tenant`: the word list cannot tell code from text, and the review then watches the text.
- **One word for one thing:** a business term has the same name in code, tables, API and screens, never `customer` here and `client` there (the words of an outside system stay in its adapter). A file name says what is inside, never only `misc` or `helpers`.
- **Banned migration tags:** `new`, `old`, `legacy`, `v2`, `core`, `enhanced`, `modern` used to contrast old vs. new implementations. `epoch`, `legacy` and `enterprise` are fine as the correct technical term (Unix epoch, a vendor's plan name); the review catches the rest. When a replacement completes, the surviving code takes the plain name.
- **Code-only exception:** `purge` (permanent delete) and `upsert` (create or update) are permitted in internal repository code, never in user-facing text.
