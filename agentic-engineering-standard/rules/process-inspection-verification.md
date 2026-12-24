---
title: Primary Source Inspection, Honest Verification, and Runtime Proof
impact: CRITICAL
sections: "§2, §3, §7, §8"
enforced_by: agent-standards inspection-log + agent-standards check (acceptance lines) + review
---

## Primary Source Inspection, Honest Verification & Doc-Sync

### Proof-of-Reading Protocol & Primary Source Inspection Log (§2)
Before the first code edit of a task, after refactors, and before finalizing, read the matching spec/standard rule files and the nearest existing repository pattern. Write the log **in chat before the first code edit** (and again after context compaction), and include/cite it in the completion summary:

```markdown
### Primary Source Inspection Log
- **Specification / Standard Sections Read:** `<doc>` §<number> (<heading>)
- **Repository Patterns Inspected:** `<path-to-file>` (<pattern followed>)
- **Conformance Statement:** <How the change conforms>
```

### Zero False Verification (§3.1)
- Never claim a test, linter, typecheck, build, or smoke check passed unless you ran that exact check after your final edit in this session and observed exit code `0`.
- If a check could not run (missing DB, Docker, browser, credentials), report **`NOT RUN (Reason: ...)`**. Reporting partial, mocked, or stale runs as full passes is a critical defect.

### Mandatory Completion Report (§3.2)
End completed work with:
1. **What Changed:** Files created/modified grouped by concern.
2. **Primary Source Inspection Log:** Sections and pattern files inspected.
3. **Verification Gate Results:** Table of required gates (`PASSED`, `FAILED`, or `NOT RUN (reason)`), and the acceptance list with its proofs (§7.2) when there is one.
4. **Runtime Verification:** Live smoke/runtime checks run (or explicit limitation).
5. **Spec & Memory Impact:** Spec/doc sections updated, discrepancies found, and `docs/AUDIT_BACKLOG.md` open-item count/IDs added or closed.
6. **Open Risks & Follow-ups.**
- **Short report:** for a change of at most 3 files without server, UI, gate, hook, test or CI changes, items 1, 3 and 6 and one line naming the inspection log are enough; add items 4 and 5 when they apply.
- **Milestone Reset:** When you stop after a milestone commit, end with one context-reset line matching the active CLI (e.g., `"Run \`/clear\` now"`, `"Run \`/compact\` now"`, `"Start a fresh session"`, or `"No reset yet: <reason>"`).

### Runtime Verification Over Static Faith (§7)
Static builds and linters never prove runtime correctness. Exercise changed endpoints, UI routes, or CLI flows against a running system (boot probe, HTTP request, or browser check) before completion, or state the exact environment blocker in §3.2.

- **Acceptance list first (§7.1):** before a feature or behaviour change that people or other systems notice, list what must work, one line each, including what happens when it fails, is repeated or is refused: `- [ ] Must: <what works> | fails when: <what you would see if it did not>`. Add `| open: <question>` where the spec does not decide; such a line is never done until the owner answers. Keep the list in the feature's `docs/designs/` file, or in `TASK.md` §2 when it fits its 40 lines (in chat where the project has neither). For a small fix (one behaviour, no new action or side effect), one line and its regression test are enough, and §7.3 does not apply, except to a change in auth, an API or money.
- **Proof for every line (§7.2):** a line is ticked only when it names its proof (`| proof: ...`, checked by `agent-standards check`): a named test that passed after the final edit and fails without the behaviour, or the browser or HTTP run and what was seen. A line without proof is reported as not done. Only the owner removes or weakens an open line. When the task closes, its proven lines leave `TASK.md` as one archive line that names the proofs (§9.3); lines in a design file stay there.
- **Follow the real path (§7.3):** at least one proof goes from the person's action (the pressed button, the sent request) to the final effect (the saved row, the message handed to the provider), with no fake between the project's own parts. Where it was a run and not a test, write it as `proof: run: <what was done and seen>`; `review-diff` reminds the reviewer when server or UI code changed and no line has one, which is fine for such a small fix or for an end-to-end test against the running system.
- **Measure speed (§7.4):** when a change touches queues, worker or connection limits, locks, or a query over many rows, passing tests do not show that it is still fast. Run it with a realistic amount of data and parallel work, and also the old version when there is one, and report the numbers.

### Continuous Documentation Synchronization (§8)
- Update affected docs/specs (routes, error codes, DB columns, env vars + `.env.example`) **in the same commit** as the code change.
- If an existing spec conflicts with the requested behavior or is ambiguous, stop and ask (§5.1) before rewriting the spec; otherwise record spec gaps in the completion report.
