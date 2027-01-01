---
name: agentic-engineering-standard
description: Universal AI agent workflow, token hygiene, verification honesty, git/commit rules, TASK.md/docs memory, TDD, decision standard, and language-agnostic code invariants (§13).
---

# Agentic Engineering Standard

**Applies to:** Every AI coding agent, subagent, and swarm worker across any language or harness.
**Domain separation:** Process, verification, memory, decisions, and code invariants live here. Server: `backend-engineering-standard`. UI: `frontend-engineering-standard`. Monorepo: `monorepo-engineering-standard`. Enforcement layers: [enforcement/README.md](enforcement/README.md).
**Memory templates:** [references/memory-schemas.md](references/memory-schemas.md).

## Rules (Read the Matching Files Before Acting)

| Read when | File in `rules/` | Covers |
| :--- | :--- | :--- |
| Reading large files, searching, delegating to subagents | `process-token-hygiene.md` | §1: sliced reads, capped output, subagent cost |
| Before the first edit, starting a feature, verifying, reporting, syncing docs | `process-inspection-verification.md` | §2, §3, §7, §8: reading the rules first, honest results, completion report, acceptance list with proofs, runtime checks |
| Running tests, checks or CI, repeat failures, stop-and-ask, destructive actions | `process-fast-gates-safety.md` | §4, §5: gate order, fast suites without losing checks, 2-strike stop, surgical scope, banned actions |
| Committing, branching, updating `TASK.md` or `docs/`, setting up a repository, proposing a rule for every project | `process-git-memory.md` | §6, §9: explicit-path single-line commits, never push, memory files and size limits |
| Writing tests or fixes, rule conflicts, design advice | `process-tdd-decisions.md` | §10, §11, §12: failing test first, one place for tests, Tier 1/2/3 precedence, argue before agreeing |
| Writing or reviewing any source or test file | `code-invariants.md` | §13: zero comments, type bypasses and suppressions; size limits; plain names |
