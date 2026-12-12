---
title: Token Preservation and Context Hygiene
impact: HIGH
sections: "§1, §1.1, §1.2, §1.3, §1.4, §1.5"
enforced_by: review
---

## Token Preservation & Context Hygiene (§1)

- **Targeted Reading (§1.1):** Never read large files (specs, schemas, logs, manuals over ~150 lines) from top to bottom. Search first (`rg`/`grep` or search tool) to locate exact headings or symbols, then read a 50–150 line slice. Use the project's spec/doc index when one exists.
- **Piped Command Output (§1.2):** Never run unbounded dumps (`find .`, `ls -laR`, full `git log`, raw large logs). Always cap output (`| head -n 30`, `| tail -n 25`, `git log --oneline -n 10`, `wc -l <file>`).
- **Non-Regurgitation (§1.3):** Do not paste entire created/edited files or command logs into chat. After writing a doc or artifact, link the path and highlight only decisions, risks, or questions.
- **Targeted Search Before Reading (§1.4):** Confirm the right file via symbol/text search before reading it; never open candidate files sequentially to hunt for a declaration.
- **Delegation Cost / Subagents (§1.5):** Each subagent starts cold (~30k tokens of system context) and re-reads repo state. Do small tasks inline; delegate only large fan-outs or isolated multi-file jobs. Brief every subagent with these token rules (sliced reads, piped output, targeted checks only, no full gates, no commits). Report subagent outcomes (and token totals if your harness exposes them).
