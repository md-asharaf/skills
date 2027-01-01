## Token Preservation & Context Hygiene (§1)

- **Rules before tokens:** save tokens by reading and running precisely, never by skipping a rule, a pattern search or a check.
- **Targeted Reading (§1.1):** Never read large files (specs, schemas, logs, manuals over ~150 lines) from top to bottom. Search first (`rg`/`grep` or search tool) to locate exact headings or symbols, then read a 50–150 line slice. Never open one file after another to hunt for a declaration. Use the project's spec/doc index when one exists.
- **Piped Command Output (§1.2):** Never run unbounded dumps (`find .`, `ls -laR`, full `git log`, raw large logs). Always cap output (`| head -n 30`, `| tail -n 25`, `git log --oneline -n 10`, `wc -l <file>`).
- **Non-Regurgitation (§1.3):** Do not paste entire created/edited files or command logs into chat. After writing a doc or artifact, link the path and highlight only decisions, risks, or questions.
- **Delegation Cost & Specialized Subagents (§1.5):** Each subagent starts cold (~30k tokens of system context) and re-reads repo state; one that is continued carries its whole history into every round, so start a new reviewer for every review. Keep small tasks (`<= 3` files), TDD Red-Green-Refactor, mechanical linting, and same-commit doc-sync inline in the main coder; use at most three specialized read-only/probe subagents (`agents/`):
  - `codebase-researcher`: before an edit over more than 3 files or in an unfamiliar area.
  - `standards-reviewer`: always before a commit of server, UI, gate, hook, test or CI changes.
  - `runtime-qa-verifier`: after UI, auth/isolation, API, concurrency, or migration changes.
  - **Subagent brief & cross-CLI parity:** Brief every subagent with exact target paths, the rules read and the pattern followed (when reviewing), token rules (`<= 150`-line slices, piped output, targeted checks only, no full suites, no edits/commits/pushes), and strict `NOT VERIFIED` / `NOT RUN` honesty. How each tool starts them: `enforcement/README.md`. Report subagent outcomes (and token totals if exposed).
