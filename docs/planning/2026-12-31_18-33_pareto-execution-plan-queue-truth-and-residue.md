# Pareto Execution Plan — queue truth, GO-section residue, hygiene ladder

2026-12-31 18:33 · HEAD `01427223` · everything pushed (unpushed=0) · owner
rulings Q1 let-run / Q2 heal-closed / Q3 commit-first-authorized absorbed.

This plan covers ALL standing TODOs after the 2026-12-30 ruling batch and the
2026-12-31 done-prompt window (report `docs/status/2026-12-31_14-09_done-prompt-window-reviewerfix-batch-sessionlineage.md`).

## Rulings recorded 2026-12-31 19:37 (native tool, continuation session)

1. **P0 NOW** — T01–T03 execute in-session; interlocks lift on verify+tick.
2. **Expiry-plus** — future temporary BLOCKED suffixes carry a hard expiry
   date AND a standing TODO row re-flagging the audit at expiry (fails
   toward harvest, never toward silence). Applies to every interlock after
   T00.
3. **Session manual for T04–T06** — rows 7/9/11 stay BLOCKED against pool
   minting; sessions execute per Tables 1–2, pool only reviews.

Count receipt: Table 1 = 36 `| T` rows, Table 2 = 106 `| S` rows (grep -c,
2026-12-31 19:40 — the "~130" figure existed only in session prose, never
in this doc).

## P0 EXECUTED — outcome (2027-01-02 04:30)

Every GO'd crush-resume row is now CLOSED. T01/T02/T03 in-session audit
(this session + the 01-01 re-dispatch-verify session working the same plan):
rows 5/7/8/9/10/11 all ticked with file:line receipts — row 7's three
surfaces and row 9's comment+glossary were ALREADY LANDED (premise-checks
found zero residue), row 8's TestCloseoutTurnNeverOverlapsWorkTurn green
(agent_test.go, 2.02s — the landing commit is e4f614b0, NOT ea8a8f90 as the
12-15 report claimed), row 10's TestKeeperEnv green via the tracked go.work
(GOWORK=off cmd/tq build fails at HEAD as documented), row 6 re-dispatch
verified (79bfc5b0), row 5 reconciled against the 12-15 buckets (13 fresh /
14 gate / 9 dead / 10 cancelled / 12 unnamed-changed-prompt; zero standing
parks) — the last interlock lifted. T06 annotated (01-01). Remaining plan
work starts at T07 (hygiene ladder) and T18 (facade tail); new residue
since: two SystemNix rows (package pin bump + input re-float) minted by the
01-01 window.

## Context absorbed since the ruling batch

| Fact                        | Receipt                                                                                                                                                                                                                                                                                                                                                                                                        |
| --------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Rows 1–4 TICKED DONE        | batch `000001a2c8b47cbf` completed attempts=1; window §a7: `RequeueEvidence.Session` (queue.go:441), journal-first `retrySession` (agent.go:705), `resumeModelArgs` (agent.go:817), `resumeWithProgress` + burned-cutoff (9e544e84), session-lost class (982a0136), conform pins, facade re-export (executor.go:328), ADR-0025, README note L255–262; ~21 footer commits healed+attributed by the batch itself |
| Row 5 forensics OPEN        | batch died `context deadline exceeded` mid-item-5; the 12-15 session already recomputed it once (13 fresh / 14 gate / 9 dead / 10 cancelled / 12 unnamed) — reconcile, don't re-run                                                                                                                                                                                                                            |
| Row 6 trailer-first MINTED  | task `000001a2cac60cdb` pending, dedup `batch:a321b461f1507372`, rate-limited retry ≈3h36m — rides the pool, zero manual cost                                                                                                                                                                                                                                                                                  |
| Rows 7–11 OPEN, unminted    | one-in-flight-per-repo pacing; they mint after the pending batch runs                                                                                                                                                                                                                                                                                                                                          |
| **Harvest re-arm deadline** | the pending task (row 6) opens ≈22:10 today; the next pool tick after it completes re-harvests the section — unaudited rows 5/8/10 would mint as duplicates. **Interlock T00 executed 2026-12-31 18:50**: those rows carry a temporary `— BLOCKED: landed-state audit pending` suffix until T01/T02 resolve them                                                                                               |
| Q2 heal CLOSED              | folds `4f88a76c`/`60a7e28f`/`4f5ee8f4` are ancestors of origin/master (verified `git branch -r --contains`) — pushed-history policy bars rewrite; the attribution gap stays recorded in `docs/status/2026-12-30_22-04_12-question-ruling-batch-status.md` + its index row                                                                                                                                      |
| #205 + #206 CLOSED upstream | adapter SHIPPED on go-cqrs-lite master UNTAGGED → the two ship-gated wiring rows re-key from "ship" to "tag"                                                                                                                                                                                                                                                                                                   |
| Window residue              | §f 24 items (2 minted: retro-closeout for `a2c8b47cbf`, deliberate-closeout ruling for `a2cac60c`); §g 2 owner questions; §h zero `task.reprioritized` facts all-time                                                                                                                                                                                                                                          |
| Known reds NOT mine         | tick-claims 54>35, dprint (~280 files), `check-script-syntax` 1 failed (`heal-daemon-sweep.sh:542` SC2034), docs-gates freshness, INDEX BLOAT 429>400                                                                                                                                                                                                                                                          |

## Pareto ladder — what delivers the result

The result = an honest self-driving queue: work minted ONCE, verified,
attributed, observed.

| Layer             | Cumulative | The work                                                                                                                                                                                    | Why it carries the weight                                                                                                                                                                                   |
| ----------------- | ---------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **1%**            | **51%**    | Landed-state verify-and-tick pass (T01–T03): run the pins behind rows 8/10 + the batch's four tick receipts, reconcile row 5 against the 12-15 recompute, confirm 7/9/11 are genuinely open | Every un-narrowed stale row is a future duplicate paid mint. This pass is the only thing standing between the pool and re-implementing landed code — the exact failure class the 12-30 batch barely avoided |
| **4%**            | **64%**    | + close the GO'd section (T04 row 7 observability, T05 row 9 docs truth, T06 row 11 Q3 annotate; row 6 rides the pool)                                                                      | Completes every row the owner explicitly GO'd; the section stops generating queue traffic                                                                                                                   |
| **20%**           | **80%**    | + hygiene ladder (T07–T16): ci-local truth pass, digest ritual 429>400, archive gates, gomod-sync legs, mod=mod writer hunt, LSP carve-out, CHANGELOG/COVERAGE                              | Kills the advisory-noise + gate-drift classes that cost reviewer round-trips                                                                                                                                |
| **remaining 80%** | **100%**   | + facade/IO/BuildFlow/upstream-gated/owner-gated tail (T17–T35)                                                                                                                             | Real but deferred-value: owner rulings and foreign repos gate most of it                                                                                                                                    |

## Table 1 — the plan, 30–100 min tasks, sorted by impact/effort/value

| #   | Task                                                                                                                                                                                                                                                                                                               | Layer | Min | Impact                                                               | Depends on           |
| --- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ----- | --- | -------------------------------------------------------------------- | -------------------- |
| T00 | **INTERLOCK (executed 18:50)**: rows 5/8/10 temporarily `— BLOCKED: landed-state audit pending` — the pool cannot mint them before T01/T02; suffix lifted on verify+tick                                                                                                                                           | 1%    | 12  | prevents duplicate mints across the 22:10 harvest re-arm             | —                    |
| T01 | Verify-and-tick rows 8 + 10: run the ea8a8f90/window pins (one-process-per-session regression, keeper env strip + idle test) **+ spot-verify the batch's four tick receipts ONCE (executor Session/Resume battery + facade parity)**; verify-before-tick: a false landing claim keeps the row open with the reason | 1%    | 45  | blocks duplicate mints                                               | T00                  |
| T02 | Row 5 forensics: **check the dead batch's working-tree residue first (status/stash)**, reconcile the 12-15 recompute with the row ask (parked/burned/retried verdict — note the 12-15 numbers lack the changed-prompt dimension), write the verdict into the row, tick, lift the interlock                         | 1%    | 45  | closes a died-mid-batch item without re-paying it                    | T00                  |
| T03 | Rows 7/9/11 residue confirmation: read the three code/doc sites, confirm genuinely open (no narrowing edits unless discovered landed)                                                                                                                                                                              | 1%    | 30  | protects the next harvest                                            | —                    |
| T04 | Row 7 implement: calibration reset-parse outcome column + pool-health parks-per-repo lane + `tq calibration` requeue_class filter                                                                                                                                                                                  | 4%    | 100 | last big GO'd feature                                                | T03                  |
| T05 | Row 9 implement: fix the stale `--verbose` rationale comment (executor), sharpen glossary Session resume entry, link the research note                                                                                                                                                                             | 4%    | 60  | cheap truth pass                                                     | T03                  |
| T06 | Row 11 implement: ANNOTATE §g Q3 of the 12-12 audit inline (failure-wording table; Q1/Q2 untouched)                                                                                                                                                                                                                | 4%    | 30  | closes the audit loop                                                | T03                  |
| T07 | CHANGELOG `### Internal` entries: `github.com/*` cite skip + gate self-test growth (+ session-lineage line if the window missed it)                                                                                                                                                                                | 20%   | 30  | operator-visible-change contract                                     | —                    |
| T08 | COVERAGE.md: confirm/add the check-cite-drift row                                                                                                                                                                                                                                                                  | 20%   | 12  | coverage honesty                                                     | —                    |
| T09 | Full `./scripts/ci-local.sh`; classify every red (tick-claims 54>35, dprint, script-syntax SC2034, docs-gates freshness) mine vs foreign with receipts                                                                                                                                                             | 20%   | 100 | the pre-push truth battery                                           | T01–T03 (tree quiet) |
| T10 | Status-index digest ritual (432 > 400; ANNOTATE+ARCHIVE sweep + `digest 2026-12` row per ratified format), **run via T11's helper — the 12-12 sweep paid a theft loop on an ephemeral /tmp script**                                                                                                                | 20%   | 100 | index scannability                                                   | T11                  |
| T11 | digest-sweep helper script (banner + git mv + index repoint + manifest + counter, one atomic dry-run-first step, --self-test)                                                                                                                                                                                      | 20%   | 100 | makes T10 repeatable                                                 | —                    |
| T12 | Archive-counter honesty gate (README counter == `ls docs/status/archived/*.md \| wc -l`, --self-test battery)                                                                                                                                                                                                      | 20%   | 60  | kills the drifted-counter class                                      | —                    |
| T13 | Archived-report discoverability gate (manifest line XOR disposition banner)                                                                                                                                                                                                                                        | 20%   | 60  | archive integrity                                                    | —                    |
| T14 | AGENTS.md LSP carve-out (gopls tidy advisories are verifiable) + sanctioned agentsDocMaxBytes twin reset IN THE SAME CHANGE                                                                                                                                                                                        | 20%   | 60  | stops a true-positive dismissal class                                | —                    |
| T15 | check-gomod-sync.sh: `go mod tidy -diff` parity leg + real go.work.sum FAIL hint + self-test pins                                                                                                                                                                                                                  | 20%   | 60  | gate-time death for the misclassification class                      | —                    |
| T16 | `-mod=mod` writer hunt: bisect `-S gochecknoglobals` over go.sum/go.work.sum, name the invoker, pin the sanctioned invocation list                                                                                                                                                                                 | 20%   | 100 | the re-plant class died twice already (window: cure undone in 7 min) | —                    |
| T17 | Row 6 monitor-only: confirm `a2cac60cdb` runs post-rate-limit and ticks honestly                                                                                                                                                                                                                                   | 4%    | 12  | zero-cost ride                                                       | pool                 |
| T18 | Facade §g1: raise five stale go directives to 1.27.4 + rerun the 10-gate battery                                                                                                                                                                                                                                   | 80%   | 60  | module-graph consistency                                             | —                    |
| T19 | Facade §g2: farewell-tag vs frozen-tags decision doc (owner input)                                                                                                                                                                                                                                                 | 80%   | 30  | release-doctrine                                                     | —                    |
| T20 | Facade §g3: record ACCEPT verdict (folds pushed — heal illegal now)                                                                                                                                                                                                                                                | 80%   | 12  | row closure                                                          | —                    |
| T21 | Crush-store prune script + monthly timer (90d retention, cascade+VACUUM) — needs D1 delete-vs-archive ruling                                                                                                                                                                                                       | 80%   | 100 | 100 GiB/yr store growth                                              | owner D1             |
| T22 | BuildFlow: rebuild + reinstall binary, PATH precedence check, re-run cqrs-lint finding-set check                                                                                                                                                                                                                   | 80%   | 100 | advisory freshness                                                   | —                    |
| T23 | BuildFlow: disk reclaim (state DB VACUUM, cache DB delete)                                                                                                                                                                                                                                                         | 80%   | 60  | 1.8 GB back                                                          | —                    |
| T24 | File buildflow result-cache staleness upstream (verify-before-filing against latest pinned release)                                                                                                                                                                                                                | 80%   | 60  | upstream fix                                                         | T22                  |
| T25 | F004 re-key: confirm #205 adapter tag; update `.cqrs-lint.json` F004 disable-reason to cite #205 by number                                                                                                                                                                                                         | 80%   | 30  | waiver citation truth                                                | —                    |
| T26 | Duplicate-waiver regression smoke (root waiver config + subdir target): **the PINNED v4.22.2 build stays RED until T28's tag bump — that red is the designed return-trip alarm, not a failure**; optionally add a master-build leg for an early green                                                              | 80%   | 60  | return-trip alarm                                                    | —                    |
| T27 | #205 ship-gate: when the adapter is TAGGED → wire cqrsprometheus + adapter into `tq serve --health-metrics`, extend the otel-span smoke                                                                                                                                                                            | 80%   | 100 | the F004 early-retirement path                                       | T25, tag             |
| T28 | #206 ship-gate: when TAGGED → bump pinned cqrs-lint build + quiet repro                                                                                                                                                                                                                                            | 80%   | 60  | owner-policy gate quiet                                              | tag                  |
| T29 | F004/F005 re-litigation prep ≤ 2027-05-31 (evidence refresh for both waivers)                                                                                                                                                                                                                                      | 80%   | 30  | deadline discipline                                                  | T25                  |
| T30 | cmdServe `composition.New` error path store.Close (row 1278-class) — first verify whether the window's cmdServe work covered it                                                                                                                                                                                    | 80%   | 30  | hygiene                                                              | —                    |
| T31 | Window §g: surface the 2 owner questions + deliberate-closeout ruling; record rulings in the rows. **Batch ALL owner questions (T19, T21-D1, T31, T32) into ONE native-tool session** — one interruption instead of four                                                                                           | 80%   | 30  | unblocks window residue                                              | owner                |
| T32 | Closeout-less completion ruling (§g2) + engine-tier span ledger shape (§g1) — owner inputs to two open rows                                                                                                                                                                                                        | 80%   | 30  | two rows unblock                                                     | owner                |
| T33 | Evidence-archive row: /tmp artifacts after a day — verify existence; salvage what survives via scripts/archive-evidence.sh, else close with dated note                                                                                                                                                             | 80%   | 12  | receipt preservation                                                 | —                    |
| T34 | single_choice-over-yes/no ruling → crush-config `references/lessons.md` (commit THERE) + foreign_path other-forges YAGNI note                                                                                                                                                                                      | 80%   | 30  | cross-session behavior                                               | —                    |
| T35 | monitor365 rows (PSI attribution, zram alert) + host `MemoryMin=256M` — foreign-repo/host session                                                                                                                                                                                                                  | 80%   | 60  | fleet observability                                                  | foreign              |

## Table 2 — ≤12-minute subtasks (ALL todos)

| Sub   | Task | Min | Action                                                                                                                   | Verify                             |
| ----- | ---- | --- | ------------------------------------------------------------------------------------------------------------------------ | ---------------------------------- |
| S00.1 | T00  | 6   | Append temporary `— BLOCKED: landed-state audit pending` to rows 5/8/10                                                  | todo gate green; grep = 3 suffixes |
| S00.2 | T00  | 6   | Lift each suffix on verify+tick or re-scope (audit step)                                                                 | rows resolved or ticked            |
| S01.2 | T01  | 12  | Locate + run the one-process-per-session regression test at ea8a8f90/window                                              | test rc=0                          |
| S01.3 | T01  | 12  | Locate + run the keeper env-strip test (CRUSH_SPAWNED_SERVER)                                                            | test rc=0                          |
| S01.1 | T01  | 12  | Read rows 8+10 live text + the 12-15/12-31 receipts naming their landings                                                | receipts cite file:line            |
| S01.5 | T01  | 12  | Spot-verify the batch's four tick receipts in ONE pass: executor Session/Resume battery + facade parity                  | battery rc=0, parity rc=0          |
| S02.1 | T02  | 12  | Pull the 12-15 recompute numbers (index row 2026-12-15) + batch closeout §                                               | numbers in one place               |
| S02.2 | T02  | 12  | Run the read-only journal query for the 58 sessions against TQ_DB (if the 12-15 numbers lack the parked/burned split)    | query output saved                 |
| S02.3 | T02  | 12  | Write the parked/burned/retried verdict into row 5; tick                                                                 | row reads verdict+date             |
| S02.4 | T02  | 9   | FIRST: check the dead batch's leftover worktree residue (`git status`/`git stash list`) — salvage or discard with a note | tree clean                         |
| S02.5 | T02  | 9   | Lift the row-5 interlock suffix when the verdict lands                                                                   | suffix gone                        |
| S03.1 | T03  | 10  | Row 7: grep calibration/pool-health for reset-parse + parks lanes — confirm absent                                       | grep receipts                      |
| S03.2 | T03  | 10  | Row 9: read the executor `--verbose` rationale comment + glossary entry — confirm stale                                  | lines quoted                       |
| S03.3 | T03  | 10  | Row 11: read audit §g Q3 — confirm unannotated                                                                           | quote                              |
| S04.1 | T04  | 12  | Design: reset-parse enum (parsed/unparsed/capped) + column write site in executor calibration                            | enum named                         |
| S04.2 | T04  | 12  | Implement the column + legacy fallback read                                                                              | build rc=0                         |
| S04.3 | T04  | 12  | Implement pool-health parks-per-repo-per-window lane from facts                                                          | test rc=0                          |
| S04.4 | T04  | 12  | Implement `tq calibration --requeue-class rate-limit` filter                                                             | test rc=0                          |
| S04.5 | T04  | 12  | Table-driven tests for all three surfaces                                                                                | battery rc=0                       |
| S04.6 | T04  | 12  | Module gates (executor + cmd/tq) + commit with footer                                                                    | gates rc=0                         |
| S05.1 | T05  | 12  | Fix the `--verbose` rationale comment (quiet runs DO log the session id)                                                 | comment matches reality            |
| S05.2 | T05  | 12  | Sharpen glossary Session resume entry (persisted-before-first-call, model stickiness, not-found wordings)                | glossary diff                      |
| S05.3 | T05  | 12  | Link docs/research/2026-12-13_09-53 from the glossary + tick row 9                                                       | link resolves                      |
| S06.1 | T06  | 12  | Open audit §g Q3; draft the ANNOTATE banner from the failure-wording table                                               | draft in file                      |
| S06.2 | T06  | 12  | Land the annotation (Q1/Q2 untouched); tick row 11                                                                       | gate: doc refs ok                  |
| S06.3 | T06  | 6   | Run check-doc-refs + check-dead-sha-refs on the audit file                                                               | rc=0                               |
| S07.1 | T07  | 12  | Read CHANGELOG [Unreleased] ### Internal tail; add the cite-skip line                                                    | line present                       |
| S07.2 | T07  | 12  | Add session-lineage operator line if the window missed it; run check-release-docs.sh                                     | gate rc=0                          |
| S08.1 | T08  | 6   | grep COVERAGE.md for cite-drift; add row if absent                                                                       | row present                        |
| S08.2 | T08  | 6   | Confirm ci-local ordering comment still true                                                                             | read                               |
| S09.1 | T09  | 12  | Run ci-local to a file; collect the red set                                                                              | log file                           |
| S09.2 | T09  | 12  | Classify tick-claims 54>35 (which cites are foreign)                                                                     | classification note                |
| S09.3 | T09  | 12  | Classify dprint + script-syntax reds (foreign corpus vs mine)                                                            | classification note                |
| S09.4 | T09  | 12  | Re-dispatch true-mine reds via scripts/redispatch-brief.sh (dry-run first)                                               | brief printed                      |
| S10.1 | T10  | 12  | Enumerate live reports + dates; bucket by digest-eligibility (mechanical scan)                                           | bucket list                        |
| S10.2 | T10  | 12  | Adjudicate candidates vs zero-mint/artifact/canonical-exists bar (per file)                                              | disposition list                   |
| S10.3 | T10  | 12  | Archive batch 1 (git mv + banner + manifest + repoint)                                                                   | tree clean between                 |
| S10.4 | T10  | 12  | Archive batch 2 + land the `digest 2026-12` row                                                                          | index count < 400                  |
| S10.5 | T10  | 12  | Re-derive archive counter from `ls \| wc -l`; update README                                                              | counter == disk                    |
| S11.1 | T11  | 12  | Write the helper skeleton (subcommands: banner/mv/repoint/manifest/counter)                                              | --help works                       |
| S11.2 | T11  | 12  | Dry-run mode printing computed rows first                                                                                | dry-run output                     |
| S11.3 | T11  | 12  | --self-test battery (fixture corpus, negative paths)                                                                     | battery rc=0                       |
| S11.4 | T11  | 12  | Wire into ci-local self-test-first; pin summary format                                                                   | gate ordering ok                   |
| S12.1 | T12  | 12  | Extend check-ghost-archives.sh (or sibling) with the counter assertion                                                   | assert fails on mutant             |
| S12.2 | T12  | 12  | --self-test negative battery + summary pin                                                                               | battery rc=0                       |
| S12.3 | T12  | 12  | Wire into ci-local; live run green                                                                                       | rc=0                               |
| S13.1 | T13  | 12  | Define the discoverability predicate (manifest line XOR banner regex)                                                    | predicate written                  |
| S13.2 | T13  | 12  | Implement + positive/negative fixtures                                                                                   | fixtures pass                      |
| S13.3 | T13  | 12  | --self-test + ci-local wiring                                                                                            | rc=0                               |
| S14.1 | T14  | 12  | Draft the carve-out line (gopls tidy advisories: settle with `go mod tidy -diff`)                                        | line drafted                       |
| S14.2 | T14  | 12  | Land the AGENTS.md edit + const bump + Last-reset comment + docs/agents-size-resets.md entry in ONE change               | size gate green                    |
| S14.3 | T14  | 12  | Re-run agents-size + tick-claims gates                                                                                   | rc=0                               |
| S15.1 | T15  | 12  | Add tidy-diff leg to check-gomod-sync.sh per module                                                                      | leg runs                           |
| S15.2 | T15  | 12  | Fix the go.work.sum FAIL hint to name the real heal (delete-and-regen)                                                   | hint text updated                  |
| S15.3 | T15  | 12  | --self-test misclassified-require fixture + summary pin; ci-local wiring                                                 | battery rc=0                       |
| S16.1 | T16  | 12  | `git log -S gochecknoglobals` over go.sum/go.work.sum — list re-plant commits                                            | commit list                        |
| S16.2 | T16  | 12  | Name the invoker(s) (build-webui-css.sh suspect #1)                                                                      | invoker named                      |
| S16.3 | T16  | 12  | Pin the sanctioned invocation list in the gate FAIL hint or a guard                                                      | hint/guard landed                  |
| S17.1 | T17  | 12  | After the rate-limit window: `tq tasks` — confirm a2cac60cdb ran + row 6 ticked                                          | task completed                     |
| S18.1 | T18  | 12  | Bump the five go directives (check-go-mods named them)                                                                   | check-go-mods 49 ok                |
| S18.2 | T18  | 12  | Per-module GOWORK=off build+vet+test battery                                                                             | all rc=0                           |
| S18.3 | T18  | 12  | go work edit -go= for cmd/tq; test-cmd-tq.sh                                                                             | rc=0                               |
| S19.1 | T19  | 12  | Draft the farewell-tag decision doc (retract impossible once dirs gone)                                                  | doc drafted                        |
| S19.2 | T19  | 12  | Surface to owner; record ruling in the row                                                                               | row updated                        |
| S20.1 | T20  | 6   | Record ACCEPT in the facade §g3 row (pushed folds)                                                                       | row reads verdict                  |
| S21.1 | T21  | 12  | Write the prune script (90d hot retention, cascade delete)                                                               | script exists                      |
| S21.2 | T21  | 12  | VACUUM step + free-space alert hook                                                                                      | dry-run on scratch                 |
| S21.3 | T21  | 12  | Monthly systemd timer unit + deploy note                                                                                 | unit file                          |
| S21.4 | T21  | 12  | Scratch-DB end-to-end dry run                                                                                            | no prod touch                      |
| S21.5 | T21  | 12  | Surface D1 ruling (delete-vs-archive) to owner; wire per ruling                                                          | ruling recorded                    |
| S22.1 | T22  | 12  | `cd ~/projects/BuildFlow && nix build`                                                                                   | build rc=0                         |
| S22.2 | T22  | 12  | `nix run .#reinstall` + `command -v buildflow` precedence check                                                          | fresh binary first                 |
| S22.3 | T22  | 12  | Re-run `buildflow -s cqrs-lint --format finding`; compare to the post-purge set                                          | finding set matches                |
| S23.1 | T23  | 12  | VACUUM state DB (all BuildFlow processes stopped)                                                                        | size drop                          |
| S23.2 | T23  | 12  | Delete cache DB; note the advisory                                                                                       | disk freed                         |
| S24.1 | T24  | 12  | Reproduce the stale-cache behavior against the fresh binary + latest release                                             | repro notes                        |
| S24.2 | T24  | 12  | Draft the issue (cache key omits policy config) per github-voice                                                         | draft checker-passed               |
| S24.3 | T24  | 12  | File upstream; record issue number in the row                                                                            | issue OPEN                         |
| S25.1 | T25  | 12  | Check go-cqrs-lite tags for the adapter (fetch origin)                                                                   | tag or "untagged" verdict          |
| S25.2 | T25  | 12  | Update .cqrs-lint.json F004 disable-reason to cite #205 by number                                                        | policy lint ok                     |
| S26.1 | T26  | 12  | Write the smoke skeleton (scratch-repo factory: root waivers + subdir target)                                            | smoke exists                       |
| S26.2 | T26  | 12  | Assert ZERO policy_waiver_duplicate on a master build; record red/green expectation                                      | smoke verdict                      |
| S26.3 | T26  | 12  | ci-local advisory wiring + COVERAGE row                                                                                  | wired                              |
| S27.1 | T27  | 12  | Confirm tagged adapter consumable (go get @tag in scratch)                                                               | resolve rc=0                       |
| S27.2 | T27  | 12  | Wire cqrsprometheus + adapter into serve bootstrap --health-metrics                                                      | build rc=0                         |
| S27.3 | T27  | 12  | Extend row-2033 smoke: assert cqrs_metaengine_fold/execute series                                                        | smoke green                        |
| S27.4 | T27  | 12  | Retire F004 waiver entries early                                                                                         | policy diff                        |
| S28.1 | T28  | 12  | Watch for the #206 fix tag; bump the pinned cqrs-lint build                                                              | pin bumped                         |
| S28.2 | T28  | 12  | Re-run the lint-repro-style scratch (subdir target quiet)                                                                | quiet receipt                      |
| S29.1 | T29  | 12  | Re-read both waiver reasons vs current code truth                                                                        | notes                              |
| S29.2 | T29  | 12  | Refresh evidence; schedule the ≤2027-05-31 re-litigation row                                                             | row dated                          |
| S30.1 | T30  | 12  | Read cmdServe composition.New error path at HEAD                                                                         | path quoted                        |
| S30.2 | T30  | 12  | If still open: add `_ = store.Close()` + cqrs-lint:ignore(C023) cite; tick row                                           | lint ok                            |
| S31.1 | T31  | 12  | Read the window report §g; extract the 2 questions verbatim                                                              | questions quoted                   |
| S31.2 | T31  | 12  | Ask via the native tool; record rulings in the owning rows                                                               | rows updated                       |
| S32.1 | T32  | 12  | Ask §g2 closeout-less + §g1 ledger-shape via the native tool                                                             | rulings recorded                   |
| S32.2 | T32  | 12  | Apply rulings to the two rows (unblock or annotate)                                                                      | rows updated                       |
| S33.1 | T33  | 6   | `ls /tmp/out-*.txt /tmp/lint-repro /tmp/cqrs-lint-*` — what survived                                                     | inventory                          |
| S33.2 | T33  | 6   | Salvage survivors via scripts/archive-evidence.sh; close the row with a dated note                                       | row closed                         |
| S34.1 | T34  | 12  | Add the interaction-preference lesson to crush-config references/lessons.md (commit there)                               | commit in that repo                |
| S34.2 | T34  | 12  | Record the foreign_path other-forges YAGNI note in the gate comment                                                      | comment dated                      |
| S35.1 | T35  | 12  | monitor365 session: PSI attribution row + zram alert row in THAT repo                                                    | rows exist there                   |
| S35.2 | T35  | 12  | Host: `systemctl edit tq-agent-pool` add MemoryMin=256M (owner hands or sudo)                                            | unit override                      |
| S35.3 | T35  | 12  | Close the two IO-review rows with receipts                                                                               | rows ticked                        |
| S36.1 | T31b | 12  | Read the window's deliberate-closeout minted row; prep the ruling context                                                | context ready                      |

## Execution graph

```mermaid
flowchart TD
    subgraph P0["P0 - 1% to 51%: queue truth (blocks duplicate paid mints)"]
        T00["T00 interlock: rows 5/8/10 BLOCKED until audited"]
        T01["T01 verify+tick rows 8+10 + batch receipts"]
        T02["T02 forensics reconciliation row 5"]
        T03["T03 residue confirm rows 7/9/11"]
        DL["deadline: rate-limit opens ~22:10; harvest re-arms after row 6"]
        T00 --> T01
        T00 --> T02
        DL -.-> T00
    end
    subgraph PR["Pool rides (no manual work)"]
        R6["row 6 pending a2cac60cdb"]
        RM["rows 7-11 mint after in-flight clears"]
    end
    subgraph P1["P1 - 4% to 64%: close the GO section"]
        T04["T04 row 7 observability bundle"]
        T05["T05 row 9 docs truth"]
        T06["T06 row 11 Q3 annotate"]
    end
    subgraph P2["P2 - 20% to 80%: hygiene ladder"]
        H1["T07-T09 changelog/coverage/ci-local"]
        H2["T10-T13 digest ritual + archive gates"]
        H3["T14-T16 LSP carve-out + gomod legs + writer hunt"]
    end
    subgraph P3["P3 - to 100%: facade/BuildFlow/upstream/owner"]
        F1["T18-T20 facade directives + verdicts"]
        F2["T21-T24 crush-store + BuildFlow cluster"]
        F3["T25-T29 waiver + ship-gates"]
        F4["T30-T35 owner-gated + foreign"]
    end
    T01 --> T03
    T02 --> T03
    T03 --> T04
    T03 --> T05
    T03 --> T06
    T04 --> H1
    T05 --> H1
    T06 --> H1
    H1 --> H2
    H2 --> H3
    H3 --> F1
    F1 --> F2
    F2 --> F3
    F3 --> F4
    R6 -.-> RM
    RM -.-> P1
```

## Rails (Verschlimmbesser guards)

0. **The interlock is the first move** — unaudited rows stay BLOCKED until the
   audit resolves them; lifting the interlock is part of the audit task
   itself, never a separate sweep.
1. **No history rewrite** — the 12-30 folds are PUSHED; Q2 heal is closed, not
   pending. Any future heal only while unpushed AND top-of-history.
2. **The pool owns rows 6–11 minting** — never hand-edit a row the pool has
   minted or is executing; narrow rows only between ticks, with greps.
3. **Gates before push** — cheap battery (cite-drift, todo-format, index,
   doc-refs) on every docs commit; full ci-local (T09) before the next
   code-wave push.
4. **Soft reset only, never --hard**; amend only unpushed HEAD with
   `git show --stat` proof.
5. **Owner questions go through the native tool** (single_choice + fill-in);
   yes/no only for pure propositions.
6. **Premise-check every row against the status index before acting on its
   text** — the 12-30 lesson, now a rail.

## Done-when (plan completion criteria)

- rows 5/8/10 audited: ticked or re-scoped, interlock suffixes lifted —
  `grep -c 'landed-state audit pending' TODO_LIST.md` = 0
- the GO'd section fully closed or pool-assigned with a named verification
  owner per minted task
- ci-local truth receipt exists (every red classified mine/foreign) and the
  digest ritual landed with the index under 400
- every owner-gated row carries a dated ruling or stays explicitly BLOCKED
- critical path: T00 ✓ → T01 → T02 → T03 → T04–T06 → T09 · total ≈ 34 h
  across 35 tasks (+T00) · the pool executes rows 6–11 mints in parallel;
  in-session work claims nothing the pool has already minted
