---
title: Lockfile Discipline, Workspace Protocol, and Shared Configs
impact: HIGH
sections: "§3, §5"
enforced_by: "--frozen-lockfile / knip / depcheck / syncpack"
---

## Package Protocol & Shared Configs (§3, §5)

### Package Manager & Protocol (§3)
- **Single Lockfile Authority (§3.1):** Exactly one root lockfile (`pnpm-lock.yaml`, `yarn.lock`, `bun.lock`, etc.); no nested lockfiles; never hand-edit lockfiles.
- **Explicit Workspace Protocol (§3.2):** Internal deps use the form that the package manager has for the workspace (`"workspace:*"` in pnpm, Yarn and Bun, `"*"` in npm), never a fixed version or range.
- **Anti-Phantom Dependency Law (§3.3):** Every workspace declares every package it imports in its own manifest. In pnpm, enforce strict isolation in `pnpm-workspace.yaml` (`shamefullyHoist: false`, `strictPeerDependencies: true`); pnpm 11 reads only registry, auth and network settings from `.npmrc`.
- **Single Version Policy (§3.4):** Pin shared third-party libraries (`typescript`, `react`, `zod`, `eslint`, `vitest`) to one version across the monorepo via workspace `catalog:` or `syncpack`.

### Shared Configuration Architecture (§5)
- **Shared TypeScript Configs (§5.1):** Keep strict bases (`strict: true`, `noImplicitAny: true`, `exactOptionalPropertyTypes: true` — `base`, `node`, `react`) in one shared package; extend them rather than duplicating compiler flags.
- **Shared Linter & Formatter Presets (§5.2):** Share one linter/formatter preset monorepo-wide; packages must not override rules to relax shared standards.
