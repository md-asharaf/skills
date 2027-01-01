---
title: Task Pipelines, CI Caching, Docker Pruning, and Verification
impact: HIGH
sections: "§4, §6, §7"
enforced_by: "turbo / nx + scripts/gates.sh ci + --frozen-lockfile"
---

## Task Pipelines, Caching & Audit Gates (§4, §6, §7)

### Task Orchestration (§4)
- **Topological Dependencies (§4.1):** `build`, `typecheck`, and `test` depend on upstream builds (`"dependsOn": ["^build"]` in `turbo.json`), while `lint` and independent packages run in parallel (type-aware lint that reads built types also needs `^build`).
- **Explicit Cache Inputs & Outputs (§4.2):** Declare explicit `inputs` and `outputs` (`dist/**`, `.next/**`, `!.next/cache/**`) on cacheable tasks; start `inputs` from `$TURBO_DEFAULT$` so config files, `public/`, and other tracked files are never left out of the cache key; mark continuous tasks (`dev`, `watch`) with `"cache": false`, `"persistent": true`.
- **Env Var Hashing (§4.3):** Declare every build/test-affecting env var in `env` or `globalEnv` so stale cached outputs are never served.

### CI Caching & Container Pruning (§6)
- **Caching in CI (§6.1):** Keep the task cache between runs, so that a PR rebuilds only what it affects. A remote cache is worth it when machines repeat much of each other's work.
- **Docker Pruning (§6.2):** Use `turbo prune <app> --docker` (`out/json/` before `out/full/`) so images exclude unrelated workspaces and preserve install caches.

### Automated Monorepo Audit Checklist (§7)
Run workspace commands in `AGENTS.md` and `./scripts/gates.sh ci`. Verify: (1) zero phantom/undeclared imports, (2) zero cycles (`cycles = 0`), (3) no package imports an app, (4) tests isolated under `tests/` (`agentic-engineering-standard` §10.4), (5) root lockfile matches manifests (`--frozen-lockfile` / `--immutable` / `--locked` exits `0`).
