# Review checklist: the rules no machine checks yet

Used by the reviewer agent (a project's own, which only adds project rules, or `standards-reviewer`) before every commit of server, UI, gate, hook, test or CI changes, by any other agent asked to review, and by the owner before every push. Gates (lint, typecheck, custom checks, tests) already hold the mechanical rules; a review never repeats them, it reads the diff for these. Every finding names `file:line`, the rule, and the gate that would catch it next time (`GATES.md`). A rule found broken twice moves from this list to a gate.

## How to review

1. `git diff --cached --stat` (or the commit range given, or working-tree diff + untracked files if unstaged), then read each changed hunk with enough surrounding code to judge it.
2. Read the project's `AGENTS.md` laws marked `Enforced by: review` and the directory `CLAUDE.md` of each changed part; they add to this list.
3. For every new query, side effect, component or file, find the existing pattern the project names (the "Patterns to copy" table) and compare.
4. Report findings most severe first. No finding without a line; no style opinions outside these rules.

**Review of a fix:** when the caller gives a tree id, with the earlier blockers if there were any, step 1 covers only `git diff --cached <id>`. Number the earlier findings and answer `1: fixed` or `1: not fixed`, each with the line that shows it; one that is not fixed is a blocker again. Look for new defects in that diff only. List what you see elsewhere under `Outside the fix:` as `serious` (would lose data, open access or break what was asked for) or `minor`; these do not count in `Blockers: N`.

Read the project's `agent-setup.json` first. In `light` and `client` projects the project's own style, comments, test layout and commit format decide, and the memory-file rules do not apply. Rules for a technology the project does not use never apply.

## Every change

- [ ] **Rules read:** the report names the sections read and the pattern file followed, and the diff follows them.
- [ ] **Existing pattern:** new code copies the pattern the project names; code that breaks a rule was not copied as a pattern.
- [ ] **Scope:** only the lines the task needs; no drive-by refactors, formatting sweeps or speculative options.
- [ ] **Needed at all:** the problem this code guards against can happen here. A finding names where the type, the framework or another layer already rules it out; removal is a proposal, never a blocker, and never for a guard that a rule or the spec asks for (customer filters, input checks, locks).
- [ ] **Tests first:** a bug fix has a regression test; new behaviour has a test of that behaviour; tests stand in the project's place for them (`process-tdd-decisions` §10.4).
- [ ] **Acceptance list (`process-inspection-verification` §7):** a feature or behaviour change has one, every line names a proof that exists, and one proof follows the real path from the action to the final effect (a small fix as defined in §7.1 needs only its regression test, except in auth, an API or money).
- [ ] **Speed measured (`process-inspection-verification` §7.4):** a change to queues, worker or connection limits, locks or a query over many rows names its measured numbers, also from before when it existed before.
- [ ] **No false outcome (`api-domain-exceptions` §4.6, `ui-five-view-states` §3.6):** a requested change that was refused, failed or ignored is reported; a safe repeat counts as success; after a lost answer the UI says neither that it worked nor that it failed.
- [ ] **Test suites and CI (`process-fast-gates-safety` §4.7):** no test, assertion or CI job was dropped or skipped for speed; no retries hide an unstable test; the run removes its own containers also when it fails; a known hole in a dependency is fixed, or recorded with a reason and an end date.
- [ ] **Repeated mistakes:** in `full` projects, a mistake made twice, or a new rule in the spec that code can break, is caught by a check, an existing one when it does the job, or is listed for review when no machine can judge it.
- [ ] **Rule answers (`scripts/checks/rule-coverage.json`):** each changed entry is true: the named gate catches a break of that rule, every rule in the file is accounted for, and a gap or skip is not used to avoid work.
- [ ] **Docs in the same commit:** the spec section, `AGENTS.md`, README or API docs change with the behaviour they describe.
- [ ] **Plain names:** a new teammate understands every name and text without the project's history.
- [ ] **Honest report:** every gate claimed as passed was run in this session.

## Server code (backend standard `rules/`)

- [ ] **Module borders (`arch-module-borders`, `arch-module-tables`):** code stands in the module whose business it is; a rule of another module is asked from its service, not rebuilt from its view; a published view shows only columns that a reader uses, and no secrets; an event is only added to; a new table with customer data is handled in the deletion and export; no new exception or transaction over several modules without the owner's approval.
- [ ] **Structure (`arch-three-rings`, `arch-solid-di`):** new code stands in the place of its role and with its only user; a new interface has one of the reasons of §2.4; nothing that must survive a restart is kept only in memory.
- [ ] **Side effects only in jobs (`db-transactions-outbox`):** email, SMS, chat, webhooks, payment and provider calls run inside a job handler, enqueued in the same transaction as the change; never fire-and-forget, never inside a transaction, never from a controller or plain service (except synchronous calls allowed by `db-transactions-outbox` §6.5).
- [ ] **Each table read once per request (`db-set-based-queries`):** no second read of a row already loaded; no query inside a loop; batch work in a constant number of statements.
- [ ] **Lock first, then check (`db-concurrency-locks`):** a check that reads other rows is a second statement after the one that takes the lock; tables locked in the project's written order and rows in id order; constraints reject conflicts instead of read-then-write.
- [ ] **Transactions (`db-transactions-outbox`):** opened through the repository unit of work; no network call inside, and every query inside uses the transaction's own connection.
- [ ] **Outbound calls (`api-outbound-resilience`):** timeouts, retries only when idempotent, errors mapped to typed errors; an unknown result is settled, never counted as failed.
- [ ] **Error contract (`api-domain-exceptions`):** typed errors with catalogue codes; one code, one status; no internal message reaches the client.
- [ ] **Customer data isolation (`sec-boundary-isolation`):** every new query path over customer-owned data has a test proving another customer (project, workspace, organisation) can neither read nor change it; every new route states who may call it.
- [ ] **Uploads and personal data (`api-contracts-idempotency` §5.7, `sec-boundary-isolation` §9.7):** the content of a file is checked and it is private by default; the spec says how long new personal data is kept, and deleting the person covers it.
- [ ] **Migrations (`db-migrations-lifecycle`):** journaled, forward-only, no silent data loss, destructive steps approved and planned.
- [ ] **Stopped, repeated, late (`test-backend-matrix` §10.6):** new jobs and provider messages have tests for these cases, and no "in progress" status can stay for ever.
- [ ] **Fair sharing (`ops-boot-caching` §7.5):** one customer's work or error cannot hold up the others.
- [ ] **Time and money (`api-contracts-idempotency` §5.9):** days follow the time zone the spec names; amounts are stored in the smallest unit or as exact decimals and converted once, at the edge.
- [ ] **Logins, keys and webhooks (`sec-logins-secrets`):** compared values are stored as hashes and readable secrets encrypted; a received webhook is checked over its raw body before use; no cryptography of our own.
- [ ] **Seen when it fails (`ops-monitoring-backups` §7.6):** a new job, queue or provider call shows up in the metrics, and someone hears about it when it stops.
- [ ] **Input from outside (`sec-ssrf-egress` §9.8, `api-contracts-idempotency` §5.4 and §5.5, `sec-boundary-isolation` §9.3):** it never becomes part of a command or template, and a path from it is checked; routes that need a limit on calls, size or cost have one; only named fields are taken over.
- [ ] **Requests from other sites (`sec-logins-secrets`):** with a cookie login every change checks where it comes from, and CORS names its origins.
- [ ] **Logs (`sec-ssrf-egress`):** no tokens, passwords, session ids or personal data.

## UI code (frontend standard `rules/`)

- [ ] **Shared components and tokens (`ui-primitives-props`, `ui-design-tokens`):** no hand-rolled table, alert, dialog, button or card that the project already has; no literal colours or sizes.
- [ ] **Five view states (`ui-five-view-states`):** loading, empty, error, pending and success are each handled and visible; a failed load never looks like an empty list.
- [ ] **Prop contracts (`ui-primitives-props`):** shared primitives are used through their own props (icon, loading and variant props, not hand-built children), icon-only actions have labels, navigation uses the link primitive.
- [ ] **Safe browser code (`ui-primitives-props` §2.1):** no text from outside is inserted as HTML without a sanitizer, and no secret is in the bundle.
- [ ] **Late answers (`ui-five-view-states` §3.7):** an older answer cannot replace a newer one.
- [ ] **UX golden rules (`ui-ux-golden-rules`, `ui-plain-copy`):** settings live with their item, one primary action, errors say what to do next, no internal names in text people read.
- [ ] **Screens checked (`ui-visual-testing`):** screenshots across supported viewports (phone and desktop when responsive) and themes (light and dark when themed), for each changed screen.

## Output

```
<severity> <file>:<line> <rule> — <what is wrong> — fix: <one line> — gate: <GATES.md row or "none yet">
```

Severity is `blocker` (breaks a rule above), `risk` (likely breaks one, needs a look) or `nit`. End with `Blockers: N`, and in the skills repository, when `scripts/agent-standards review-gate id` prints an id, also `Reviewed: <id>`; that gate refuses a clean report that uses the word "blocker" anywhere except in the `Blockers: 0` line. With none, end with `Clean against REVIEW.md and AGENTS.md review laws` and list the rules you could not judge from the diff.
