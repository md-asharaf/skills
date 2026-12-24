---
name: agentic-engineering-standard
description: Universal AI agent workflow, token hygiene, verification honesty, git/commit rules, TASK.md/docs memory, TDD, decision standard, and language-agnostic code invariants (§13).
---

# Agentic Engineering Standard

**Applies to:** Every AI coding agent, subagent, and swarm worker across any language or harness.
**Domain separation:** Process, verification, memory, decisions, and code invariants live here. Server: `backend-engineering-standard`. UI: `frontend-engineering-standard`. Monorepo: `monorepo-engineering-standard`. Enforcement layers: [enforcement/README.md](enforcement/README.md).
**Memory templates:** [references/memory-schemas.md](references/memory-schemas.md).

## When to Apply (Read Matching Rules Before Acting)

| Situation | Read Rule File | Sections |
| :--- | :--- | :--- |
| Reading large files, searching, delegating subagents | `rules/process-token-hygiene.md` | §1 |
| Before first edit, verification, completion report, doc-sync | `rules/process-inspection-verification.md` | §2, §3, §7, §8 |
| Running checks, hitting repeat failures, stop-and-ask, destructive guards | `rules/process-fast-gates-safety.md` | §4, §5 |
| Committing, branching, `TASK.md` or `docs/` updates | `rules/process-git-memory.md` | §6, §9 |
| Writing tests/fixes, resolving rule conflicts, design recommendations | `rules/process-tdd-decisions.md` | §10, §11, §12 |
| Writing or reviewing any source or test file | `rules/code-invariants.md` | §13 |

## Rule Catalog

- `rules/process-token-hygiene.md` (`HIGH`) — Sliced reads, piped command output, non-regurgitation, targeted search, subagent cost discipline
- `rules/process-inspection-verification.md` (`CRITICAL`) — Primary Source Inspection Log before edit, zero false verification, mandatory completion report, runtime checks, same-commit doc-sync
- `rules/process-fast-gates-safety.md` (`CRITICAL`) — Tiered fast-to-slow gates, fast suites without losing checks, never bypass hooks, 2-strike failure stop, §5.1 escalation matrix, surgical scope, banned destructive actions
- `rules/process-git-memory.md` (`HIGH`) — Explicit-path single-line conventional commits, never push, hot `TASK.md` (`<=40` lines) vs cold `docs/` schemas, project bootstrap budgets, universal rule promotion
- `rules/process-tdd-decisions.md` (`HIGH`) — Red-Green-Refactor & regression-first fixes, `tests/` isolation, Tier 1/2/3 precedence, argue-before-agreeing decision standard
- `rules/code-invariants.md` (`CRITICAL`) — Zero comments (§13.1), cross-language type safety (§13.2), zero suppressions (§13.3), complexity/size limits, plain English naming (§13.4)
