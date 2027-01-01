## TDD, Precedence Hierarchy & Decision Standard

### Test-Based Coding & TDD (§10)
1. **Red-Green-Refactor (§10.1):** Write/update a failing test first and run it to confirm expected failure -> minimal code to pass -> enforce §13 invariants and re-run tests.
2. **Regression-First Bug Fixes (§10.2):** Never edit application code for a bug fix before adding a failing reproduction test.
3. **Test Isolation & Structure (§10.4):** Each kind of test has one place in a project: `tests/unit/`, `tests/integration/` and `tests/e2e/`, or where the language expects it (Go `_test.go`, Rust `mod tests`, JVM `src/test/`). Where the framework wants unit tests beside the code ([Angular](https://angular.dev/style-guide)), the project records the exception `test-path` in `agent-setup.json`. Test observable contracts, never private implementation details. Never retry flaky tests to pass.

### Precedence Hierarchy of Truth (§11)
1. **Tier 1 (Highest):** Project primary specification (`SPEC.md`, OpenAPI, `ARCHITECTURE.md`).
2. **Tier 2:** Engineering standards & project rules (`HARD-RULES.md`, `AGENTS.md`, `CLAUDE.md`, `.skills/`).
3. **Tier 3:** Existing codebase patterns. Legacy code violating Tier 1 or Tier 2 is a defect to fix, never a pattern to copy. Report any Tier 1 vs Tier 2 conflict immediately (`process-fast-gates-safety` §5.1).
- **Applicability (§11.1):** Process rules (§1–§13) apply universally; backend, frontend, and monorepo standards apply only to matching areas; technology-specific rules apply only when that stack is used.

### Decision Standard & Honest Disagreement (§12)
- **Argue Before Agreeing (§12.1):** State what is right, what is wrong or costly, and recommend one option. Raise design objections during planning, never after building.
- **Decision Criteria (§12.2):** Read the relevant code before recommending anything. Decide on consistency, scalability, performance, clean code, change resilience, and proven industry practice — never solely on "least change" or "no migration". Per-tenant/store/device values belong in settings/records, never hardcoded. Follow the right design rather than keeping legacy routes/shapes (still migrate existing data losslessly).
- **Prove Completeness With Evidence (§12.3):** Verify spec coverage row-by-row with file paths (`built`, `partly built`, `not built`). Keyword searches never prove completeness.
- **Proven Option First (§12.4):** Hard rule 4 says how to look and how to write `Basis:`.
  - The source is the documentation, code or published design of production systems of similar size, not memory. A link looked up afterwards to support a finished choice is no basis, and the manual of a tool shows what is possible, not that the design is right.
  - Recommend the proven option also when it needs a larger refactor or conflicts with `SPEC.md`, an ADR or these rules. Name the conflict, the cost and the main downside, and build it only after the owner approves.
  - Outside approvals, `Basis: my judgment only` means you looked and found nothing. For approval of one exact edit, a test or measurement may be the basis. When a question is sent back, compare the options again.
  - Look in the same way before a decision of your own that is hard to reverse (data model, public API, access, money; §5.1 is still asked first), and record it with its basis in `docs/DECISIONS.md` (where the project has one).
