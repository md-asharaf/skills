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

1. **Understand.** Read the spec, all rule files of the areas you will touch (hard rule 2) and the nearest existing pattern. When the work spans more than 3 files in an unfamiliar area, use `codebase-researcher`. Ask the owner only what neither the spec nor the code answers and what would change the result: all questions in one message, each with your recommendation. Before you ask, look at how real systems solve the same problem, weigh that against this product's goal, and name the `Basis:` in the recommended option; never recommend against a source you found only because it is more work (hard rule 4).
2. **Plan.** Write the acceptance list (`process-inspection-verification` §7.1), one line for each thing that must work, also when it fails, is repeated or is refused:
   `- [ ] Must: <what works> | fails when: <what you would see if it did not>`
   Add `| open: <question>` where the spec does not decide. Then check the plan: every part of the request has a line, every line can be proved, and nothing is planned that no line needs. For large work cut slices that each work and can be committed alone, riskiest first. Show the owner the list and wait when the work is large or a line is open; otherwise go on.
3. **Build.** One slice at a time: rules and pattern read, failing test, code, targeted checks.
4. **Run it.** After the last code edit, prove every line. When a server, a UI, a job or a database is touched, `runtime-qa-verifier` does this on the running system, with the list. Tick a line only with `| proof: <test name>` or `| proof: run: <what was done and seen>`; the rule check refuses a tick without one. When a server or UI changed, at least one line is proved by a run or by an end-to-end test against the running system; a small fix (§7.1) needs neither, except in auth, an API or money. Fix what fails and run it again.
5. **Review and close.** Finish the edits of the slice and check them yourself first; then run the full checks once and, for server, UI, gate, hook, test or CI changes, `standards-reviewer` once on the whole diff. Stage it first, and before every review note the id `git write-tree` prints. Fix together every finding in the code this change touches, small ones too. Log only what lies elsewhere, needs a decision of the owner, or is small and comes from the third review. Run again the checks the fix can affect, and prove every fix yourself, with a test where one can.
   - **Review the fix, not everything again:** after any later edit of what was reviewed (not a log entry or a tick in `TASK.md`), stage it and start a new reviewer; never continue one that has reported, because it holds on to its first reading. Give it the request, any earlier blockers word for word, and `git diff --cached <id noted before the last review>`; it follows "Review of a fix" in `REVIEW.md`.
   - **At most three reviews of one change:** the full one and two of fixes. Stop when the third still finds a blocker or an edit after it would need a fourth, when a fix causes a new one, when the same kind of gap comes back in another form, or when a reviewer reports something `serious` outside the fix. Do not commit; ask the owner, with one recommendation: a simpler design, a smaller scope, or dropping the change.
   - **Hide nothing:** every finding left unfixed, from any review, goes into that question and into the completion report.
   - When everything is proven, update `TASK.md`, the archive line and the other notes, and commit them together with the code, without a commit hash; a second commit that only records the first is not needed (`process-git-memory` §9.3). Then give the completion report (§3.2). With open or unproven lines, say "not done" and name them.

**After a break:** read `TASK.md` §2, open the design file it names, read the rule files of its areas again, and continue with the first line that is not ticked. Between slices, `/clear` is safe there because everything needed is in those files.

**When a defect is found after "done":** add the missing line to the list, then name the rule or gate that should have stopped it (`process-git-memory` §9.6).

## Running a role in each CLI

Give a role facts only: the acceptance list, the spec sections and `git diff --stat`, never your own reasons why it should pass. For a review, also pass the output of `agentic-engineering-standard/scripts/agent-standards review-diff --no-diff` and the rules read.

- **Claude Code:** the agent of that name (`~/.claude/agents/<role>.md`).
- **Antigravity:** pass the text of `agentic-engineering-standard/agents/<role>.md` through `define_subagent` / `invoke_subagent`, without write tools.
- **No subagents:** work through `agentic-engineering-standard/agents/<role>.md` in a new chat for every review where possible; otherwise in a separate turn, reading the diff and `REVIEW.md` again, and report that the review was not independent.
