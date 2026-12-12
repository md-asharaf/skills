---
title: Module Anatomy and Boundary Hygiene
impact: HIGH
sections: "§3.1, §3.2, §3.3, §3.4, §3.5"
enforced_by: dependency-cruiser / eslint-plugin-boundaries + review
---

## Module Anatomy & Boundary Hygiene (§3)

### Single-File vs. Layer Folder Rule (§3.1)
- Allowed module root files: `index.ts`, `<module>.{module,controller,service,repository,interface,ports,errors,constants}.ts`. DTOs live in `dto/`, pure helpers in `utils/`, and job handlers in `jobs/`, even when there is only one file.
- Exactly 1 controller, service, or repository lives at the module root (`<module>.<kind>.ts`). Use `controllers/`, `services/`, or `repositories/` **only when 2+ files of that kind exist**. A layer subfolder with only 1 file is a defect. Multi-file names are kebab-case matching their class.

### Direct Contract Imports / Anti-Barrel Law (§3.2)
- Never import a sibling module's `index.ts` barrel for types, constants, ports, errors, or utils — `index.ts` barrels are reserved strictly for composition roots and integration test harnesses.
- Import directly from the target contract file (`<module>.interface`, `.ports`, `.constants`, `.errors`, `.util`). Elevate contracts shared by multiple domains downward into shared packages/layers (`packages/types`, `@infra/ports`) keeping a strict DAG.

### DTO Boundary (§3.3)
- Controllers validate DTOs and map to pure domain types from `<module>.interface.ts` before calling services.

### No Import/Export Aliasing (§3.4)
- Never alias imports or exports (`import { A as B }`, `export { A as B }`). Name symbols cleanly at their declaration.

### Minimal Export Surface (§3.5)
- Keep symbols file-private by default; `export` only what another file actively imports. Never keep backward-compatibility aliases or speculative exports.
