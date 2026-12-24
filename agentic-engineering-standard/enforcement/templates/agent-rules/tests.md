---
trigger: glob
globs: "**/tests/**,**/test/**,**/__tests__/**,**/e2e/**,**/*.test.*,**/*.spec.*,**/*_test.*,**/spec/**,**/test_*.py,**/conftest.py,.github/workflows/**,.gitlab-ci.yml,scripts/gates.sh"
---
Test suite and CI rules (see `.skills/agentic-engineering-standard/rules/process-fast-gates-safety.md` §4 and `process-tdd-decisions.md` §10; test databases and failure cases: `.skills/backend-engineering-standard/rules/test-backend-matrix.md` §10.3 and §10.6):
- Write the failing test first; while working run only the affected tests, and the full suite before a merge.
- Before a heavy suite check the machine load; when it is busy use fewer workers, never fewer tests.
- Save the output of a slow run to a file and read that file instead of running it again.
- Run independent checks at the same time, each shard with its own data, and confirm that every listed test ran.
- Start one database container per run, remove it also when the run fails, and poll its health slowly once it is ready.
- A test that passes only sometimes is a defect: fix the cause, never add retries.
