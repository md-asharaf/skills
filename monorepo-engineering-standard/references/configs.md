# Monorepo Configuration Examples (`monorepo-engineering-standard`)

Reference templates for pnpm + Turborepo monorepos. Adapt to your package manager or build runner.

## Workspace Protocol & Catalogs (`mono-package-protocol.md`)

`pnpm-workspace.yaml`:
```yaml
packages:
  - "apps/*"
  - "packages/*"

shamefullyHoist: false
strictPeerDependencies: true
autoInstallPeers: true

catalog:
  typescript: "^5.5.0"
  zod: "^3.23.0"
  react: "^18.3.1"
```

`apps/web/package.json`:
```json
{
  "dependencies": {
    "@repo/types": "workspace:*",
    "@repo/ui": "workspace:*",
    "react": "catalog:",
    "zod": "catalog:"
  }
}
```

## `turbo.json` (`mono-pipelines-ci.md`)

```json
{
  "$schema": "https://turbo.build/schema.json",
  "tasks": {
    "build": {
      "dependsOn": ["^build"],
      "inputs": ["$TURBO_DEFAULT$", ".env*"],
      "outputs": ["dist/**", ".next/**", "!.next/cache/**", "build/**"],
      "env": ["NODE_ENV", "API_BASE_URL"]
    },
    "typecheck": {
      "dependsOn": ["^build"],
      "inputs": ["$TURBO_DEFAULT$"]
    },
    "lint": {
      "inputs": ["$TURBO_DEFAULT$"]
    },
    "test": {
      "dependsOn": ["^build"],
      "inputs": ["$TURBO_DEFAULT$"],
      "env": ["NODE_ENV", "TEST_DATABASE_URL"]
    },
    "dev": {
      "cache": false,
      "persistent": true
    }
  }
}
```

List every variable the task reads in `env`; the names above are examples.

## Shared `tsconfig.json` (`mono-package-protocol.md`)

```json
{
  "extends": "@repo/config-typescript/node.json",
  "compilerOptions": { "outDir": "./dist" },
  "include": ["src/**/*"]
}
```

## Docker Pruning (`turbo prune`, `mono-pipelines-ci.md`)

```dockerfile
FROM node:22-alpine AS base
RUN corepack enable
WORKDIR /app

FROM base AS builder
COPY . .
RUN pnpm dlx turbo@2 prune api --docker

FROM base AS installer
COPY --from=builder /app/out/json/ .
RUN pnpm install --frozen-lockfile
COPY --from=builder /app/out/full/ .
RUN pnpm turbo run build --filter=api
```
