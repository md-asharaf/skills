---
name: quality-loop
description: Run the 3-role engineering quality loop across any CLI (Antigravity, Claude Code, Cursor): optional codebase mapping, pre-commit standards review, and independent runtime/UI verification.
---

# Cross-CLI Quality Loop (`/quality-loop`)

Dispatches the three specialized read-only/probe subagents from `.skills/agentic-engineering-standard/agents/` (`$SKILLS_SOURCE/agentic-engineering-standard/agents/`) across harnesses while keeping small edits (`<= 3` files), Red-Green-Refactor TDD, linting, and doc-sync in the main session (`agentic-engineering-standard/rules/process-token-hygiene.md` §1.5).

## Roles & Triggers

| Stage | Subagent Prompt | Invoke When |
| :--- | :--- | :--- |
| **1. Map** *(conditional)* | `codebase-researcher.md` | Task spans `> 3` files or unfamiliar modules before first edit |
| **2. Review** *(pre-commit)* | `standards-reviewer.md` | Before every commit of server, UI, gate, hook, test or CI changes, or of workspace config |
| **3. Verify** *(conditional)* | `runtime-qa-verifier.md` | Feature touches UI, auth/isolation, APIs, concurrency, or migrations |

## How to Dispatch by CLI

1. **Prepare the packet first:**
   - For **Review**: run `.skills/agentic-engineering-standard/scripts/agent-standards review-diff --no-diff` and pass its stdout plus your Primary Source Inspection Log summary.
   - For **Verify**: pass relevant `SPEC.md` acceptance criteria and `git diff --stat` (never pass coder rationalizations).
2. **Spawn or execute in the active harness:**
   - **Claude Code:** invoke `.claude/agents/<role>.md` (or `~/.claude/agents/<role>.md`).
   - **Antigravity (`agy`):** read `.skills/agentic-engineering-standard/agents/<role>.md` and pass its body via `define_subagent` / `invoke_subagent` (set `EnableWriteTools: false` for `codebase-researcher`; only enable command execution when running `.skills/agentic-engineering-standard/scripts/agent-standards review-diff` or live probes, preserving strict non-editing, non-migration, and owned-PID cleanup rules).
   - **Cursor:** execute the exact `<role>.md` checklist in an isolated turn using `.skills/agentic-engineering-standard/scripts/agent-standards review-diff` and targeted runtime probes.
3. **Close the loop:** Fix every `blocker` before committing, keep `NOT VERIFIED` / `NOT RUN` statuses explicit, and report subagent outcomes in your §3.2 summary.
