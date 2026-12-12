# Memory & Documentation Templates (`agentic-engineering-standard/rules/process-git-memory.md`)

Reference templates for `TASK.md` and `docs/`. Enforced programmatically by `scripts/check-rules.py`.

## `TASK.md` (`<= 40` lines, aim for 30)

```markdown
# Active Task State
**Last Updated:** YYYY-MM-DD

## 1. Goal
<High-level strategic milestone in 1 line>

## 2. Active Task
- [ ] Concrete atomic step 1
- [ ] Concrete atomic step 2

## 3. Queued Tasks
- <Next immediate task 1 with 1-line summary>
- Full Backlog: docs/BACKLOG.md | Open items (0): docs/AUDIT_BACKLOG.md

## 4. Waiting on User / Blockers
- _None_
```

*(Note: remove finished items from `TASK.md` on milestone commit and move a 1-line summary + commit hash to `docs/archive/COMPLETED_YYYY_MM.md`. If you include `Open items (N)` in `TASK.md`, `N` must match `Total: N` in `docs/AUDIT_BACKLOG.md`.)*

## `docs/AUDIT_BACKLOG.md`

Allowed `Type` values (strictly 4): `FIX`, `VERIFY`, `DECIDE`, `WATCH`.

```markdown
# Audit Backlog

| ID | Type | Date | Source | Where | Summary |
| :--- | :--- | :--- | :--- | :--- | :--- |
| OI-01 | FIX | YYYY-MM-DD | Audit / Review | `path/to/file.ts:line` | Concise issue & required fix |

## Counts
- FIX: 0 | VERIFY: 0 | DECIDE: 0 | WATCH: 0 | Total: 0
```

## `docs/BACKLOG.md`

```markdown
# Product Backlog & Roadmap

## 1. Scheduled Phases
| Phase | Target | Scope | Design Doc |
| :--- | :--- | :--- | :--- |

## 2. Queued Features
- **Feature Name:** 1–2 line scope + `docs/designs/<topic>.md`

## 3. Parked Ideas
- YYYY-MM-DD: 1-line unscheduled idea
```

## `docs/DECISIONS.md`

```markdown
# Architecture Decision Records (ADRs)

## ADR-001: <Short Title> (YYYY-MM-DD)
- **Context:** What problem or fork forced this choice
- **Decision:** What was chosen
- **Rejected:** Alternatives rejected and why
- **Status:** Proposed | Approved | Implemented (`SPEC.md §X`) | Superseded by ADR-NNN
```

## `docs/archive/COMPLETED_YYYY_MM.md`

```markdown
# Completed Tasks — YYYY-MM

## 1. Completed Milestones & Commits
- YYYY-MM-DD | `<hash/branch>` | **<Task/Scope>:** 1–2 line summary; verification; spec/docs touched.

## 2. Closed Audit Items
| ID | Closed | Outcome | Commit | Summary |
| :--- | :--- | :--- | :--- | :--- |
```
