---
title: Test-Driven Coding, Precedence Hierarchy, and Decision Standard
impact: HIGH
sections: "§10, §11, §12"
enforced_by: agent-standards check (--require-tests) + question-basis + review
---

## TDD, Precedence Hierarchy & Decision Standard

### Test-Based Coding & TDD (§10)
1. **Red-Green-Refactor (§10.1):** Write/update a failing test in `tests/` first and run it to confirm expected failure -> minimal code to pass -> enforce §13 invariants and re-run tests.
2. **Regression-First Bug Fixes (§10.2):** Never edit application code for a bug fix before adding a failing reproduction test in `tests/`.
3. **Fail Early on Edits (§10.3):** Run targeted unit tests and single-package typecheck on each modified file before moving to the next.
4. **Test Isolation & Structure (§10.4):** Keep tests under `tests/` (`unit/`, `integration/`, `e2e/`), never inside `src/` (except Go `_test.go`, Rust inline `mod tests`, and JVM `src/test/`). Test observable contracts, never private implementation details. Never retry flaky tests to pass. Deserialize third-party webhook/API tests from immutable sanitized payload files in `tests/fixtures/`.

### Precedence Hierarchy of Truth (§11)
1. **Tier 1 (Highest):** Project primary specification (`SPEC.md`, OpenAPI, `ARCHITECTURE.md`).
2. **Tier 2:** Engineering standards & project rules (`HARD-RULES.md`, `AGENTS.md`, `CLAUDE.md`, `.skills/`).
3. **Tier 3:** Existing codebase patterns. Legacy code violating Tier 1 or Tier 2 is a defect to fix, never a pattern to copy. Report any Tier 1 vs Tier 2 conflict immediately (`process-fast-gates-safety` §5.1).
- **Applicability (§11.1):** Process rules (§1–§13) apply universally; backend, frontend, and monorepo standards apply only to matching areas; technology-specific rules apply only when that stack is used.

### Decision Standard & Honest Disagreement (§12)
- **Argue Before Agreeing (§12.1):** State what is right, what is wrong or costly, and recommend one option. Raise design objections during planning, never after building.
- **Decision Criteria (§12.2):** Read the relevant code before recommending anything. Decide on consistency, scalability, performance, clean code, change resilience, and proven industry practice — never solely on "least change" or "no migration". Per-tenant/store/device values belong in settings/records, never hardcoded. Follow the right design rather than keeping legacy routes/shapes (still migrate existing data losslessly).
- **Prove Completeness With Evidence (§12.3):** Verify spec coverage row-by-row with file paths (`built`, `partly built`, `not built`). Keyword searches never prove completeness.
- **Proven Option First (§12.4):** Before you choose what to recommend, look at how real production systems of similar size and problem solve it (their documentation, code or published designs), not memory; a link looked up afterwards to support a finished choice is no basis. Weigh what you find against this product's goal, users and size, and say why it fits here. The manual of a tool shows what is possible, not that the design is right. Recommend the option proven in those systems and best for the long term, even when it needs a larger refactor or conflicts with `SPEC.md`, an ADR or these rules. In the description of the recommended option write `Basis:` with a link that supports this choice, or `Basis: my judgment only` when that check found no source, never when you did not look; for approval of one exact edit, you may also name a test or measurement in the project that supports it. Approval of a plan, commit or review needs no search: write `Basis: my judgment only` and the reason, never a link for show. State the main downside, the refactor cost and any rule it conflicts with. When a question is sent back for its basis, compare the options again and change the recommendation if the source favours another. When a technical choice is the owner's to make (§5.1), ask it in the question dialog where there is one, not in chat. This rule changes what you recommend, not what you may build: build against `SPEC.md`, an ADR or a rule only after the owner approves changing it. Look in the same way before a decision you make yourself that is hard to reverse (data model, public API, access, money; what §5.1 lists is still asked first), and record the choice with its basis in `docs/DECISIONS.md` (where the project has one).
