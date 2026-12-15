# Crush session resume follow-ups: status after the implementation window

**Date:** 2026-12-15 07:46 CET · **Session:** interactive owner session with Z.ai subagents (no TQ task) · **HEAD at report time:** `ea8a8f90`
**Created:** 2026-12-15 07:46 CET · interactive owner session (crush) · backlog basis: this session's own work (implementation of the 2026-12-13 §f list) plus the gate reds it surfaced and did not cause

**Scope line: what this report VERIFIED** (all on 2026-12-15 between 07:22 and
07:46 CET, tree clean at `ea8a8f90`; receipts under
`~/.cache/crush-session-research/exp/status/`, file names in brackets):

- Module gates, each run once from the module root with `GOWORK=off`:
  `go test ./... -count=1` in `internal/executor` rc=0 (`ok … 41.610s`,
  [rep-executor]), `internal/worker` rc=0 (`ok … 5.084s`, [rep-worker]),
  `internal/queue` rc=0, `internal/queue/companion` rc=0,
  `internal/queue/sqlitev4` rc=0 (`ok … 5.323s` plus `migration 0.062s`).
  `go vet` rc=0 in `internal/executor` and `internal/worker`.
- The opt-in contract smoke against the real host binary (crush v1.0.0):
  `TQ_CRUSH_CONTRACT_BIN=$(command -v crush) go test ./ -run
  TestContractMissingSessionFailsLoudly -count=3 -v` rc=0, 3 PASS lines
  [rep-contract].
- cmd/tq module gate `./scripts/test-cmd-tq.sh` rc=0 (`ok … 78.373s`,
  [rep-cmdtq]).
- Root `go build ./...` rc=0 and `go vet ./...` rc=0 with
  `GOEXPERIMENT=jsonv2` [rep-root-build, rep-root-vet]. Both ran BEFORE
  the last edit of this window (one facade alias line at 07:46).
- `./scripts/check-facade-parity.sh` rc=0 at 07:46, after that alias line
  (`facade parity OK: 5 facades mirror their internal packages`,
  [rep-parity2]). An earlier run of the same gate at about 07:35 was rc=1
  (missing alias for `SetSessionResume`, [rep-parity]); the alias closed it.
- `./scripts/check-cite-drift.sh` (default scope) rc=0 [rep-cite].
- After this report and its index row were written (both still uncommitted
  in the working tree at 07:55, HEAD unchanged at `ea8a8f90`):
  `./scripts/check-docs-gates.sh` rc=0 (`10 gate(s), 9 PASS / 1 SKIP / 0
  FAIL`), `check-status-index.sh` rc=0 (`status index ok`; it warns 428 live
  rows over the 400 threshold, older than this window), `check-cite-drift.sh`
  rc=0, `check-doc-refs.sh` rc=0, `check-dead-sha-refs.sh` rc=0 (`2034
  baselined, 0 new`), `check-frozen-dates.sh` rc=0, `check-todo-list.sh`
  rc=0 [rep-docsgates, rep-index, rep-cite2, rep-docrefs, rep-deadsha,
  rep-check-*]. `check-unticked.sh` was still running when this line was
  written; `check-tick-claims.sh` was not run (about ten minutes, red before
  this window).
- `./scripts/test-cmd-tq.sh` and the five module suites above are the
  commands behind every "tests green" claim in §a. Line anchors in §a were
  read back with `grep -n` at `ea8a8f90`.

**What this report did NOT verify:**

- No full `./scripts/ci-local.sh` battery and no `./scripts/root-gate.sh`
  run backs this window. Not run at all: `scripts/check-erraudit.sh`,
  `scripts/check-gosec.sh`, `scripts/lint-baseline.sh --check`,
  `scripts/check-tick-claims.sh`, `nix build`, `art-dupl`.
- `go test -race` was run only by the worker subagent on its three new
  tests (`-race -count=3`, its report), not by the manager and not on the
  executor package.
- `internal/queue/postgresv4`: `go vet` rc=0 only; its test arm needs
  `TQ_TEST_POSTGRES` and was not run. `internal/readmodel`: `go build`
  rc=0 only, its tests were not run.
- The contract smoke ran against v1.0.0 only, not against v0.105.0.
- `sessionProgress` was never exercised against a real crush database:
  its unit tests cover the pure part and the "unknown" path.
- Nothing was validated on the real pool: the running pool still uses the
  old `tq` binary, so no production `task.requeued` fact carries `session`
  yet and the keeper's spawn environment was not re-inspected.
- The 58-session forensics (§a item 8) was produced by one GLM-5.4
  subagent. The manager read its method, class table and observations; the
  numbers were not recomputed. Its own limits: both databases were opened
  with `immutable=1`, so the WAL was skipped (journal snapshot ends at seq
  36177, 2026-12-14 10:31 CET); 7 of the 58 attributions are time
  correlations, not id matches.

## Background

- Owner instructions, in order: (1) 2026-12-13, manager brief: "get this
  all done" for the 19 §f items of
  `2026-12-13_21-08_crush-session-research-status.md`; dispatch ONE item
  per prompt to Z.ai subagents only (`glm-5.3-flash`, or `glm-5.4` for hard
  tasks), max 2 at once, low or high reasoning, 5-line reports; never
  commit. (2) "resume Subagents!" (2026-12-13), (3) "resume" (2026-12-14),
  (4) "Resume Subagent!" (2026-12-15), each after a provider quota kill.
  (5) 2026-12-15, this status request.
- Window: 2026-12-13 22:00 to 2026-12-15 07:46, cut by three quota
  exhaustion events (§d 1) and two session-length compactions.
- 65 daemon commits from `d4fb7d2b` to `ea8a8f90`; code diff in that range
  (cmd/tq, executor, queue, worker, facades): 37 files, +3469/-69.
- 23 subagent dispatches: 14 flash, 9 GLM-5.4; 5 of them were killed by
  the quota and 3 of those were resumed (2 on flash).

## a) FULLY DONE

Verified 2026-12-15 by the module gates in the scope line unless a line
says otherwise.

1. **§f 1, session-lost class.** A `--session <id>` that crush rejects is
   detected (`internal/executor/sessionlost.go:31` `sessionLost`, both
   wordings, last output line only). The work turn re-runs fresh exactly
   once (`agent.go`, after the first `execWithTransientRetry(runOnce)`;
   `withoutSessionArg` at `:787`). The close-out returns a typed
   `CloseoutSessionLostError` (`sessionlost.go:50`) and both callers skip
   the close-out with a logged marker instead of burning a retry. Tests:
   `sessionlost_test.go` (11 cases plus the message),
   `TestSessionLostWorkTurnFallsBackFresh`,
   `TestSessionLostWorkTurnFallbackFailureIsFresh`,
   `TestCloseoutSessionLostSkipsCloseout`,
   `TestSessionLostResumedCloseoutSkipsCloseout` in `agent_test.go`.
2. **§f 2, the session id is a journal fact.** `task.requeued` facts carry
   `queue.RequeueEvidence.Session` (`internal/queue/queue.go:441`,
   optional, absence documented); the worker hands the id over through the
   context (`internal/queue/requeuesession.go:17,26`;
   `internal/queue/companion/claims.go:301`), so `Store.Requeue` kept its
   signature. `task.failed` evidence carries
   `executor.FailureEvidence.Session` (`internal/executor/result.go:162`),
   filled from the per-run Sink (`SetSession`, `result.go:276`), which is
   stamped at the ONE seam every agent executor passes
   (`runAgent`, `agent.go:838`). The worker injects the store as the trail
   reader (`internal/worker/worker.go:785`), wraps the terminal context
   (`:805`) and stamps the session into failure evidence
   (`judgedFailureEvidence` `:378`, `withEvidenceField` `:417`). Facade
   aliases: `executor/executor.go`, `queue/queue.go`. Tests:
   conform pin `TestRequeueFactCarriesSession`
   (`internal/queue/companion/conform/requeue_session.go:19`, registered
   `suite.go:246`; PASS inside the sqlitev4 suite as
   `TestStoreConformance/TestRequeueFactCarriesSession`, two subtests, per
   the agent's `-v` run), `internal/worker/session_fact_test.go` (three
   tests from `:91`; the agent also ran them `-count=30` and `-race -count=3`
   and showed them failing against the pre-change worker through a
   `go test -overlay`), `sink_session_test.go`, `sessiontrail_test.go`,
   `TestRunAgentStampsSessionIntoSink` (`session_seam_test.go:54`).
3. **§f 2, the ladder reads the journal first.** Order is now payload-pinned
   session, journal fact, sidecar trailer, fresh: `retrySession(ctx, t)`
   (`agent.go:687`) reads the trail through `WithFactTrail` /
   `LastSessionFromTrail` (`internal/executor/sessiontrail.go:20,38`).
4. **§f 3, a resumed session honors the repository's model.**
   `RepoCrushModel` parses the tq-managed block of `.crushrc`
   (`internal/executor/crushrc.go:32`); `resumeModelArgs` (`agent.go:811`)
   passes `--model` and `--reasoning-effort` together on a resume (work
   turn and close-out, the latter only when the payload pins no model).
   Tests: `crushrc_test.go` (10 cases), `TestResumeHonorsRepoCrushModel`
   (`crushrc_resume_test.go:78`, 7 cases).
5. **§f 4, resume only a session that made progress.** `sessionMadeProgress`
   and `sessionProgress` (`internal/executor/outcome.go:165,197`) over one
   shared open/close seam (`withCrushProjectDB`, `:112`); the rule sits at
   the ladder site (`resumeWithProgress`, `agent.go:725`; call site about
   `:918`). An unreadable session is still resumed. Tests:
   `sessionprogress_test.go` (8 entries), `TestResumeRequiresProgress`
   (`resume_progress_test.go:65`, 4 cases), `TestResumeWithProgress`.
6. **§f 12, calibration columns.** `CalibrationRow.ResumedSession`
   (`omitzero`, because jsonv2's `omitempty` keeps `false`) and
   `PriorFirstToken` ("yes" / "no" / "unknown") on completion AND failure
   rows (`internal/executor/calibration.go:67-78`, both writers,
   `SetSessionResume` `result.go:301`, worker call site). The "no" verdict
   is kept on rows the rule sent fresh, so the dataset can tell "no previous
   session" from "previous session made no progress" (a gap the subagent
   flagged and the manager closed at 07:1x; covered by the 07:3x executor
   run). Tests: `calibration_resume_test.go` (4 tests).
7. **§f 6, contract smoke against the real binary.** Opt-in behind
   `TQ_CRUSH_CONTRACT_BIN` (not `TQ_CRUSH_BIN`, which is the production
   binary override): `sessionlost_contract_test.go:30`. It isolates
   HOME, XDG and CRUSH directories and declares a dummy provider on an
   unroutable port, because crush v1.0.0 exits with "No providers
   configured" BEFORE the session lookup when no provider exists. PASS x3
   on v1.0.0 (scope line).
8. **§f 8, forensics for the 58 sessions.** Script, JSON and note under
   `~/.cache/crush-session-research/forensics/` (`report.md`, 87 lines;
   `run.out` rc 0). Recomputed total 58 (2026-09: 4, 2026-10: 8, 2026-11:
   45, 2026-12: 1), on 30 distinct tasks: 13 completed in a fresh session,
   0 in the same session, 14 completed by the done gate without an agent
   run, 9 dead on 4 exhausted tasks, 10 cancelled by the stale sweeper
   while parked, 0 still open, 12 never named by the journal (5 never
   queue work, 7 inferred review/status runs). 39 of the 58 had made tool
   calls before the limit.
9. **§f 9, one-process-per-session pin.** `TestCloseoutNeverOverlapsWorkTurn`
   (`session_seam_test.go:238`): two distinct stub processes, the work
   turn's `end` line precedes the close-out's `start` line.
10. **§f 10, `CRUSH_SPAWNED_SERVER` at the spawn.** `keeperEnv`
    (`cmd/tq/agentpool.go:1229`) drops `CRUSH_SPAWNED_SERVER` and any
    stale `CRUSH_SERVER_IDLE_TIMEOUT`, appends the 12 h idle timeout, never
    mutates its input; spawn at `:1288`. `TestKeeperEnv`
    (`cmd/tq/agentpool_test.go:1095`, 7 cases).
11. **§f 7, sidecar trailer precedence.** `sidecarSession` reads the
    `session: <id>` trailer from the end of the sidecar first
    (`result.go:462`); the verbose session regex also matches
    `Continuing session` (`result.go:447`). `result_test.go`.
12. **§f 16, cite-drift cured.** Three cites rewritten to the foreign
    `../go-cqrs-lite/...` form the gate skips (TODO_LIST rows "Cure the two
    cite-drift findings" context at about lines 2344 and 2354, and this
    section's own row 30). Default-scope gate rc=0 (scope line).
13. **Two host-dependent test failures fixed on the way.**
    `TestAgentExecutorYoloWithoutRepoAutonomyFailsFast` and
    `TestAgentDirtyTreeAndAutonomyArePreflight` failed on any host that has
    `~/.config/crush/crush.json`; `noGlobalCrushConfig` (`agent_test.go`)
    pins the package variable for those two tests.

## b) PARTIALLY DONE

1. **§f 13, session lineage in `tq show` and the web UI.** Done: the pure
   helper `sessionLineage` / `sessionLineageLines`
   (`cmd/tq/sessionlineage.go:73,113`) with `TestSessionLineage` and
   `TestSessionLineageLines` (both PASS, cmd/tq gate). Open: nothing calls
   it yet; `tq show` text and JSON, `tq tasks --parked` rows and the web UI
   timeline render no lineage. Effort S, S and M.
2. **§f 14, docs truth pass.** Done: nothing in living docs. Open: the
   glossary's `Session resume` row still says the id rides the sidecar
   trailer; the four new behaviors (journal-first ladder, session-lost
   fallback, progress rule, model on resume) are in no doc; AGENTS.md
   payload contracts are unchanged; no CHANGELOG `[Unreleased]` entry
   exists for any operator-visible change of this window. Effort S each.
3. **§f 17, dprint.** Done: measured. Open: see §d 8. Effort S plus an
   owner decision (§g 2).
4. **Backlog rows.** None of the 13 rows is ticked. Ticking needs the tick
   commits cited per `scripts/check-tick-claims.sh`, whose header I have
   not read in this window. Effort S.
5. **§f 5 (crush.log fallback).** Superseded, not built: `--verbose` swaps
   crush's logger to stderr, so `<data-dir>/logs/crush.log` holds nothing
   for tq's runs; the journal fact (§a 2) replaces it. The TODO row that
   merged it stays open for its other half until ticked.

## c) NOT STARTED

1. **§f 11, rate-limit observability bundle** (reset-parse outcome column,
   per-repo park counts from facts, `tq calibration` filter). Design notes
   only: `DetectRateLimit` would need to return which rule produced the
   delay (reset timestamp, retry-after hint, or the 15-minute default).
2. **§f 19, crush store prune.** Design fixed by the manager, no code:
   dry-run by default, straight delete per the 2026-11-17 note, optional
   archive directory, no timer installed (SystemNix owns timers). Waits on
   the delete-or-archive ruling D1.
3. **§f 15, upstream crush issues.** Not filed: a public external action
   that needs an explicit instruction.
4. **§f 18, closing §g Q3 of the 2026-12-12 audit inline.** The answer
   exists (§a 8); the audit report is not annotated.
5. **Rollout.** `tq` is not rebuilt, the pool is not restarted, CHANGELOG
   and release notes are untouched.

## d) TOTALLY FUCKED UP

1. **Z.ai subagent quota killed the window three times.** GLM-5.4:
   "Usage limit reached for 5 hour" at about 22:30 on 12-13 (reset 07:41),
   and again at about 13:20 on 12-14 (reset 22:47). `glm-5.3-flash`: the
   same at about 07:35 on 12-14 (reset 17:46). Five agents died mid-item;
   roughly 9 hours of wall clock were lost per night. Their files were on
   disk and correct, which is the only reason nothing was redone.
2. **A wrong test run went into a receipt file.** At about 07:15 I ran the
   "executor suite" from `cmd/tq` with `GOWORK=off`: `[build failed]`,
   rc=1 (`exec-full-4`). That is the known cmd/tq `GOWORK=off` failure, not
   a code break, but for twenty minutes my last executor edit rested on a
   failed run. Replaced by the proper module run (rc=0) and by
   `./scripts/test-cmd-tq.sh` rc=0.
3. **The facade parity gate was red for about eleven hours.** An agent
   added `SetSessionResume` without the facade alias; my report gate run at
   07:35 caught it (`MISSING-ALIAS executor:
   internal/executor.SetSessionResume`). Fixed 07:46 with one line. Root
   cause: I did not re-run the parity gate after each agent report.
4. **My spec for the first conformance pin produced a dead test.** A
   `_test.go` inside the conform package never runs against a store backend
   (those tests are plain functions registered in `conformanceTests`). The
   agent noticed and skipped; a second dispatch moved it into
   `requeue_session.go` and `suite.go:246`.
5. **My spec asked for `omitempty` on a bool.** Under jsonv2 it keeps
   `false`, so "absent means fresh run" was false; the agent switched to
   `omitzero`. Related, pre-existing and not fixed: `cost_usd,omitempty`
   writes `"cost_usd":0` on every calibration row.
6. **The progress rule lost its own evidence on fresh rows** (agent
   finding): a "no progress" verdict sent the attempt fresh and the row
   then carried nothing. Closed at 07:1x; verified by the 07:3x run.
7. **The research note's "Neither" column is inflated by its own twin
   test.** tq appends per-run temp-file paths to every work prompt since
   2026-11-01, so the first-prompt hash differs per run and the note's
   "identical first prompt" test finds no twins from November on (36 and 56
   in September and October, 1 in November, 0 in December). In the journal,
   13 of the 58 were fresh restarts that finished. The note's table stands
   as computed; its reading needs a correction line.
8. **`dprint check` rejects about 280 files, not four.** Files untouched
   for weeks fail too, so the formatter disagrees with the whole corpus.
   `dprint fmt` on `TODO_LIST.md` rewrites bare globs (`scripts/*.sh`
   becomes `scripts/_.sh`, 64 non-whitespace lines): it corrupts the
   backlog file. dprint is deliberately not gated (`flake.nix:178`).
9. **Pre-existing red, not touched:** `check-tick-claims.sh` 54 warns over
   a baseline of 35 (last measured 2026-12-13; not re-run).
10. **Production is unchanged.** Until `tq` is rebuilt and the pool
    restarted, a lost session still burns attempts and facts carry no
    session.
11. **What the forensics shows about the old ladder** (not caused here):
    one task accumulated 6 usage-limit sessions, another 4; 10 parked
    tasks were cancelled by `harvest --prune-stale` (7 items withdrawn, 3
    ticked). The new rules reduce the first pattern; nothing caps it.
12. **Two commands of mine were refused by the bash guard:** an unscoped
    `gofmt -l .` (blocked, the scoped form is the rule) and a multi-file
    `tail`. No damage; both are AGENTS.md "Known Issues".

## e) WHAT WE SHOULD IMPROVE

1. **Re-run the cheap repo gates after every agent report, not at the
   end.** Facade parity takes seconds and was red for eleven hours.
2. **Name the harness shape in a spec before dispatching.** The conform
   package, the stub pattern and the facade alias rule cost two dispatches;
   a five-line "how tests are wired here" note per package in AGENTS.md's
   per-package map would have prevented it.
3. **Verify an interrupted agent's files myself before dispatching
   replacements.** Done this time (full suite at 07:3x on 12-14); make it
   the standing first move after "resume".
4. **Run `go test` from the module root the gate uses.** `cmd/tq` is
   `./scripts/test-cmd-tq.sh` only.
5. **Keep the `session` fact additive end to end.** Every reader decodes
   into a struct and ignores the unknown key (`internal/readmodel` builds,
   conform pin); a strict reader anywhere would reject the new key. A
   forward-compat pin for `session` next to the existing unknown-key pins
   would make that a test instead of a reading.
6. **Calibration row writers now share the Sink.** `recordCalibration` and
   `RecordCalibrationFailure` both take `*Sink`; the next column should
   ride the Sink too, not a new parameter.
7. **The contract smoke is opt-in and therefore easy to forget.** It
   needs a line in the crush upgrade checklist (AGENTS.md §Commands).
8. **Quota is a scheduling input.** Two heavy GLM-5.4 items in parallel
   (worker wiring, forensics over a 7 GiB database) drained the 5-hour
   bucket in under two hours; one heavy item plus one flash item per slot
   pair fits.

## f) Up to 50 things to get done next

17 real items, ranked by impact; the list is not padded. Every item routes
to a line that already exists under `## Crush session resume follow-ups`
in TODO_LIST.md, or is a closeout step of that section; dispositions and
dedup receipts are in the harvest ledger below.

1. Wire the lineage helper into `tq show`: the text output prints the
   `sessionLineageLines` block, the JSON gains a `sessions` array; test
   both. High · S · Feature.
   **→ routed to TODO_LIST Crush session resume follow-ups section, the "Record the crush session id as a journal fact" row (its lineage half)**
2. `tq tasks --parked` rows show `session=<first 8>` when the latest
   requeue fact carries one. Medium · S · Feature.
   **→ routed to the same "Record the crush session id as a journal fact" row**
3. Web UI timeline shows the session a `task.requeued` / `task.failed`
   fact names. Medium · M · Feature.
   **→ routed to the same "Record the crush session id as a journal fact" row**
4. Docs truth pass: rewrite the glossary `Session resume` row (journal
   first, lost-session fallback, progress rule, model on resume), link the
   research note, fix the stale comment near the ladder. High · S ·
   Documentation.
   **→ routed to TODO_LIST Crush session resume follow-ups section, the "Docs truth pass from the crush research" row**
5. Annotate the research note's "Neither" column with the twin-test
   blindness and the journal answer. Medium · S · Documentation.
   **→ routed to the same "Docs truth pass from the crush research" row**
6. Close §g Q3 of the 2026-12-12 audit inline with the forensics numbers.
   High · S · Documentation.
   **→ routed to TODO_LIST Crush session resume follow-ups section, the "Close §g Q3 of the 2026-12-12 rate-limit audit inline" row**
7. CHANGELOG `[Unreleased]`: one entry per operator-visible change of this
   window, each with its BEHAVIOR CHANGE flag (lost-session fallback,
   session on the facts, model honored on resume, progress rule,
   calibration columns, spawn environment strip). High · S ·
   Documentation.
   **→ merged into the five feature rows of the same section (an entry is part of landing each change)**
8. AGENTS.md: journal-first ladder and the two `session` keys under
   payload contracts, plus the contract smoke under Commands; size reset
   in the same change. High · S · Documentation.
   **→ merged into the "Docs truth pass from the crush research" row**
9. Tick the finished rows of the section with tick-commit citations
   (read the `check-tick-claims.sh` header first). High · S · Cleanup.
   **→ closeout of the section's rows; not a backlog item**
10. Full battery on the final tree: `./scripts/ci-local.sh`,
    `scripts/check-erraudit.sh` per module root, `scripts/check-gosec.sh`
    (the contract smoke starts a process from an environment path, expect
    a new finding to triage), `scripts/lint-baseline.sh --check`, worker
    and executor suites with `-race`. High · M · Quality.
    **→ closeout step of the section; not a backlog item**
11. Rate-limit observability bundle: which rule produced the park delay
    (reset timestamp, retry-after hint, default), park counts per project
    from the facts, a `tq calibration` filter. Medium · M · Feature.
    **→ routed to TODO_LIST Crush session resume follow-ups section, the "Rate-limit observability from the audit" row**
12. `tq calibration` renders `resumed_session` and `prior_first_token`.
    Medium · S · Feature.
    **→ routed to the same "Rate-limit observability from the audit" row**
13. Crush store prune: dry-run default, per-store before and after sizes,
    optional archive directory, `--self-test`, no timer installed.
    Medium · M · Cleanup.
    **→ routed to TODO_LIST IO-review follow-ups section, the "Implement the crush store prune script" row**
14. dprint: exclude `TODO_LIST.md` in `dprint.json`, format the front page,
    the research index and the 2026-12-12 audit, then the owner decision on
    the corpus (§g 2). Low · S · Cleanup.
    **→ routed to TODO_LIST Crush session resume follow-ups section, the "Bring `dprint check` back to green" row**
15. Rebuild `tq` and restart the pool, then confirm on the live journal
    that a park writes `session` and that the keeper environment no longer
    inherits `CRUSH_SPAWNED_SERVER`. High · M · Rollout.
    **→ routed to TODO_LIST Crush session resume follow-ups section, the "Check the environment of the pool actor that boots the shared crush server for `CRUSH_SPAWNED_SERVER`" row (its live half)**
16. A forward-compat pin: a `task.requeued` / `task.failed` detail with
    the `session` key decodes in every reader. Medium · S · Quality.
    **→ routed to TODO_LIST Crush session resume follow-ups section, the "Record the crush session id as a journal fact" row**
17. File the upstream crush issues (sticky model on resume, prompt sent
    twice on a token-less resume, provider gate before the session lookup).
    Medium · M · Documentation.
    **→ routed to ROADMAP Raw ideas section, the "File the upstream crush issues" row; needs an explicit instruction**

## g) Questions I cannot figure out myself

1. **Subagent provider policy.** Three quota kills in two nights; the
   owner brief says Z.ai only, flash or GLM-5.4. Should I keep waiting out
   the resets, should the limits be raised, or do you approve a second
   provider for subagents? I did not switch: the provider is your choice.
2. **dprint scope.** The backlog row names four docs; `dprint check`
   rejects about 280, and formatting `TODO_LIST.md` corrupts it. Options:
   format only the front page, the research index and the audit report and
   exclude the backlog file (my plan, item 14), or reformat the whole
   corpus after pinning the formatter, or drop the row. Which one?
3. **Rollout authority.** May I rebuild `tq` and restart the pool service
   so these fixes reach production (item 15), or do you roll it out through
   your release flow? I will not restart a production service without your
   word.

## Self-review (what I forgot / could do better / still improve)

- **Forgot:** the facade alias for `SetSessionResume` (§d 3); the CHANGELOG
  entries and the AGENTS.md contract lines for every landed change; to
  read `check-tick-claims.sh` before planning the ticks; that
  `RecordCalibrationFailure` is exported and has a facade alias; to run
  `check-gosec.sh` on a new test that starts a process.
- **Could have done better:** not run a module suite from the wrong
  directory; re-run parity after every report; spec the conform harness
  shape; put two heavy GLM-5.4 items in parallel only once.
- **Still to improve:** everything in §b and §c; the forward-compat pin;
  a cap on sessions per task behind a repeated usage limit; the two
  pre-existing reds that are mine to name and yours to assign.

## Harvest ledger (pass artifact, 2026-12-15)

Every disposition was checked against TODO_LIST.md at `ea8a8f90` by
reading the section header and its 13 rows (lines 17-31) and the IO-review
row at line 64. No new living-doc line was written from this report, so
the docs-gates pre-flight did not run.

- §f 1, 2, 3, 16: existing open row, "Record the crush session id as a
  journal fact" (TODO_LIST.md, same section).
- §f 4, 5, 8: existing open row, "Docs truth pass from the crush
  research".
- §f 6: existing open row, "Close §g Q3 of the 2026-12-12 rate-limit
  audit inline".
- §f 7: merged into the five feature rows of the section (closeout step of
  each; no row of its own).
- §f 9, 10: closeout steps of the section's rows; not backlog items.
- §f 11, 12: existing open row, "Rate-limit observability from the
  audit".
- §f 13: existing open row, "Implement the crush store prune script"
  (IO-review follow-ups).
- §f 14: existing open row, "Bring `dprint check` back to green".
- §f 15: existing open row, "Check the environment of the pool actor that
  boots the shared crush server for `CRUSH_SPAWNED_SERVER`".
- §f 17: existing ROADMAP row, "File the upstream crush issues".
- §g 1, 2, 3: not rowed. They are owner decisions asked in this report;
  §g 2 and §g 3 are answerable inline, §g 1 belongs in ROADMAP "Open
  questions" only if it outlives this session.
- Dedup receipts: none needed, because no line lands. The noun counts the
  2026-12-13 header records for this section still hold for its rows.
