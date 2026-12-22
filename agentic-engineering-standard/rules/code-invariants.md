---
title: Language-Agnostic Code Invariants
impact: CRITICAL
sections: "§13, §13.1, §13.2, §13.3, §13.4"
enforced_by: check-rules.py + cspell (flagWords, single words) + language typecheckers/linters + review (phrases)
---

## Language-Agnostic Code Invariants (§13)

### Zero Comments (§13.1)
- No `//`, `/* */`, JSDoc, or `#` comments in source or test files (only tool/license pragmas allowed by `check-rules.py`: `#!/usr/bin/env`, `/// <reference`, `//go:`, `// Code generated`, `# -*- coding`, `SPDX-License-Identifier`, `/*! @vite-ignore */`, `@__PURE__`, `@__NO_SIDE_EFFECTS__`, `@jsxImportSource`, `webpackChunkName`, `@vitest-environment`, and `--> statement-breakpoint`). Express intent through clear names and small functions.

### Absolute Type Safety (§13.2)
- Zero `any`, `@ts-ignore`, `@ts-expect-error`, double casts (`as unknown as T`), `: Function`, `: Object`, `: {}`, or `as never` in application code (and equivalents per `GATES.md`: Python `Any`/`cast`, Go `interface{}`/`any` in domain code (variadic `...any` required by drivers and loggers is allowed), Rust `unsafe`/`transmute`, Kotlin `!!`, C#/Dart `dynamic`).
- Narrow unknown inputs with runtime guards/validators (e.g. Zod/Valibot or type predicates).
- `as never` is allowed **only** in test files to stub third-party SDK types.

### Zero Suppression Directives (§13.3)
- Never silence lint/type tools per-line or per-file (`eslint-disable`, `biome-ignore`, `noqa`, `type: ignore`, `//nolint`, `@SuppressWarnings`, `#[allow(...)]`, etc. — full list in `scripts/check-rules.py` and `enforcement/GATES.md`). Fix the code or request a repo-wide config change.

### Structural Complexity & Function Size
- Keep functions focused and shallow: defaults enforced by `check-rules.py` are `<= 80` lines per function, nesting depth `<= 4`, `<= 5` parameters, and `<= 800` lines per file (alongside linter complexity rules in `GATES.md`).

### Plain English Naming — Zero Jargon (§13.4)
- Use plain everyday words in code, DB identifiers, errors, and UI text.
- **Banned jargon:** `telemetry`, `control plane`, `mutation payload`, `holistic`, `enterprise`, `seal`, `epoch`, and `tenant` in code/DB/UI copy (name the real domain boundary: `project`, `workspace`, `organisation`, `shop`; "tenant" appears only in standards docs to name the concept).
- **Banned migration tags:** `new`, `old`, `legacy`, `v2`, `core`, `enhanced`, `modern` used to contrast old vs. new implementations. When a replacement completes, the surviving code takes the plain name.
- **Code-only exception:** `purge` (permanent delete) and `upsert` (create or update) are permitted in internal repository code, never in user-facing text.
