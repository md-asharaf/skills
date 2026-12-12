# Monorepo Configuration Examples (`monorepo-engineering-standard`)

Reference templates for pnpm + Turborepo monorepos. Adapt to your package manager or build runner.

## Workspace Protocol & Catalogs (`mono-package-protocol.md`)

`.npmrc`:
```ini
shamefully-hoist=false
strict-peer-dependencies=true
auto-install-peers=true
```

`pnpm-workspace.yaml`:
```yaml
packages:
  - "apps/*"
  - "packages/*"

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
      "inputs": ["src/**", "package.json", "tsconfig.json"],
      "outputs": ["dist/**", ".next/**", "!.next/cache/**", "build/**"]
    },
    "typecheck": {
      "dependsOn": ["^build"],
      "inputs": ["src/**", "tests/**", "tsconfig*.json"]
    },
    "lint": {
      "dependsOn": ["^build"],
      "inputs": ["src/**", "tests/**", "eslint.config.*", ".eslintrc*", "biome.json", "biome.jsonc"]
    },
    "test": {
      "dependsOn": ["^build"],
      "inputs": ["src/**", "tests/**"]
    },
    "dev": {
      "cache": false,
      "persistent": true
    }
  }
}
```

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
FROM node:22-alpine AS installer
WORKDIR /app
COPY --from=builder /app/out/json/ .
RUN pnpm install --frozen-lockfile
COPY --from=builder /app/out/full/ .
RUN pnpm turbo run build --filter=api
```
