# 12-question ruling batch: TODO unblock + cite-gate module-path (2026-12-30 22-04)

Scope: the in-session 12-question owner ruling batch (crush-resume § rows), the
TODO_LIST unblock, the cite-drift gate `github.com/*` module-path change, and
the pool-harvest consequence discovered while writing this report. Session
window ≈ 21:00–22:05 CET. HEAD `4f5ee8f4` (three footer-less daemon folds:
`4f88a76c` 21:43, `60a7e28f` 21:47, `4f5ee8f4` 21:52 — all unpushed).
No tq code touched; docs + one bash gate only.

## a) FULLY DONE

1. **12 owner rulings collected** via the native question tool, 4 batches × 3:
   11 GO + row 12 answered with a counter-proposal ("why not just use
   `github.com/larsartmann/go-cqrs-lite/..`?"). Batches 1–2 were yes/no (no
   free-text channel); the owner corrected mid-flow and batches 3–4 used
   single_choice with fill-in.
2. **TODO_LIST.md ruling edits (15 + 12 exact-match edits)**: 11 crush-resume
   rows unblocked with `— GO 2026-12-30 (ruling batch N; research
   docs/research/2026-12-13_09-53_crush-sessions-and-resume.md[, lesson/tq-side
   note])` suffixes; section header re-dated ("owner go-ahead granted
   2026-12-30 in-session…"); row 1 body `(owner ruling 2026-12-12)` →
   `(ruled 2026-12-12)`; row 12 ticked DONE with the full receipt; dprint row
   (13) left `— BLOCKED: corpus-wide formatting…` untouched.
3. **Row 12 executed with premise-check first**: the two cite-drift findings
   were verified ALREADY SILENT at session start (gate `0 new, 7 baselined`;
   the 7 are unrelated pre-2026-11-01 grandfathered rows at TODO_LIST 581/665/
   666/891/989/1624/1852; the two cites carried the `../` prefix since
   `eb5f0cd3`, so `foreign_path` skipped them). The findings the row described
   had not printed since the prefixes landed.
4. **Owner's module-path cite form adopted end-to-end**:
   `scripts/check-cite-drift.sh` `foreign_path()` now skips `github.com/*`
   (dated comment: 2026-12-30 owner ruling), header "deliberate
   non-findings" section updated, self-test gained the module-path branch
   (fixture `docs/foreignmod.md` + rc/summary asserts; ok-line pin grown in
   the same change per the fleet countable-gate convention), and both foreign
   cites in the #205/#206 DONE rows rewritten to
   `github.com/larsartmann/go-cqrs-lite/…`.
5. **Verification battery**: cite gate `0 new, 7 baselined, 14 file(s)` rc=0
   before AND after the rewrite (the new cites are foreign-skipped, verified
   by the self-test branch, not by luck); `check-cite-drift.sh --self-test`
   rc=0; `check-todo-list.sh` rc=0, 0 structural, advisories 180 → 169 (the
   11 `UNBLOCKED-OWNER-GATED` warns my first suffix wording added — the
   heuristic fires on the literal word "owner" — were rephrased away); grep
   receipts: 11 GO markers, 0 stale `BLOCKED: owner go-ahead` suffixes,
   exactly 1 remaining 2026-12-13-triage blocker (dprint row); 
   `check-script-syntax.sh`: zero findings for `check-cite-drift.sh` (its
   `1 failed` is the pre-existing `heal-daemon-sweep.sh:542 newtip_sweep`
   SC2034 red, standing row, red since 2026-11-29).

## b) PARTIALLY DONE

1. **The 11 GO rulings are recorded, but their WORK state is unverified
   against the 2026-12-15 session**: the status index row
   (`docs/status/README.md` 2026-12-15 entry) reports 13 of the 19
   crush-resume items ALREADY LANDED IN CODE at `ea8a8f90` (verified tonight
   as an ancestor of HEAD; its stat shows `resume_progress_test.go` +
   `calibration_resume_test.go`) — with "rows unticked" named as that
   session's own OPEN item. Mapping its landed/OPEN claims onto tonight's 11
   rows (claims NOT re-verified tonight): row 1 core facts/ladder LANDED
   (rendering tail open), row 2 LANDED, row 3 LANDED, row 4 LANDED, row 5
   DONE (recomputed: 13 fresh / 14 gate / 9 dead / 10 cancelled), row 8
   LANDED, row 10 strip LANDED; rows 6, 7, 9, 11 OPEN (plus row 1's
   `tq show`/parked/web rendering tail).
2. **The pool harvested the unblock**: batch task `000001a2c8b47cbf520b03d2cc1800000000`
   (dedup `batch:bff1ec4bcb04dccf`, rows 1–5 as ONE 5-item batch, 150-min
   timeout) minted ~21:48 and was RUNNING at 22:04 (attempts 0; its last
   preflight error line shows the dirty-tree refusal from my edit window —
   it claimed cleanly after the daemon swept at 21:52). Rows 6–11 remain
   unminted (one-in-flight-per-repo pacing); a second batch looms after the
   first completes.
3. **Attribution**: the session's edits landed as 3 footer-less daemon folds
   (see header). Unpushed, so the heal window (`scripts/heal-daemon-sweep.sh`)
   is open; heal-vs-accept is the owner call (§g3 class).
4. **ci-local**: every gate I touched ran green directly, but the full wired
   battery (where tick-claims 54>35 and dprint are known red NOT mine) did
   not run.

## c) NOT STARTED

1. Per-row landed-vs-open verification against `ea8a8f90` (top priority,
   §b1) — without it the pool pays agents to re-implement landed code.
2. CHANGELOG `### Internal` entry (O14 policy) for the `github.com/*` skip.
3. COVERAGE.md row check for the cite-drift gate.
4. Durable recording of the interaction ruling (single_choice-with-fill-in
   over yes/no for owner rulings) — belongs in crush-config
   `references/lessons.md`, which needs a commit in THAT repo.
5. Rows 1–11 implementation residue beyond what `ea8a8f90` already carries
   (exact residue unknown until §c1 runs).
6. dprint row 13 (still blocked on triage); whether tonight's TODO edits
   worsened the backlog file's dprint state is unchecked.

## d) TOTALLY FUCKED UP

Nothing red at HEAD — every gate touched is green and the one red
(`check-script-syntax` 1 failed) is pre-existing and rowed. Honest damage
assessment, worst first:

1. **The wholesale unblock raced a landed-work record I never read.** I armed
   11 rows from ROW TEXT; the 2026-12-15 index row two lines below my new
   index row says most of the substance landed at `ea8a8f90` with "rows
   unticked" as its own OPEN residue. The pool minted within minutes of my
   edit and a paid 150-min session is re-working possibly-landed code RIGHT
   NOW. The section header's dedup receipts covered ROW-text dedup, not
   WORK-state dedup — I treated a stale row as a true premise (the repo's own
   convention is "premise-check first"; I ran it for row 12's gate but not
   for the section's implementation state).
2. **Asked a stale-premise question**: row 12's "two findings the check
   prints" were already silent — the owner ruled on a cure for something
   already cured. The question should have led with "already silent; adopt
   your cite form?"
3. Process stumbles, all self-caught in-session: first question call errored
   (270 > 240-char cap, constraint unread); batches 1–2 gave the owner no
   free-text channel (his correction: "use multiple!"); one edit refused
   (grep/sed read ≠ View-before-edit); first TODO edit batch grew the
   advisory-warn count +11 because I baselined the cite gate but NOT the
   todo gate before editing (observe-first honored selectively).

## e) WHAT WE SHOULD IMPROVE

1. **Premise-check rows against the status index + code BEFORE asking the
   owner anything about them.** Row text rots; the index had the answer two
   days before the question.
2. **Baseline every gate an edit can touch**, not just the obvious one —
   the todo-gate heuristic surprise was fully avoidable.
3. **Default to single_choice (fill-in) for owner rulings**; yes/no only for
   pure propositions — an owner ruling without an amendment channel is a
   truncated answer.
4. Read tool constraints (240-char question cap) before composing batches.
5. View-before-edit even when grep/sed already showed the bytes (tool
   contract, one wasted call).
6. **Narrow rows to true residue before re-arming harvest** when a section's
   substance may be partially landed — "GO" on a stale row mints duplicate
   work.
7. Resolve the commit-first-vs-no-commit tension with a standing per-repo
   ruling (§g3): the gates advise stage+commit first; the assistant rule
   forbids committing unasked; tonight the daemon folded footer-less as a
   result.
8. Record the single_choice preference durably (crush-config lessons) so the
   correction never needs repeating.

## f) NEXT (44 items; [NEW] = this session's residue, [ROW] = standing row)

Urgent [NEW]:
1. Rule on the RUNNING batch `000001a2c8b47cbf…` — cancel (then narrow) vs
   let it finish as a paid verify-and-tick pass (§g1).
2. Verify `ea8a8f90` against each of the 11 GO rows; tick/close landed
   halves, narrow the rest to true residue BEFORE any further pool tick.
3. After narrowing: let the pool harvest the TRUE residue (expected open:
   row 1 rendering tail, 6 trailer-first, 7 observability, 9 docs truth,
   11 Q3 annotate — per the 12-15 OPEN list, minus whatever ea8a8f90's
   "lineage helper unwired" note re-scopes).
4. Heal-or-accept the 3 footer-less folds `4f88a76c`/`60a7e28f`/`4f5ee8f4`
   (unpushed; §g2).
5. CHANGELOG `### Internal` entry for the `github.com/*` skip (O14).
6. Full `./scripts/ci-local.sh` on the touched tree (the gate's wired
   context; also re-baselines the known tick-claims/dprint reds as not-mine).
7. Confirm COVERAGE.md carries the cite-drift gate row; add if absent.
8. Record the single_choice-over-yes/no ruling in crush-config
   `references/lessons.md` (commit in that repo).
9. Decide whether `foreign_path` should learn other forges (gitlab.com,
   sr.ht) — recommend YAGNI until a real cite appears.
10. Check whether tonight's TODO edits worsened the backlog file's dprint
    state (fold into row 13 when triaged).
11. Confirm the minted batch's itemKeys (`todo:7a90e43a…` ×5) won't fork
    when rows are narrowed/re-ticked (text edits change keys; no completed
    keys exist for these rows, so safe — verify at the next `tq tasks`).

The 11 GO rows' substance [ROW, crush-resume § — narrowed by item 2]:
12. Row 1 residue: lineage rendering in `tq show` retry trail +
    `tq tasks --parked` + web UI (12-15: "lineage helper unwired").
13. Row 6: `ExtractSessionID` trailer-first (Windows-gated redaction test).
14. Row 7: rate-limit observability bundle (calibration reset-parse column,
    pool-health parks lane, `tq calibration` filter).
15. Row 9: docs truth pass (stale `--verbose` rationale comment + glossary
    Session resume entry + research-note link).
16. Row 11: §g Q3 of the 2026-12-12 audit annotated inline (Q1/Q2 untouched).
17. Row 1 tail: README operator note + ADR decision-block date + conform-pin
    receipt (verify which of these ea8a8f90 already carries).

Standing blocked rows noticed tonight [ROW, not re-minted]:
18. Row 13: dprint green for the four docs (BLOCKED: corpus formatting).
19. Facade §g1: raise five stale go directives to 1.27.4.
20. Facade §g2: farewell tag vs frozen tags for retired queue/{sqlite,
    postgres} proxy modules.
21. Facade §g3: heal or accept the five footer-less folds 8aa1c81d→11afb00d.
22. IO §a: host `MemoryMin=256M` on the tq-agent-pool unit (owner host act).
23. IO §g2: llama-vlm-cap.service GGUF streaming investigation.
24. monitor365: per-service IO/PSI attribution.
25. monitor365: zram swap-in-rate alert.
26. Crush-store prune script + timer (owner D1).
27. §g1: engine-tier span boundary ledger entry shape.
28. §g2: closeout-less completion ruling (feeds the presence gate).
29. Gated digest-sweep helper (scripts/digest-sweep.sh).
30. Archive-counter honesty gate (README counter vs `ls | wc -l`).
31. Archived-report discoverability gate.
32. F004/F005 waiver re-litigation no later than 2027-05-31.
33. cmdServe `composition.New` error path: close the store.
34. BuildFlow disk reclaim (state DB VACUUM + cache delete).
35. BuildFlow binary rebuild/reinstall + PATH precedence.
36. File buildflow result-cache staleness upstream (after 35).
37. Pin the lint-evidence receipt convention (AGENTS §Conventions, budget).
38. `go mod tidy -diff` parity leg in check-gomod-sync.sh.
39. Hunt the `-mod=mod` go.sum/go.work.sum re-planter.
40. AGENTS.md LSP carve-out scope fix (+ sanctioned size twin reset).
41. Fix check-gomod-sync.sh's go.work.sum FAIL hint (+ self-test pin).
42. Status-index digest ritual (423 live rows vs 400 threshold).
43. go-cqrs-lite#205 ship-gate: wire cqrsprometheus + adapter, retire F004.
44. go-cqrs-lite#206 ship-gate: bump pinned cqrs-lint + quiet repro.

## g) QUESTIONS (asked via the native tool after this report)

1. The RUNNING batch (cancel-and-narrow vs paid verify-and-tick) — §b2/§d1.
2. The 3 footer-less daemon folds — heal while unpushed, or accept?
3. Commit-first standing authorization for this repo's sessions?

fresh:skip (§f items 1–11 are THIS batch's own residues and the owner ruling
loop is open — harvesting them into TODO_LIST while the questions are pending
would mint the same duplicates this report warns about; items 12+ are standing
rows already in TODO_LIST; harvested on owner instruction).

— session record ends; instructions pending —
