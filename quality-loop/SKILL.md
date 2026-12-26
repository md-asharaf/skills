---
name: quality-loop
description: The way of working from a request to a proven result - understand, plan, build, run it, review, close. Use at the start of every request to build, add, change, fix or refactor something in a project, before the first edit, even when the user does not name this skill, and when continuing unfinished work after /clear. Not for questions, explanations or pure documentation edits.
---

# From Request to Proven Result (`/quality-loop`)

Each step ends with something the next step needs, so follow them in order. The rules say what good work is; this skill says when each rule applies. All paths are under `.skills/` (or `$SKILLS_SOURCE/`).

## Choose the size first

| Size | When | Steps |
| :--- | :--- | :--- |
| Small | One behaviour, no new action or side effect | One acceptance line and a failing test, the fix, then steps 4 and 5; a one-line change to auth, an API or money is still proved by running it |
| Normal | Fits in one reviewable commit | All steps; the list lives in `TASK.md` §2 |
| Large | Several commits or parts, or more than one session | All steps; the list and the slices live in `docs/designs/<topic>.md`, and `TASK.md` §2 names that file and the next slice |

`light` and `client` projects have no `TASK.md` or design files: keep the list in chat, repeat the open lines at the end of each message, and do not `/clear` while a line is open. When a small change grows, stop and go to the next size.

## Steps

1. **Understand.** Read the spec, the matching rules and the nearest existing pattern. When the work spans more than 3 files in an unfamiliar area, use `codebase-researcher`. Ask the owner only what neither the spec nor the code answers and what would change the result: all questions in one message, each with your recommendation.
2. **Plan.** Write the acceptance list (`process-inspection-verification` §7.1), one line for each thing that must work, also when it fails, is repeated or is refused:
   `- [ ] Must: <what works> | fails when: <what you would see if it did not>`
   Add `| open: <question>` where the spec does not decide. Then check the plan: every part of the request has a line, every line can be proved, and nothing is planned that no line needs. For large work cut slices that each work and can be committed alone, riskiest first. Show the owner the list and wait when the work is large or a line is open; otherwise go on.
3. **Build.** One slice at a time: rules and pattern read, failing test, code, targeted checks.
4. **Run it.** After the last code edit, prove every line. When a server, a UI, a job or a database is touched, `runtime-qa-verifier` does this on the running system, with the list. Tick a line only with `| proof: <test name>` or `| proof: run: <what was done and seen>`; the rule check refuses a tick without one. When a server or UI changed, at least one line is proved by a run or by an end-to-end test against the running system; a small fix (§7.1) needs neither, except in auth, an API or money. Fix what fails and run it again.
5. **Review and close.** Finish the edits of the slice and check them yourself first; then run the full checks once and, for server, UI, gate, hook, test or CI changes, `standards-reviewer` once. Fix together what must be fixed before a commit; fix or log the rest. Run again the checks the fix can affect, and have the changed part reviewed again, as after any later code change. First check every earlier finding against the diff yourself: a test proves the fix where one can, otherwise read the line again. Then start a new reviewer; never continue one that has reported for another review, because it holds on to its first reading and carries its whole history along. Give it the whole diff and name the part that changed, not what the earlier reviewer thought. In that second round fix only what must be fixed and log the rest. A blocker that the fix itself caused means the design is being patched: stop and find the cause before the next review. When everything is proven, commit, update `TASK.md`, and give the completion report (§3.2). With open or unproven lines, say "not done" and name them.

**After a break:** read `TASK.md` §2, open the design file it names, and continue with the first line that is not ticked. Between slices, `/clear` is safe there because everything needed is in those files.

**When a defect is found after "done":** add the missing line to the list, then name the rule or gate that should have stopped it (`process-git-memory` §9.6).

## Running a role in each CLI

Give a role facts only: the acceptance list, the spec sections and `git diff --stat`, never your own reasons why it should pass. For a review, also pass the output of `agentic-engineering-standard/scripts/agent-standards review-diff --no-diff` and the rules read.

- **Claude Code:** the agent of that name (`~/.claude/agents/<role>.md`).
- **Antigravity:** pass the text of `agentic-engineering-standard/agents/<role>.md` through `define_subagent` / `invoke_subagent`, without write tools.
- **Cursor, or no subagents:** work through `agentic-engineering-standard/agents/<role>.md` in a separate turn, for a second review in a new chat where possible; otherwise read the diff and `REVIEW.md` again and report that the review was not independent.
