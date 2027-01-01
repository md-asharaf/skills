---
title: Module Anatomy and Exports
impact: HIGH
sections: "§3.1, §3.3, §3.4, §3.5"
enforced_by: dependency-cruiser / eslint-plugin-boundaries + review
---

## Module Anatomy & Boundary Hygiene (§3)

### Names and Places of Files (§3.1)
- **The name or the place of a file shows its kind** (`arch-file-roles`). The project chooses the names, writes them down once (such as in `AGENTS.md`) and uses them everywhere. Example in TypeScript: `orders.service.ts` and `orders.repository.ts` in the folder of the module, `dto/`, `utils/` and `jobs/` for the small kinds.
- **The checks use the same names.** A check that looks for `*.service.ts` finds nothing where services are named otherwise, and reports nothing. Set its paths to the project's names, and show on a bad example that it still refuses.
- **No folder for one file:** make a folder for controllers, services or repositories when the second file of that kind comes.

### DTO Boundary (§3.3)
- Controllers validate DTOs and map them to the module's own types before calling services.

### No Import/Export Aliasing (§3.4)
- Never alias imports or exports (`import { A as B }`, `export { A as B }`). Name symbols cleanly at their declaration. Exception: two packages that export the same name.

### Minimal Export Surface (§3.5)
- Keep symbols file-private by default; `export` only what another file actively imports. Never keep backward-compatibility aliases or speculative exports.
