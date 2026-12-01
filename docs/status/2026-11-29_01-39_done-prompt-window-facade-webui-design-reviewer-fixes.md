# Done-prompt window — facade-retirement follow-ups, reviewer-fix chain, webui design sweep

**Written:** 2026-11-29 01:39 (clock-read, not guessed; filled in place and amended per the checkpoint-early contract). **Head at composition:** ab6faa28→a8860a22 (content verified there; this report's own skeleton commit c611ffb6→93259e4f carries the docs).
**Scope:** 20 completed tasks, window span 2026-11-23 15:27:28 → 2026-11-29 00:36:31 (journal-read from the production DB `/mnt/pool/services/tq/tq.db`, completed facts at seqs 22477→28445; repo-root `tasks.db` is stale since 2026-10-17 and holds none of this window).
**VERIFIED:** all 20 `task.completed` facts read from the journal; 11 closeout reports read (16-12, 17-09, 18-42†, 18-58†, 19-15†, 00-23†, 00-44, 00-51†, 00-59, 01-53, 02-05 — † = also index-summarized); outcome commits inspected for every task carrying one; gate/script landings grepped at HEAD (facade-parity self-test, ci-local wiring, consumer-store-impl derivation, fork-record file in BOTH heal tools, jstest fidelity header, renderbudget test, version-agreement pname anchors, `tq answer` registration).
**NOT verified:** a fresh ci-local battery or nix build at HEAD (docs-only pass — none of this window's code changed after 0e57f538→3b540bc1; the last full battery receipt remains row 2248's blocked chase); the 01-53/11-29 webui pixels (unmeasured-at-pixel-level caveats ride rows 2273/2274); foreign-repo state beyond SystemNix row 2251's recorded adjudication.

**Dispatch-time window dedup:** FULL PASS — no prior done-prompt/window report covers this task set. The nearest neighbor, `2026-11-24_04-31_window4-residue-chase-status.md`, is the window-3 §f residue chase (a different job) whose span overlaps the interim; it is cited where it verified the same ground, not treated as a same-window report. The dedup itself ran before derivation per the dispatch contract (index + report greps for all 20 task IDs: zero hits outside this window's own closeouts).

## a) FULLY DONE

Every task below completed with journal proof (timestamp, worker) and landing evidence at HEAD; closeout citations refer to `docs/status/tasks/`.

1. **Facade-retirement follow-up batch** (task `…08d119363e`, 5 items, closeout 16-12): full pre-push bar ×3 on the retirement tree + windows cross-compile rc=0 (`0fbcf62c`; docs-gates freshness reds were the concurrent 15-29 window's own self-healing rows; CI_CHECK bypass consciously judged); network publication gates green against the live proxy at v0.4.2 (consumer-install, pkg-proxy 6/6, consumer-tag; `eb8980da`); nix gates green with a REAL root-cause fix — the templ-CLI override had planted a second `version =` attr and both extractors took the first match, so version-sync read the templ pin; both extractors now anchor at `pname = "go-taskqueue";` (verified at HEAD in flake.nix:72/267 + check-version-agreement.sh:20; `fa1d40fb`/`996eaced`); dedup indirect-dep recount = exactly 10 modules (`064b4c7a`); dead "facade Open" phrasing swept in 3 living sites (`9f8fdb42`).
2. **Reviewer fix on that batch** (task `…091eea504d`, closeout 17-09): FEATURES.md row 54 renamed to the real seam `internal/queue/sqlite.Open` (the sweep had grepped the literal phrase, not domain nouns — reviewer's root cause executed as a domain-noun sweep receipt); latent check-doc-refs red (broken by the batch's own last commit after the battery ran) cured with a dated allowlist entry; timing forensics proved the batch's green receipt honest.
3. **Countable-gate rails** (task `…08fede5e`): `check-facade-parity.sh --self-test` landed and is wired into ci-local (verified at HEAD: script :12/:24/:125, ci-local :464/:467). The queue's outcome pointer for this task (`54b1129a`) is a TODO-mint-only commit — the substance rode daemon-swept paths; see §d5.
4. **Consumer-store-impl replace pin** (task `…093ef4b12c`): the HEAD-truth leg now derives its replace list LIVE from examples/embed/go.mod's KEEP-FOREVER block with a loud `EMPTY REPLACE LIST` refusal (verified at HEAD script :44-57), closing the hand-synced-mirror class at gate level.
5. **Proxy-surface gate** (task `…095f010fe`, closeout 18-42): `check-proxy-surface.sh` resolves each facade's latest proxy tag in a /tmp scratch module and build+runs a sentinel-symbol probe; 5 facades verified / 0 skipped / 0 failed at v0.4.2 with `^ok:` receipts; hermetic self-test 11 pins; then hardened by the review chain below.
6. **Reviewer-fix chain, five tickets** (tasks `…095f02220d2`, `…095f025496f`, `…09acd320de`, `…09acd339b7`, `…09acd3cd8b`): repo-root two-up derivation + the leg's own imports covered (`08e32855`); the lying tick-note replaced with a verified-by-method receipt and both legs re-run for real (`61cdcc35`); the branch-less `if` rc-capture bug in `default_probe` fixed with default-path self-test batteries E/F (`8a43609d`, 15 ok / 0 fail); the missing index row for the 18-42 report added (`1efd15a5`); the pushed-history attribution smears (78d90f22/5e45cc16) disclosed in the original report per the heal-or-accept convention (`836b9e5b`).
7. **Zero-cost reviewer cure** (task `…0b1239d4bb`): done-preflight cured the fix ticket with ZERO attempts and zero session cost — the rejected commit `126f8495` is unreferenced and the anchor text absent at HEAD (the harness edit lives attributed elsewhere; the SHOTS_ADDR override survives today inside the canonical `scripts/webui-shot.sh`, verified 3 hits). The finding's substance was already cured by the time the ticket claimed.
8. **cmd/tq tidy-red cure** (task `…09a3af7bab`, closeout 00-23): premise-check beat the plan — the v0.4.2 wave was already pushed, so the residual red was just cmd/tq go.sum missing the mcpserver@v0.4.2 entries; `e0c18150` → tidy rc=0 zero-drift; check-gomod-sync + test-cmd-tq + dead-sha all green; the tick-claims red proven PRE-EXISTING via throwaway-worktree comparison.
9. **Webui design-pass sweep** (task `…0afb3c2187`, 5 items, closeout 01-53): tq-top header `done` → `compl` with a vocabulary ruling comment + `TestRenderTopHeaderVocabulary` pin; tc-content-auto APPLIED (ships in the templ-components sheet; the settled fold carries `mt-2 tc-content-auto`); `BudgetView.ByProject` per-project meter split pinned by test; touch-hover guard wraps both `.tq-seg:hover` rules in `@media (hover: hover)`; dead-state favicon variant with `TestFaviconVariesWithDLQ`. Four mid-window daemon-sweep thefts healed with paste-fork-records.
10. **Design vocabulary minted** (task `…0adfe510`): docs/DOMAIN_LANGUAGE.md carries the **bezel** and **queue chip** rows (present at HEAD); harvest row ticked `3d1fb3f9`.
11. **Session-start partial-overlap WARN** (task `…0b12333b65`, closeout 02-05): the per-ID cross-window dedup now emits `WARN: partial window overlap` + an `overlap_hits` counter in the pinned summary; pins grown in the SAME commit (`2a3fefeb`); row 2166 ticked. This dispatch's dedup pass is the contract working end-to-end.
12. **docs-gates host-binary repin** (task `…0b1ff5af`): outcome recorded `d921f748` — the v0.5.0 pin landed in SystemNix's lock (docs-gates_3 = 7a2d69b, carries `annotate_corpus`); activation stays owner-gated (§b1).
13. **Machine-readable fork-record file** (task `…0b76d578`): `fork_record_file` in BOTH `heal-daemon-sweep.sh` and `rebuild-lineage.sh` — per-run full-sha old→new map persisted to `<git-dir>/fork-records/<utc-ts>-<pid>-<tool>.txt` with a stdout pointer (verified at HEAD); self-tests extended (46/14 checks); row 2247 ticked DONE by the implementing session. The same footer-chase cured the pushed-master CI reds (go.work.sum lint-leak prune `808df372`, templ regen `331eb542`, dangling-sha cures `012d92a2`/`d4bfcc86`).
14. **jstest DOM stub fidelity boundary documented** (task `…04233ffe`): the harness header at HEAD (internal/webui/jstest/app_test.mjs:12-17) documents `:hover` via `el.hovered` and removeChild's non-owned-child no-op. The substance landed `c92e10d2` under the PRIOR window's session (00:01, inside the 15-29 window's span); this window's task closed verify-only with the TODO tick + a repri-history pin (`a31d06ab`) — a window-boundary re-dispatch the new overlap tooling is designed to catch (§e6).
15. **Render-budget guard** (task `…1fcb3258e1`): `internal/webui/renderbudget_test.go` + browser gates at HEAD (code `0e57f538→3b540bc1`, closeout/ticks `791d1405→052f5835`); the concurrent 2026-11-29_01-09 batch session verified chromium axe + render-budget green live. The five-day gap between this task's siblings (11-24) and its completion (11-29 00:36) is §d7's subject, not a work failure — the 11-28/29 webui batch carried it to done.

## b) PARTIALLY DONE

1. **docs-gates activation** (rows 2248/2251 territory): the pin is confirmed in SystemNix's lock, but `/run/current-system/sw/bin/docs-gates` still resolves the stale e305834 binary — activation needs a privileged `nix run .#deploy` and agent shells run under no_new_privs; the repo gate still needs the `TQ_DOCS_GATES_BIN` override. BLOCKED on the owner's deploy train (question parked via tq ask in that window).
2. **The green end-to-end battery receipt** (row 2248): every chase leg was cured locally (lint-leak prune, templ regen, dangling cites, attribution grandfathering) but the rc=0 run stayed interdicted — first by churn, now BLOCKED on the pushed-master CI red the local cures belong to. One quiet-tree post-push run owed.
3. **v0.4.3 release wave** (row 2233): not cut; cmd/tq at-pins `GOWORK=off` build still fails at v0.4.2 pins and the class re-mints every window (verified row text cites 2026-11-24; nothing in this window changed it).
4. **Attribution debt on mixed unpushed sweeps** (883f31b7, 29c7535f, de7442c8): heal is blocker-refused, grandfathering is documented for pushed only — the unhealable-unpushed posture has no ruling (window-4 §b3/§e7; row 1985 owns the span-semantics question, BLOCKED).
5. **This window's own §f lists**: harvested by their sessions into rows (2126-2129, 2233-2243, 2265-2281); the residue is open work, not lost work — §c/§f carry it.

## c) NOT STARTED

Backlog the window skipped (all with live rows — cited, not re-minted):

1. Phase 2 channels build (owner serve-per-repo gate; ROADMAP Phase-2 prep section minted by window-4).
2. park_task write tool (owner gate, window-3 §f6).
3. The monthly digest sweep for the CURRENT accrual — 427 live index rows vs the 400 threshold; the standing ritual's 2026-11 accrual is overdue (minted as a new row this pass; prior sweeps own rows 828/1070/1298, all ticked).
4. Webui residue rows 2268-2281 (dark-mode a11y pass, fact-tone contrast measurement, landmark-unique advisory, 1440px lane evidence, aria-label sweep, dead CLI-reference audit, fold-marker attribution shape, `tq show` question refs, lane-width vocabulary row, journal-browser status pin, DLQ "newer than X" hint, stuck-lane accent).
5. Design-pass follow-ups rows 2126-2129 (field-split vocabulary pin, queue-side file-derivation fold, heal `--exclude-glob`, `tq top --json` spend split).
6. Churn-era guardrails rows 2234-2243 (gomod-sync post-push window detection, commit-theft detection, atomic amend-mine guard, countable-gate default-path batteries, tasks/-scan index widening, footer-attribution usage note, smear audit).
7. Owner-ruling rows 2265/2266/2280 (DLQ window constant-vs-flag, dead tasks in the paged ledger, "newest" semantics).

## d) TOTALLY FUCKED UP

1. **The premature-amend failure mode went live twice**: task …09acd320de's first amend destroyed a foreign commit's message (restored byte-exact as `a3d3205e` via rebase-reword + revert-reapply under the fix footer); window-4's final go.work.sum re-prune was swept between `git add` and `git commit --amend`, and the amend re-branded the DAEMON's sweep (4fbbe6d4→a027c021). Root cause: the "prove it mine, then amend" fallback is stateless across tool calls (row 2236 owns the atomic wrapper).
2. **Commit-task commits consumed by churn** (window-4 §d1): the code batch, reset-history move, and ticks of that chase survive only inside footerless sweeps — a three-writer race (commit-task + daemon + foreign healer) on the same refs. Attribution debt, content intact.
3. **Pushed-history attribution smears disclosed, not curable** (78d90f22 / 5e45cc16 under the 18-42 report's claims): history policy bars the rewrite; the disclosure block (`836b9e5b`) is the designed remedy, but the 18-42 closeout's "ONE commit" claim is still smeared in pushed history.
4. **A red gate shipped at a batch HEAD**: check-doc-refs broke with the batch's own final commit because no gate re-ran after it (17-09 §a6 forensics; ordering-gap row minted by that session). The battery's green receipt predated the break by 7 minutes.
5. **Outcome-pointer drift is routine, not exceptional**: the queue's recorded outcome commit for a task is often a rider, not the substance — …08fede5e's pointer (`54b1129a`) is a TODO mint (the parity gate rode swept paths), …04233ffe's pointer (`a31d06ab`) touches provenance_test.go while its substance landed a window earlier (`c92e10d2`), and the ROADMAP doc-refs cure (`066e68c9`) carries the tidy task's footer instead of its own. Verify-only closeouts are the designed cure; the pointer semantics still mislead any consumer diffing footer commits alone (row 2127 owns the file-derivation half; §g3 asks the queue-semantics question).
6. **Done-prompt latency**: the window's last task completed 2026-11-24 08:23 but its done-prompt fired 2026-11-29 01:39 — five days with no window report (the interim was covered only by window-4's residue chase, a different job). Mechanism unidentified (minted row; §e5).
7. **The daemon add→commit theft re-entered repeatedly** (00-59 §d2 and again in the chase): the theft signature ("nothing to commit" right after a successful add) keeps costing heal cycles; the detection wrapper row (2235) is still open.
8. **Index bloat crossed the ritual threshold**: 427 live rows vs 400 (advisory; the digest sweep is minted in §f).

## e) WHAT WE SHOULD IMPROVE

1. **Push-then-validate under churn** (window-4 §e1, reinforced): a 40-minute local battery is not a receipt while other sessions land commits every few minutes; CI on the pushed tip is. The 28-commit unpushed span (§g1) is exactly the posture's cost.
2. **The golangci-lint LSP re-leak** needs its crush-config `-mod=readonly` pin (window-4 §a15 identified the writer; the lesson is filed there; the config pin is the open half).
3. **Countable gates must self-test their DEFAULT path** (row 2237): the proxy-surface bug lived precisely in the hook-bypassed default (batteries rode `TQ_PROXY_PROBE_CMD`, so the swallowed-rc bug was invisible to its own battery until the reviewer found it).
4. **check-status-index should scan tasks/** (row 2239): this window produced the exact unindexed-closeout class the widening prevents (18-42 committed unindexed while ci-local stayed green).
5. **Done-prompt pacing needs observability** (minted row): window-close latency is currently invisible until a five-day gap makes it obvious; pin the expected max latency next to the pool's pacing config.
6. **Window-boundary dedup should fire at MINT time**: …04233ffe was minted ~15h after its substance landed under the prior window; the session-start WARN catches shared IDs at dispatch, but the queue minted the verify-only round-trip anyway. A mint-time dedup grep over the harvest's own item keys would have suppressed it.
7. **Amend-mine atomicity** (row 2236) and **commit-theft detection** (row 2235): both failure modes went live again this window; the wrappers remain unwritten.
8. **Fix the EN-dash/arrow citation class at the source**: three closeouts this window had to paste fork-record arrows because backticks between token and arrow break the dead-sha regex — the convention line exists; the gates that re-wrap citations (dprint) still mangle them.

## f) NEXT (up to 50 — strongest first; existing rows cited by number, new mints starred)

1. ★ Run the 2026-11 monthly digest sweep: 427 live rows vs the 400 threshold — per-item ANNOTATE triage of the oldest accrual, archives where earned, `digest 2026-11` row updated in place (standing ritual; rows 828/1070/1298 are the ticked precedent).
2. ★ Investigate the 5-day done-prompt dispatch lag and pin the expected window-close latency (minted row).
3. Row 2233: cut the v0.4.3 release wave so cmd/tq at-pins stops drifting (owner cadence ruling rides §g2 of the 00-23 closeout).
4. Row 2248/2251: after the owner push + SystemNix deploy, archive the green battery receipt and re-verify the docs-gates gate WITHOUT the override.
5. Row 2235: commit-theft detection wrapper (the signature fired twice more this window).
6. Row 2236: atomic amend-mine wrapper (went live twice this window).
7. Row 2237: audit the six named countable gates for the hook-bypasses-default battery gap.
8. Row 2239: widen check-status-index to docs/status/tasks/ + pin the id-column length.
9. Row 2234: check-gomod-sync post-push-window detection (the mcpserver-entry class is one forgotten tidy away).
10. Row 2243: audit "final state is ONE commit" report claims for undisclosed smears (the 78d90f22/5e45cc16 class is disclosed but the audit is unbuilt).
11. Row 2126: normalize TestRenderTopHeaderVocabulary to field-split comparison.
12. Row 2127: queue-side file-derivation folds re-footered sweeps into their footer commit's fileset (the §d5 outcome-drift class's detection half).
13. Row 2128: heal-daemon-sweep `--exclude-glob`/file-split mode for mixed windows.
14. Row 2129: `tq top --json` carries the per-project spend split (shared decode, not a third anonymous struct).
15. Rows 2265/2266/2280: DLQ window rulings (constant-vs-flag, dead-in-ledger, "newest" semantics) — owner first, then implementation.
16. Row 2268: dark-mode pass for the axe a11y gate.
17. Row 2269: measure factToneClass warning/success tones on white (WCAG ratios).
18. Row 2270: cure the landmark-unique advisory (label the duplicate nav/region).
19. Row 2273: 1440px board evidence via webui-shot.sh (the lane flex shipped on container geometry, not measured pixels).
20. Row 2274: sweep every aria-label for the label-content-name-mismatch class.
21. Row 2275: audit CLI-command references in webui copy against cmd/tq's commands map (the `tq answers` ghost hint survived a release).
22. Row 2276: teach check-footer-attribution the fold-marker claim shape.
23. Row 2277: pin `tq show`'s text rendering of question refs (the `tq answer` multi-open error routes users there).
24. Row 2278: record the board lane-width ruling in DOMAIN_LANGUAGE's webui vocabulary.
25. Row 2279: pin the journal-browser status/busy swaps in the JS harness.
26. Row 2281: "stuck > 24h" lane accent.
27. Row 2240: footer-attribution usage-line note (first positional is the task id).
28. Row 2238: AGENTS Known Issue for the quoted-heredoc-in-command-substitution parse failure (with the size-twin reset).
29. Row 25: heal-or-accept the five facade-retirement daemon folds (owner §g3; now 5 days staler).
30. Row 1985: nearest-bounded-span heal semantics (owner ruling; the mixed-desert refusals recur).
31. Row 958: document the pushed+footer-above unhealable shape in AGENTS Known Issues.
32. Row 1464 (foreign): push erraudit master + close #12-#14 with fix SHAs.
33. Row 936 residue: request_timeout managed-block decision + 429-storm policy + bootstrap xhigh default flip (sequenced behind the receipt lane).
34. ★ Mint-time window-boundary dedup in the queue's harvest/enqueue path (§e6 — suppress re-dispatches of items whose dedup keys were satisfied hours earlier under another window).
35. Phase 2 channels build remains owner-gated (ROADMAP Phase-2 section has the prep).
36. park_task write tool remains owner-gated.
37. Quiet-window rc=0 battery run once the span pushes (the §b2 receipt).
38. Re-run `nix build .#checks…vendor-hash` after any future go.mod move (standing; no drift this window — the facade deletion did not move the graph).
39. Keep the renderbudget/axe browser gates green under TQ_CHROME_BIN as the webui residue rows land (standing discipline from the 01-09 batch).
40. ★ §g3's outcome-pointer semantics ruling, once made, lands as a queue-side pin or an AGENTS convention line.

## g) QUESTIONS (≤3 — things only the owner can decide)

1. **Push the 28-commit unpushed span** (origin/master..HEAD, incl. the render-budget guard, axe a11y gate, webui-shot harness, `tq answer`, and this window's docs) — agents are push-blocked; CI on the pushed tip is the only end-to-end receipt per the push-then-validate posture, and every day unpushed grows the heal-or-grandfather debt (row 25's five folds are the oldest).
2. **Unhealable-unpushed posture** (carried from window-4 §g): when heal is blocker-refused on interleaved sweeps and grandfathering is documented for pushed only — grandfather with a dated reason, or hold for a quiet-window heal? (Row 1985 owns the span-semantics half.)
3. **Outcome-pointer fidelity**: should the queue's derived outcome commit be required to carry the task's substance (or cite its report), given that verify-only closeouts routinely land substance under other footers? (§d5; row 2127 is the detection half — this is the semantics ruling.)

## h) BAND DRIFT

Journal read fresh this pass: `tq facts -db /mnt/pool/services/tq/tq.db -type task.reprioritized` → **0 facts**. No priority moved in this window or ever — "none recorded" for the fourth consecutive done-prompt window (11-14, 11-19, 11-20 reports recorded the same). The ADR-0015 accountability answer stands: claim order is governed by stored priority + aging + markers; nothing in the journal says otherwise.
