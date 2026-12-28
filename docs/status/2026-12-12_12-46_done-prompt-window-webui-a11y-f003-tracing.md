# Done-Prompt Window (reported 2026-12-12) — webui a11y wave (span 2026-11-29 01:09→04:35) + F003 tracing re-litigation

**Created:** 2026-12-12 12:46 · done-prompt agent (task 000001a269f9b0bdce240097494000000000) · backlog basis: 11 window tasks + their closeout reports + journal probes + TODO_LIST/HEAD @ 2e951088→6a73a215
**Dispatch dedup:** full pass — no earlier window report names this task set. The nearest window report (`2026-11-29_01-39_done-prompt-window-facade-webui-design-reviewer-fixes.md`) covers a window ENDING 11-29 00:36, before this window's earliest closeout (01:09); all eleven task ids grep to their own `tasks/` closeouts plus this report only.

**Window inventory (11 tasks, all attributed via `tasks/` closeouts or footer commits):**

| #  | Task                                 | Completed         | What it was                                                                                                                                                                 |
| -- | ------------------------------------ | ----------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1  | 000001a224876ae65da4ab58589f00000000 | 11-29 01:09       | 5-item webui/UX batch (rows 2260-2264): agent-pane count announcements, AGENTS bounded-surfaces note, per-project DLQ jump, `tq answer` + copyable command, board-lane flex |
| 2  | 000001a224b0aafa5bde46cd650700000000 | 11-29 02:02       | 3-item a11y batch (rows 2268-2270): dark-emulated axe pass, fact-tone WCAG retune, landmark-unique cure                                                                     |
| 3  | 000001a224b9bfa7e5d2dcc2ad0500000000 | 11-29 02:20       | Reviewer fix (high): stale jstest harness pins in `check-webui-js.sh` (21/22 vs live 29)                                                                                    |
| 4  | 000001a224b9bfb4732fe449108500000000 | 11-29 02:33       | Reviewer fix (medium): `agentsDocMaxBytes` reset lineage records skipped                                                                                                    |
| 5  | 000001a224f54800d42c9ccee54b00000000 | 11-29 02:56       | Tone batch (rows 2271/2272): a11y fixture journal seeds success/warning facts; library Scrollback tone audit                                                                |
| 6  | 000001a2250c3ada673d841635d400000000 | 11-29 03:21       | 5-item tone-residue batch (rows 2273-2277): completed-detail axe page, chromium cache, drift-pin observation, feed-pin scoping, facttone lint                               |
| 7  | 000001a22510b72d8b1751907afe00000000 | 11-29 03:40       | Reviewer fix (medium): four unindexed 2026-11-29 closeout reports                                                                                                           |
| 8  | 000001a225355f876d00a5c647e500000000 | 11-29 03:57       | Chromium-cache path unification (row 2283): one canonical `/tmp/tq-chromium-shot`                                                                                           |
| 9  | 000001a22539e83b202dbcb0d6af00000000 | 11-29 04:18       | Reviewer fix (medium): 16 dead-sha cites cured to fork-record arrows                                                                                                        |
| 10 | 000001a22539e866affced607c5900000000 | 11-29 04:35       | Reviewer fix (low): `bodySlice` symmetric end-marker Fatal                                                                                                                  |
| 11 | 000001a265ce9c67bef4431ae5c100000000 | 12-12 12:10-12:14 | cqrs-lint F003/F004/F005 owner-waiver re-litigation: `TQ_OTEL` tracing knob adopted, F003+F005 waivers retired, F004 kept                                                   |

Note on #11's id: the dispatch payload carried one extra trailing zero (37 vs the actual 36-char id); prefix greps resolve. Trivial, but exact-match tooling would miss — recorded as an improvement finding.

## a) FULLY DONE

Every claim below was re-verified at today's HEAD (2e951088→6a73a215, the skeleton amend's fork pair) — by direct code grep, live gate runs, or a fresh `go test` receipt — not just taken from the closeouts.

**Webui a11y wave (tasks 1-10), all landed and green at HEAD:**

1. **Agent-pane accessible noise cure** (task 1, row 2260; `69603622→577b37e7`): the live agent feed's raw lines are `aria-hidden="true"` noise; the accessible interface is the `role="status" aria-live="polite"` count region carrying the 200-line cap note (`internal/webui/layout_templ.go:248`, verified in the generated template at HEAD). First reveal no longer reads the whole backlog.
2. **Dark-emulated axe pass** (task 2, row 2268; `d5ef032f→1494314e`): `TestA11yAxeSeededPages` now scans both schemes through the real bootstrap path — CDP `Emulation.setEmulatedMedia` `prefers-color-scheme: dark` (`internal/webui/a11y_test.go:140`, verified) — and caught a REAL shipped dark violation on landing: `.tc-log` unlayered `text-blue-600` dark retune beat the layered dark utility at 3.15:1; fixed to blue-400 (9.33:1). The fix's CHANGELOG row is live under `[Unreleased]→Fixed`.
3. **Fact-tone WCAG retune** (task 2, row 2269; `1f160d75→82115722`): light green-600 3.30:1 → green-700 5.02:1, amber-600 3.19:1 → amber-700 5.02:1 (`--color-green-700`/`--color-amber-700` verified at `internal/webui/theme.css:62,64`); `TestFactToneContrast` cross-checks table vs class so they cannot drift.
4. **Landmark-unique cure** (task 2, row 2270; `4553a080→0061f5fa`): DLQ table caption renamed "Dead-letter queue window"; axe 0 serious/critical on all scanned pages in BOTH schemes.
5. **Stale jstest pins cured** (task 3, row 2171 twin; `de839fc4→c02fa59f`): `check-webui-js.sh` pins bumped 21/22 → 28/29 matching the live 29-test harness; `--self-test` green; the harness has since grown to 29 exactly as pinned (subagent re-verified the gate live today).
6. **Reset-lineage records restored** (task 4; `b8795d78→1b4c1117`): the 28_250→28_560 `agentsDocMaxBytes` reset now carries BOTH its comment line (`cmd/tq/facts_json_test.go:23`) and the `docs/agents-size-resets.md` ledger entry; the twin gate derives its budget from the const, so it re-synced by construction.
7. **Tone seeds + premise-stale resolution** (task 5, rows 2271/2272; `339de9b4→9438e233`, `11c2a54a→a7d18751`): the a11y fixture journal seeds `task.completed` + `task.requeued` facts into the feed window via type-filtered claims (server-pinned by `TestRenderBudgetSeededCounts`); the Scrollback audit resolved its row premise STALE — templ-components v1.27.0 already emits AA-passing tones — and landed `TestLibraryScrollbackToneDrift`/`ToneContrast` pins so a dep bump forces re-audit.
8. **Five-item tone-residue batch** (task 6, rows 2273-2277, one commit each): completed seed's detail page in `a11yPages` (axe 8 page×mode scans green), chromium cached at the canonical path, drift-pin token branch observed-failing then byte-identical revert, tone-seed pin slice-scoped via the new `bodySlice` helper, `facttone_test.go` clean of all 8 golangci advisories.
9. **Closeout indexing cure** (task 7; `7bd42204→1768b45e`): the four unindexed 2026-11-29 closeouts gained index rows; `check-status-index.sh` is green at HEAD (it ran green during my own skeleton commit).
10. **Chromium-cache unification** (task 8, row 2283; `117422b7→39f1a52c`, on-sight `d79c42c3→a9a4a59a`): one canonical `/tmp/tq-chromium-shot` across `scripts/webui-shot.sh` (fallback recipe at `:12,:100-101`, verified), ci-local and the Go gates' `chromeBinary` (new cache fallback after env/PATH before skip); all three resolvers aligned on `chrome-headless-shell`; CHANGELOG Internal row with BEHAVIOR CHANGE flag.
11. **Dead-sha cure** (task 9, row 2309; `54c3891f→6badaa63`): all 16 bare pre-heal cites reshaped to arrow fork-record pairs; gate `rc=1→rc=0` (2070 baselined, 0 new); `verify-fork-record.sh` patch-id proof on the rebase-class pair.
12. **Symmetric slice guard** (task 10; `0f754e98→579ea0b7`, `5ae7e3f4→5ce49918`): `bodySlice` takes `*testing.T` and Fatals on EITHER marker missing (`internal/webui/renderbudget_test.go:179`, verified) — renaming/hoisting a marker can no longer silently widen a pin to EOF; symmetric empty-slice Fatals for the table/DLQ slices cured a pre-existing `dlq[0]` panic path.
13. **My own HEAD receipt**: `GOEXPERIMENT=jsonv2 GOWORK=off go test ./internal/webui/ -count=1` → `ok … 15.877s`, rc=0 (log `/tmp/webui-verify-2026-12-12.log`). The whole wave's surface compiles and passes 13 days later.

**F003 tracing re-litigation (task 11, completed today 12:10-12:14):**

14. **`TQ_OTEL` tracing knob shipped** (`cmd/tq/tracing.go` at HEAD, 1888 B): `TQ_OTEL=console` registers global OTel providers at `tq serve`/`tq api` bootstrap and exports the readmodel fold's spans (`projectionhost.handle_event` + `drain` per folded fact, with `cqrs.projection.name=readmodel`, `task.enqueued` attributes); unset/`off` = no-op globals; unknown values refused naming the valid modes. Live span smoke captured 2026-12-12 (quoted in the `.cqrs-lint.json` F003 retirement comment).
15. **Waiver outcomes recorded**: F003 RETIRED from `rules.disable` + `disable-reasons` + `policy.owner-waivers` (verified at HEAD: owner-waivers now holds exactly F032 + F004 until 2027-06-01); F004 KEPT with its reason upgraded to the re-litigation verdict (cqrsprometheus is bus-agnostic, the only bus-free instruments are rare health-transition counters, fold-latency histograms would be tq-private hand-rolls the waiver bars); F005 RETIRED (additive growth is the version story). Footer commits `489575bc` (F003), `7aceb287` (F004), `b4008bba` (F005), `b0bc42e5` (gofmt residue), all carrying the task's trailer.
16. **CHANGELOG + FEATURES brought current**: the `TQ_OTEL` Added row exists (verified verbatim); this session added the missing FEATURES row for the knob and corrected two stale pinned-version claims (see §e).
17. **Sibling-session note (NOT this window's work, for boundary honesty)**: the 12:28 task (`000001a269f9aeed…`) filed go-cqrs-lite#205/#206 and ticked rows 2327/2328 — its closeout exists; I cite it only to disambiguate the F004 overlap.

## b) PARTIALLY DONE

1. **TQ_OTEL instrumented surface is projectionhost-only**: the queue engines (`queue/{sqlite,postgres}/v4`) emit ZERO spans — the re-litigation verified instruments-without-bus holds for the projection host only and ACCEPTED the engine-tier gap as the boundary. The knob works; the boundary is a design decision, not a defect — but it is currently recorded only in `.cqrs-lint.json` comments + CHANGELOG prose, not in `docs/platform-divergence-ledger.md` (§g1).
2. **F003 task has NO closeout report** (`ls docs/status/tasks/ | grep a265ce9c` → empty): the work is otherwise fully traceable (4 footer commits, policy comments, CHANGELOG rows, ticked rows 2326/2329), but the close contract's report leg produced nothing for it — the first closeout-less completion since the 000001a141d63a4b retro-closeout incident (row 1116 precedent). Additionally, the load-bearing source file `cmd/tq/tracing.go` rides ONLY the footer-less daemon commit `0eb5c14e` (12-11 18:54, "Auto-Commit-Group: cmd") — none of the task's footer commits touch it, so footer greps for this task never surface the knob's implementation.
3. **chromeBinary cache fallback cost unruled**: bare `go test` runs on cache-bearing hosts now execute the browser gates (~+25s) instead of skipping — a deliberate trade whose policy ruling is still open (03-57 §g1 question, folded into row 2279's helper design).
4. **Fork-record pair proofs 1/4 mechanical** (task 9): only the rebase-class pair is patch-id verified; the fold/amend supersets rest on record files + prose. Cure rows minted (`--fold` subset-proof mode; amend-persists-record).
5. **Axe scan surface doctrine open**: "4 pages × light/dark" is practice, not a ratified surface (~2.8s/page, gocognit pressure); row 2284 owns the ruling.
6. **ci-local full battery unrunnable for 13 days**: preflight dies on the toolchain-pins red (8 stale setup-go pins vs bare go.mod floors, verified live at HEAD today, rc=1) — every window task since 11-29 verified scoped-gates-only and said so honestly. The wave (v0.4.3) that unblocks it is owner-gated (row 19 + row 90 chain).

## c) NOT STARTED

Backlog the window skipped; states re-verified at HEAD today:

1. **check-toolchain-pins still red at HEAD** (8 FAIL: setup-go 1.27.4 ≠ go.mod floor 1.27 in ci.yml ×7 + fuzz.yml ×1) — row 19 (BLOCKED: owner directive wave) + the minted GOTOOLCHAIN minor-only-floor derivation guard row. The 02-20 closeout's owner question (bare `1.27` vs full `1.27.4` floors) is still unanswered.
2. **check-script-syntax still red at HEAD** (SC2034 `newtip_sweep` unused, `scripts/heal-daemon-sweep.sh:542`, from footer-less daemon folds 80125e8b/4a142ed3) — row 2312, re-verified live today (rc=1, 151 ok / 1 failed).
3. **v0.4.3 release wave** — still uncut (row 90 chain; predecessor §f item 3); every cmd/tq at-pins build stays broken by design until it lands.
   3b. **check-dead-sha-refs red at HEAD on 4 FOREIGN cites** in the 2026-12-11_00-39 owner-session report (four bare SHA cites at :21/:48, each "commit exists, unreachable from HEAD"; re-verified live today, noticed in passing; foreign file, not cured by this session — minted below).
4. **Monthly digest/archive sweep** — INDEX BLOAT now 439 live rows (>400 advisory); docs-gates cadence still green (240 unarchived < 280, oldest 72d < 75d) but both buffers are ~2 weeks from tripping. Row 82 + predecessor §f item 1 own it; not re-minted.
5. **DLQ window rulings** (rows 2265/2266/2284: constant-vs-flag, dead-in-ledger, "newest" semantics, axe surface) — owner-first, untouched.
6. **O7 index-exemption contradiction** (README header clause vs AGENTS convention vs the reviewer finding that spawned task 7) — rowed for ruling, untouched.
7. **bodySlice contract test + `countFeedLines` conversion + webui gopls sweep** — minted rows from task 10's closeout, all open.
8. **Render-budget/a11y lint advisory rows** (2280/2281/2282: TestA11yAxeSeededPages gocognit 44>25, TestRenderBudgetLayout 32>25, agentfeed scannererr) — open.
9. **Dispatch-lag investigation** (row 2297) — untouched; THIS dispatch adds a fresh worst-case data point: the webui wave's last task completed 11-29 04:35 but its done-prompt fired 12-12 12:46 (13 days), vs the row's named 5-day lag.
10. **Owner push + SystemNix deploy chain** (rows 2248/2251, BLOCKED owner) — unchanged.

## d) TOTALLY FUCKED UP

1. **commit-last ordering was the window's dominant self-inflicted incident — again, and again**: task 1 (4 sweeps/3 heals/cite-cure cascade), task 2 (repeated the PRIOR window's §d1 hours after reading it — 3 sweeps/2 heals), task 5 (3 more sweeps healed), task 6 (3 more, ~4 wasted rounds), task 7 (1), task 8 (2 during closeout), task 10 (1). Roughly a dozen daemon sweeps and heals across ten tasks, each burning paid rounds on a convention every agent had just read. Task 2's own §e said "if it fails a 3rd window it needs a hook" — it failed three more times the SAME DAY.
2. **The pre-push gate has been silently unrunnable for 13 days**: ci-local's preflight dies deterministically on the toolchain red (first recorded death 11-29 02:21). Ten closeouts honestly recorded "NOT run: full ci-local" — but the effect is that the repo's strongest gate has produced zero full-battery evidence for two weeks while 20+ task closeouts accumulated "green" claims of scoped scope only.
3. **tracing.go's footer-less attribution** (§b2): the F003 task's headline artifact is daemon-attributed; its footer commits carry only tests/policy/docs. A footer-based audit of task 11 finds no implementation commit.
4. **A closeout-less completion** (§b2) — the report leg of the close contract has no mechanical check, and this window's task 11 silently skipped it.
5. **Verified-but-wrong claims caught only by luck or reviewers**: task 2 nearly shipped a junk write by probing the verdict channel with a bare `tq verdict` (17 junk bytes into `$TQ_RESULT_FILE`, saved by last-wins); task 9 dropped the words "bash guard's" from a frozen report by reflow-by-reconstruction (caught by re-read, no gate would catch it); task 9/7 both read lying rcs through pipes (`| head; echo $?`); task 10's self-review nearly shipped a FALSE regression claim about the `dlq[0]` panic path; task 3's predecessor verified the raw harness line while the pinned `--self-test` surface failed by construction.
6. **Test-infrastructure nits shipped on landing**: FakeAgentES wired `fail()` to `addEventListener("error")` while the code uses `onerror` (task 1); scratch Go source written INTO the repo tree — daemon food (task 6); a manufactured empty-commit false positive of the daemon-sweep alarm (task 2).
7. **Stale doc claims this session found and fixed in place** (docs-health VERIFY): FEATURES.md pinned templ-components "v1.17.0" (actual v1.28.0) and go-health-dashboard "v0.8.1" (actual v0.15.0) — version prose with no re-derivation rots silently; both corrected today.

## e) WHAT WE SHOULD IMPROVE

1. **Make commit-first mechanical, not advisory.** A dozen heals in one window, recurring across windows, each agent freshly warned by AGENTS.md. The pre-commit hook already intercepts; a PreToolUse nudge on edit-then-gate sequences (or a `commit-task.sh` wrapper with a locked edit→add→commit shape) is the structural cure — row 2308 (atomic doc-commit path) is minted but undispatched; task 6 proposed exactly this ("commit-first always") and then task 8 raced the daemon twice more the same day.
2. **Gate the closeout report leg.** Every footer commit's task id should resolve to a `docs/status/tasks/` closeout (or an explicit exemption class for docs-only/policy tasks) — the `check-status-index.sh` TRAILER WARNING is the right shape to extend; task 11 is the live motivating instance.
3. **Heal-or-account for 0eb5c14e.** While the window is unpushed, fold the tracing.go daemon commit into the task's footer span (`heal-daemon-sweep.sh --from`/`--retitle`); if already pushed, record the attribution gap in the ledger instead.
4. **Receipt realism**: a receipt produced by re-running a COPIED block of ci-local (task 6 item 2) proved nothing about the script; task 6's own improvement ("run the real entrypoint or self-test-pin copied blocks") was correct and is rowed (2279) — dispatch it.
5. **rc discipline as reflex**: two pipe-masked rc reads in one window (tasks 7, 9). The `> file 2>&1; echo rc=$?` shape belongs in the bash-guard advice row, not just AGENTS prose.
6. **FEATURES version claims should re-derive from go.mod** (or gain a standing gate) — hand-pinned versions drifted ~11 minor versions on two libraries without any gate noticing (the BUILD rule "prefer a standing gate that re-derives doc numbers" exists; it just isn't wired here).
7. **Window-dedup at dispatch worked** — this dispatch's dedup grep correctly found no same-window report and avoided a full duplicate pass (the 17-task double-dispatch class stays cured).
8. **Dispatch-payload ID hygiene**: task 11's id arrived with one extra trailing zero. Harmless for prefix greps, fatal for exact greps — the queue should validate the id shape it stamps into prompts.
9. **Keep the wave's verification gains**: observe-first (capture the failing output before pinning) was credited by tasks 5, 6, 9, 10 independently; the two-tick and greps-with-receipts conventions held. The window's process debt is concentrated in ordering (§e1) — everything else held.
10. **Citing an unresolved dead sha verbatim in a report or TODO row multiplies the dead-sha gate's findings** — this session did exactly that (4 foreign findings → 16, twelve self-inflicted, cured in the same session by describing the cites as file:line and letting a gate re-run produce the inventory). A report that DOCUMENTS a dead-cite finding must not itself become a new cite source: name the file+lines, or baseline through the gate's own mechanism.

## f) UP TO 50 NEXT THINGS

Existing open rows cited by number; new mints (★) carry dedup receipts and land in TODO_LIST below (hard cap 10):

1. ★ **FEATURES pinned-version gate**: a small `check-features-versions.sh` (or FEATURES prose convention) re-deriving every `<library> vX.Y.Z` claim from go.mod — live 2026-12-12: two stale pins (templ-components v1.17.0 vs v1.28.0, go-health-dashboard v0.8.1 vs v0.15.0) corrected in place; no gate would have caught either. (dedup: FEATURES-version greps = 0 rows)
2. ★ **Closeout-report presence check**: extend `check-status-index.sh` (or a sibling) to WARN when a Task-Queue-ID footer commit's task has no `docs/status/tasks/` closeout — live instance: task 000001a265ce9c67bef4 completed closeout-less 2026-12-12; precedent row 1116 was a manual retro-closeout. (dedup: trailer-warning rows own the id↔trailer leg, not report presence)
3. ★ **Heal 0eb5c14e**: fold/retitle the footer-less daemon commit carrying `cmd/tq/tracing.go` into task 000001a265ce9c67bef4's footer span while unpushed (`heal-daemon-sweep.sh` rails; verify contiguity first), else record the gap. (dedup: 0eb5c14e/tracing.go greps = 0 rows; class owned by rows 2235/2236, instance unowned)
4. ★ **TQ_OTEL span smoke**: make the 2026-12-12 live span capture repeatable — a smoke (or `internal/webui`-style Go test) running `tq serve` with `TQ_OTEL=console` against a scratch journal and asserting `projectionhost.handle_event`/`drain` spans appear, so the F003 retirement's evidence stays reproducible after refactors. (dedup: otel smoke greps = 0 rows)
5. ★ **Platform-divergence-ledger entry for the engine-tier span gap**: the F003 retirement's accepted boundary (queue engines emit zero spans; projectionhost-only) is recorded in `.cqrs-lint.json` comments but not in `docs/platform-divergence-ledger.md`, the file that owns every designed tq-vs-go-cqrs-lite divergence with a revisit date — BLOCKED on the §g1 ruling (permanent boundary vs revisit-dated).
6. <!-- fresh:skip: rowed at TODO_LIST row 19 + the minted GOTOOLCHAIN minor-only-floor guard row; citation only, not re-minted --> Row 19 + the GOTOOLCHAIN guard row: cure the toolchain red (owner floor ruling first) — the 13-day-unrunnable pre-push gate is the repo's largest standing risk (§d2).
7. Row 2312: cure the SC2034 `newtip_sweep` red at `heal-daemon-sweep.sh:542` (still live today).
8. Row 90 chain: cut the v0.4.3 wave after the owner push (unblocks ci-local + cmd/tq at-pins).
9. Rows 2265/2266/2284: the DLQ-window + axe-surface owner rulings, then implementation.
10. <!-- fresh:skip: rowed at row 82 + the December digest-ritual row appended 2026-12-12; citation only, not re-minted --> Row 82 / predecessor §f item 1: the monthly digest+archive sweep before INDEX BLOAT (439) or cadence (240/280, 72d/75d) trips.
11. Row 2297: dispatch-lag investigation — this window adds the 13-day worst-case instance (webui wave closed 11-29 04:35, done-prompt 12-12 12:46).
12. Row 2284-adjacent: O7 contradiction ruling (row minted by task 7).
13. Rows 2278-2282: the undispatched task-6 minted set (paint-check promotion, real-script receipt, renderbudget lint, a11y gocognit, agentfeed scannererr).
14. Task 10's minted set: bodySlice table-driven contract test, `countFeedLines` onto bodySlice, webui gopls sweep.
15. Task 9's minted set: `verify-fork-record.sh --fold` subset-proof mode, amend-persists-fork-record, AGENTS minimal-span one-liner (row exists — the last is this window's own §e5 cousin).
16. Row 2279: shared chromium realize helper + the +25s fallback ruling.
17. Row 2283's follow-up section (rows at TODO 2311-2313): SC2034 cure (dupe of #7's row), cache post-reboot story.
18. Row 2171-adjacent: mechanize the pins convention at edit time (tq-edit-advice jstest note — minted row from task 3).
19. Task 4's minted set: reset-lineage consistency gate + tq-edit-advice agentsDocMaxBytes note.
20. Rows 2248/2251: owner push + SystemNix deploy, then archive the green battery receipt and re-verify docs-gates without override.
21. Standing: keep the renderbudget/axe gates green under TQ_CHROME_BIN as webui residue rows land; re-run `nix build .#checks…vendor-hash` after any go.mod move; the two foreign-red bystanders (§c1/§c2) are the natural first dispatches once the owner rules the floor format.
22. ★ **Cure the 4 dead-sha cites in `docs/status/2026-12-11_00-39_git-sync-push-timing-guard-fix.md`** (two at :21, two at :48; run the gate for the SHA inventory): re-resolve each to its reachable counterpart (arrow fork-record pairs) or baseline with a dated reason — live 2026-12-12, gate rc=1; the existing census row owns 11 SHAs in the 2026-11-19/20 reports, not this file. (dedup: 2026-12-11 report greps = 0 rows)

(No further mints — the remaining wave residue is exhaustively rowed by the closeouts; re-listing would mint paid duplicates.)

## g) UP TO 3 QUESTIONS

1. **Engine-tier span boundary — permanent or revisit-dated?** The F003 re-litigation accepted "queue engines emit zero spans" as the boundary and retired the waiver. Should that boundary enter `docs/platform-divergence-ledger.md` as a designed divergence with a revisit date (the ledger's own convention), or is the `.cqrs-lint.json` comment its canonical and final record? Decides mint #5's shape.
2. **Is closeout-less completion acceptable for policy/docs-only tasks?** Task 11 completed with no closeout report (verdict-only). If acceptable, the presence check (mint #2) needs an exemption class; if not, it should be a hard gate. The 000001a141d63a4b precedent (row 1116) suggests "not acceptable", but no ruling is recorded.
3. **Floor format for the toolchain wave** (re-asked because it now blocks every full-battery claim, 13 days running): bare `1.27` floors with the gate comparing minors, or full `1.27.4` floors restored? First asked by the 02-20 closeout §g1; nothing has moved.

## h) BAND DRIFT

**None recorded.** `tq facts --type task.reprioritized` returns 0 facts in every journal readable from this shell (the cwd-fallback `./tasks.db` and the pool state db at `~/.local/state/tq/tasks.db`) — zero reprioritized facts have EVER been recorded, consistent with the predecessor window report's finding. The dispatching pool's own journal is not readable from an agent shell (`TQ_DB` denylist-stripped by design), so drift inside a journal this shell cannot open cannot be fully excluded; within every readable surface, no priority moved in the window span (2026-11-29 → 2026-12-12). This remains the ADR-0015 accountability answer: no band moved, so nothing needs explaining.

## Docs-health pass (this session)

- `docs-gates run .` (fleet binary, `/run/current-system/sw/bin/docs-gates`): **PASS — all doc gates green** (freshness, annotate, routing 0 unrouted, cadence ARCHIVE-HEALTHY 240<280 + oldest 72d<75d, stub, citations, stamps, vocabulary, agents freshness). Log: `/tmp/docs-gates-2026-12-12.log`.
- **Fixed in place (VERIFY leg)**: FEATURES.md — added the missing `TQ_OTEL` row (shipped, verified at HEAD); corrected templ-components v1.17.0→v1.28.0 and go-health-dashboard v0.8.1→v0.15.0 against go.mod.
- **Fixed in place (README leg)**: commands table gained the three shipped-but-undocumented operator surfaces: `tq ask`, `tq answer`, `tq mcp` (all verified in `cmd/tq/main.go`'s command map + CHANGELOG rows).
- **CHANGELOG verified current**: the window's user-visible changes all carry `[Unreleased]` rows (Fixed: dark-mode + fact-tone contrast + dark-emulated axe + landmark-unique; Changed: board lanes; Added: `tq answer`, `TQ_OTEL`; Internal: chromium-cache BEHAVIOR CHANGE, jstest pins) — O14 policy held by the closeouts.
- **AGENTS.md**: docs-gates agents gate PASS (within freshness bars); no window finding warrants an edit this session — the minted convention asks (slice-scoped-pins canon, minimal-span line, dep-premise line) are owner questions with rows, not settled doctrine.
- **Archive decisions**: none this session — the two archivable candidates fail the bar honestly (01-39 predecessor keeps open §f mints; 12-03 taskwarrior report is owner-wait KEEP-OPEN); cadence gate is green and row 82 owns the next sweep.
- **Index**: this report indexed in `docs/status/README.md` on creation (skeleton commit 2e951088→6a73a215, amended in place per the close contract).
