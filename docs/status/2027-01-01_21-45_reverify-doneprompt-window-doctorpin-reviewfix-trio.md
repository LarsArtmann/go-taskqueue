# Re-verification — done-prompt window 2027-01-01 doctor-pin + reviewer-fix trio (attempt 5, 2027-01-01 21-45)

SAME-WINDOW dedup HIT: docs/status/2027-01-01_19-09_done-prompt-window-doctorpin-reviewfix-trio.md
covers this dispatch's identical 5-task window and was authored by THIS queue task's own
attempts (1 committed the skeleton 19:17→19:28, 4 filled it 21:25, all under this task's
Task-Queue-ID footer). Verification-only pass per the dispatch contract: landings re-grepped
at HEAD, journal re-read, no re-derivation. The queue re-dispatched this done-prompt a FIFTH
time (21:38:46) because attempt 4 died post-commit with a zero-byte verdict file — the
re-dispatch itself is this report's §d/§e subject, not new window work.

## a) FULLY DONE

Every §a landing of the 19-09 report re-verified at HEAD 09dc32b6 (this dispatch's own
footer commit; the greps ran against the same tree content) — all green, nothing
re-derived:

| Landing (19-09 §)                                                      | HEAD evidence                                                                                                                                                                 | Verdict |
| ---------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------- |
| a1 `headWindowReport` zero-cost resume preflight (7ebbd91b)            | `internal/executor/status.go:147` call site, implementation `:274`                                                                                                            | GREEN   |
| a3/d22508e9 `statusReportName` clock-first evidence matcher (7c169f9f) | `status.go:255-260` (`^\d{4}-\d{2}-\d{2}_\d{2}-\d{2}_`), gate `:314`                                                                                                          | GREEN   |
| a1/a3 the three new pins                                               | `status_test.go:403` TestStatusPromptRecordsVerdictImmediately, `:431` TestHeadWindowReportTable, `:586` TestStatusExecutorResumeCompletesWithoutAgent                        | GREEN   |
| a3/d2250959 doctor `lastModelEffort` unconditional (532a6d60)          | `cmd/tq/doctor.go:2295` — runs with no block-scope precondition (`fileEffort != effort` drives the override)                                                                  | GREEN   |
| a3/d2250973 closeout count prose 5→7 (72d4e776)                        | commit in lineage; the 16-51 closeout §a2 now reads "5→7"                                                                                                                     | GREEN   |
| a4 autopsy classification fix (492f2832)                               | `internal/executor/effortpin.go` present + `effortpin_test.go` (2 test funcs)                                                                                                 | GREEN   |
| a2 `agentsDocMaxBytes` twin reset 29_000→32_000 (873a4b9f)             | `cmd/tq/facts_json_test.go:29` `= 32_000`; twin `scripts/check-agents-size.sh` derives from the const                                                                         | GREEN   |
| attempt 4's living-docs rows                                           | CHANGELOG `[Unreleased]` Added "Zero-cost done-prompt resume"; FEATURES row 89 (zero-cost resume extension); docs/status/README.md index row 129; the five 21-25 TODO appends | GREEN   |
| §h band drift                                                          | fresh journal read 21:44: 0 `task.reprioritized` facts (all-time) — see §h                                                                                                    | GREEN   |

## b) PARTIALLY DONE

By citation to the 19-09 report §b (all four items stand unchanged at HEAD):

1. Trio closeout gap (d22508e9 + d2250973 completed without closeout reports) — owned by
   the still-open "Audit closeout-report presence" row (18-06 §f7 / 21-25 appends).
2. Verdict-file orphan (preflight completions carry no verdict; agents' JSONs in /tmp).
3. a2cac60cdb paperwork (row 2435's stale PENDING premise; BLOCKED row, not rewordable).
4. 16-51 carry-forwards: CV pin attribution unhealable; re-pin durability hostage to the
   stale binary — RE-VERIFIED LIVE 21:43: `pgrep -af go-taskqueue-0.4.2` → agent-pool
   (pid 2799175), api (3444447), serve (3444449) all execute
   `/nix/store/fv6a5qvqjjsy67xds2qhbqcyhh923qws-go-taskqueue-0.4.2/bin/tq`. The xhigh
   re-plant hazard is armed until the SystemNix package bump (row 19).

## c) NOT STARTED

By citation to the 19-09 report §c, re-checked at HEAD: everything the window MINTED is
still unchecked — verdict-file consumption, post-artifact silent-death diagnosis,
buried-skeleton fill shape, enrolled-repo crush-pin sweep command, released-reason render
(the five 21-25 rows), plus the 16-51/18-06 minted rows (RepoCrushModel parity, ensureCommitted
race, lastModelEffort table-test, override boundary shapes, flag-less/equals-form probes,
unusedfunc triage, SIGPIPE cure, eight block-less repos). Standing owner-blocked rows
unchanged (2435/2445, rows 19/1034/1553/1535/1895/1899/2430). This pass minted ONE new row
(§e1); archive sweep of finished reports is deliberately NOT run here — the open
"2026-12 status-index digest ritual" row owns it (the INDEX BLOAT WARNING fired at 494
live rows during this pass's own commit).

## d) TOTALLY FUCKED UP

By citation to the 19-09 report §d1-5 (lease-release class, xhigh death class, the
preflight's wrong first ship, the checkpoint amend break, daemon reflow churn) — plus the
chain grew:

1. **The done-prompt was released a FOURTH time (21:38:46) — attempt 5 is this dispatch.**
   Attempt 4 held ALL its artifacts committed (the report fill, index row, five TODO
   appends, CHANGELOG/FEATURES rows — landed 21:25→21:36 via footer-less daemon sweeps
   3dc89e50/8751477a/d092fd58/8796b1ce/8ffcb717) and a ZERO-byte verdict file
   (`/tmp/tq-verdict-41959420.json` + `4294718079.json`, both 21:10, 0 B). This is the
   post-artifact silent-death class's clearest instance yet: everything committed, the
   completion still never fired, and the reclaiming dispatch (me) had to re-verify.
   The rowed diagnosis (21-25 "Diagnose the post-artifact silent-death sub-class") now
   carries its strongest datapoint.
2. **The daemon stole this dispatch's staged skeleton mid-commit** (3ac6a31c, 2 files,
   footer-less): the pre-commit hook REJECTED my first commit attempt (footer not in the
   final trailer block — the 💘 attribution line is not `Key: value` shaped and breaks
   git's trailer parsing), and the add→commit gap widened by the hook run was exactly the
   window the daemon needed. Healed by the documented amend-mine fallback (`git show
   --stat` proved the sweep exactly-mine → amended into this dispatch's own footer
   commit, 09dc32b6, with the footer as a pure trailer block). Sixth+ live instance of
   the theft class, with a NEW trigger shape:
   the hook-fail window itself.

## e) WHAT WE SHOULD IMPROVE

1. **THE DOUBLE DISPATCH'S ROOT CAUSE — the committed window report names ZERO
   full-length task IDs.** `grep -o '\b[0-9a-f]{32}\b'` over the 19-09 report → 0 hits;
   every task is named truncated (a2cac60cdb, d1b3b4f7, d22508e9, d2250959ec, d2250973).
   `headWindowReport` matches full IDs ONLY (partial IDs are deliberately pinned
   no-signal by TestHeadWindowReportTable), so the resume preflight — the exact machinery
   this window shipped to kill re-dispatch burn — could not fire on the one report that
   covers this window, and the queue paid for attempt 5 over a fully committed
   same-window report. Contract gap: nothing in the done-prompt/statusPrompt contract
   REQUIRES the committed report to quote every window task's full 32-hex ID. **Minted**
   as this pass's single TODO row (statusPrompt `Window:` line + test pin + index-row
   template mirror).
2. **The fill contract needs one surface, two clauses**: the rowed buried-skeleton item
   (continue-skeleton instruction + append-commit fill) plus the full-ID evidence
   requirement above both land in the statusPrompt — one change, one pin battery.
3. **Attempt 4's fill landed ONLY via footer-less daemon sweeps** — its own footer commit
   never happened, so every artifact it produced is attributed only through
   heal/amend forensics. The one-invocation stage+commit discipline (16-51 §e3) remains
   the cure; this session adds the corollary that a hook-rejected commit must be retried
   IN THE SAME INVOCATION (stage-set intact), or the daemon wins the gap.
4. **Keep doing this**: the dispatch-time dedup contract + the surviving skeleton cut
   this re-dispatch to a ~25-minute verification-only pass instead of a full window
   re-derivation; the landing table above is entirely green. The window's machinery
   works — its failures are lease semantics and an evidence-shape gap, both now rowed.
5. **Small correction applied in passing**: the CHANGELOG `[Unreleased]` sentence "the
   window-report variant awaits its first re-dispatched window" was stale — a
   re-dispatched window occurred and did NOT resume (truncated ids). Corrected in place
   (Unreleased draft, not released history).

## f) NEXT THINGS

1. [MINTED this pass] statusPrompt report contract: committed window reports quote EVERY
   window task's full 32-hex ID (`Window:` line), pinned beside the verdict-first wording;
   README index-row template mirrors the requirement.
2. [ROWED 21-25] verdict-file consumption on preflight reclaim; post-artifact silent-death
   diagnosis (now with the attempt-4 all-artifacts-zero-verdict instance); buried-skeleton
   fill shape; enrolled-repo crush-pin sweep as one committed command; render
   `task.released`'s reason.
3. [ROWED 18-06] lastModelEffort table-test; override boundary shapes; flag-less line +
   equals-form probes; unusedfunc triage; pre-commit SIGPIPE cure; eight block-less repos;
   trio closeout-presence audit.
4. [ROWED 16-51] RepoCrushModel effective-pin parity (2449); `ensureCommitted` lock-ref
   race cure (2450).
5. [ROWED standing] stale 0.4.2 binary bump (row 19; re-verified live this pass), six
   model-less repos (2445, BLOCKED), 2026-12 digest ritual (INDEX BLOAT 494 rows fired
   during this commit), zero-cost completion ratification (2435 / earlier §g1).
6. Report-only smalls (fresh:skip): the hook-trailer rejection + daemon-race trigger
   shape belongs in the rowed commit-theft wrapper's narrative, not a new row; no other
   unrowed residue found — this pass re-verified rather than re-derived.

## g) QUESTIONS FOR THE OWNER

None new. The 19-09 report's three stand, each now with one more datapoint: zero-cost
completion ratification (§g1; the window-report variant's first would-be resume failed on
evidence shape, not on policy), attempt accounting for lease-expiry loops (§g2; this
dispatch is release #4 of one done-prompt, six releases across the window), and
buried-skeleton fill authority (§g3; this pass's amend-mine fallback over the daemon sweep
is one more live instance of the same shape).

## h) BAND DRIFT

**none recorded** — fresh journal read 2027-01-01 21:44 via
`tq facts --db /mnt/pool/services/tq/tq.db --type task.reprioritized`: 0 facts, all-time
zero, consistent with the 19-09 report's §h and the 14-41 pass. ADR-0015 accountability:
no priority moved in this window. (This pass read the live store via explicit `--db`,
avoiding the stale repo-root `./tasks.db` misdirection that hit the 19-09 session's first
read — rows 1034/1553's hazard, avoided rather than re-evidenced.)
