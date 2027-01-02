# Done-prompt window report — 2027-01-01 19:09 (skeleton committed 19:17→19:28 by attempt 1; filled in place 21:25 by attempt 4)

Window: 5 tasks, span 2027-01-01 14:52 (first window claim of a2cac60cdb) → 18:54:01
(last completion, d2250973); the done-prompt dispatch itself runs 18:54 → now and is on
its FOURTH claim (three lease-expiry releases before this one).

Dispatch dedup: **full pass, continuing this dispatch's own checkpoint.** No same-window
report exists: the 19-09 skeleton below was committed by THIS task's attempt 1 (commits
3d835cfb/30e32d19/b3be6668 all carry `Task-Queue-ID: 000001a2d2635c3ffcbd61c5dc7f00000000`
— footer-verified), died at the 19:47 lease expiry before filling it, and the queue
re-dispatched (attempts 2 and 3 released 20:21/21:10 with zero artifacts; attempt 4 =
this pass). The skeleton names no full task IDs, so `headWindowReport` correctly did NOT
resume on it — this dispatch is the honest re-run its absence permits, and the skeleton
is why attempt 4 resumed instead of re-deriving. The 14-41 report covers the 2026-12-31
window, not this one.

## a) FULLY DONE

### a1. The reported-but-never-completed done-prompt class closed BOTH ways (task d1b3b4f7, commits 7ebbd91b + 873a4b9f, closeout ce9e8891, verdict recorded)

Verified at HEAD beyond the 16-51 closeout's own receipts: `headWindowReport` resume
preflight lives in `internal/executor/status.go` with `TestHeadWindowReportTable`
(8 rows), `TestStatusExecutorResumeCompletesWithoutAgent` and
`TestStatusPromptRecordsVerdictImmediately` present; the Finish contract's
verdict-first wording is pinned by test. TODO row 2439 ticked with full receipts by the
same session. First production exercise this very dispatch: a skeleton naming no IDs
produced NO false resume (correct negative), and the preflight's design decision
(README excluded) was itself review-hardened within the window (§a3).

### a2. Pool re-pin + doctor truth + sanctioned size reset (873a4b9f)

CV re-pinned xhigh→max via the rebuilt binary (attribution lost to CV's daemon — §b of
the 16-51 closeout), SystemNix left by design (deliberate outside-block `--think` pin),
doctor judges the effective pin (file-last wins when the block pins none) with verbatim
ok×3 receipts in the 16-51 §a2; `agentsDocMaxBytes` twin reset 29_000→32_000 with
ledger entry (the gate had sat red four days on foreign 12-28 growth — attributed,
never pruned).

### a3. Reviewer-fix trio: all three findings fixed, gated, landed

- **d22508e9 (medium, on 7ebbd91b)**: `headWindowReport` accepted any top-level
  `docs/status/*.md` — including README.md, whose index rows quote full task IDs, so a
  resume could complete on index mentions alone (tree order examines README first).
  Fix **7c169f9f** (17:54): evidence must match the clock-first report-name shape via
  `statusReportName`; two new `TestHeadWindowReportTable` rows pin README+report →
  report, README-only → no signal. Executor module gofmt+build+vet+test `-race` green
  (verdict-file receipt). NOTE: the verdict file names commit 28143df8 (17:52) — that is
  the orphaned pre-heal twin of 7c169f9f (identical diff, re-landed two minutes later;
  `git merge-base --is-ancestor` proves 28143df8 is NOT in HEAD's lineage). Cite
  7c169f9f, not the verdict's sha.
- **d2250959ec (low, on 873a4b9f)**: doctor ignored a stale file-level pin placed AFTER
  a pinning block (false OK for exactly the dead-pin shape the check exists to catch).
  Fix **532a6d60** (18:03): `lastModelEffort` runs unconditionally; a differing file-last
  effort IS the effective pin; non-max overrides WARN "after the managed block — the
  block's pin is dead". +2 test shapes; full cmd/tq module gate green (13.682s);
  closeout 18-06 shipped with a live sweep receipt: zero trailing pins across all 18
  `~/projects/*/.crushrc` (its first awk measure "found" 3 — cross-file state artifact,
  confessed and corrected in that closeout's §d2).
- **d2250973 (prose)**: the 16-51 closeout claimed the doctor table grew 5→8; actual
  5→7. Fix **72d4e776** (18:38, docs-only); verdict recorded with anchor-count receipt.

### a4. The window's dead task completed: a2cac60cdb (rescue chain, zero paid re-work)

The pre-formed ruling-batch task dead-lettered 14:58 ("agent closeout failed") →
autopsy fix **492f2832** (15:55, `internal/executor/effortpin.go` + classification +
103 test lines): the tq-managed `.crushrc` pinned `--reasoning-effort xhigh`, the zai
catalog renamed the top effort to `max`, crush ≥v1.2.1 rejected the stale pin
client-side BEFORE any provider call, and both failure paths classed it transient —
burning identical retries and ~20 h of rate-limit parks on a dead pin. The autopsy
classified the mismatch permanent, the batch session re-enqueued the task 16:07
(rescue), and the done-preflight completed it 16:14:38 — `preflight_done` receipt,
0 tokens/0 cost. Its underlying fix commits (79bfc5b0/8a7fe24b/e4f614b0/d35ef3bb)
landed 12-31 and were re-verified green by the 14-41 pass.

### a5. Zero-cost completion machinery proven live, three times

Completion facts carry `{"preflight_done":"done preflight: commit(s) already carry this
task's Task-Queue-ID footer", ...0 usage}` for a2cac60cdb, d22508e9 and d2250973 —
all on RECLAIM after a lease-expiry released the working claim (footer-signal variant;
the window-report variant has not fired in production yet — no re-dispatched window
with a committed report has occurred since 7ebbd91b).

## b) PARTIALLY DONE

1. **Trio closeout gap**: d22508e9 and d2250973 completed with footer commits but NO
   closeout report (sibling d2250959ec shipped one); the closeout-presence gate stayed
   silent. Row 2461 (minted by attempt 1) owns the audit; this report adds the evidence
   that both agents DID record verdict files (§d2) — the reports are missing, the
   verdicts existed.
2. **Verdict content orphaned**: the completion facts of all three preflight completions
   carry NO verdict; the agents' `tq verdict --file` JSONs sit in `/tmp` (ephemeral —
   recoverable today, gone after a tmpfs reaping). The close contract's result channel
   was written by the agent and never read by the queue (§d1/§e1).
3. **a2cac60cdb's paperwork**: TODO row 2435's premise is stale — it says the task "sits
   PENDING with attempts=0"; it is now COMPLETED (rescue + preflight). Cannot reword
   (append/tick-only rule); the row stays BLOCKED-open for the owner, read with §b3
   context. The batch rows it covered were ticked by the 12-31 passes; no new closeout
   exists for a2cac60cdb itself.
4. **16-51 carry-forwards stand**: CV's pin attribution unhealable; the re-pin's
   durability is hostage to row 19 — the stale 0.4.2 binary still EXECUTES (pgrep:
   serve/api/agent-pool all on the 0.4.2 store path) and re-plants xhigh on bursts;
   this window's dead-letter (§a4) is exactly that hazard's cost class.

## c) NOT STARTED

- Everything the window MINTED, none started: 2454 (lastModelEffort table-test),
  2455 (override boundary shapes), 2456/2457 (flag-less line + equals-form probes),
  2458 (unusedfunc triage), 2459 (pre-commit SIGPIPE cure), 2460 (eight block-less
  repos), 2461 (trio closeout audit), plus 2449 (RepoCrushModel parity — the two
  readers still disagree), 2450 (ensureCommitted lock-ref race), 2434 (a2c8b47cbf
  retro-closeout), and BLOCKED 2435/2445.
- Standing open classes the window only re-evidenced: stale repo-root `./tasks.db`
  misdirecting bare tq reads (row 1553, BLOCKED — hit live again today: this pass's
  first journal read returned 0 facts from the wrong db), TQ_DB unset in done-prompt
  shells (row 1034, BLOCKED), claim→spawn observability (row 1895), liveness/attempt
  accounting (row 1535), amend-vs-cite (row 1899), 2026-12 digest ritual (row 2430;
  archive counter 701 vs disk 701 — honest), six model-less repos (2445, BLOCKED).

## d) TOTALLY FUCKED UP

1. **Lease-expiry released FIVE claims across this window's tasks** (d22508e9
   17:59:59 and d2250973 18:54:01 — both AFTER their fix commits landed and
   verdict files were recorded; the done-prompt at 19:47:47 after attempt 1
   committed the skeleton, then 20:21:01 and 21:10:00 with attempts 2+3 having
   produced ZERO artifacts across ~82 paid minutes). The working claims never
   wrote `task.completed`; the reclaiming claims finished via done-preflight and
   discarded the verdict files. Kin: rows 1534 (pre-artifact variant, DONE), 1535
   (liveness policy, BLOCKED), 1895 (claim→spawn observability).
2. **The xhigh death class was live until 15:55 today**: a2cac60cdb's ~20 h of parks +
   2 identical burns + a dead-letter were all caused by a config-vs-catalog mismatch
   misclassified transient (autopsy 492f2832 cured the classification); re-planting
   stays possible until row 19's binary bump lands.
3. **headWindowReport's first ship was wrong** (16:36): it accepted README.md as resume
   evidence — the check built to kill re-dispatch burn could have completed resumes on
   index mentions alone. Caught by review and fixed same window (7c169f9f); the
   medium-severity finding landed ~80 minutes after the code did.
4. **The checkpoint ritual's amend step broke in practice**: attempt 1's skeleton
   commit was buried under another task's fix commit (72d4e776, 18:38 pre-dating the
   skeleton — so the ritual as written was already impossible) plus three daemon
   reflow sweeps (20:48→20:57). Nothing in the contract names the append-commit fill
   shape this pass used; attempts 2+3 evidently re-derived from scratch instead of
   continuing the skeleton.
5. **Daemon reflow churn mid-window** (eea3c623: 10 files, docs/status/README.md
   148-line reflow; 96fc917e/895200ad single-file reflows): foreign rewrites of the
   exact files this dispatch edits. No damage; noted as the standing
   edit→commit-race tax every closeout in this window also paid.

## e) WHAT WE SHOULD IMPROVE

1. **Preflight reclaim should consume the prior claim's verdict file**: the file
   channel is the close contract; today lease-expiry + reclaim completes the task and
   throws the recorded result away. On a `preflight_done` completion, sweep the
   released claim's run dir for a verdict file and attach/merge it (shapes §g1).
2. **Render the release reason**: `task.released` carries
   `{"effect":"unknown","reason":"lease-expiry"}` but every renderer shows
   `[effect=unknown]` — the one actionable field is buried in base64 detail (this pass
   misread it as uninformative until hand-decoding).
3. **Post-artifact silent deaths are their own sub-class**: rows 1895 (claim→spawn)
   and 1534 (pre-artifact) cover the death windows BEFORE artifacts; this window's
   deaths came AFTER commits + verdict files. Diagnosis (§f2) should name why a claim
   holding finished work fails to complete (verify gate still running at lease TTL?
   worker context canceled at release? completion path killed with the lease?).
4. **The statusPrompt needs the buried-skeleton branch**: amend only while the
   skeleton commit IS HEAD; otherwise append a NEW footer commit with the fill, and
   re-dispatched attempts must CONTINUE an existing skeleton under their own footer
   (`git log --grep <id>`) before re-deriving. Attempt 4's recovery shape should not
   have to be improvised.
5. **Fleet receipts need one committed command**: the enrolled-repo crush-pin sweep
   (18-06 §f16) is re-derived as hand-rolled awk every time, and that awk class
   already minted three phantom repos once (18-06 §d2). A committed script with
   per-file state discipline + countable summary kills both the toil and the
   false-receipt class.
6. **GOOD — keep doing this**: the review→fix loop closed three findings inside one
   hour; the autopsy→rescue→preflight chain self-healed a2cac60cdb with zero paid
   re-work; the done-prompt dedup contract plus the surviving skeleton cut this
   re-dispatch's cost substantially. The window's machinery worked; its failures are
   lease semantics and one wrong first ship, both now rowed.

## f) NEXT THINGS (minted = appended to TODO_LIST this pass)

1. [MINTED] Done-preflight reclaim consumes the working claim's verdict file into the
   completion fact (§e1/§d1/§b2).
2. [MINTED] Diagnose the post-artifact silent-death sub-class — why a released claim
   holding landed commits + a recorded verdict never completes (§e3/§d1; kin rows
   1895/1535/1534).
3. [MINTED] statusPrompt buried-skeleton branch: append-commit fill when the skeleton
   commit is no longer HEAD + continue-skeleton instruction for re-dispatches (§e4).
4. [MINTED] Enrolled-repo crush-pin sweep as one committed command, per-file state
   discipline, countable summary (§e5; 18-06 §f16 promoted from report-only).
5. [MINTED] Render `task.released`'s reason in the facts/tasks renderers (§e2).
6. [ROWED 2461] Trio closeout-presence audit — enriched by this report's verdict-file
   evidence (§b1/§b2).
7. [ROWED 2435] Zero-cost completion ratification — now at three live instances; the
   row's PENDING premise is stale (§b3); the owner reads §g1 alongside it.
8. [ROWED 2449/2450] RepoCrushModel effective-pin parity + ensureCommitted race cure
   (the 16-51/18-06 minted rows; the two readers still disagree for the same file).
9. [ROWED 2454→2460] Effort-pin follow-ups (lastModelEffort table, override boundary
   shapes, flag-less/equals-form probes, unusedfunc triage, SIGPIPE cure, block-less
   repos).
10. [ROWED 19/2445] The stale 0.4.2 binary bump (re-plant cure) + six model-less repos
    (BLOCKED on owner model choice).
11. [ROWED 1535/1895/1899/1553/1034/2430] Standing owner-blocked rows this window
    re-evidenced (liveness policy, claim→spawn facts, amend-vs-cite, ./tasks.db,
    TQ_DB dispatch env, digest ritual).
12. Report-only smalls from 18-06 §f not yet minted: doctor rc-contract exit-code pin;
    fold the file-last verdict into the no-managed-block branch; doctor model-id shape
    validation; aggregate per-repo crush checks into one row; pool-health lane fed by
    doctor WARNs; `inBlockSeen` unit test; `tq bootstrap` repair path for the override
    shape; shared "effective crush pin" helper pending §g rulings; heal-daemon-sweep
    range fold. <!-- fresh:skip: report-only pointers carried by row 2461's source report; each needs its own mint decision -->

## g) QUESTIONS FOR THE OWNER (dedup: each is owned by an open BLOCKED row — NOT

appended to TODO_LIST; this section carries the sharpened, current-state form)

1. **Zero-cost completion ratification** (row 2435's ruling, now at THREE live
   instances + this window's mechanics): when a lease-expiry reclaim completes a task
   via the footer-signal preflight while the working claim's verdict file sits
   unconsumed and no closeout exists — ratify the class as-is, or require the
   reclaiming completion to consume the verdict file and mint a retro closeout?
   Answer shapes §f1.
2. **Attempt accounting for lease-expiry loops** (row 1535's ruling, sharpened by
   this dispatch): attempts 2+3 of THIS task burned ~82 paid minutes on zero
   artifacts after a lease-expiry release. Should consecutive artifact-less releases
   on ONE dispatch cap paid re-claims (tombstone or autopsy instead of a fresh full
   run)?
3. **Buried-skeleton fill authority** (kin row 1899): when the skeleton commit is no
   longer HEAD (buried by a foreign commit + daemon sweeps), is the append-commit
   fill shape this pass used the sanctioned continuation, with the skeleton commit
   cited as checkpoint provenance?

## h) BAND DRIFT

**none recorded** — 0 facts of type `task.reprioritized` on the live journal
(`/mnt/pool/services/tq/tq.db`, read 2027-01-01 ~21:15; all-time zero, consistent with
the 14-41 pass). ADR-0015 accountability: no priority moved in this window. (Caveat:
the first read of this session hit the stale repo-root `./tasks.db` and returned zero
facts from the WRONG database — rows 1034/1553 own that hazard; the live-store re-read
above is the authoritative answer.)
