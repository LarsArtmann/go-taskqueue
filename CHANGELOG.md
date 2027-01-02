# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/).

## [Unreleased]

## [v0.4.4] - 2027-01-02

### Added
- **Zero-cost done-prompt resume** (`tq agent-pool --status-every`): a
  re-dispatched done-prompt completes at zero cost when a committed top-level
  `docs/status/*.md` window report at HEAD names EVERY task id in its window
  (`headWindowReport`: newest-first, clock-first report names only — the README
  index and `tasks/` closeouts never qualify, partial ids and uncommitted files
  are no signal; git plumbing failures degrade to the prompt's dispatch-time
  dedup). No agent run, no verdict channel, no calibration row; the verify gate
  still runs and a red gate at the baseline rev requeues WITHOUT burn. Paired
  prompt contract: the verdict is the FIRST command after the report commit.
  First production exercises 2027-01-01: the footer-signal preflight completed
  three reclaim/rescue completions with zero session usage; the window-report
  variant has not fired yet — the window's committed same-window report
  (2027-01-01 19-09) names only truncated task ids, which the full-id matcher
  never treats as evidence (re-dispatch attempt 5 re-verified the window
  instead of resuming). The report contract closes that gap: the done-prompt
  now requires a `Window:` line quoting every window task's full 32-hex id
  (the committed skeleton included), pinned beside the verdict-first wording
  and mirrored in the docs/status README.
- **`--verify-wrapper`** (`tq agent-pool`, `tq worker --agents`): start every
  verify gate, and the baseline probe that re-runs it, through a command line
  of the pool's choosing (split on whitespace, `{task}` = the task id, the
  gate's `sh -c <verify>` follows as arguments; the baseline probe's `{task}`
  word is `<id>-baseline`, so a wrapper that names a unit per gate gives it
  two names). A pool that bounds its own memory keeps a heavy gate from
  taking it down
  (`systemd-run --scope -p MemoryMax=…`). Unset: the gate stays a direct
  child, as before.
- **The gate sees the run it judges**: every verify command receives
  `TQ_TASK_ID`, `TQ_RUN_DIR` and, when the queue has a base for the run,
  `TQ_BASE_REV`, so a repo's `.tq-verify` can scope itself to the attempt's
  own diff.
- **`TQ_OTEL` tracing knob** (`tq serve`/`tq api`): set `TQ_OTEL=console`
  to register global OpenTelemetry providers at bootstrap and export the
  readmodel fold's spans (pretty-printed JSON on stderr) — spans such as
  `projectionhost.handle_event` per folded fact, with trace/span IDs,
  projection and event-type attributes. Unset or `off` (default) leaves
  the no-op globals in place; unknown values are refused with the valid
  modes named. First cqrs-lint F003 re-litigation outcome: tracing works
  over the engine-tier adoption without a bus or dispatcher.
- **`tq answer`**: answer an open owner question from the CLI (`tq answer --task <id> [--ref <qref>] "<ruling>"` — the ref is derived when exactly one question is open, required when several are) and a copyable `tq answer` command rendered in the read-only question pane — the pane's hint previously named a nonexistent `tq answers` command and survived a release. The AnswerPoller/store path is unchanged; this is the operator-facing entry.
- **Session lineage is journal state** (`tq show <id> --sessions`, ADR-0025):
  the crush session an attempt ran in is recorded on the `task.requeued` /
  `task.failed` facts (`RequeueEvidence.Session`, additive `session` key;
  the dead-lettered mirror carries it too), so the resume ladder reads the
  JOURNAL FIRST and the `$TQ_LOG_DIR` sidecar second — a vanished log dir no
  longer silently degrades every resume to a fresh session. Parks resume the
  same session on every re-claim; a session that never produced model output
  goes fresh instead of double-paying the prompt; a resumed run re-pins the
  repo's CURRENT model + reasoning effort; crush's not-found / child-session
  refusals classify as a session-lost failure class (fresh fallback, no
  attempt burn). `tq show <id> --sessions` prints the lineage per hop and
  `tq tasks --parked` names the session each parked row will resume.
  (BEHAVIOR CHANGE for journal readers: requeue/failure facts gain a
  `session` key; unknown-key readers are unaffected.)
### Changed
- **`tq facts --json` streamId drops the stream-type prefix** (BEHAVIOR
  CHANGE for consumers of the facts JSON): the `streamId` field rendered
  the branded display form (`task:0000…`) while every other id field
  (`taskId`, `id`) carries the raw value — feeding `streamId` back into
  `tq show <id>` failed on the prefix. It now renders the unprefixed
  stream value; the stream type stays in its own `streamType` field.
- **Dashboard ergonomics overhaul** (`tq serve`): the dead-letter table is
  now a bounded triage window (25 newest-created rows plus an honest
  "showing the 25 newest of N dead tasks — open the full list in the task
  table" line) instead of rendering the entire dead population — one
  537-dead journal produced a 26,927-pixel page (now ~4,068). The "active
  now" card loads running/pending tasks independently of the paged table
  (whose severity order ranks dead first), long owner questions collapse
  behind a preview with options as chips, the trend charts moved below the
  queue, and the page gained a real heading/landmark structure (`<h1>`
  wordmark, `<h2>` sections, topbar outside `<main>`, the library skip link
  targeting the page's own `<main id="main-content">`). Task ids display
  their random body instead of the zero padding (`…ed4cff21`, not
  `…00000000`), the filter bar carries real labels and puts "apply" last,
  and the connection lamp no longer jumps left after the first live tick.
  (BEHAVIOR CHANGE for dashboard readers: the DLQ shows 25 rows by default
  and the full list lives behind its link; long questions start collapsed.)
  Details and receipts:
  `docs/status/2026-11-28_02-26_webui-ux-review-fix-status.md`.
### Fixed
- **Pool runs died on the `xhigh` effort pin** (BEHAVIOR CHANGE for pool
  operators): the zai catalog renamed glm-5.3-flash's top effort level
  `xhigh`→`max` and crush ≥ v1.2.1 rejects `xhigh` client-side before any
  provider call (`Model "glm-5.3-flash" does not support reasoning effort
  "xhigh", accepted values: low, high, max`) — every `crush run` that
  applied a repo managed block pinning `xhigh` exited 1, and a
  dead-lettered batch burned 3 identical attempts on it (2027-01-01
  autopsy). The managed-block pin, the `tq bootstrap` `--reasoning` default
  and the `tq doctor` crush-pin check now speak `max`; a legacy xhigh pin
  WARNs in doctor, and `tq bootstrap --reasoning xhigh` is accepted as a
  deprecated alias that writes `max`.
- **`scripts/ci-local.sh` could not run on this fleet's Go form**: the
  battery pinned `GOTOOLCHAIN=go<floor>` from the shared `go` directive,
  and since the directives returned to minor form (`go 1.27`) that name is
  not a toolchain ("a language version but not a toolchain version"): every
  later `go env` printed nothing and the GOROOT probe read that as a
  half-extracted toolchain, so the battery stopped at 6 seconds. The pin is
  now taken only from a patch-level floor; a minor-form or unreadable floor
  falls back to `GOTOOLCHAIN=auto` and says so.
- **`tq serve` dark-mode + fact-tone contrast**: the detail page's journal
  browser tag rendered the LIGHT info tone in dark mode (blue-700 at
  3.1:1 on the gray-900 pane — an unlayered light-only retune in
  theme.css outranked the tone's own `dark:` utility); dark mode now
  restores blue-400 (9.3:1). The fact feed's warning/success tag tones
  sat at 3.19–3.30:1 on the white pane (never axe-measured: the seeded
  journal exercises neither fact type) and moved one ramp step darker
  (amber-700/green-700, 5.0:1). The axe a11y gate gained a
  dark-emulated pass over the same pages (same serious/critical bar) and
  now reports 0 violations on every scanned page in BOTH color schemes;
  the DLQ table's region label was renamed "Dead-letter queue window"
  (the domain term) so it stops duplicating the enclosing section
  region's accessible name (axe landmark-unique advisory cured).
- **`tq doctor` crush-pin false-OK on a stale file-last effort pin**: crush applies
  rc lines in order, so a `model large … --reasoning-effort <non-max>` line placed
  AFTER the tq-managed block is the effective pin — the check consulted the file's
  last effort line only when the block itself pinned nothing, so the override shape
  passed as ok while the run would die on it (a legacy `xhigh` line: crush ≥ v1.2.1
  rejects it client-side). The file's last effort line is now judged
  unconditionally: a non-max override WARNs with re-emit-max advice naming the dead
  block pin; a same-value trailing max line stays ok, and the deliberate
  outside-block shape keeps its own wording. (BEHAVIOR CHANGE for doctor readers:
  a previously-ok shape now WARNs.)
### Internal
- **F005 owner-waiver re-litigated: stays dismissed** (`.cqrs-lint.json`,
  2026-12-12): the fact-family walk confirmed the additive-growth contract
  IS the version story — tq facts ride upstream `facts.Fact` with ONE
  SchemaVersion(1) stamp (the repo's only `WithSchemaVersion` call),
  details cross internal/journal/cqrs as opaque bytes (pinned: unknown
  families + unknown keys byte-exact, malformed JSON the sole refusal),
  and every tq detail addition documents absence meaning with a legacy
  fallback read (`RequeueEvidence.Class` → `RequeueClassUnknown`, no
  journal backfill; conform suite caps `EnqueuedSnapshot=false`). No fact
  type needs version migration, so no upcaster path is designed with the
  go-cqrs-lite owner; the waiver STAYS in rules.disable, disable-reasons
  and policy.owner-waivers with the reason upgraded to the re-litigation
  verdict (valid to 2027-06-01) — retiring it re-arms a permanent
  unacknowledged finding, because the rule cannot be satisfied by design:
  registering a `schema.NewUpcaster` would extend the proprietary
  read-only adapter AGENTS.md/ADR-0014 bar, and un-suppressed the rule
  fires at internal/journal/cqrs/doc.go:11 (verified 2026-12-12).
- **F004 owner-waiver re-litigated: stays dismissed** (`.cqrs-lint.json`,
  2026-12-12): the verdict replaced the old reason in both the waiver and
  the disable-reasons slot — cqrsprometheus is a bus-agnostic OTel bridge,
  but the only bus-free CQRS instruments are otelobserver's rare
  health-transition counters, so fold-latency/engine-rw histograms would
  be tq-private hand-rolls over metaengine.Hooks (the engine-tier
  instrumentation the waiver bars, ADR-0019); `/health/metrics` stays
  go-health-dashboard's dependency-free hand-rolled exposition, and fold
  health already ships tq-native (projectionhealth + wedged-fold alert
  lane). Re-opens when go-cqrs-lite ships otel fold metrics (TODO_LIST
  follow-up row).
- **F003 owner-waiver retired** (`.cqrs-lint.json`, 2026-12-12): the
  re-litigation found go-cqrs-lite otel/v4 instruments the projectionhost
  fold (spans per folded fact) WITHOUT a bus/dispatcher, so tracing was
  adopted behind the `TQ_OTEL=console` exporter knob on serve/api (live
  span smoke 2026-12-12: `projectionhost.handle_event` + `drain` spans
  for a `task.enqueued` fact) and the F003 entries left rules.disable,
  disable-reasons and policy.owner-waivers. F004/F005 waivers stay — both
  re-litigated 2026-12-12, kept with upgraded reasons to 2027-06-01.
- **cqrs-lint policy brought current** (`.cqrs-lint.json`, 2026-12-11):
  the go-cqrs-lite usage lint ran clean-of-suppressions for the first time
  since the config shipped — 148 findings triaged to 24 code/directive
  fixes (branded task id at the fold-payload wire boundary, unprefixed
  `streamId`, table-driven executor registration, projection-host stop/
  close errors joined into Close's error, metaengine Volume hints) plus
  recorded dismissals for the doctrine-mismatched classes (errorfamily
  D006/C025, satellite-SQL E023, engine-tier F-series owner-waived until
  2027-06-01 with TODO_LIST re-litigation rows).
- **Push-timing guard measures sweep age by author date, not committer
  date** (`scripts/check-push-timing.sh`, 2026-12-10): `git rebase` —
  which every `git sync` over a diverged remote runs — resets committer
  dates to "now", so the guard read every rebased footer-less daemon
  sweep as 1s old and blocked the push for the full 10-minute window;
  a diverged sync with unpushed daemon history could never push on the
  first try. Author dates survive rebase and carry the sweep's real age,
  so the heal-window semantics are unchanged (a genuinely fresh sweep is
  still refused). Self-test pins the rebase class (past-window author +
  fresh committer → allowed).
- **One canonical chromium cache path (2026-11-29 webui batch §e6)**:
  `scripts/webui-shot.sh` realized its cached browser at
  `/tmp/chromium-shot` while `scripts/ci-local.sh` and the webui browser
  gates consume `/tmp/tq-chromium-shot` — two conventions, so a single
  `nix build nixpkgs#chromium` never served both surfaces and a capture
  run could pay a fresh ~GB build beside an existing cache. The capture
  harness now realizes the canonical `/tmp/tq-chromium-shot` (and the
  webui Go gates fall back to it after env/PATH, before skipping), so
  one `nix build nixpkgs#chromium -o /tmp/tq-chromium-shot` wires the
  captures AND the axe/render-budget gates. (BEHAVIOR CHANGE for
  `webui-shot.sh`/`webui-screenshots.sh` users: re-run the recipe with
  the `-o /tmp/tq-chromium-shot` target; `CHROME_BIN` still overrides.)
  No operator-visible behavior change beyond the documented recipe.
- **Synced `scripts/check-webui-js.sh`'s summary pins to the live harness
  (2026-11-29 review finding)**: the `?`-overlay dialog commit grew
  `app_test.mjs` from 22 to 23 tests and later commits took it to 29
  while the gate's `--self-test` pins stayed at 21/22, so every
  `--self-test` run failed both `must_mention` checks and aborted the
  ci-local pre-push gate at that step (the raw harness stayed green —
  only the pinned gate surface detects the drift, by design). Pins now
  read 29 ok / 0 failed positive and 28 ok / 1 forced-failure negative
  (de839fc4). No operator-visible behavior change.

## [v0.4.3] - 2026-11-24

### Added
- **`tq mcp`**: a stdio MCP (Model Context Protocol) server over the
  queue's reads — JSON-RPC 2.0 tools `task_list`, `task_show`,
  `queue_stats`, `dlq_list` so agent sessions query the journal through
  tool calls instead of shelling out (`tq tasks | grep` quoting
  hazards). Read-only; the database rides the standard `--db` /
  `$TQ_DB` resolution like every read command. First Phase-1 slice of
  the tq-channels plan (plan 2026-10-16_01-11); `park_task` and the
  push channel stay behind the owner gate.
- **Fact-feed type filter chips** (`tq serve`): the dashboard fact feed
  gains a client-side chip row that hides non-matching feed lines by fact
  type; the selection persists across page reloads (sessionStorage) and
  re-applies on every SSE swap. Paired with it: a per-burst "N new facts"
  badge on the feed (exact via per-line journal seq) and a pause-on-hover
  accumulator that resurfaces "N new while paused" on un-hover.
- `tq serve --daily-budget N`: the live dashboard now renders the budget
  meter (`budget today spent/cap` + fill bar) when the operator passes the
  cap — previously the meter only existed behind the agent pool's own
  flag. The meter element is exposed to assistive tech
  (`role="meter"`, `aria-valuemin`/`aria-valuemax`/`aria-valuenow`).
- **Network-outage park + session-resuming retries** (observed
  2026-11-17: a DNS outage minted a fresh crush session per attempt per
  task — 24+ sessions in minutes — then dead-lettered everything into
  autopsy mints). Agent runs that die on connectivity loss (`dial tcp:
  lookup … Temporary failure in name resolution`, no-such-host,
  no-route) now classify `executor.NetworkOutageError` and requeue
  WITHOUT burning an attempt (`requeue_class` `network`, escalating
  ladder, outside the env-streak breaker; `tq tasks --parked` and
  pool-health carry the new lane). Retries after a failed run now RESUME
  the previous attempt's crush session instead of opening a new one
  (parks resume on every cycle; only the second BURNED retry goes fresh)
  — failed runs persist a `$TQ_LOG_DIR/<task-id>.log` sidecar whose
  `session:` trailer feeds the ladder, and work turns always run
  `--verbose` so the session id is extractable. A severed close-out
  parks with the resume-closeout flag, like a 429. (BEHAVIOR CHANGE for
  outage windows: tasks park instead of dead-lettering, and one task
  costs one session, not one per attempt.)
- **Prometheus metrics for the health dashboard** (`tq serve
  --health-metrics`): the exposition at `/health/metrics` rides the same
  token gate + security headers as every other health route. Default
  OFF (the deliberate min-surface posture); the config seam and the
  cmd/tq flag are both wired — a parity test refuses any future
  unwired `webui.Config` field.
- **Receipt verdict as an evidence-stage filter term** (`tq dlq
  --evidence-stage verify-ok` / `verify-mismatch`, webui evidence filter
  inherits): dead tasks can now be swept by the write-time attestation on
  their verify receipt — `verify-mismatch` keeps gates whose stored verdict
  refused (head-mismatch / command-mismatch / count-mismatch), `verify-ok`
  keeps attested-clean gates, and a receipt without an attestation (legacy
  or interrupted write) matches neither: unverified is not verified.
  (BEHAVIOR CHANGE for `--evidence-stage` users: the two terms joined the
  known-vocabulary warn set — a previously-unknown term now filters
  silently-green no more.)
- **Health alerts via PapDashboard** (`tq serve --alert-url` /
  `--alert-api-key`, same env vars as the pool's bridge): the health
  dashboard's status transitions now reach the operator's alert surface —
  a fall into warn/fail raises an alert naming the degraded checks (store
  down, wedged fold, fold-follower demotion), recovery resolves it.
  Default OFF (no URL = unchanged).
- **Health trend + export** (`GET /health/trend`, `GET /health/export`):
  the health dashboard now records a status-history ring (72 samples ≈ 6
  minutes at the refresh cadence), renders the trend sparkline, and
  exports the history as JSON/CSV/NDJSON — "has this check been warning
  since Tuesday?" is answerable from the surface instead of process
  memory.
- **Visible off-row for the unmounted read model** (`GET /readyz` and
  the dashboard): a store-backed serve now reports the projection check
  as `off` with the enable recipe (restart with `--read-model`) instead
  of omitting the row — off grades with pass, so readiness never flips.
  (BEHAVIOR CHANGE for /readyz JSON consumers: a `projection` key now
  always exists; previously present only when a fold was mounted.)
- **Per-check health-probe abandonment + durations**: a store probe that
  ignores its context (wedged driver, lock storm) is abandoned at the
  5s batch deadline with a fail-closed error while the batch completes
  with every check present, and each check now reports its measured
  duration (DurationNanos) — the dashboard's duration column renders
  probe-observed truth instead of empty cells.
- **Server-Timing trial on `tq serve`**: with `--verbose` (request
  logging) the dashboard's JSON endpoints carry a `Server-Timing` header
  (`stats`, `facts`, auto `total`) — browser DevTools visibility into
  per-segment latency, never shipped on the default loopback posture.
- **Calibration dataset reader** (`tq calibration [--log-dir DIR]
  [--json]`): per-kind row counts, verdict-value distribution, review
  approve→commits-shipped cross-tab, attestation refusal rates, and
  failed-attempt counts per class over the local `calibration.jsonl`
  dataset — the tuning loop's one-command intake
  (`internal/executor/calibration_read.go`, facade re-export).
### Changed
- **Board lanes cap and scroll internally** (`tq serve` board view): a
  lane with more cards than fit now scrolls within a capped column
  (`max-h-96`, ~10 compact cards, `overscroll-contain`) with the lane
  header and the "+N older" escape link kept outside the scroll box —
  previously a bloated lane grew the full column and pushed every other
  lane off-screen. (BEHAVIOR CHANGE for operators who relied on
  full-column growth: tall lanes now scroll in place.)
- **go-cqrs-lite version wave** (security + currency): `system/v4`
  v4.16.0→v4.18.0 (AggregateFn SQL-injection hardening in the engine
  family tq ships), `metaengine/v4` v4.20.0→v4.23.0,
  `metaengine/sqliteengine/v4` v4.6.0→v4.8.0, `id/v4` v4.7.4→v4.7.5
  across every module in the graph.
- **go-datastar v0.7.0 lockstep + go-sse v0.7.0 residue sweep**: all
  9 adopted libraries now sit on their latest tags; the embedded health
  SDK is served by `datastar.ScriptHandler` (ETag + conditional GET +
  HEAD) with a versioned script URL, replacing the hand-rolled handler.
- **`tq serve` survives a panicking health probe**: a panic in one
  health-check batch now degrades the response (fail + a prober check
  naming the panic) instead of killing the SSE pusher goroutine — and
  with it the whole serve process.
- **Health rows carry metadata**: per-check "since" transition times and
  the batch latency (`total_latency_ms`) now populate, so the dashboard's
  since/latency columns render instead of sitting empty; the `/health`
  JSON also carries a `live-sse` check (subscriber census, fail when the
  SSE hub is closed).
- **Exhausted store-busy retries are loud**: when an outcome write
  exhausts its 3 store-busy attempts, the worker logs at ERROR that the
  lease-reclaim backstop owns the task — a known handoff, not a silently
  stuck task.
- **Calibration dataset retention + failure-path rows**: the pool tick
  trims `calibration.jsonl` keep-the-tail at 64 MiB (atomic,
  line-boundary-safe — long-lived pools no longer grow the dataset
  unbounded), and every judged failure (verify deaths, permanent fails,
  env-streak burns, 429 requeues) appends one verdict-less row stamped
  with its failure class, so the per-kind denominators count attempts,
  not just completions. (BEHAVIOR CHANGE for calibration consumers: rows
  now carry the OPTIONAL `Failure` half; absence still means completion,
  per the additive-growth contract.)
- **Budget meter announces "N of M" to assistive tech**: the dashboard's
  daily-budget meter now carries `aria-valuetext` (e.g. "2 of 5"), so
  screen readers with uneven `role="meter"` support still announce the
  spend in human phrasing — mirroring the visible readout, raw over cap
  included ("9 of 5").
### Removed
- **The public `queue/sqlite` and `queue/postgres` driver facade modules**
  (BEHAVIOR CHANGE for external library consumers): the modules are gone
  from the tree. The SQLite/PostgreSQL store drivers remain published,
  tagged modules at their in-repo paths
  (`internal/queue/sqlite`, `internal/queue/postgres`) — importable from
  within the `go-taskqueue` module path; external adopters implement
  `queue.Store` or vendor the tree. The five contract facades (`task`,
  `journal`, `queue`, `executor`, `worker`) are unchanged, and the
  historical `queue/{sqlite,postgres}` tags (v0.3.0–v0.4.2) stay
  proxy-frozen. Rationale + details: ADR-0016 retirement addendum
  (2026-11-23).
### Internal
- **Fixed the consumer-store-impl smoke's HEAD-truth leg (2026-11-23
  review finding)**: the script derived its repo root one level up
  (resolving to `scripts/`, not the repo), so the live replace-block
  derivation failed inside a process substitution and the leg either ran
  proxy-mixed under the `local-tree replaces (HEAD truth)` label (pre-
  refusal) or exited 1 (`EMPTY REPLACE LIST`) at HEAD — a red ci-local
  step either way. The root is now derived two levels up, and the
  derivation extends embed's block with the facades the leg's own
  main.go imports (the journal facade, which embed's graph never covers)
  so the full Store surface compiles against the local tree — the leg is
  now genuinely HEAD-truth and runs offline. Still derived, never
  frozen; the check-embed-replace-sync pins hold. No operator-visible
  behavior change.
- **New `scripts/check-embed-replace-sync.sh` gate (2026-11-23)**:
  examples/embed/go.mod's KEEP-FOREVER replace block is the one
  hand-maintained tq module-graph list feeding both the embed example
  build and the consumer-store-impl smoke's HEAD-truth leg (which derives
  its block from it live); the gate pins requires-vs-replace coverage,
  replace-target liveness, and the smoke's derivation (extraction
  present, no hand-frozen module list, empty derivation now refused by
  the smoke), self-tested per the countable-gate convention and wired
  into ci-local beside check-embed-tidy. No operator-visible behavior
  change.
- **Deleted the local `vendor/` tree and retired its drift gate leg**
  (2026-11-23): `vendor/` was a gitignored 167 MB local-only tree that
  root builds silently read (`-mod=vendor`) — every internal-module
  change needed a `go mod vendor` follow-up or builds died on stale
  vendoring. The tree is gone permanently (never re-plant; `go mod
  vendor` now draws a tq-bash-guard advisory) and the drift gate is
  renamed `scripts/check-gomod-sync.sh` (formerly `check-gomod-vendor-sync`)
  with the vendor leg removed: per-module
  tidy drift detection, cmd/tq cqrs parity (now REQUIRED to report its
  ok-line), and the lint-leak go.sum scan all stay. Env hooks renamed
  (`GOMOD_SYNC_SELF_TEST`/`GOMOD_SYNC_OFF`/`TQ_GOMOD_SYNC_EXTRA_SUMS`).
  No operator-visible behavior change.
- Re-enabled the templ-freshness regenerate-and-diff gate (disabled
  red-by-construction 2026-11-17): go-nix-helpers `templCliPackage`
  oracle override consumed via a flake.lock bump, oracle pinned to
  templ v0.3.1100 in flake.nix (gate green at cc2b0e37; drop-day =
  nixpkgs ships >= 0.3.1100).
- Dedup sweep to zero harmful clones (2026-11-13 `-t 1` scan, canonical
  `scripts/art-dupl.json` verdict): 9 extraction seams landed — shared
  slogcapture.Handler (new `internal/slogcapture` package) replacing four
  byte-identical sweeper
  test doubles, harvest `runOverRepos` fixture, `openDoctorStore` test
  prolog (9 sites), executor `bufferedProcessGroup` probe convention,
  conform `requeueEvidenceOf`/`trailOf` fetch helpers,
  `fullOutputLine` templ component (the four `full agent output` blocks),
  webui `openSSEStream` gate, and readmodel `statusCounts` now delegating
  to `matchesFilter` instead of hand-rolling the filter twice. Canonical
  scan 14→9 groups; every survivor is a verdicted accept class (sweeper
  mirror twins, seq-codec parity mirror, templ view twins, idiom tail).
  No operator-visible behavior change.
- Done-prompt dispatch-time window dedup (2026-11-02 twenty-seventh
  dispatch §e6): the done-prompt contract now orders a cheap same-window
  check before the full derivation — grep the docs/status/README.md index
  rows and the window reports they name for the window's span and task
  IDs; a SAME-WINDOW hit downgrades the pass to verification-only
  (re-greps + journal read, no re-derivation) instead of a full
  re-derivation, with band drift still read fresh from the journal and the
  double dispatch recorded as a finding. The twenty-sixth/twenty-seventh
  double dispatch burned a full second pass over the identical 17-task
  window. Pinned by `TestStatusPromptCarriesWindowDedup`.
- retire the dead `FuzzExtractResultPayload` fuzz target (2026-11-02
  daemon sweep removed `internal/executor/result_fuzz_test.go` with the
  TQ_RESULT verdict channel its target function parsed; the committed
  seed corpus parsed TQ_RESULT-line strings and was orphaned): drop
  the target from `scripts/fuzz/nightly.sh` rotation and the
  `.github/workflows/fuzz.yml` corpus sync, delete the orphaned corpus,
  and allow-list the two historical CHANGELOG cites
  (`scripts/check-doc-refs.sh`). The surviving output parser
  (`parseStatusResult`, `internal/executor/status.go`) keeps table-test
  coverage; a replacement fuzz target is rowed in TODO_LIST.
- `scripts/check-proxy-surface.sh`: per ADR-0016 facade (task, journal,
  queue, executor, worker), resolve the latest tag at the module proxy
  inside a /tmp scratch module and build+run a sentinel-symbol probe, so
  "proxy consumers receive X" is an rc-captured fact instead of a
  compile-only inference. Network gate: wired as a ci-local step
  (self-test first) and a CI consumer-job step; network absence can only
  SKIP; never flake checkPhase (hermeticity rule).
- fix `scripts/check-proxy-surface.sh` default-probe rc capture
  (2026-11-24 review finding): `local probe_rc=$?` after the branch-less
  `if` read the if-construct's 0 on the failure path, so a real probe
  failure counted as verified and the gate exited 0 — the exact
  v0.3.0-regression class the gate exists to catch. The rc now comes off
  the subshell directly (`|| probe_rc=$?`), and the self-test grows two
  default-probe body batteries (failure → gate FAILS rc=1; happy →
  verified) via the `TQ_PROXY_PROBE_BODY_CMD` self-test-only hook, per
  the countable-gate negative-path convention.

## [v0.4.2] 
- **Browser QA gates for `tq serve`** (2026-11-28/29 webui batch): a chromium axe-core accessibility gate (AA contrast fixes included), a seeded-journal render-budget test (DLQ rows / table rows / feed lines / page height under pinned ceilings), and `scripts/webui-shot.sh` as the canonical capture harness — all wired behind `TQ_CHROME_BIN` so hermetic environments skip them; plus the dashboard UX wave it gated (per-project DLQ jump links, board lanes flexing in a min/max band, error cell as a native button, agent pane announcing coalesced counts).
- 2026-11-07

### Added

- **docs-gates bridge sweeper** (`tq agent-pool --docs-gates`,
  `--docs-gates-repos`, `--docs-gates-bin`, `--docs-gates-interval`,
  default 30m): on a timer the pool runs
  `docs-gates run <repo> --json` per listed repo (names resolve against
  `--projects-dir`) and mints ONE agent fix task per FAIL gate — dedup
  key `docs-gates:<repo>:<gate>` makes repeat sweeps free; the minted
  task's verify gate is `docs-gates run .`, so the fix must green the
  battery to complete. A journal watermark cursor (`docsgates-bridge`,
  `tq watermarks show`) checkpoints each fully-successful pass; a repo
  whose gate run fails aborts the pass WITHOUT checkpointing, so the
  next tick re-assesses. Opt-in flag, default OFF.

- **Effort-aware batch sizing + optional Jev estimates** (2026-11-03):
  batched runs now also stop at an effort budget — `--effort-budget`
  (minutes; 0 = batch-items x 30m, which under the flat default
  estimates reproduces the count-cap grouping exactly, so nothing
  changes unless configured) — and `--jev` (default OFF) sizes runs by
  per-item effort predicted by TypeSafe's Jev: one 5-level rubric
  score per item, mapped to minutes (clamped 10..240) in code, cached
  in `<db>.effort.json` keyed by item key and model-stamped. Estimates
  are scheduling signals only: they may RAISE payload timeouts, never
  lower them below the count ceiling; the unset `--task-timeout`
  default covers the clamp while `--jev` is on; any API failure falls
  back to flat per-item sizing. WARNING: with `--jev`, item texts,
  section headings, repo name and repo purpose are sent to the
  TypeSafe API. Payloads record per-member `effortMinutes` for the
  later estimate-vs-outcome audit.
- **Failure evidence carries the files a dying run already changed**
  (2026-11-01, row 806): `tq show`'s `failure` section and
  `tq dlq --json` evidence rows gain `files_changed` — the union of
  files the run's `Task-Queue-ID`-footer commits touched, derived
  after a failing agent/verify run so a DLQ autopsy sees what shipped
  before the death without re-deriving from rotated sidecar logs
  (empty when the run died before any footer commit).
- **`tq doctor` verdict-channel check** (2026-11-01, row 806): a new
  `verdict-channel` probe WARNs when `tq` is not on PATH — the work
  and closeout prompts bake `tq verdict`/`tq ask` rails, so a pool
  PATH without `tq` fails every paid turn's recording channel at the
  source; a PATH hit differing from the running binary still passes
  with a shadowing note.
- **`tq verdict --file` and `tq ask --file`** (2026-11-01, client/server
  adoption): both agent→queue channels gain a flag form that overrides the
  env channel — the work/closeout prompts now bake a one-line rail naming
  the per-run path (`tq verdict --file <path> '<json>'`;
  `tq ask --task <id> --file <path> '…'`), so the channels survive
  `--crush-server` routing where the bash tool cannot see the client's
  env (crush#4210). Local runs keep the env channels byte-identical; the
  rails are additive and always-on.
- **Crush-server death never burns an attempt** (2026-11-01): a routed
  turn severed by the shared server dying exits 0 with only a WARN line —
  the executor classifies the signature (`[crush-server]`), the worker
  requeues WITHOUT attempt burn (new requeue class `crush-server`,
  exempt from the env-streak breaker), the DLQ-autopsy sweeper refuses
  to mint one, and the supervisor's restart ladder owns recovery.
- **`--crush-server` seam hardening** (2026-11-01): a scheme-less socket
  path is normalized to `unix://` (crush rejects bare paths with
  "Invalid host URL" — caught live by the pool smoke's mid-run kill
  leg); pinned three-way by `TestAgentCrushServerSeam`.
- **Shared-server memory watch** (2026-11-01): the pool's crush keeper
  logs the server's RSS on every dial and appends samples to
  `<journal-dir>/crush-server-rss.log`; `tq pool-health` folds the log
  into a `crushServerRss` summary (samples/last/max, WARN above a 2 GiB
  band) — the L4 fleet GO/NO-GO evidence feed.
- **Stuck-turn detector on the live agent pane** (2026-11-01): an
  attached workspace whose session stays busy but silent for ≥10 minutes
  surfaces a `stall` line in the `/agents/live` feed (re-warned every
  30 min); quiet-but-idle workspaces never warn.
- **`tq doctor` smokes-proven crush pin** (2026-11-01): the
  crush-version check now also WARNs when the host binary differs from
  the version the client/server smokes were proven on (currently
  0.99.0), naming the re-run ritual before trusting `--crush-server`.
- **NixOS module `crushServerSocket` option** (2026-11-01): the
  `tq-agent-pool` module gains a `crushServerSocket` option (default
  null = today's in-process runs) wiring `--crush-server` into BOTH the
  pool and (with serve enabled) the dashboard unit; unset is the
  one-line rollback.
- **Dashboard questions pane with browser answers** (2026-10-31, L3):
  the dashboard surfaces every OPEN `tq ask` question (unanswered
  question-asked facts on parked tasks) as an amber pane with an inline
  answer box; answering POSTs through the same AllowWrites + CSRF +
  lockout + token rails as cancel/rescue and routes home via the
  AnswerPoller's home-side seam (`RecordAnswer`: answer injected into
  the task payload, park cleared, `task.question-answered` fact — one
  transaction). Unknown or lapsed refs answer 409; without
  `--allow-writes` the pane is read-only with a CLI hint. The pane rides
  the SSE fragment stream (`#frag-questions`), so answered questions
  disappear live.
- **`tq dlq --json`** (2026-10-31): machine-readable DLQ — a summary
  lead object (`{count,total,evidence_read}`) followed by one JSON
  object per dead task. Evidence prefetch is bounded (cap 200) for
  unfiltered runs; over-cap runs skip evidence reads, mark
  `evidence_read:false`, and note the cap on stderr — filtered runs
  always read.
- **`tq dlq --evidence-stage` unknown-term warning** (2026-10-31): an
  unknown evidence term prints a stderr warning naming the closed
  known-term vocabulary (`executor.KnownEvidenceTerms`) — typos no
  longer silently match nothing.
- **Dashboard evidence filter is a datalist-backed text input**
  (2026-10-31): the DLQ `evidence:` control now accepts the full
  `!`-negation grammar (it round-trips `tq dlq --evidence-stage`
  specs) while offering the known terms as datalist suggestions; the
  pane also shows an "N of M dead tasks match" count so a
  narrowed-to-zero filter no longer looks like an empty DLQ.
- **Dirty-tree parks get their own pool-health lane** (2026-10-31):
  dirty-tree preflight refusals (a parked class that never burns an
  attempt) now surface as a dedicated `DirtyTreeStreak` WARN plus a
  text row instead of hiding inside the env-streak lane;
  `tq tasks --parked` rows carry `requeue_class` and a dirty-tree
  hint line.
- **`tq stats` verify-deaths-by-stage** (2026-10-31): a
  `verify_deaths_by_stage` counter (bounded LastFacts read) splits
  verify deaths per stage for a quick health glance.
- **`tq audit --journal` env-streak classification** (2026-10-31): the
  failure summary now reports total burns / env-streak burns (by
  `[env-streak]` marker) and deaths by verify stage.
- **`tq api` lockout policy banner** (2026-10-31): startup prints the
  lockout policy (max strikes, lockout window) and the usage line
  mentions the lockout guard.
- **`tq doctor` warns on legacy projection DLQ sidecars**
  (2026-10-31): a `projection-dlq-legacy` WARN row appears whenever
  both the deployment and legacy DLQ sidecars exist (derived via the
  new named helpers, no path composition in doctor).

### Changed

- **Release wave v0.4.2 — install `cmd/tq@v0.4.3`, not `cmd/tq@v0.4.2`**
  (2026-11-07): the proxy's existing `cmd/tq@v0.4.2` is the v0.4.1-era
  saga patch (ffcef51f), tagged before this wave existed; this wave's
  cmd/tq module tag is `cmd/tq/v0.4.3` (requires root v0.4.2, which
  carries `internal/docsgates`). Until the owner-gated push lands, the
  cmd/tq go.sum at HEAD is incomplete by design — the post-push tidy
  (the 00c8ef28 class) completes it.

- **(BEHAVIOR CHANGE for depbump on BuildFlow-covered repos)** gomod
  sync delegates (2026-11-07): a consumer repo carrying
  `.buildflow.yml` with the buildflow binary on PATH now runs
  `buildflow -s gomod-check --fix` for the tidy/vendor parity ritual
  instead of hand-rolled `go mod tidy`/`go mod vendor`; a missing
  binary falls back to the hand-rolled pair (no behavior change
  there), and a buildflow step failure rolls the bump back as before.
  The vendorHash (flake.nix got:) ritual stays hand-rolled —
  `buildflow -s nix-hash-fix --fix` remains barred until BuildFlow
  #88 lands.

- **(BEHAVIOR CHANGE for agent pools using default batching)** Batches are
  section-scoped and bigger (2026-11-03): harvest groups EVERY admissible
  open item of a TODO_LIST section into chunks of `--batch-items` members
  (default raised 3 → 5; cap stays 10) instead of runs of
  consecutively-admissible items — a ticked/blocked/already-queued item
  between fresh ones no longer forks a section into 1-item tasks (the
  section-goal form of docs/problems/major-prompting-and-batching.md
  proposal 1). An UNSET `--task-timeout` now scales with the batch
  (30m per member over the 45m floor; an explicit flag or pool-config
  line stays authoritative), fixing the silent truncation where the 45m
  worker ceiling killed the per-member-scaled payload timeout mid-run
  (90m for a 3-batch) and dead-lettered whole batches; the startup
  banner prints the effective ceiling.
- **(BEHAVIOR CHANGE for postgres filter users)** `Query` /
  `PayloadContains` filters are now case-insensitive on postgres
  (2026-10-31): companion list-where wraps both LIKE sides in
  `LOWER()` — previously postgres matched case-sensitively while
  sqlite already matched insensitively; mixed-case parity is pinned
  in the conform suite on both backends.
- **`ErrDirtyTree` failures render `… [dirty tree]`** (2026-10-31):
  the dirty-tree park marker rides the error chain (`%w` in
  brackets) so downstream surfaces can classify it without string
  matching the message body.

### Fixed

- **routed turns ran quiet, hiding mid-run server deaths** (2026-11-01):
  a `--crush-server` work or closeout turn ran `crush run --quiet`,
  which suppresses the severed-stream WARN — a server death mid-run
  exited 0 with a 1-byte output and the task COMPLETED on the silence.
  Routed turns (work and closeout) now always run `--verbose`, the only
  mode that emits the WARN the death classifier matches; caught live by
  the pool smoke's mid-run kill leg.
- **readmodel same-status transitions drained counters** (2026-10-31):
  `transitionDelta` / `projectTransitionDelta` netted -1 for
  from==next facts (same-status transitions), silently draining
  per-status counters on every such event; both now return the empty
  delta.
- **`cmd/tq@v0.4.1` is uninstallable — install `cmd/tq@v0.4.2`**: the
  v0.4.1 cmd/tq module's go.sum pinned a pre-merge hash for
  root@v0.4.1, so cold-cache installs die with a checksum mismatch
  (the module proxy had already indexed v0.4.1, so superseding — never
  re-tagging — is the fix). cmd/tq/v0.4.2 carries the canonical hash;
  root@v0.4.1 and every other v0.4.1 tag are unaffected.

### Internal

- heal cross-repo mode (2026-11-10): `scripts/heal-daemon-sweep.sh --repo
  <path>` runs the full heal rails (contiguity guard, backup-on-failure,
  footer verification, citation sweep) against a sibling checkout, so daemon
  sweeps outside go-taskqueue heal through the script instead of hand-rolled
  `GIT_SEQUENCE_EDITOR` rebases; all git operations run inside the target
  repo; `--self-test` pins the cross-repo heal and the nonexistent-dir
  refusal.

- post-heal attribution gate (2026-11-09): `scripts/check-footer-attribution.sh
  <Task-Queue-ID>` re-runs the queue's footer view (`git log --grep`) against
  the unpushed span and FAILS when any span commit lacks a trailer-parseable
  footer (rebuild changed SHAs after a heal; caught by manual inspection
  before), printing the span's per-commit file-set fingerprints on drift;
  `heal-daemon-sweep.sh` tail-runs it after a verified heal; both self-tests
  pinned.

- depbump `runGo` deadline clamp is pinned by tests (2026-11-07): the
  clamp decision moved into a named `depbumpTimeoutContext` helper
  (identical semantics) with a table test covering no-deadline,
  expired-never-resurrected, tighter-kept, looser-tightened and
  deadline-equal paths, plus behavioral timing tests through `runGo`
  against a hermetic fake `go` (the test binary as a sleeper child) —
  a wrongly loosened timeout would now fail the suite instead of
  silently extending a bump run.
- companion-tag marshal surface has one home (2026-11-07): `tq ask` now
  marshals question details through the existing `companion.MustJSON`
  (the v0.4.1 floor already carries it) instead of a private
  `mustMarshalDetail` clone in cmd/tq; the companion package doc no
  longer claims a bare "zero cross-backend adapter groups" — it now
  states the enforcement-era contract (zero NEW groups in the canonical
  view; known-acceptable raw-view pairs pinned in
  scripts/mirror-baseline.txt, gate widened 2026-11-07).
- mirror-clone gate widened past the canonical view (2026-11-07):
  `scripts/check-mirror-clones.sh` now parses a second raw
  `--show-suppressed` art-dupl pass so clone groups the actionability
  filter hides fail strict instead of silently passing; the two
  known-acceptable adapter pairs (engine-backed delegators, test-prolog
  idiom) are pinned in `scripts/mirror-baseline.txt` with recorded
  reasons, `--show-suppressed` lists the baselined rows line-by-line for
  triage, and the fleet-convention `--self-test` battery (summary-format
  pin, baseline-identity drift, hidden-new strict fail) is wired into
  ci-local.
- docs-gates doctrine gate adopted (2026-11-06): this repo now runs the
  org docs-gates battery as a ci-local gate (`scripts/check-docs-gates.sh`,
  countable contract with `--self-test`); `.docs-gates.json` tunes the
  doctrine (audit-all + annotate sweep-only, cadence pileup tripwire
  280/75d), AGENTS.md §Relation records the BuildFlow deliberate
  non-coverage alongside the docs-gates adoption, and the AGENTS.md byte
  budget was consciously reset 25,400 → 26,400 (both twins, same change).
  Operator-invisible: repo-internal docs-health tooling.
- O14 ruling on the push-timing pre-push guard (2026-11-02, row 1243):
  a push refusal is CONTRIBUTOR-visible, not tq-product-visible — the
  guard lives in `scripts/check-push-timing.sh` and installs into
  contributor clones via `install-pre-commit.sh`; an operator of the
  shipped `tq` binary never encounters it, so it stays repo-internal
  and the 2026-10-26 Internal row stands (its "ruling still pending"
  note is resolved by this ruling; no Added entry). The 2026-11-02
  `--check <sha>` dry-run is contributor triage tooling under the same
  ruling.
- Pre-push timing guard range walk + smoke stub verdict-rail cures
  (2026-11-02, eleventh dispatch): `check-push-timing.sh` now walks the
  whole pushed range (`git rev-list <remote>..<local>` per stdin line) so
  a fresh footer-less daemon chore MID-HISTORY is refused, not only ref
  tips (self-test extended); the status-loop/dogfood-once/redaction/
  status-rewind smoke stubs moved off the retired stdout `TQ_RESULT:`
  fallback onto the file-only verdict rail (`$TQ_RESULT_FILE`) — the
  status-loop smoke had failed 10/10 at HEAD from the stub break; a
  10x build-storm rerun passed clean.
- Commit-msg hook pin hardening (2026-11-02): `check-commit-msg-hook.sh`
  now pins CRLF line-ending messages (footer-final accepted, stranded
  rejected) and fixup!/squash!/merge special shapes (footer-final
  accepted — no exemption needed), 15 cases green; stale footer-placement
  owner-question wording cleared from FEATURES.md + TODO_LIST.
- Verdict→outcome calibration dataset (2026-11-02): every paid agent/
  review/status/dlqfix/prioritize run appends one `CalibrationRow` (raw
  verdict-channel body, `Verify`/`Attestation` join keys, derived
  commit/file counts, session usage) to
  `$TQ_LOG_DIR/calibration.jsonl` (`internal/executor/calibration.go`);
  best-effort — unset `TQ_LOG_DIR` records no dataset. Repo-internal
  tuning input, no operator surface yet.
- Done-prompt window pass (2026-11-02, twenty-sixth dispatch): the
  2026-10-30→31 window's sixteen tasks audited against their 13
  a)-g) closeout reports and re-verified at HEAD
  (`docs/status/2026-11-02_12-26_done-prompt-window-report-twentysixth-dispatch.md`);
  the pass also repaired the two dangling `56d949ad→3c875802` dead-SHA
  cites the 2026-11-02 00-25 heal left red
  (check-dead-sha-refs rc=1→0) and appended six work rows + three
  BLOCKED owner rows to TODO_LIST.

- OKF (Open Knowledge Format) lessons note + forward-compat pins
  (2026-11-01): `docs/research/2026-11-01_okf-lessons.md` records what
  Google's agent-written-knowledge format teaches tq — provenance as
  objective signals rather than scores, `generated` ≠ `verified` with
  derived trust tiers, freshness as an absolute anchor rather than a
  TTL, and attested computations carrying a declared receipt plus a
  no-LLM attester — and separates what to adopt from what to reject
  (including why execution payloads keep rejecting newer contract
  versions). The two consumer behaviours tq already had are now pinned:
  `internal/readmodel/forwardcompat_test.go` (unknown fact types are
  skipped, unknown detail keys ignored, corruption still rejected) and
  `internal/executor/payload_test.go` (unknown payload keys ignored,
  plus a counterfactual proving the pin bites under a strict decoder).
- verify receipt + attester (2026-11-01): every gate run now records WHICH
  gate ran (`executor.VerifyReceipt`: command, rc, HEAD at gate time, and the
  `^ok:`/`^FAIL` tallies the closeouts used to hand-grep) on BOTH the success
  and failure details, and a deterministic, model-free `AttestVerify` grades it
  against the pinned declarations and the claimed HEAD — refusing the receipt
  (`head-mismatch` / `command-mismatch` / `count-mismatch`) instead of
  annotating it. Surfaces: `tq show` renders a `verify` section, `tq dlq` rows
  carry `verify=<verdict>`. Repo-internal for now: no operator flag, no schema
  requirement, absent = unverified. Extends the existing evidence shapes — no
  parallel format, no second writer.
- doc-honesty gates (2026-11-01): `scripts/check-cite-drift.sh` re-reads every
  living-doc `path:NNN` claim (missing file, line past EOF, or an anchor unique
  in the file that is nowhere near the cited line) with a baselined set of six
  pre-existing drifts; `scripts/check-research-note-shape.sh` requires a
  citations TABLE and a non-empty Verification trail in every template-era
  research note (two pre-template notes grandfathered). Both carry
  `--self-test` and are wired into `ci-local.sh`.
- five trust words in `docs/DOMAIN_LANGUAGE.md` (provenance, trust, freshness,
  lifecycle, attestation) with the tq mechanism beside each and the two rules
  they exist to make obvious; the research-note template gains the acquisition-
  pass + cite-then-verify obligations and an ABSOLUTE `stale_after` field.
- dprint now excludes the generated, minified `internal/webui/static/app.css`
  and `*_templ.go`: a formatter run had prettified the stylesheet to 8,154 lines
  and shipped CSS that no longer matched a rebuild.
- `internal/{queue,journal/cqrs,readmodel}` forward-compat pins: unknown keys
  ignored, malformed detail skipped (or refused at marshal, which is byte
  validity rather than a key whitelist), each of the eight ledgerless fact
  families skipped BY NAME, and a payload type-mismatch case with a canary for a
  future strict-by-default Go.
- dead-exports gate (2026-11-01): importer scan rewritten from
  per-symbol whole-tree sweeps (O(symbols × tree), hours under the
  grown vendor/) to ONE identifier-token sweep + awk containment join
  (~20 s); `rg -o -F -f` overlapping-name shadowing fixed via token
  extraction; the `.tq-verify` clone no longer counts as an importer
  (it had silently masked every symbol for weeks) — honest floor now
  179 dead / 555 alive / 28 structurally alive, self-test pins
  byte-identical (b714c6b0).
- prompt-stack de-micromanagement residue (row 470, 2026-11-01): the
  last mechanics dictation ("Run `date` (CLI)…") in the closeout and
  status prompts became the clock-first outcome ("timestamp from the
  clock, never guessed") — DefaultCloseoutPrompt 1243→1233 chars;
  footer-last/verify-gate/.tq-verify/dedup+HARD CAP invariants
  untouched, all prompt pins green.
- executor test pins: crushdeath_test.go tagged `//go:build unix`
  (windows cross-compile); argv-contract + closeout-turn pins extended
  to the always-on verdict and owner-question rails (6668d0d8,
  09afb5fd, f803b203).
- CI: the erraudit step ran `go install` of a PRIVATE module
  (proxy 404, no runner credentials), failing every `test` job since
  2026-10-30 — CI now runs only the hermetic `--self-test`; the
  per-module lint run stays enforced by `scripts/ci-local.sh`.
- agent-pool crush-server keeper + supervisor (client-shaped
  keepalive dial, 45s cadence, backoff restart ladder) so an idle
  suicide can no longer kill the pool's run.Group actor.
- structured closeout facts (row 1446): routed runs
  (`--crush-server`) enrich the agent result from the crush server's
  messages endpoint — session id without stdout scraping (extracted id
  wins; start-window discovery only when stdout gave nothing), usage
  block from the session summary, and a per-tool-call inventory
  (command redacted, duration, working directory, error flag) as
  AgentResult.tool_calls; every fetch failure keeps the stdout-derived
  values (the fallback channel stays).
- scripts/smoke/crush-pool-supervisor.sh: the pool-side E-gap legs —
  routed 429 fast-refuse under the executor's exact seam argv (rc!=0 +
  rate-limit text; the signature rides the agent-stream error, not the
  env channel) and the keeper/supervisor restart ladder live (kill -9
  → restart line + new pid; SIGTERM pool → clean exit, no orphan).
- scripts/check-vendor-hash.sh: vendorHash drift detector — realizes
  only the go-modules FOD (seconds), prints the got→flake.nix copy
  recipe on drift, --self-test pins the drift branch per the countable
  convention; drop-day watch + provenance runbook in
  docs/planning/2026-11-01_03-30_vendorhash-drift-and-drop-day-watch.md.
- scripts/smoke/crush-server-route.sh: the crush client/server route's
  wire legs end-to-end against an isolated scratch server + mock
  provider (zero spend) — isolation gate, health, routed verdict
  round-trip, live workspace + session/message shapes mid-run, a
  two-sided env-gap canary (v0.99.0 does NOT forward client env to
  the server-side bash tool — the `--crush-server` verdict/question
  env channels stay caveated until upstream fixes it), server-side
  hook denies, and client-led server respawn.
- release.sh fresh-GOMODCACHE re-tidy gate: root and cmd/tq are
  re-tidied in a scratch copy against the public proxy; committed
  go.mod/go.sum must be byte-identical or the release dies.
- scripts/smoke/postgres-conform.sh: one-command scratch postgres
  cluster + full conform suite (free port, readiness probe,
  zero-pass=FAIL).
- check-tick-claims.sh commit-message scanner (subject claims like
  "two rows blocked" are now verified against the diff).
- httpapi auth-plane body-shape pin ({error,fix} JSON + Content-Type
  on 401/429) and WithFoldLockWait injectable fold-lock timeout.

## [v0.4.1] - 2026-10-31

### Added

- **`tq agent-pool --crush-server <socket>` (L1 client-server seam)**:
  when set, the pool runs a shared `crush server` on the socket as a
  lifecycle actor and every dispatched agent run becomes a thin client
  (argv adds `-H <socket>`, env adds `CRUSH_CLIENT_SERVER=1`); absent =
  today's in-process runs, rollback = unset the flag. Executors pin the
  seam via internal/executor v0.4.1.
- **`tq serve --crush-server <socket>` + live agent pane (L2
  observability)**: pointing serve at a running crush server's unix
  socket lights the dashboard's append-only live-agents pane —
  `GET /agents/live` streams distilled tool events from routed runs
  (race-attach with reconnect, byte-exact excerpts; can share the
  agent-pool's socket). Absent flag = pane hidden and `/agents/live`
  serves 503; rollback = unset the flag.

### Changed

- **(BEHAVIOR CHANGE for release consumers)** v0.4.1 supersedes the
  v0.4.0 tag wave: the v0.4.0 tag tree failed CI (cmd/tq tidy drift plus
  two treefmt formatting drifts) and tags are immutable, so the fixes
  ship here. The v0.4.0 module tags remain proxy-resolvable and the
  consumer job was green on them; `cmd/tq@v0.4.1` is the FIRST published
  cmd/tq module tag of the 0.4.x line — install that.

### Internal

- Riding this release: release-docs O14 self-test anchored under
  [Unreleased] itself; report-secrets gate broken-on-arrival heal
  (quoted-redirect fixtures) plus two documentation-fake redactions;
  daemon-sweep attribution baseline regen (+179, the 2026-10-30
  multi-session window); dupe-type ledger row 11
  (FailureEvidence vs cmd/tq view); dlq evidence-stage e2e smoke wired
  into ci-local (was orphaned); treefmt sync (executor test imports,
  fragments.templ).

## [v0.4.0] - 2026-10-30

### Added
- **`tq dlq --evidence-stage` accepts a comma-separated term spec with
  `!`-negation** (2026-10-30): e.g. `gate-env,!gate-slow` narrows to
  environmental-gate deaths that are NOT slow-gate; negation-only specs
  (`!gate-slow`) match every non-hit. The dashboard `evidence:` filter
  shares the semantics (`executor.MatchesEvidenceStageSet`).
- **`tq dlq` rows carry their failure evidence inline** (2026-10-30): each
  dead-task row appends an `evidence=stage/class exit=N` suffix — the same
  `FailureEvidence.Summary` shape the webui detail timeline uses — so
  `--evidence-stage` output is self-describing instead of looking
  identical to an unfiltered list.
- **Dashboard DLQ evidence-stage filter** (2026-10-30): the web filter bar
  gains an `evidence:` select narrowing the dead-letter queue to rows
  whose failure evidence names the chosen stage class — the same semantics
  as `tq dlq --evidence-stage`, including the gate-env/gate-dead/gate-slow
  error-text aliases (shared `executor.MatchesEvidenceStage` matcher).
- **`tq serve` surfaces a demoted (fold-lock loser) dashboard's staleness**
  (2026-10-28): a second serve that loses the projection fold-lock
  election mounts read-only — the model never folds again, SSE never
  fires, and reads stay frozen at mount. The demotion now announces
  itself three ways: the startup banner carries a STALE FOLD marker, the
  `/readyz` and `/health` projection check reports
  `fold: follower` (WARN) with the trust-the-lock-holder ruling, and the
  demotion flips the health snapshot on the next probe instead of riding
  the 5s cache.
- **Dashboard renders poisoned-repo DLQ backoff** (2026-10-28): `tq
  serve --dlq-backoff <dur>` folds the same shared dlqbackoff derivation
  as `tq pool-health`/`tq dlq` into every dashboard snapshot — repos
  currently backing off appear as a nowband chip (`backoff N`) and a red
  panel above the dead-letter queue carrying the per-repo deadline, an
  in-estimate, and the shared poisoned advice; the flag default is seeded
  from the pool config file's `dlq-backoff` like the other surfaces
  (precedence flag > config > off; 0 = off: no journal read, nothing
  rendered) (BEHAVIOR CHANGE for `tq serve` operators: where the pool
  config exists, the backoff surface is now ON without an explicit flag).
- **`tq pool-health` surfaces poisoned-repo DLQ backoff** (2026-10-28):
  `tq pool-health --dlq-backoff <dur>` folds dead-letter facts per repo
  into the harvest pool's poisoned verdict — a repo whose latest
  dead-letter is fresher than the window with no completion on record
  reports a `poisoned: recent dead-letter, DLQ backoff until <ts>` WARN
  and carries `dlqBackoffUntil` in the JSON output; completion of any
  task or DLQ dismissal of the dead-lettered task lifts it (0 = off,
  unchanged output). The `--dlq-backoff` default is seeded from the pool
  config file's `dlq-backoff` (`--config`, `$TQ_POOL_CONFIG`, falling
  back to the bootstrap-installed `~/.config/tq/pool.conf` when it
  exists; precedence flag > config > off) (BEHAVIOR CHANGE for scripted
  `tq pool-health` runs: in an environment where the pool config exists,
  the backoff surface is now ON without an explicit flag).
- **Dirty-tree preflights park instead of burning via the env-streak
  breaker** (2026-10-27): a dirty-working-tree preflight refusal no longer
  counts toward the 3-streak environmental-requeue breaker — after 3
  consecutive dirty-tree refusals the task now parks on the escalating
  ladder (capped 15 min) with NO attempt burn, instead of losing an
  attempt via a `task.failed [env-streak]` fact (BEHAVIOR CHANGE for
  `tq tasks --parked` readers and env-streak journal consumers: dirty-tree
  streaks no longer produce burns; gate/toolchain environmental refusals
  still burn as before). Root cause: under concurrent-agent co-tenancy the
  uncommitted changes usually belong to ANOTHER session's in-flight files,
  which the breaker cannot distinguish from the task's own repo state —
  task 000001a13d99f1 lost attempt 1 to foreign dirt. The dirty-tree class
  is now a typed marker (`executor.ErrDirtyTree`,
  `PreflightError.DirtyTree()`), not a string match.
- **Provider surfaced on parked JSON rows** (2026-10-27): `tq tasks
  --parked --json` rows now carry a `provider` field (from the latest
  requeue evidence, omitted when absent), so JSON consumers get the
  one-glance "which provider is limited?" answer without journal reads;
  non-parked JSON output is unchanged.
- **Doctor parked check names the exhausted provider** (2026-10-27):
  `tq doctor`'s parked check now reads "parked by zai — WAITING, not
  broken" (providers sorted and joined when several) instead of the
  generic "parked by a provider rate limit", extending the parked-surface
  provider tag to the doctor surface.
- **Verify-evidence stage surfaced as queryable data** (2026-10-26):
  `tq dlq --evidence-stage <class>` filters the dead-letter list by the
  failure evidence's stage class (evidence stage, verify-gate stage such
  as `gofmt`/`test`/`e2e-timeout`, retry-taxonomy class, or the
  `gate-env`/`gate-dead`/`gate-slow` aliases), `tq show` renders the last
  `task.failed` fact's structured evidence as a `failure` JSON section,
  and the web UI detail page appends an `evidence=` line to failed-fact
  trail entries — so gate-env/e2e-timeout/gate-dead deaths are queryable
  data instead of log forensics.
- **Module scaffolder emits the Dependabot entry** (2026-10-20):
  `scripts/new-module.sh` now appends the new module's
  `.github/dependabot.yml` block at creation (refusing a duplicate
  directory or a missing config) so gomod coverage parity is produced at
  the source instead of relying on clerical cross-checks; a scratch-repo
  smoke pins the emission and refusals, wired into ci-local's cheap
  gates.
- **Projection-home single-writer fold lock** (2026-10-20): every
  folding readmodel Open elects via a non-blocking flock on
  `<projection-home>.fold-lock`; a lost election mounts the model
  read-only (no fold, no checkpoint — store-backed reads) so the
  non-idempotent Delta counters can never double-count under a
  concurrent `tq serve` + `tq stats`/`tq api`/doctor overlap. The
  composition runtime hands its pre-elected lease (5 s bounded wait) to
  the model; the api pump skips host+DLQ on a read-only mount; doctor
  reads via `WithReadOnly` (never contends). The sidecar is never
  unlinked (unlinking under a held lock would let a third folder lock a
  fresh inode).
- **`Model.TasksPage` cursor pagination** (2026-10-20): the row-rich
  readmodel read rides metaengine's TypedReader keyset cursor
  round-trip (HTTP-safe continuation cursor; a malformed cursor FAILS
  the read instead of silently restarting at page one; default page
  200; the compound sort-key cursor keeps unix-milli created_at ties
  drop/duplicate-free across pages). `Model.Tasks` stays the documented
  unbounded export path.
- **Mint-time coordination-marker gate** (2026-10-20, CV owner rulings
  fam.12.2/12.3): `harvest.Config.RedispatchCooldown` (default 6h, the
  tq-claim.sh `TQ_STALE_AFTER`) and two new `RedispatchCheck` signals —
  a prior dispatch's `.tq/verdicts/<id>` already_done marker blocks the
  re-mint while present (terminal state, expires via the marker TTL
  sweep), and a live `.tq/claimed/<id>` claim marker blocks within the
  cooldown window. The prior task's id is found by prompt citation or by
  the item-key join through the queue, closing the re-harvest shape (an
  open TODO row re-minted after its dispatch already recorded a no-op
  verdict — the CV df4c314 class: eleven paid re-dispatches for a row
  closed at dispatch one). `--force-redispatch` bypasses with the rest
  of the mint gate.
- **Accepted-dupe-group ledger + dupe growth gate** (2026-10-20):
  `docs/dupe-type-accepted-ledger.md` records all 10 accepted duplicate
  groups with per-row rationale and file:line anchors, and
  `scripts/dupe-baseline.sh` (regen / `--check`, seeded with the 9
  actionable GroupKeys from a fresh `branching-flow dupe` run) fails
  ci-local on any NEW actionable group — growth-gate semantics mirroring
  lint-baseline (shrink is advisory only, availability-guarded skip when
  the binary is absent).
- **Cost-denominated daily budget cap** (2026-10-11, ADR-0023): the agent
  pool's claim-time budget gate can now cap on real derived spend instead
  of run count — `--daily-cost-cap USD` (budget `Guard.DailyCostCapUSD`)
  blocks paid claims once today's settled session cost reaches the cap
  (parked until local midnight, requeue class `budget`, no attempt burn,
  same as the count cap); `UsageToday` settle is FAIL-OPEN (a usage read
  failure never blocks claims). Rides beside `--daily-budget`, not instead
  of it.
- **Windowed session-volume band + sessions lamp** (2026-10-20): `tq stats
  --since DUR` prints a windowed band (`sessions(Nh) N opened / M closed`)
  beside the all-time totals, and the webui nowband carries an amber
  `card-sessions-lamp` tone when sessions are open (minified `app.css`
  rebuilt; webui smoke asserts the lamp + `1 open`; print pin in
  `cmd/tq/stats_session_test.go`).
- **`/api/v1/healthz` projection section** (2026-10-20): when the read
  model is mounted, the token-gated health endpoint reports a `projection`
  section — cursor vs journal-head lag, durable-checkpoint state, and
  per-engine health (`readmodel.Model.ProjectionHealth`, metaengine
  `HealthSnapshot` overlaid on the engine roster); store-backed servers
  keep the bare shape (pinned by `TestHealthzCarriesProjectionSection`).
- **Fixture-attribution meta-gate for check-script fixtures** (2026-10-21):
  `scripts/check-fixture-attribution.sh` requires every fixture heredoc in a
  `scripts/check-*.sh` gate to carry a grep-able `pins: <branch>` attribution
  naming WHICH branch the fixture pins (on the `cat >` line, inside the block,
  or in the contiguous comment lines above); all 17 existing fixture heredocs
  across 9 check scripts annotated; ships its own `--self-test` (four good
  shapes + exactly-one-violation bad), wired into ci-local directly after
  check-script-syntax. Enforces existence of the attribution, not its accuracy
  — the v2 canary-token contract is a separate follow-up row.
- **Gosec canary list single-sourced** (2026-10-21): `scripts/for-each-module.sh
  --canaries` is the one home of the five-core-sub-module pin;
  `scripts/check-gosec.sh` derives its short-enumeration guard from the
  enumerator instead of keeping a second literal (the drift class is now
  structurally impossible), with an empty-derivation hard-fail so a silently
  empty canary set can never neuter the guard.
- **Go floor raised to 1.27.2 across the graph** (2026-10-20/21): root go.mod
  and the cmd/tq workspace floor moved to 1.27.2 (directive moves up, never
  down), the flake `goToolchainVersion` tarball pin moved in lockstep (paired
  hash) with a vendorHash refresh, after the initial wave landed without the
  cmd/tq + flake halves and broke workspace builds (masked as "undefined
  symbols") and `nix build` eval. CI setup-go pins still read 1.27.1 and ride
  the default `GOTOOLCHAIN=auto` bridge until bumped.

### Changed
- **`tq dlq` cross-links poisoned-repo DLQ backoff** (2026-10-28): with the
  backoff window resolvable (`--dlq-backoff`, seeded from the pool config
  file exactly like `tq pool-health`; 0 = off), listing the DLQ appends
  `poisoned: repo in DLQ backoff until <ts>` under rows whose repo is
  currently backing off — the same journal fold `tq pool-health` reports,
  surfaced DLQ-side (BEHAVIOR CHANGE for scripts parsing `tq dlq` output:
  poisoned repos gain an extra line per affected row when the window is
  on).
- **`tq pool-health` summary line counts repos in DLQ backoff** (2026-10-28):
  the trailing summary now reads `N repos, M in DLQ backoff, W warn, F
  facts folded, window since <ts>` with `M` always present (0 included
  when the backoff surface is off) (BEHAVIOR CHANGE for scripts parsing
  the summary line: a new field sits between the repo and warn counts).
- **All `/health*` responses now carry the health security-header set** (2026-10-26)
  (BEHAVIOR CHANGE for clients parsing `/health*` response headers: the SDK
  bundle, favicon, and JSON probes gain the health CSP override and
  `X-Robots-Tag: noindex` — previously only `/health` and `/health/sse` had
  them): the new SECURITY.md matrix-pinning tests caught the other five
  routes missing the documented posture, so every `/health*` binding now
  runs through the health header wrapper; the matrix's cache cell was also
  corrected (health HTML/SSE carry the library's `no-cache`, not unset).
- **Go floor raised to 1.27.3 across the graph** (2026-10-24) (BEHAVIOR CHANGE for
  consumers building with toolchains older than 1.27.3: the module graph now
  requires go >= 1.27.3): all 24 module `go` directives, the 8 setup-go pins
  (ci.yml + fuzz.yml), and the flake `goTarball*` pin moved in one lockstep
  sweep to clear the GO-2026-6809 stdlib advisory govulncheck flagged at the
  net/http call sites; `check-toolchain-pins.sh` now gates the four sources so
  the next bump is one edit + one red gate (`d44a8a5a`).
- **lint-baseline cache staleness fixed at the source** (2026-10-20):
  `scripts/lint-baseline.sh` regen mode now ALWAYS runs
  `golangci-lint cache clean` (a stale cache can never seed a new
  baseline again), and `--check` gains an opt-in `--clean-cache` flag
  for the same guarantee on warm verification runs — both following two
  cited stale-cache false-OK incidents.
- **Readmodel stats reads fold onto metaengine Delta counter
  collections** (2026-10-20): `Model.Stats`/`StatusCounts`/`ProjectCounts`
  read the `status_counts` + `project_status_counts` counters folding the
  same fact stream as the tasks collection (wire-typed `OnRecordTyped`
  folds); transitions carry from-status/project filled by an apply-time
  prev-read so lease reclaims, dead rescues, and dismissals stay exact;
  the GROUP-BY-pushdown read path is deleted; projections folded before
  the counters existed replay once via a counter-version guard
  (`797f3938` + `db241bc0`; parity lifecycle unchanged and green).
- **2026-09-14 webui overhaul coverage entry**: the 22-workstream `tq serve`
  overhaul (swap-guard with focus/details grace, per-fragment state re-apply
  via `data-state-key`, server-side per-stream change detection, GET-filter
  auto-submit with pushState + SSE re-scope, board full-bleed + scroll
  affordance, error-signal row system, mobile filter row + nowband wrap,
  a11y/motion pass, `CopyButton` + `RelativeTime` adoption) shipped with
  v0.3.1 but only its visual-identity half had a changelog row (the
  "instrument pass" entry); this entry closes the coverage gap
  (self-review: `docs/status/archived/2026-09-14_18-14_ui-overhaul-self-review.md` §a).
- `tq audit --journal` SECRET EVIDENCE row label renamed `hits` → `locations` (operator-facing honesty: a location is a distinct secret site after span-merge `4ba81d8`; pre-`4ba81d8` "hit-count"s counted raw pattern matches and are not comparable). JSON shape unchanged (`count`).
- `executor` facade: `WorktreeOrphan` type alias joins `ScanWorktreeOrphans` — the
  worktree-orphan reaper surface is fully consumer-importable (ADR-0016 parity
  restored after a daemon-swept skew).
- **Webui CSP `form-action 'self'` (O11)** (BEHAVIOR CHANGE for dashboard
  users: the no-JS filter fallback form submits again where it was
  blocked): the dashboard CSP relaxes
  `form-action` from `'none'` to same-origin `'self'`; every other directive unchanged, `/health*`
  still pins `'none'`, and the route-table security test + SECURITY.md +
  ADR-0003 document the ruling (2026-10-05, surfaced during G1).

### Fixed
- **Windows: converging a divergent projection home no longer dies on the
  rename sharing violation** (2026-10-25): `snapshotProjectionHome` renames
  the legacy home through `renameWithTransientRetry` (go-retry, 3 attempts) —
  the sqlite probe connection closed microseconds earlier is not yet released
  by the OS on windows, the delayed-release sibling of the ETXTBSY doctrine
  (`fa867e99`).
- **`tq serve` releases the projection runtime on pre-run failure paths**
  (2026-10-25): a `cfg.Validate`/composition failure after the runtime was
  built returned without closing it, holding the projection-home flock until
  process exit so a second concurrent `tq serve` mounted read-only; the
  runtime now closes on every early return (`ee0cb980`).
- **Readmodel/sqlite test surfaces no longer leak open handles** (2026-10-24):
  `UseReadModel` arms three surfaces (projection host, DLQ sidecar, model) but
  only `ListenAndServe`'s defer closed them — tests that never served leaked
  all three, failing windows `t.TempDir` cleanup on `unlinkat`. The production
  close order is extracted into the new `Server.CloseReadModel` (additive
  exported method, no behavior change for existing callers) and non-serving
  tests mount it via `t.Cleanup` (`03c1f7a6`).
- **AnswerPoller bound drains oldest-first** (2026-10-20): the
  MaxAnswersPerPoll take-max applied newest-first while the cursor
  skipped everything older, so a bound-truncated poll silently dropped
  the remainder of a mass-answer session (the old pin encoded a contract
  no time-cursor poller can satisfy and sat red for four days); pages
  now apply oldest-first so everything applied sits at-or-below the
  returned cursor and the remainder stays strictly ahead of it —
  lossless drain, no duplicates (`internal/bridge/papdashboard/answers.go`).
- **Status done-guard reachable on watermark-rewind replays** (2026-10-20):
  the review window's recency cutoff filtered out a replayed trigger
  completion (its `UpdatedAt` predates its own report's `CreatedAt`),
  emptying the window before the dedup probe — replays silently minted
  nothing and never counted known (deterministic
  `TestSweepDoneGuardIsKnownNotRefusal` red); the trigger task is now
  exempt from the cutoff (behavior-identical in normal operation;
  pinned at Every=1, Every>1 tracked separately).
- **Plain `cd cmd/tq && go build/vet/test` works again without the devmod
  shim** (2026-10-17): the replace-free committed go.mod pins released
  internal-module tags that lag HEAD symbols, so the obvious in-module
  commands failed while the shim gate passed; a committed
  `cmd/tq/go.work` now carries the shim's local use-set (replace-free
  discipline intact — workspace detection never affects `go install
  pkg@version`; nix build + all gates pin `GOWORK=off`). ADR-0017
  amended; `scripts/test-cmd-tq.sh` stays the release-authoritative gate
  (`0f0e8167`).
- **Worktree reaper no longer pins cancelled tasks' worktrees** (BEHAVIOR
  CHANGE for pool operators): a task that died CANCELLED while its
  closeout was parked kept its `tq/<id>` worktree and branch until
  process restart, because the reaper consulted the executor's
  `WorktreeInUse` probe over a terminal store verdict. `worktreeInFlight`
  now lets the store's terminal status win outright (the executor probe
  is consulted only for unknown ids); pinned by
  `TestWorktreeInFlightTerminalStatusWins` (2026-10-13 04-11 window,
  27c21de2/e7587106).

### Added
- **Fast-refuse requeue class**: `queue.RequeueClassRateLimitGate`
  (`rate-limit-gate`) names the sibling fast-refuse park in the journal —
  per-repo 429 gates requeue siblings under this class WITHOUT burning an
  attempt, and pool-health skips + journal-audit counts read it; shipped
  after the v0.3.4 tag wave, so consumers see it from the next internal/queue
  release (2026-10-13 03-38 window, 93acad87).
- **Pool liveness alerts (B10)**: the agent pool now surfaces dead
  projection fold workers (the B9.3 marker watched every harvest tick;
  WARN + `NotifyWorkerExhausted` PapDashboard alert, resolved when a
  fresh host clears the marker) and frozen sweepers (armed consumers
  whose watermarks stand still while the journal head advances — the
  silent sweep-stop class; streak reuses `--dead-pool-ticks`); a
  budget-parked pool escalates an all-day alert after 8h at day
  rollover. The stub-mode e2e smoke gained an agent-pool phase that
  stages the worker-death marker and asserts raise + resolve.
- **Projection worker-death surface**: a fold worker that exhausts its
  restart budget stops consuming while the platform reports it at
  lag 0 — invisible to the cursor-vs-head doctor checks. Every
  projection host (serve's composition root and the api pump) now
  wires the platform's WorkerFailed metrics hook to a durable marker
  beside the projection db (`readmodel.WorkerFailedMarkerPath`;
  fresh hosts clear it, so a standing marker means the fold died and
  nobody restarted it), and `tq doctor` reports it as a WARN naming
  the restart remedy (`doctorProjectionWorkerDeath`).
- **Doctor stale-items check**: `tq doctor --projects-dir` now runs the
  prune-stale derivation read-only (DryRun) and warns when PENDING
  tasks join TODO_LIST items already `[x]` or gone — the
  dedup-already-ticked zombie class a pool relaunch would execute as
  done work (`doctorStaleItems`; the sweep itself stays the remedy).
- **Doctor legacy-DLQ-sidecar WARN** (2026-10-12): `tq doctor --dlq` warns
  when a pre-fix legacy poison sidecar (`<db>.dlq.db`) exists while the
  corrected projection-beside sidecar (`<db>.readmodel.db.dlq.db`) is
  absent — poison facts stranded by the pre-fix derivation stop being
  invisible (inspect, then remove or migrate; no auto-move).
- **`tq park` verb** (2026-10-12): `tq park <id> --until DUR [--reason R]`
  parks a PENDING task — claims suppressed until the instant, no attempt
  burn, one `task.parked` fact (Owner + reason) in the same tx as the
  NotBefore move; 7-day ceiling (re-park to extend, mirroring `tq ask`);
  `--release` re-arms the task immediately (mutually exclusive with
  `--until`); running tasks refused with a pointer at `tq cancel --force`.
- **Forensics filters** (2026-10-12): `tq tasks --dedup KEY` (exact
  dedup-key match) and `tq audit --journal --task-id <id>` (task-scoped
  drift replay over exact-or-unique-prefix branded ids) replace
  scan-and-grep journal forensics.
- **Owner-session park policy** (2026-10-12) (BEHAVIOR CHANGE for pooled
  agents: claimable work in a live-owner repo parks for 15m by default
  instead of being claimed): `tq agent-pool
  --owner-session-park` (default ON; `--owner-session-hold`, default
  15m) — a tick-time PRE-claim sweep parks claimable pending tasks in
  repos with a live owner session (session-registry ping ≤10m, cwd
  anywhere under the repo) so a pooled agent never rewrites files under
  the owner's cursor; already-future NotBefore rows are skipped (no fact
  spam) and the hold lapses on its own — no `task.claimed` churn, ≤1
  park fact per task per hold window.
- **Parked-surface provider tag** (2026-10-15): `tq tasks --parked` rows
  prefix the exhausted provider on the last-error cell (`[zai] rate
  limited …`) so "which provider armed the gate" is one glance — the
  provider now rides the persisted requeue evidence
  (`RequeueEvidence.provider`, sqlite + postgres adapters) instead of
  living only in the worker log; the ratelimit-e2e smoke greps the slog
  text shape `provider=zai`, so a log-handler change breaks it loudly
  (2026-10-15 01-15 batch, `9e23e1c5`).

### Changed

- `Store.Park` (tq park store surface): operator parks suppress claims on PENDING tasks until an instant without burning attempts — same-transaction NotBefore move + `task.parked` fact; a past until is the release.
- `Store.ClaimDueTypes`: claim-time executor-type filter — a pool whose registry lacks a type never claims it (bare workers can no longer dead-letter agent tasks).
- `Filter.DedupKey` exact-match list filter.
- The agent pool's claim-time done gate (`--done-preflight`) now defaults
  ON (BEHAVIOR CHANGE for pool operators: tasks minted before their work
  landed complete at claim time with zero agent spend instead of burning a
  paid re-dispatch window).

### Fixed
- `GitLogScanner` now attributes commits whose footer git refuses to parse as a trailer (a footer stranded above the attribution block — 59% of footer commits were invisible) via an exact column-0 body-line fallback that still never attributes quoted or indented footers (BEHAVIOR CHANGE for attribution consumers: stranded-footer commits now attribute where they previously went unattributed).
- **Doctor projection-DLQ path split-brain** (2026-10-11; code shipped in
  the v0.3.4 tree, entry backfilled 2026-10-12): the doctor's sidecar stat
  and the store's count read went to two different files
  (`<db>.readmodel.db.dlq.db` vs `<db>.dlq.db`), so a serve-created
  sidecar holding poison entries could report "no poison facts";
  `OpenDeadLetters` now derives the ONE projection-beside path
  (`DLQPathFor(PathFor(d.DBPath))`), `TestDoctorProjectionDLQ` is
  un-papered, and the legacy-sidecar WARN above covers pre-fix databases.

### Internal

Repo-internal tooling and non-operator-facing changes (O14 audit
2026-10-13: kept for the record, excluded from operator release notes).

- **check-status-index path battery made non-vacuous** (2026-10-31):
  the negative-path self-test wrote its fixture rows unbackticked, so
  the gate's backtick-only extraction matched zero paths, and the
  assertion wanted exit 0 on a fixture containing a missing path.
  Fixtures now carry backticked paths; the missing-path run must exit 1
  printing the pinned `PATH MISSING` line and `row-paths 3 ok / 1
  missing` summary, the clean run pins exit 0 with its summary, and the
  summary counts real resolving paths (new `ROW_PATH_CHECKED` counter,
  was a fabricated fails+1). Non-vacuity mutation-proven: broken
  extraction and a neutered fail-branch both FAIL the self-test.
- **S3 tag wave unblocks the replace-free consumer graph** (2026-10-30):
  `internal/dlqbackoff` extracted to its own module (import path
  unchanged) and tagged at v0.3.4 alongside the missing
  `internal/retryx` v0.3.4 tag — the cmd/tq proxy graph and the
  examples/embed on-ramp resolve again. Same wave: vendorHash resync,
  per-module go.sum heals (dep-bump drift), `cmd/tq/go.work` back in
  sync with the root replace set (retryx use-line had drifted).
- **Crush client/server relations researched + fleet hook FPs fixed**
  (2026-10-30): mechanics proven live on installed crush v0.98.2 (SSE
  tool-call telemetry, server-side hooks, `--session` resume, env carry,
  idle-server self-termination) and mapped with a migration ladder in
  `docs/planning/2026-10-30_04-43_crush-client-server-relations.md`;
  L1/L2 TODO rows added BLOCKED on owner GO. Same day: `tq-bash-guard`
  smoke rule narrowed to command-position (first fleet FP blocked
  `git add` of a smoke file; 04-40 closeout §d1) and the chained-`&`
  advisory taught `2>&1`/`&>` redirect forms (self-inflicted FP);
  self-test battery 35→41 cases.

- **Evidence triage pins + smoke** (2026-10-30): requeues (429 / budget /
  env) pinned evidence-free (`TestRequeuesCarryNoFailureEvidence`) so
  `--evidence-stage` triage is dead-only BY DESIGN; new
  `scripts/smoke/dlq-evidence-stage.sh` drives the real binary against a
  seeded scratch store through the full filter surface.

- **Crush PreToolUse hook fleet** (2026-10-29): project `.crushrc` wires
  `scripts/hooks/tq-bash-guard.sh` — denies `${PIPESTATUS}`, `printf
  %.0s`, ERE bracket `\t`/`\d` classes, unscoped `gofmt` over dirs,
  `scripts/smoke` without `TQ_DB=`, force-push forms, `filter-branch`,
  redirects writing `*.go`; advises inherited TQ_DB, bare `unset`,
  multi-file `tail`, chained `&`, bare `\d`, stale vendor, GOCACHE into
  `/nix/store`, missing `GOWORK=off`, nix-untracked — plus
  `tq-edit-advice.sh` (per-path convention notes); both carry
  `--self-test` fixture pins.
- **Canary-accuracy layer for negative fixtures, adopted fleet-wide**
  (2026-10-28): `scripts/lib/expect-branch.sh` (`expect_branch_fail`
  requires rc!=0 AND a branch-canary grep before accepting, countable
  FAILS tally, `--self-test` pinning both negatives) closes the
  false-green class where a no-op or mis-aimed fixture still "passes" a
  bare rc!=0 assertion; the fixture-attribution meta-gate now also scans
  `scripts/smoke/*.sh` heredocs (53/53 attributed) and the sweep
  converted 8 `check-*` gates + the archive-evidence smoke
  (`check-flag-count` gains a `FLAG_COUNT_BASELINE` seam so its drift
  self-test re-runs the REAL gate) (c2b3d439, f8e3a10a, 0ae5ff83).
- **Proxy-wait smoke reports an unreadable netns dev file distinctly**
  (2026-10-28): `netns_is_empty` in scripts/smoke/proxy-wait.sh is
  tri-state (loopback-only / non-empty / UNREADABLE) — a hermetic
  sandbox masking `/proc/self/net/dev` now fails with a technical-
  failure diagnostic instead of being reported as a real non-empty
  namespace; fixture-driven self-test legs exercise the real detector
  via `TQ_NETNS_DEV_FILE`, mutation-verified.
- **Report-body secret gate widened beyond docs/status** (2026-10-28):
  the gate now sweeps docs/problems, docs/planning, and README.md
  alongside docs/status (per-surface subtests with an emptiness guard);
  the re-sweep came back clean; the test drops its Status-only name.

- **Batch-aware done-preflight footer signal** (2026-10-28): for a
  MULTI-member batch, the claim-time footer signal completes only when
  every member key is ticked-or-gone — a footed commit over a
  partially-landed batch now falls through and the agent re-runs over
  the open members (the 2026-10-14 04:17 reclaim of task
  000001a1382a1765 completed 1/3 members zero-cost on the footer alone).
  Pinned by TestDonePreflightBatchFooterRequiresAllMembersLanded
  (harvest) + TestDonePreflightAfterLeaseReclaimCompletesWithoutRerun
  (worker). Single-key tasks unchanged.

- **statsPayload wire goldens** (2026-10-27): `TestStatsPayloadGoldenJSON`
  + `TestStatsPayloadBareShape` (cmd/tq/stats_json_test.go) pin the
  `tq stats --json` surfaces the budget goldens don't cover — by_status,
  by_project, consumer_lag, and the claim_anomalies envelope — as
  exact-JSON strings, closing the last unpinned silent-wire-break class
  on the stats surface.

- **cmd/tq version-parity + one tool-pin source** (2026-10-27):
  `check-gomod-vendor-sync` now gates cmd/tq's go-cqrs-lite pins against
  the root sub-module graph's max (caught + healed seven lagging pins and
  a stale cmd/tq go.sum on landing); gosec + golangci-lint versions
  derive from ONE file (`scripts/lib/tool-pins.sh`) consumed by
  check-gosec.sh, ci.yml (all four install/derivation lines), and a new
  ci-local pin-format hard gate with an advisory host-drift WARN.
- **Mechanical archive bar** (2026-10-26): `scripts/check-archive-eligibility.sh`
  — a status-report candidate may only move to `docs/status/archived/`
  when every numbered / checkbox item is struck or marked; `--self-test`
  pins the countable summary + negative/positive/empty battery
  (`TQ_ARCHIVE_FILES`); wired into ci-local next to check-status-index.
- **SECURITY.md response-header matrix pinned to shipping code** (2026-10-26):
  `internal/webui/headermatrix_test.go` asserts the exact per-surface
  header sets (serve + api, conditionally-present model, negative-path
  self-check) against the doc table two ways, so a header or doc-cell
  drift fails a test instead of an audit; caught and fixed five
  `/health*` bindings missing the documented wrapper (see Changed).
- **Footer-last commit-msg guard + push-timing pre-push guard** (2026-10-26):
  the commit-msg hook asserts the `Task-Queue-ID` trailer is the last
  non-empty line (footers stranded above attribution blocks were
  invisible to git trailers); dispatch templates pin the same contract;
  `scripts/check-push-timing.sh` refuses fresh footer-less daemon
  chores at push (`--self-test` pinned; O14 operator-visibility ruling
  still pending per row 1200).

- **ci.yml parity sweep wiring** (2026-10-15): `golangci-lint config
  verify` joins CI as a HARD step (kills the silent-disabled-linter
  class), `scripts/smoke/reviews.sh` hard (hermetic), `scripts/smoke/journal-drift.sh`
  advisory (`continue-on-error`, mirroring the ci-local ruling),
  `check-module-loop-capture.sh` hard (`7e45d620`).
- **dep-sweep e2e smoke** (2026-10-16): `scripts/smoke/dep-sweep.sh` —
  stub planner mints a two-module release plan, a `--once` pool drains it
  through the deterministic executor, scratch repos prove the
  go get→commit→tag happy path, and the second pool run pins the
  convergence rule (completed dedup keys = known hits, never sweep
  failures); wired into ci-local; env-gated live-calibration entry
  `internal/depsweep/calibration_live_test.go` (`TQ_DEPSWEEP_LIVE_CALIB=1`)
  reports what a first real `--dep-sweep` pool run would mint
  (`a2e30bef`, `058923db`).
- **`heal-daemon-sweep.sh --retitle <subject>`** (2026-10-17): healed
  footer-less sweeps can take their true subject (footer-carrying commits
  pass through byte-identical); self-test 21 checks (`c3cf5191`).
- **`companion.Enqueue` homing** (2026-10-17): the byte-identical
  cross-backend `Enqueue` mirror the strict `-t 3` rerun surfaced is homed
  once in `internal/queue/companion` (engine-driven routing); sqlitev4 +
  postgresv4 adapters are one-line delegates, mirror gate strict-green
  (`3990c6e9`).

- **check-release-docs.sh `--self-test` alarm pin** (2026-10-12): the drift
  smoke re-runs itself against a mutated copy of RELEASE.md (newline-
  flattened so a doc reflow can't defeat the mutation, `go list -m
  -versions` deleted) and requires the exact doc-side miss — wired as a
  ci-local step — so a reshaped needle, a lost `drift=1` or a neutered
  grep fails the gate instead of rotting the smoke into always-green
  (sibling pattern: check-transient-retry.sh).
- **check-release-docs.sh `poked demand-fill` log-line pin** (2026-10-12):
  the proxy on-demand-fill echo (scripts/lib/proxy-wait.sh) is
  `need_in_both`-pinned, so RELEASE.md's timeout-fallback citation and the
  release script's log line can no longer drift apart silently — rewording
  either side fails the drift smoke naming where the needle died (closeout
  2026-10-09 §b/§e1).
- **check-release-docs.sh doc pins are reflow-tolerant** (2026-10-12):
  `need_in_both`'s doc-side grep runs on a newline-normalized RELEASE.md
  copy (`tr '\n' ' '`), so a doc reflow that wraps a pinned phrase
  across lines no longer false-fails the drift smoke; the call-site
  FALSE-FAIL HAZARD comment shrinks to the why-normalized one-liner
  (the fix for the hazard the 1075248c annotation documented).
- `tq stats` loop-suspect census now reads ONE `Store.ClaimCounts` grouped
  query — the per-task `task.claimed` facts walk and its cmd/tq twin
  retired with the C16.4 flip (2026-10-12).
- `scripts/heal-daemon-sweep.sh` fork records now carry the true pre-rewrite SHA on the left (previously post-rewrite SHAs on both sides, i.e. identity pairs), and the heal id accepts session-scope slugs like `20261011-b10-alert-routing-pack` alongside hex task ids.
- **Readmodel schema probe honors ctx and reports close errors** (2026-10-12):
  the projection-home convergence probe (the legacy-schema crash-loop
  guard) ran context-less SQL and ignored `db.Close`/`rows.Close`
  errors; the probe now threads the caller's ctx into
  `QueryRowContext`/`QueryContext` and promotes close failures to the
  returned error (resolves the noctx ×2 + errcheck ×2 debt accepted
  into the v0.3.4 lint baseline).
- **Backfill (coverage gap, closed 2026-10-12)**: minted verify gates'
  gofmt stage is scoped to non-gitignored files (`executor.ScopedGofmtStage`,
  shipped 2026-10-01) — the structural vendor-gofmt red class that killed
  ~103 tasks is gone at the gate source; the tracking TODO row was deleted
  2026-10-12 (docs-health sweep 6).
- **Heal tool closes the dangling-cite loop** (2026-10-20): a successful
  `scripts/heal-daemon-sweep.sh` heal now sweeps the dead-sha gate's
  living-docs scope for lines still citing a rewritten sha and prints
  each stale site with its paste-ready fork-record arrow (arrow-pair
  members are recognized as already cured), so the residue is fixed in
  the healing window instead of a later one; pinned in the self-test.
  (Moved from `[Unreleased]` Added 2026-10-24 per the O14 guard —
  repo-internal tooling row, operator sections stay operator-visible.)
- `Store.ClaimCounts` GROUP BY pushdown — perf-only query change, no
  operator surface (split from the mixed `[Unreleased]` Changed row
  2026-10-24 so the operator half, `Filter.DedupKey`, stands alone).
- **Countable-gate self-test fleet convention** (2026-10-24): all four
  countable gates gained `--self-test` (summary pin + negative-path battery
  via env hooks); convention PINNED in AGENTS.md and wired into ci-local
  self-test-first (`46eb4dc8`, reorder `1c7ce882`); check-gosec's self-test
  gained six micro-polish pins (`9660f35b`).
- **Webui swap-guard verification debt closed** (2026-10-24): zero-dep Node
  harness (`internal/webui/jstest/app_test.mjs`, 13 tests over the swap
  invariants), `scripts/check-webui-js.sh` gate with self-test, and the
  living contract doc `docs/webui-live-contract.md` (`1dc53ed0`).
- **O14 CHANGELOG guard** (2026-10-24): `scripts/check-release-docs.sh` fails
  internal-only signatures in the `[Unreleased]` operator sections (self-test
  pins the exact miss); the AGENTS.md O14 policy bullet landed for real after
  the dispatch premise (88e78e00) proved daemon-folded 11 days prior
  (`027aafc1`, `ad3e5363`, `c3977468`).
- **worktreeInFlight executor-side test pin + OR-over-store audit**
  (2026-10-24): `AgentExecutor.ParkCloseoutForTest` + the cancelled+parked
  regression test; audit memo `docs/memos/2026-10-24_executor-store-or-audit.md`
  — the reaper probe was the only OR-over-store liveness decision
  (`20fc83ab`, `762e7a41`).
- **webui-screenshots capture guard + self-test** (2026-10-24/25):
  `check_png` fails the run on trivially-small captures; `--self-test` pins
  the FAIL lines verbatim; fixed the `kill "${PID:-0}"` process-group trap on
  early exit (`558a3d47`, `e0532f80`).
- **check-ci hermetic red-branch pins** (2026-10-24): scratch-repo self-test
  pins same-tree/ancestor/diverged selection and the @tsv parse — which
  caught a live null-conclusion field-shift bug, now fixed via an
  `"unknown"` jq sentinel (`e94ed705`).
- **check-toolchain-pins.sh + ci-local GOTOOLCHAIN single-source**
  (2026-10-25): gate proves go.mod floors == setup-go pins == flake >= floor
  (self-test via env hooks); `ci-local` derives `GOTOOLCHAIN` from
  `--print-floor` (`7742973b`, `d34b3770`).
- **proxy-wait netns marker hardening** (2026-10-23): `TQ_SMOKE_NETNS=1` is
  honored only inside an actually-empty network namespace; a marker on a
  non-empty netns now refuses loudly (`f4d1da08`).
- **Session-close smoke coverage micros + smoke index** (2026-10-24):
  ping/`--allow-dirty`/payload-contract legs, `--db` flag-placement audit,
  and the `scripts/smoke/COVERAGE.md` leg→assertion index (`bc5a347b`,
  `1dd616de`).
- **Zero-deployment freeze-class sweep** (2026-10-24): the `config.*("")`
  sweep found both hits on the annotated readmodel self-open seam, already
  env-honoring and test-pinned; classification recorded, no code change
  (`3f5e8dd1`).
- **Standing tooling-gate reds cleared** (2026-10-25): the 8 unattributed
  `--self-test` fixture heredocs (gosec ×3, poll-loudness ×3, go-mods,
  tick-claims) carry `pins:` attributions and the 2 orphaned guards are
  wired — `check-consumer-tag.sh` counts as release-flow-wired
  (`scripts/release.sh` joined check-guard-wiring's surface list) and
  `scripts/smoke/worktree.sh` joined ci-local's live smokes; the four standing
  reds from TODO row 1109 are green (syntax 102/0, guard-wiring 68 wired /
  0 orphaned, fixture-attribution 25/25); the worktree smoke re-pin
  REWROTE `scripts/smoke/worktree.sh` to the evolved contract (in-run
  review auto-merge, watermark-driven completion consumption, plumbing
  merges, reap residue) after the first live run proved the old shape
  rotted.
- **Gate-trust batch 2** (2026-10-25): `check-toolchain-pins.sh` grew a
  go.work surface (tracked dev-workspace `go` directives must equal the
  shared floor — the 1.27.2 cmd/tq miss class; 4-branch self-test);
  ci.yml gained a countable-gate self-test parity step ahead of the
  toolchain-pins real gate and ci-local's webui-js ordering inversion
  (real-before-self-test) was fixed; `tq doctor` gained the paid-noops
  check (completed paid tasks whose completion fact attributes ZERO
  output — the review-fix twins class) and `tq doctor --gates`, the
  countable-gate fleet board (row 1119); consolidated red inventory at
  `docs/planning/2026-10-25_19-04_fleet-red-evidence.md`.
- **Gate-trust batch 3** (2026-10-25): ci-local's early death class cured
  — `check-todo-list.sh` advisories (owner-gated phrasing, DONE-annotation
  rows) no longer exit 1 (only structural checkbox damage does; row 1098),
  and four new countable gates landed self-test-first: gate-ordering (the
  ORDERING property pinned; seven live self-test-after-gate inversions
  rewired), smoke-coverage freshness, worktree-consumer allowlist, and the
  tracked-but-ignored path guard (the committed fold-lock class). The
  webui smoke now keeps its TMP and dumps log tails on any assert failure
  and the auth/writes dashboard waits fail loudly (rows 1127/1128); the
  css rebuild refuses a <20KB stripped sheet and the drift gate only
  advises committing a plausible rebuild (row 1125); heal-daemon-sweep
  auto-narrows a single different-id footer span and prints the exact
  `--from` on mixed spans (rows 55/56); commit-task.sh echoes the landed
  hash+subject; cmd/tq gate-board tests green (injected-list seam fixed).
- **Close-contract verdict-at-exit rail** (2026-10-25): the a)-g)
  closeout skeleton's final exit step is codified in AGENTS.md — record
  `tq verdict` BEFORE session end; a committed report without a recorded
  verdict is a half-closeout (the 09-05 third-redispatch incident: two
  committed reports, zero recorded verdicts, two burned paid claims). The
  done-prompt work-prompt template carried the rail as its Finish step 2
  since `25eb96b8` and now states the half-closeout consequence +
  re-claim warning explicitly.
- **Tick-claim guard + status-doc conventions** (2026-10-25):
  `scripts/check-tick-claims.sh` (advisory ci-local WARN, self-tested)
  verifies aggregate "rows N-M ticked" claims against TODO_LIST at the
  claim's authorship tree (report ADD commit / README pickaxe span
  commit; cited tick commits override), catching the 68a20cdb
  "row 777 `[x]`" reviewer finding mechanically; AGENTS.md gains the
  Closeout TICK-AUDIT and tick-claims-cite-the-tick-commit conventions.
- **Dupe-gate runner-inventory note** (2026-10-25): the ci-local
  dupe-baseline step records the derived inventory — all ci.yml jobs run
  GitHub-hosted runners that carry neither branching-flow nor nix (only
  golangci-lint is CI-installed), so the dupe gate is dev-host-only and
  silently skipped on every CI run.

## [v0.3.4] - 2026-10-11

### Changed
- **Throughput-engine redesign (2026-10-11)**: dispatch prompts are now
  outcome contracts and batching is on by default, per the measured
  problems in docs/problems/major-prompting-and-batching.md (owner GO via
  the SUPERB pareto plan): work/batch/cqa/reviewfix prompts drop the
  distrust prose that restated AGENTS.md (10x bloat; work prompt
  1,802→1,206 chars, 282→184 words, distrust markers 5→2 hard safety
  rails) and keep only mechanical rails — re-dispatch no-op protocol,
  `Task-Queue-ID` footer, build+tests verify, push/self-dealing-file
  safety lines, TODO loop-closing, backlog routing; pinned against
  regression by `TestAgentPromptsOutcomeShaped`. `--batch-items` default
  flips 0→3 (micro-batch waste fix; 0/1 = off still honored).

### Added
- **Deployment-consuming API wave** (floors for the replace-free CLI
  module, ADR-0017): `queue/sqlite` and `sqlitev4` gain
  `OpenWithDeployment(config.Deployment, ...)`; `composition` gains
  `NewProjectionRuntime` and its `New` consumes the deployment, as does
  `readmodel.OpenDeadLetters(ctx, Deployment)` — both breaking, hence
  v0.4.0; additive v0.3.4 floors carry `config.Deployment.DLQPragmas`,
  the executor's env-death/finding-merge helpers, and the root module's
  `internal/incident` package. cmd/tq floors move to this wave.
- **`tq pool-health`** (2026-10-11): one-shot per-repo liveness from the
  fact journal — outcome counts, requeue classes, skip streaks (trailing
  environment-class requeues since the repo's last terminal fact; WARN at
  3, mirroring the env-streak breaker), starvation (enqueued work with
  zero outcomes in the window), and harvest recency via todo:/batch:
  dedup rows; advisory exit 0, `--since DUR` (default 168h) + `--json`.

### Fixed
- **Projection home opened through ONE tq-owned engine** (2026-10-10): serve
  used to open `<db>.readmodel.db` twice (readmodel internally + the system
  root's declared engine) with two diverging pragma copies; `readmodel`
  gained `WithEngine`, `composition.NewProjectionRuntime` opens the single
  engine, and both paths derive pragmas from the one `config.Deployment`
  source (f6492a00).
- **`tq api` projection pump is crash-safe** (2026-10-11): the api's
  readmodel fold ran as a raw `Model.Run` loop, so a poison fact wedged the
  cursor at repeated error logs forever; the pump now runs under the managed
  projection host — non-retryable poison facts dead-letter to the DLQ
  sidecar and the fold keeps converging, retryables ride the platform
  restart budget (07995bf8; decision record
  docs/memos/2026-10-10_readmodel-open-seams.md).
- **release-gate hardening trio** (2026-10-09): the proxy-wait smoke's
  offline claim is now structural where `unshare -n` is permitted (loud SKIP
  otherwise, a3f6264); the two die messages live as lib constants asserted
  verbatim by the smoke instead of substring greps (dfd3e6c); and
  check-release-docs.sh's `need_in_both` emits per-target miss messages so a
  drift failure names where the needle died (9080294).
- **release.sh proxy verification demand-fill + die diagnosis** (2026-10-08):
  the 5-attempt proxy wait now pokes `proxy.golang.org/<module>/@v/<ver>.info`
  (on-demand fill) on every attempt before the passive `go list -m -versions`
  poll — passive @v/list never triggers a fetch, which is what killed the
  v0.3.3 publish at attempt 5/5 — and the exhaustion message distinguishes
  "all .info pokes failed" (network outage) from "@v/list never listed"
  (proxy lag), ending doomed polling + misattributed postmortems
  (4e6d7f88, 8fed04f3; RELEASE.md synced).
- **proxy-wait extraction + testable offline smoke** (2026-10-09): the
  release.sh proxy-verification loop moved verbatim into
  `scripts/lib/proxy-wait.sh` (`wait_for_proxy_version`) with overridable
  probe seams (`tq_proxy_poke`, `tq_proxy_lists`); new offline smoke
  `scripts/smoke/proxy-wait.sh` drives both die branches plus poke-flicker
  and recovery with zero network, wired into ci-local (058a4b37).
- **proxy-wait die classification is HTTP-semantic + LAST-attempt** (2026-10-09):
  the `.info` poke captures `%{http_code}` — 2xx/404 count as
  proxy-reachable (lag), DNS/TLS/5xx as network-dead — and the code is read
  AFTER each poke with `poke_ok` reset on failure, so the 5/5 die reflects
  the LAST attempt's class, not a stale earlier code
  (b1999bb9 fixed in bf424139; smoke 8/8).
- **check-release-docs.sh drift scope follows the lib extraction** (2026-10-09):
  `need_in_both` code-side pins now grep `scripts/release.sh` AND
  `scripts/lib/*.sh` with per-target miss messages, fixing the false-fail
  the proxy-wait extraction minted (67dfcc7e, 612148d9).
- **check-release-docs.sh reflow hazard documented** (2026-10-08): the
  line-pinned `need_in_both` grep pins (most reflow-fragile:
  `go list -m -versions`) carry a call-site comment naming the
  false-fail hazard and the first diagnostic step (1075248c;
  reflow-tolerance itself is a rowed follow-up).

### Added
- **One deployment description: `--store` + `config.Deployment`**
  (2026-10-10, C-track of the config-system plan): the queue, projection,
  and CLI open paths now consume ONE struct — `config.Deployment` (in `internal/config`)
  — so exactly one pragma builder and one `TQ_SQLITE_SYNC` reader exist
  (composition root + readmodel delegate to it; `sqlite.OpenWithDeployment`
  + facade re-export; `--store PATH|postgres://DSN` on
  serve/api/worker/agent-pool, `--db` keeps its exact legacy meaning
  everywhere else; doctor/audit consume the struct and refuse postgres
  with a pointer until live-instance verification lands).
- **Incident pipeline: error reports as commands** (2026-10-08):
  `POST /api/v1/errors` (armed by `tq api`) accepts clipped,
  secrets-unrepresentable error reports and appends exactly one
  `error.observed` fact on the synthetic `incident:<fingerprint>` stream;
  a pure fold projects occurrences/status; the agent-pool tick runs a
  watermark-cursor incident policy that mints ONE agent fix task per
  incident (priority 120 first / 150 regression, dedup `err:<fp>:<seq>`)
  riding all autonomy gates; task lifecycle facts fold back to
  resolved/fix-failed. `tq incidents` renders the projection
  (ADR-0021; internal/incident, 9 tests + httpapi contract test + E2E
  dead-letter path).
- **Root-gate cheap bash -n syntax guard** (2026-10-08): root-gate.sh
  syntax-checks scripts/release.sh + scripts/lib/*.sh + itself (~10 ms)
  before the Go gates, so a slip in the un-push-gated release path fails
  in milliseconds instead of after a full ci-local battery
  (bb280c05; ci-local fast-pass hoist rowed).

### Added
- **`check-dead-sha-refs` covers `docs/status/tasks/*.md`** (2026-10-07,
  O7 routing follow-up): closeout reports moved to `tasks/` had been
  escaping the dead-SHA gate — the widened scan caught the O7 closeout's
  two healed-sweep citations on its first run (converted to sanctioned
  fork records).
- **Closeout TODO-appends capped at 10** (2026-10-07, O7): the
  `--task-closeout` prompt now carries a HARD CAP 10 on new unchecked
  TODO_LIST items plus the status prompt's mandatory dedup-check wording;
  pinned by `TestDefaultCloseoutPromptTodoAppendCap`.
- **`composition.NewProjectionRuntime`** (S4 factory): the model + DLQ
  sidecar + managed projection host assembled at the composition root
  with LIFO close ordering; `tq serve`'s webui wiring now consumes it
  (internal/composition v0.3.4).
- **`tq doctor --dlq`**: opt-in inspection of the projection fold's
  poison-fact sidecar — absent/empty sidecar reports ok, stored poison
  facts report WARN with the count and the 3 most recent failures
  (projection, event type, error) as structured Items.

## [v0.3.3] - 2026-10-07

### Added
- **Claim-wake seam wired end to end** (2026-10-07, M7 / ADR-0020):
  both v4 stores (sqlite via the facade alias, postgres) expose
  `queue.Waker.Notify()` — a buffered-1, non-blocking signal fired after
  commits that re-land work in PENDING (enqueue, retry, requeue, rescue,
  answered question). Worker idle loops select wake against the poll
  ladder and re-claim in milliseconds (pinned <250ms CI-stable, observed
  ~10ms against a parked 10s gap) with the ladder reset on wake; both tq
  pools arm the seam (`tq agent-pool` prints an armed stderr line); the
  consumer dispatcher drains on wake with the ticker as fallback; the
  postgres backend reaches wake parity with sqlite, verified live under
  TQ_TEST_POSTGRES. Polls stay the degraded, cross-process fallback —
  the signal is process-local by design.
- **Mint-time re-dispatch gate + `--force-redispatch`** (2026-10-07, M5 /
  O4): every mint surface (harvest single/batch/catch-up, `tq enqueue`)
  now checks the candidate against repo-side done signals BEFORE any
  queue write — a review-fix whose rejected SHA lives but its anchor text
  is gone from HEAD (the four-paid-lap re-verification class), a TODO row
  ticked/removed between scan and mint (the check-off race), and a prompt
  citing a task ID with an indexed closeout report are refused with
  `ErrRedispatchRefused`; `tq enqueue --force-redispatch` (and
  `harvest.Config.ForceRedispatch`) is the sanctioned escape hatch for
  deliberate verify-only windows. The claim-time fix-ticket cure gains
  the same unreferenced-SHA branch, so a re-claimed cured ticket
  completes without an agent run.
- **Gate-slow done guard** (2026-10-07, M5): when a verify-gate death that
  never judged the task happens AFTER the run already landed its work
  (footer commits, closeout report), the done-preflight hook completes
  the task mechanically at the failure site instead of requeueing into a
  second full agent window — the receipt class where the work was visible
  and only the verify leg had died.
- **`tq audit --redispatch`** (2026-10-07, M5): re-dispatch storms are a
  queried fact instead of close-out prose — live tasks sitting on
  already-closed TODO rows (money about to burn proving done work) and
  terminal tasks that burned multiple attempts on closed work, listed
  per repo with class, status, and attempts.
- **`scripts/redispatch-brief.sh <id>`** (2026-10-07, M5): the
  re-dispatch first batch (tq show, newest prior report, git log -5) as
  one command — the three-window class of agents skipping `tq show`
  while citing the convention ends by mechanism.
- **Daemon-sweep doc gate + footer-fold tooling** (2026-10-07, M4):
  `scripts/check-daemon-sweep-docs.sh` scans `<ref>..HEAD` for
  footer-less daemon-subject commits touching doc-gated files and runs
  the cheap doc gates (agents-size, doc-refs, todo-list) over the
  swept result — the "daemon commits a broken TODO_LIST between hook
  runs" class is now caught at ci-local and CI time instead of
  surfacing on the next agent's verify. `scripts/fold-marker.sh`
  discloses a footer-less daemon sweep that folded exactly-mine local
  work (empty-claim commit with fold disclosure; rails: unpushed-only,
  footer-less-only, exactly-mine file set). `commit-task.sh` now
  detects the "nothing to commit because the daemon already swept it"
  case and prints the heal/fold guidance, and
  `heal-daemon-sweep.sh` verify step 3b pins that the healed footer
  survives `git interpret-trailers --parse`. Owner-side systemd timer
  spec for a host cron of the doc gate is recorded in
  `docs/planning/2026-10-07_04-25_daemon-doc-gate-wiring-ruling.md`.
- **Dep-bump drift gate** (2026-10-07): `scripts/check-gomod-vendor-sync.sh`
  regenerates `vendor/` (root) and runs `go mod tidy` in every module,
  then requires an empty scoped git status — the bump-without-vendor /
  without-tidy class (2026-10-07 03:12, multi-hour red window) now fails
  at ci-local and CI gate time while the same run heals the tree. Ships
  with a self-test pinning drift detection (bump-without-vendor and
  missing-go.sum cases); `VENDOR_SYNC_OFF=1` is the network-tolerant
  escape.
- **Fold-poison DLQ sidecar + projection surfaces in /health and `tq
  doctor`** (2026-10-06, M09 slice 1): poison facts land in a SQLite
  sidecar beside the projection db (`readmodel.DLQPathFor`,
  `OpenDeadLetters` — Store/Count/Recent; queue-sqlite posture: WAL,
  busy_timeout, single conn); serve wires it as the fold's
  `DeadLetterStore` (threshold 1; a sidecar failure is
  warn-and-continue — the fold runs without a DLQ rather than
  refusing to serve). The health prober emits a `projection` check
  only when a read model is mounted (pass within a 100-fact head
  tolerance, warn past it: "the fold is wedged or restarting"), and
  the doctor grew a projection section — cursor lag vs journal head
  (serve-aware wording), projection-file presence with the
  delete-to-replay escape hatch, folded-count drift vs the queue's
  own counts — built strictly on released readmodel APIs (cmd/tq is
  replace-free, ADR-0017).

### Fixed
- **Projectionhost live tail: skipped facts + unowned shutdown**
  (2026-10-07): the fold's journal tail anchored one past the last
  delivered fact, but `ReadFrom` is exclusive of its cursor — every
  poll boundary permanently skipped exactly one fact, and a skipped
  terminal fact (Completed, DeadLettered) wedged the fold ledger with
  a running residual (the webui smoke's stats assertion caught it).
  The tail now anchors AT the last delivered seq, pinned by a
  regression test that fails under the old cursor. Same window, a
  REAL goroutine leak: the tail subscriber spawned
  `context.Background()` ticker goroutines with no stop path (one per
  worker and one more per restart, outliving store close, racing
  checkpoint saves) — `ProjectionHost` now owns shutdown (`Close`
  stops every tail and waits), the subscriber is pointer-receiver and
  shared across worker generations, and every host test plus serve's
  `runReadModel` is close-guarded.
- **journal/cqrs tests track the upstream `StreamID` display format**
  (2026-10-07): the go-cqrs-lite dep bump gave branded `StreamID` a
  `StreamMarker:` display prefix on `String()` (the underlying value and
  parse path stay bare); the adapter tests now assert the identity value
  via `Get()`, so the module is green again on the new id/v4 lineage.

### Changed
- **IO efficiency pass across the store, worker, and bridges**
  (2026-10-07): every steady-state SQLite handle (queue store,
  read-model projection, DLQ sidecar) runs WAL + `synchronous=NORMAL`
  with a 32MB page cache, memory temp store, and a bounded WAL —
  checkpoint-only fsyncs instead of one per commit (36× fewer fsync
  syscalls for the same work, measured via strace), with `TQ_SQLITE_SYNC`
  restoring the strict tier; the sqlite store's engine and companion
  surfaces now share ONE serialized connection (no more WAL writer-lock
  handoff between two single-conn pools); companion migrate adds partial
  `running`-only indexes (`idx_tasks_project_running`,
  `idx_tasks_lease_running`) so ClaimDue's project-exclusivity probe
  answers from the running set instead of the project's whole history
  (claim with 20k-row history: 8.8ms → 0.25ms); idle worker loops back
  off their poll gap exponentially (default cap 2s, reset on claim,
  `IdlePollMax`); and the HTTP executor plus both bridges use
  connection-pooled transports (16 idle conns/host) instead of the
  two-connection default.
- **Closeout reports move to `docs/status/tasks/`** (2026-10-07, O7
  report-placement ruling): the `--task-closeout` prompt now names
  `docs/status/tasks/<ts>_task-<id>.md`, keeping the `docs/status/`
  root for window reports; the done-preflight gate and the status
  sweeper read both locations, so legacy root-level closeout reports
  stay resolvable, and `tasks/` files are exempt from the status-index
  gate by routing.

## [0.3.2] - 2026-10-06

### Fixed
- **Module graph** (2026-10-06): the v0.3.1 require sweep missed the
  three-segment internal requires (queue/sqlite, queue/postgres,
  journal/cqrs, companion, and the v4 drivers), leaving the proxy graph
  uncloseable; every repo require now pins v0.3.2 and v0.3.1 is
  retracted in the root and CLI modules.

## [0.3.1] - 2026-10-05

### Added
- **Dependabot covers the full 23-module Go tree** (2026-10-06): the
  weekly gomod config (added 2026-09-29) missed the three post-S2
  modules (internal/composition, internal/readmodel,
  internal/queue/companion) and still listed the deleted
  internal/queue/cqrsqlite directory; every go.mod directory now has
  exactly one entry, unblocking the O15 ruling — `--dep-sweep` retires
  after Dependabot's first week (queued row, earliest 2026-10-13).
- **Metaengine pushdown stats counters** (2026-10-05): `readmodel.Model.Stats`
  serves by-status and per-project-per-status counts as SQL GROUP BY
  pushdowns over the planned tasks table (O(groups), zero rows loaded) —
  exact by construction because they derive from the same folded rows
  the board renders; a stateless event-counter projection was rejected
  because rescues re-enqueue from dead and dismissals cancel from dead,
  so no statically knowable from-status exists. `tq stats` (read-model
  and store paths), `/api/v1/stats` and the dashboard ride it; both
  hand tallies are gone and the store escape hatch reads the store's own
  GROUP BY surfaces.
- **Durable readmodel journal cursor** (2026-10-05):
  `readmodel.WithDurableCursor` checkpoints the projection cursor into
  the queue db's watermarks table after every applied batch and resumes
  from it on open — restarted serve/api/stats models fold only new
  facts instead of replaying the whole journal (the 9.5k-fact restart
  replay the adoption review measured). An empty projection under a
  nonzero checkpoint replays from zero once, keeping the
  delete-the-file rebuild escape hatch working.
- **Internal tag wave completed** (2026-10-05):
  `internal/{composition,queue/companion,queue/postgresv4,queue/sqlitev4,readmodel}/v0.3.0`
  tagged and proxy-published; the pending-tag verify bridge in
  `check-go-mods.sh` is gone; dogfood cutover runbook landed
  (`docs/release/2026-10-05_CUTOVER-RUNBOOK.md`).
- **Backward auto-upgrade on facade Open** (S1 flip residue, landed
  2026-10-04/05): the `queue/sqlite` facade `Open` converges a legacy pre-flip journal
  in place via `migration.UpgradeIfNeeded` — schema probe, `VACUUM INTO`
  snapshot kept as `<db>.legacy-*.bak`, verify, auto-restore on mismatch;
  absent feature-era tables are tolerated; refuse with
  `TQ_NO_AUTO_UPGRADE=1`; manual replay lives in
  `internal/queue/sqlitev4` (`go run ./replay`). Pinned by
  `scripts/smoke/legacy-serve-upgrade.sh` (legacy fixture → one .bak →
  readmodel default-ON → graceful close → journal intact).
- **Terminal-write retry in the worker pool** (2026-10-05): every store
  transition write (complete/fail/requeue/cancel) now retries in-process
  on busy-class errors (3 attempts, 50–400 ms) — a lost terminal write
  used to orphan the task in Running until lease-expiry reclaim re-ran
  it, for a completed agent task a paid turn executed twice (the
  root cause of the exactly-once concurrency flake). SQLITE_BUSY fires
  before a statement runs, so retries cannot double-apply; lease reclaim
  remains the backstop.
- **Retry failure-classification** (2026-10-05): `executor.FailureClass`
  (transient / permanent / provider-window / environment) produced by
  `ClassifyFailure` from the final error wrapper chain and stamped by
  the worker onto failure evidence, so DLQ autopsy prompts lead with
  the classification instead of re-deriving it from the output tail;
  rate-limit detection now also reads the JSON body shapes
  OpenAI-convention providers relay (`reset_at`, `retry_after` with
  quoted keys).
- **Same-session first retry** (2026-10-05): a retrying agent task
  resumes the previous attempt's session (paperclip's same_session
  rung, read from the deterministic run-output sidecar); from the
  second retry on the ladder goes back to fresh. Payload-pinned
  sessions win; every miss degrades to the previous fresh-run behavior.
- **Class-park surfaces** (2026-10-05): `tq top` gains a bpark column
  (+ `budget_parked` JSON), `tq tasks` gains `--parked-class`, and the
  readmodel projection gains `not_before` + `parked_by` columns folded
  from the requeue evidence — the exactness the budget lamp and future
  filters are specified to read instead of re-deriving parks from the
  fact tail.
- **Stranded-work lamp** (2026-10-05): the webui nowband counts pending
  tasks whose dependency is dead or cancelled — tasks the claim gate
  skips forever, invisible until now; derived from existing reads, no
  new fact type.
- **Repo-purpose ancestry in work prompts** (2026-10-05): harvested
  prompts (single + batch) carry `Repo purpose:` from
  `.config/metadata.yaml`'s `purpose:` scalar; repos without one get an
  honest README pointer, never an invented purpose.
- **Agent env denylist** (2026-10-05): the agent process no longer
  inherits `TQ_DB` (the queue's own journal path) — an autonomous shell
  shelling out to `tq` cannot read or mutate the live journal; the
  successor design (minted per-run allowlist, strict mode, managed
  HOME) is specified in
  `docs/planning/2026-10-05_secret-injection-seam-design.md` and
  widens only by owner ruling. SECURITY.md names the
  injection-vs-redaction posture.
- **Shared verify wrapper with flake-retry** (2026-10-05, TODO row 132,
  born from the 02-11 report §d4): root-gate.sh's known-flaky-signature
  retry is extracted into `scripts/lib/verify-retry.sh` (ONE signature
  list, ONE retry mechanism) and reused by a new `scripts/verify.sh` —
  the exact `.tq-verify` battery line (byte-parity pinned; the wrapper
  adds the sibling-gate env exports) under ONE retry when a failure
  matches a known load-flaky signature, so an agent
  verify gate death on a flake the repo already cures stops burning an
  attempt plus a re-dispatch cycle. `scripts/check-verify.sh` pins the
  parity and the retry semantics as a ci-local step and runs
  `verify.sh` itself in situ through a scripted flake-heal under a
  PATH-shimmed toolchain — the wrapper file's own retry path executes
  in the self-test (03-47 §b2). `.tq-verify` itself
  is untouched — switching it to the wrapper stays an owner ruling
  (02-11 §g2).
- **`scripts/audit-daemon-attribution.sh`** (2026-10-05, 00-55 report
  §f2): doctor-style audit mapping the auto-commit daemon's footer-less
  `chore: auto-commit …` sweeps to task ids via the two attribution
  channels — a `docs/status/**/<...>_task-<id>.md` report file inside
  the sweep, or a later footered marker commit citing the sweep's sha —
  and flagging every unattributed SHIPPING sweep (any touched file
  outside `docs/status/`). Doctor semantics: exit 1 when flags exist,
  every result printed first; `--json` rows for tooling, `--from` range
  bound, `--all-chore` widening, scratch-repo `--self-test` (13 checks).
  Read-only — healing stays with `scripts/heal-daemon-sweep.sh` (unpushed)
  or a footered marker commit (pushed). First live report: 1275 sweeps →
  125 attributed, 70 report-only, 1080 unattributed shipping (the
  historical §b2 backlog; gate wiring with a baseline is rowed in
  TODO_LIST.md). Gate landed the same day (TODO row 131):
  `scripts/daemon-sweep-baseline.txt` freezes the 1076 shipping shas and
  `scripts/check-daemon-attribution.sh` (NEW-shipping-only fail, shrink
  advisory, missing-baseline fail-closed) runs as two ci-local steps.
- **Claim-time budget gate** (2026-10-04, from the paperclip research
  window): the agent-pool now blocks paid turns at claim time once
  `--daily-budget` is spent (or `--budget-cmd` refuses) — a task enqueued
  before the cap bit is requeued WITHOUT burning an attempt (journal
  requeue class `budget`), parked until the next local midnight (cap) or
  a 15-minute cooldown (cmd). Previously only enqueues were gated, so
  work already queued could still burn money after the cap. The full
  paperclip comparison (source-verified 2026-10-05):
  `docs/research/2026-10-05_paperclip-lessons.md`.
- **Requeues summary in `tq audit --journal`** (2026-10-02): the drift
  report carries a requeues breakdown — total, per-class (legacy facts
  normalized to `unknown`), resume-closeout parks, and the
  rate-limit/env-streak hint — in text and `--json`; the fact feed
  already renders per-line `[class=…]`.
- **`scripts/heal-daemon-sweep.sh`** (2026-10-02, hardened through three
  review fixes): scripted heal of daemon-swept footer-less commits on the
  UNPUSHED range only — footer applied as the LAST trailer via
  `git interpret-trailers`, five mandatory verifications (subjects,
  per-commit change sets, one well-formed footer, byte-equal tree vs the
  backup ref, no tags in range), backup ref resolved from the current
  branch and kept on failure, fork records printed, ids hex-validated
  and transported via env (no shell interpolation). `--self-test`
  covers 10 branches; see AGENTS.md "Concurrent agents" bullet.
- **README-as-contract rot guard** (`scripts/smoke/readme-install.sh`, wired
  into ci-local): the guarded install + quickstart lines must exist in README
  AND run green on a scratch DB (enqueue raw+JSON, `worker --once`, `stats`,
  `tail -f` TERM-clean, hello-task completes); negative-verified against a
  rotted README line.
- **Smoke forensics for `multi-repo.sh`**: any failure now keeps the workdir
  and prints its path (pool-log tail 8 → 40 lines; `SMOKE_KEEP=1` still keeps
  it on success), and the D24 set asserts zero `task.requeued` facts so a
  retry ladder can no longer masquerade as a clean 6-claim pass.
- **`tq agent-pool --model` retirement**: the option (CLI and pool-config
  `model =` line) is refused at parse with remediation pointing at `tq
  bootstrap`'s managed `.crushrc` block — model + reasoning effort live only
  there per the `.crushrc` ruling.
- **`scripts/verify-battery.sh`**: the verify-window battery as one
  command — per-leg rc captured to files, `-v` legs must show a PASS
  count (bare-ok / "no tests to run" fails the leg with the conform
  subtest-path hint), `-m` module gates, `-r` date-measured report-name
  check, own-file dead-SHA leg (check-dead-sha-refs now accepts explicit
  files), and the a)-g) close-out skeleton with the leg table. Pinned by
  `--self-test`.
- **Auth-plane lockout smoke** (`scripts/smoke/api.sh`, wired into
  ci-local): a live `tq api` socket walks 200 → 3×401 → 429 +
  Retry-After (still locked WITH the correct token) → expiry → 200.
- **Secrets-pass smoke** (`scripts/smoke/redaction.sh`, wired into
  ci-local): a stub agent leaks fake provider tokens on success and
  failure; the sidecar, the failure evidence surface and
  `tq audit --journal` must all come back redacted with zero SECRET
  EVIDENCE (also folded into the journal-drift smoke as phase 4).
- **Double-checkbox rejection**: TODO rows mangled into `- [ ] [x] …`
  (a tick that leaves the row machine-open) now fail both consumers —
  the harvester rejects the file (strayCheckbox) and
  scripts/check-todo-list.sh reports DOUBLE-CHECKBOX lines.
- **ci-local pool-env scrub**: the gate script unsets the pool session's
  TQ_* channel vars up front, so agent-run windows see the same clean
  environment CI runners do (the executor question-channel pin no longer
  fails on an inherited `$TQ_QUESTION_FILE`).
- **`tq tasks` NOTBEFORE column + `tq show` liveness view**: the task
  list now renders the park/backoff countdown for a future not_before
  (rate-limit requeues, deps) instead of a bare "-", and `tq show`
  reports a `liveness` object — lease owner/expiry, `leaseStale` for an
  expired lease (crash-reclaim candidate), and `parked`/`notBefore` —
  so a stalled-looking queue explains itself (05-30 report c3/f6).
  Pinned by cmd/tq/liveness_test.go.
- **`tq tasks` lease liveness in the STATUS column** (2026-10-03): a
  RUNNING row with an EXPIRED lease renders `STALE` (crash-reclaim
  candidate, mirroring the `tq show` `leaseStale` view), and a RUNNING
  row with a valid lease renders its remaining lease time as a live
  countdown (`running 9m59s`) — a stalled or soon-to-expire claim now
  explains itself in the list view. Pinned by `TestStatusCell`
  (cmd/tq/liveness_test.go).
- **`tq tasks --count --json`** emits `{"count": N}` (machine-parseable
  total instead of prose), and **`tq tasks --json --json-envelope`** wraps
  the list as `{tasks, total, truncated}` so paging consumers can see the
  uncapped total and that a cap bit. The default human listing is
  unchanged and its truncation footer is now test-pinned end-to-end.
- **`tq audit --journal` coverage honesty**: when priority and dedup-key
  coverage are both 0 (the engine's thin `{project,type}` enqueue detail,
  S1 divergence D2), the output now says NOT REPLAYABLE with the cause
  instead of a bare "0 of N" that reads as "tasks lack priorities".
- **`tq doctor --service-unit UNIT`**: service-context mode diagnoses the
  systemd unit's OWN environment instead of the invoking shell's —
  `systemctl cat` reads the unit, its `Environment=`/`EnvironmentFile=`
  settings are parsed, and the unit's PATH is probed for
  crush/git/go plus the GOEXPERIMENT=jsonv2 pin (`svc:*` checks). The
  20h dead pool died on a unit PATH missing git/go/crush while a doctor
  run from a healthy laptop said ok (05-38 report §f). Default OFF.
- **Shared token-auth seam (`internal/httpauth`)**: `tq serve` and
  `tq api` now extract bearer tokens (case-insensitive `Authorization:
  Bearer` scheme per RFC 9110 + `?token=` fallback) and compare them
  through one SHA-256 constant-time helper — healing two httpapi defects
  in one move: the raw compare leaked the token-length mismatch via
  timing, and the Bearer prefix match was case-sensitive. Behavior
  unchanged for valid tokens; invalid-token handling is now identical
  across both surfaces (BEHAVIOR CHANGE for `tq api` clients sending
  `bearer`-lowercase prefixes: they authenticate where they previously
  got 401).
- **dlqfix auto-dismiss for gate-artifact + shipped-proof deaths** (TODO
  row 145): a dead agent task whose failure evidence names the
  unscoped-gofmt verify artifact (`executor.IsGateArtifactDeath` —
  the stamped `vendor-gofmt` environmental code, or a legacy fact whose
  all-ok tail plus a gofmt stage in the recorded verify command is the
  witness) AND whose work demonstrably shipped — at least one footer
  commit carrying the task's `Task-Queue-ID` plus a TODO_LIST item that
  is ticked or gone — is dismissed MECHANICALLY by the sweeper
  (`stats.AutoDismissed`, cancelled fact `dismissed_by: dlqfix-sweeper`)
  instead of minting an autopsy. Every unmet condition falls through to
  the normal autopsy; the verdict channel's wontfix-without-summary rule
  does not apply (no agent verdict is parsed). The 2026-09-29 02-5x
  verdict list (103 gofmt-vendor deaths) is the spec and first input:
  an operator rewind (`tq watermarks set dlqfix-sweeper <seq>`) replays
  them through the new path.
- **`tq tasks`: truncation is no longer silent, plus `--count`**: the
  default 50-row cap used to read as the whole set (`"50 task(s)"`),
  hiding terminal tasks from census work — a dead-letter sweep listed
  50 of 156 with a 2026-09-20 death invisible in the default view.
  When the listing hits the limit the footer now reports
  "showing N of M matching task(s) (capped by --limit …)", and the
  new `--count` flag prints just the total match count for the
  current filters.
- **Enqueue done-guard: completed dedup keys refuse re-dispatch**
  (`queue.ErrTaskDone`): re-enqueuing a `DedupKey` whose task already
  COMPLETED now returns the stored row PLUS a refusal instead of silently
  succeeding — a dispatcher that treated the return as admission minted a
  fresh agent window for already-finished work (the DONE-on-arrival burn
  class, five same-ID windows wasted by 2026-09-14). The refusal lives on
  the `queue.Queue` wrapper: cancelled/dead keys keep their
  suppress-and-return semantics (rescue/re-arm flows), the store layer
  still suppresses silently (pinned in the conformance suite), and the
  harvest dispatcher renders the refusal as its own skip class
  (`done: already completed (edit the item text to re-arm)`). Re-arming a
  completed item deliberately stays: edit the item text (fresh key).
  Pinned by `TestEnqueueDoneGuard*` (queue),
  `TestDoneGuardRefusesCompletedKeyRedispatch` (harvest), and the
  completed-key leg of the conform `TestEnqueueDedupKey`.
- **Verify-failure classification: gate-dead / gate-slow never burn an
  attempt**: a failed verify gate is now classified before it counts.
  A deadline-killed gate (context deadline exceeded — no verdict) is
  `gate-slow`; any other failure is re-run at the PRE-attempt rev in a
  throwaway worktree — baseline fails too → `gate-dead` (pre-existing or
  environmental, e.g. a boot-fragile host precondition). Both classes
  requeue WITHOUT burning an attempt on the preflight backoff ladder, so a
  gate outage holds finished work instead of DLQ-ing it (the 2026-09-25
  incident: a completed task burned attempts 2-3 on gate failures alone,
  one cycle from DLQ). Only an introduced failure — baseline green,
  post-attempt red — still fails the attempt. Cooperative cancel keeps
  the existing cancelled path and never triggers the baseline probe.
  Pinned by `TestVerifyGateDeadIsNotATaskFailure`,
  `TestVerifyGateIntroducedStillCounts`, `TestVerifyGateSlowOnDeadline`,
  `TestVerifyGateCooperativeCancelStaysCancelled` (executor) and
  `TestVerifyGateRequeuesWithoutAttemptBurn` (worker).
  (`internal/executor/verifygate.go`, `internal/executor/agent.go`,
  `internal/executor/status.go`, `internal/worker/worker.go`,
  `executor/executor.go`)
- **Verify-gate environmental signature: proven-environmental verify
  deaths dead-letter on the first death instead of re-dispatching**
  (`VerifyGateEnvironmental`): a verify failure matching the vendor-gofmt
  signature — the gate carries a `gofmt -l` stage, the output tail shows
  every package stage passed (ok lines, no FAIL), and a direct gofmt
  re-measure against the LIVE tree flags files ONLY under the gitignored
  `vendor/` tree — classifies as `gate-env` and the worker dead-letters
  immediately carrying the `vendor-gofmt` reason code
  (`executor.VerifyGateEnvCode`), instead of riding the retry ladder that
  re-dispatched finished work into an identical death (the row-109 loop:
  attempt 1 closed its TODO row, attempt 2 re-verified it, both
  gate-killed). The signature is measured against the live tree because
  the baseline worktree probe is structurally blind to it (gitignored
  `vendor/` never enters a fresh worktree, so the gate passes there and
  the death misclassified as introduced); a gofmt-flagged NON-vendor file
  (the agent's own formatting) never suppresses — introduced defects
  still count. Recovery stays: remove `vendor/`, then `tq dlq --rescue`.
  Classified BEFORE the baseline probe, so the expensive worktree run is
  skipped when the signature is definitive. Pinned by
  `TestVendorGofmtSignatureClassifiesEnvironmental`,
  `TestVendorGofmtSignatureNeverMasksIntroducedWork` and the clause/tail
  unit pins (executor), and `TestVerifyGateEnvironmentalDeadLettersImmediately`
  (worker: 1 executor run, 1 attempt, signature code on the dead task).
  (`internal/executor/verifygate.go`, `internal/worker/worker.go`,
  `executor/executor.go`)
- **Agent-run outcome badges in the task table**: completed agent tasks now
  carry an "N commits" badge in the dashboard table (the run's derived
  footer-commit count), closing the table/detail parity gap — the "agent
  run" detail card shipped the number first, and `loadSnapshot` now
  populates the page's `AgentResults` alongside the review/status maps so
  table badge and card badge render from the same outcome. Pinned by
  `TestAgentResultBadgeAndCard` (`internal/webui`).
- **`tq doctor --hygiene` known-stale verify patterns**: the stale-pin
  audit now matches PENDING agent tasks' verify pins against the KNOWN-
  STALE minted forms (`executor.StaleVerifyReasons`) — the root-module-
  only gate (the f46 vacuous-verify class), the `-execdir` find walk that
  swallows inner exit status, and any Go gate missing the
  `GOEXPERIMENT=jsonv2` export (the env-self-contained mint). The match
  is repo-independent content checking, so a stale pin warns even where
  the repo directory is absent — the f46-style audit is now a gate, not
  an investigation. Pinned by `TestStaleVerifyReasons` (executor) and
  `TestDoctorVerifyPinsFlagsKnownStalePatterns` (cmd/tq).
  (`internal/executor/staleverify.go`, `cmd/tq/doctor.go`)
- **`tq show --commits` folded-here view**: the git cross-reference now
  surfaces footer-less auto-commit-daemon commits ADJACENT to (parent or
  child of) a footer-bearing work commit as a `folded_here` section with
  their relation, instead of leaving the folded work invisible to the
  queue↔git attribution — the daemon regularly folds source changes into
  `chore:` commits beside a task's footer commit. Only exact daemon
  subject shapes are claimed (`chore: auto-commit N changed file(s)
  (heuristic)`); human-adjacent commits stay silent, and sha-dedup keeps
  multi-footer tasks from double-claiming. Pinned by
  `TestCommitsForTaskFoldsAdjacentDaemonCommits`,
  `TestCommitsForTaskNoFoldForHumanNeighbors`,
  `TestDaemonCommitSubjectShape`. (`cmd/tq/main.go`,
  `cmd/tq/show_commits_test.go`)
- **Board band grouping**: the web UI board's status lanes now group their
  cards by the ADR-0015 priority band (hot → machine → backlog) as a
  secondary grouping whenever the cards span more than one band, with a
  `tq-label` band heading per group; single-band lanes render as one
  unlabeled list as before. (`internal/webui/fragments.templ`,
  `internal/webui/render.go`)
- **Score-cache aging + orphan eviction (`--prioritize`)**: cached AI
  verdicts in `priority_scores` no longer live forever. Verdicts AGE
  (default `DefaultScoreTTL` 30d on `SweeperConfig.ScoreTTL`; a negative
  value disables aging): a stale item re-joins the next scorer mint even
  though an old batch covered it, and the re-score's upsert overwrites
  in place. Orphaned keys (item reworded/re-keyed, checked off, task
  terminal) are evicted at every scorer completion (`pruneCache` runs at
  the cache-growth moment; the count surfaces as `SweepStats.CachePruned`)
  through the new store surface `Store.PriorityScores` +
  `Store.DeletePriorityScores` (queue contract, mirrored in both backends
  and their conformance suites). (`internal/prioritize/sweep.go`,
  `internal/queue/queue.go`, `internal/queue/sqlite/sqlite.go`,
  `internal/queue/postgres/postgres.go`)
- **Derived session usage on the detail page for status + prioritize
  outcomes**: the status report card now carries the run's derived session
  usage line (prompt/completion tokens, cost) under the report path, and a
  new prioritize card renders the AI scorer's verdict count plus the same
  derived session usage and the full agent output path; results with no
  derived session data render no line. `tq show` additionally decodes the prioritize completion
  fact typed (`PrioritizeResult`), so its detail payload section shows the
  structured scorer result. (`internal/webui/fragments.templ`,
  `internal/webui/components.go`, `internal/webui/handlers.go`,
  `internal/webui/render.go`, `cmd/tq/main.go`)
- **DLQ autopsy spend joins the budget token projection**: autopsy runs
  are paid agent turns, but `DLQFixResult` carried no session-usage
  fields, so their cost never reached `budget.session_usage` /
  `UsageToday` / the daily-cap refusal reason. The result type now embeds
  the shared session-usage block (the standalone `SessionID` field is
  retired; the JSON spelling is unchanged so existing facts unmarshal
  unchanged) and `Execute` derives usage after the run exactly like the
  review/status/prioritize turns — the projection picks autopsy spend up
  via the shared key parse with zero budget-code change. Pinned by
  `TestUsageTodaySumsDerivedSessionUsage` marshalling the real
  `DLQFixResult`. (`internal/executor/dlqfix.go`,
  `internal/budget/budget_test.go`)
- **`check-dead-sha-refs.sh --emit-baseline` generator** (2026-10-05, owner
  ruling O16): one command converts a gate run's dead-SHA findings into a
  sorted, deduplicated baseline addendum (arrow-pair members excluded);
  the arrow escape tightened to per-token pair matching, so a dead sha
  sharing a line with an unrelated `old→new` record still fails; the
  2026-10-01..05 heal mass (71 tokens) baselined under a dated provenance
  block. (`scripts/check-dead-sha-refs.sh`,
  `scripts/dead-sha-baseline.txt`)

### Changed
- **`tq api` auth-plane failures now answer `{error, fix}` JSON** (2026-10-04):
  401 auth failures and lockout 429s on the machine API go through the shared
  `writeError` seam instead of plain-text `http.Error` (headers
  `WWW-Authenticate`/`Retry-After` and `nosniff` unchanged); producers that
  string-matched the old text bodies must parse JSON now.
  (`internal/httpapi/httpapi.go`, fix commit `6369ea75`)
- **First strikes-map bound eviction in the lockout limiter now warns once**
  (2026-10-04): `internal/lockout` fires a one-time `slog.Warn` (per Limiter,
  gated on an actual least-recently-active eviction — an idle sweep alone
  stays silent) when the strikes map exceeds `MaxKeys`, surfacing surprise key
  populations (large NAT pools or abuse) that were previously invisible.
  (`internal/lockout/lockout.go`, commits `68e568c7`, `6116e23a`)
- **Active sort renders as a removable filter chip in the dashboard** (2026-10-04):
  an active `?sort=` shows alongside the project/status/query/band chips with its
  own ×-to-clear link (`clearSort` strips only the sort param), and the clear-all
  link now appears for sort-only filter state; sort-header theme duality
  (light/dark) verified in the pinned templ-components table component.
  Pinned by `TestSortChip`. (`internal/webui/fragments.templ`,
  `internal/webui/render.go`, `internal/webui/filter_test.go`)
- **Dashboard metric AreaCharts cap y-axis ticks at 5** (2026-10-03): the two
  560×200 metric charts adopt templ-components' `display.MaxTicks` (v1.19.4),
  ending the Height-200 stopgap. (`internal/webui/fragments.templ`)
- **check-ci classifies a CANCELLED master run as NEUTRAL, not red**
  (2026-10-05, owner ruling O17): a cancelled run carries no pass/fail
  signal (usually a newer push superseded it), so the gate exits 0 with a
  `gh run rerun <id>` hint instead of refusing every local battery;
  classification pinned by `CHECK_CI_SELF_TEST=1` (wired into ci-local
  beside the live probe). (`scripts/check-ci.sh`, `scripts/ci-local.sh`)

### Removed
- **`internal/queue/cqrsqlite` module deleted** (2026-10-05, O12): the
  third ADR-0019 spike backend is gone — module, conform wiring,
  mirror-clone allowlist entry and AGENTS references; the platform runs
  100% on the two engine-backed backends (`sqlitev4`, `postgresv4`) +
  the shared `companion` surfaces.

### Fixed
- **`archive-evidence.sh` no longer refuses negated gitignore matches**
  (2026-10-05, 03-47 report §b5/§e5): `git check-ignore -v` reports a
  negation (`!`) rule hit and exits 0 even though the path is NOT ignored,
  so archiving a `.log` into `docs/status/assets/` (un-ignored at
  `.gitignore:94`) was refused as ghost-risk and worked around with a
  `.txt` rename. The tripwire now skips negation hits (deliberate content
  by the repo's own convention) and refuses only positive-rule matches;
  pinned in `scripts/smoke/archive-evidence.sh`.
- **`tq tasks` STATUS column widened to fit the lease countdown** (2026-10-03):
  the `running 9m59s` countdown (13 chars) overflowed the fixed `%-10s` column
  and pushed the trailing columns right on healthy RUNNING rows; header and row
  formats are now `%-14s`. (`cmd/tq/tasks.go`)
- **Task IDs are process-monotonic** (2026-10-03): `task.NewID` previously
  randomized the suffix after the timestamp prefix, so same-millisecond
  fixtures sorted nondeterministically and the status sweeper's
  RFC3339+ID window tiebreak could flip; the suffix now carries a
  process-local sequence (format unchanged, pinned by `TestNewID`),
  fixing the internal/status window-sort flake.
- **Fullcore fatal paths run their deferred cleanup** (`examples/fullcore`):
  `run()` returns errors instead of `log.Fatal`-exiting past the deferred
  store `Close()`/`cancel()`; a `stop()` seam fully stops the worker pool
  before the deferred Close fires (LIFO ordering — the naive conversion
  closed the store under live workers).
- **`executor.Excerpt` rune-safe truncation**: the 200-byte cut could split
  a multi-byte UTF-8 rune mid-sequence, corrupting the last character of
  truncated prompt/log excerpts (mojibake in evidence tails). The cut now
  backs off to a whole-rune boundary at the single choke point
  (`internal/executor/excerpt.go`), pinned by `TestExcerptRuneSafe`.
- **Journal-consumer unsubscribe race**: an in-flight `drain` could
  deliver facts to a subscriber AFTER `unsubscribe` returned (the
  subscriber was removed from the dispatcher's map but the drain loop
  still held the stale pointer), so a fact enqueued after unsubscribing
  reached a handler that should already be detached — the intermittent
  `internal/consumer` suite failure under load. A `removed` flag under
  the subscriber's existing mutex is now checked before every handler
  invocation in drain; unsubscribe guarantees no further deliveries
  (at-least-once semantics and cursors unchanged). Stress-gated 30x under
  `-race`. (`internal/consumer/consumer.go`)
- **CI toolchain alignment (master red since 2026-09-20)**: the go.mods
  moved to a `go 1.27.1` floor but the seven `setup-go` pins stayed on
  1.26.7 — runners run `GOTOOLCHAIN=local`, so every go step (vet, build,
  windows, postgres, govulncheck, cqrs-lint) died with "go.mod requires
  go >= 1.27.1". Pins now match the floor exactly (`1.27.1` in ci.yml ×6
  + fuzz.yml ×1); `GOEXPERIMENT=jsonv2` stays as an accepted no-op on
  1.27 so CI and local shells carry one identical env story. Also
  nixfmt'd `flake.nix`, whose unformatted formatting had the nix job's
  treefmt check red on runners. (`.github/workflows/ci.yml`,
  `.github/workflows/fuzz.yml`, `flake.nix`)
- **Gate-script ergonomics**: `check-go-mods.sh` now prints the
  underlying stderr of a failed `go mod verify` instead of naming only
  the module (04-21 §f14); `lint-baseline.sh --check` ends with an
  explicit `lint-baseline: OK/FAIL` verdict line so truncated reads
  cannot misjudge the result (01-17 §e3); `test-cmd-tq.sh` forwards its
  arguments to the `go test` line for targeted `-run` scoping without
  hand-rolling the devmod shim, and forces `GOTOOLCHAIN=auto` so hosts
  pinning `local` on an older binary stop dying the env-lie death
  (10-19 §d1).
- **Malformed TODO checkbox rows are loud (04-46 §d4/§f1)**: a backlog
  row written as `--- [ ] …` was silently invisible to BOTH consumers —
  the harvester skipped the line and `check-todo-list.sh` passed the
  file. `ParseRepoAll` now REJECTS the file with a "malformed bullet"
  error naming the line (a repo's harvest scan fails loudly instead of
  minting nothing), and the gate emits a `DAMAGED-CHECKBOX` finding.
  Well-formed `- [ ]`/`- [x]`/`*` bullets and the space-less `-[ ]`
  shape the parser always tolerated are unaffected.
  (`internal/harvest/harvest.go`, `scripts/check-todo-list.sh`)
- **Owner-question channel is work-turn-only (21-04 §f42)**: the
  second-opinion clones built via `WithoutCloseout` (review / status /
  dlqfix / prioritize) no longer receive `$TQ_QUESTION_FILE`, so a
  reviewer or scorer can never park a task on an owner question; work
  executors (including closeout-less literal construction) keep the
  channel and the park path. Pinned by
  `TestQuestionChannelScopePinsSecondOpinions`.
  (`internal/executor/agent.go`)
- **Dead-pool / starvation alerts survive a failed delivery (06-06
  §b1)**: the detectors armed their streak BEFORE calling notify, so one
  transient post failure burned the streak's only alert forever. notify
  now reports delivery, the alert arms only on delivery, and the next
  blind tick retries the raise (both detectors; regression-pinned by
  `TestDeadPoolDetectorRetriesFailedDelivery`). (`cmd/tq/agentpool.go`,
  `cmd/tq/main.go`)
- **Test-infrastructure hardening**: `captureStdout` in cmd/tq is
  mutex-guarded — the helper swaps process-global `os.Stdout`, and
  overlapping captures corrupted each other's output ("jsontext:
  unexpected EOF"); the sequential-by-convention discipline is now
  mechanical. New executor pins: secretPatterns overlap census
  (bearer × auth-header is the only overlapping pair, 02-37 §b4), the
  N-tokens-→-N-hits property over benign filler (02-37 §f2), and the
  auth-header-masks-to-exactly-one-marker mirror (02-37 §f11);
  `GitLogScanner` trailer visibility is pinned END-TO-END against a real
  temp repo — a footer demoted out of the final paragraph by an
  attribution block is INVISIBLE (03-00 report §e2 tripwire); the
  internal/task status oracle literals collapsed into one shared var
  (04-31 §f13).
- **Session-start ritual completeness**: with task-ID arguments the
  ritual now also prints each prior report's VERDICT line (a DONE
  verdict is a stronger stop signal than a filename), the `tq show`
  queue record (status/attempts/lastError), and the status-index tail —
  the tq-show and sibling-report turn-1 gaps become mechanical (07-12
  §d2/§f1; 04-46 §e1; 2026-09-22 repeat-dispatch window).
- **Docs accuracy**: AGENTS.md's vendorHash note now prescribes the fast
  `checks.vendor-hash` gate with the literal-hash copy instead of the
  stale `lib.fakeHash` dance (09-44 §e1); `internal/httpapi` gained its
  missing architecture-table row (06-01 §f); CONTRIBUTING's dprint
  paragraph now matches the docs-formatting MANUAL ruling (2026-09-21
  08-56 §d4), its gate list carries the six post-2026-09-16 gates, and
  the baseline count is current (~1100); the status-index header prose
  admits that ordering is presence-only (09-10 §f18); CHANGELOG caught
  up on the shipped session-bridge surface (`session list/ping/sweep`,
  `--dry-run`, Postgres `AppendFact`) and dropped the stale "parity
  remain open" claim (2026-09-17 03-26 §f2).
- **fullcore smoke deadline no longer covers setup and observation**
  (2026-10-05): the `--timeout` drain deadline also capped postgres Open,
  the demo enqueues and the drain polls, so a loaded CI runner's 50ms
  deadline arm failed with `enqueue demo 2: context deadline exceeded`
  instead of the contracted drain-deadline message (CI wrong-reason
  smoke death). Open/enqueue/List now run outside the drain context;
  the deadline fires only in the drain wait, making the smoke's
  fail-reason deterministic. (`examples/fullcore/main.go`)

## [v0.3.1] - 2026-09-18
### Fixed
- **`/health` stat card rendered "Version unknown" forever** — the
  hand-rolled queue prober never copied the application version into its
  `health.Response`, so the go-health-dashboard Version card (and the
  JSON probes a textfile/dashboard consumer reads) had nothing to show
  even though the binary knew its release (`tq version` reported it since
  round-5 M25/F133). `tq serve` now threads the ldflags-injected
  `main.version` through `webui.Config.Version` into every health
  response — dashboard card, /healthz, /readyz, /startupz, and the SSE
  snapshots ride the same cached response. (`internal/webui/health.go`,
  `internal/webui/webui.go`, `cmd/tq/main.go`)
### Added
- **PapDashboard questions loop (`tq ask`)**: an agent parked on a
  decision can now ask its owner. `tq ask --task <id>` (RUNNING only)
  redacts the question, appends a `task.question-asked` fact, and writes
  the per-run `$TQ_QUESTION_FILE` marker; the executor parks the run
  (`QuestionPendingError`) and the worker requeues WITHOUT burning an
  attempt, NotBefore set to the question's expiry (`--expires`, default
  72h, cap 7d — expired questions re-enter the task as the safety valve).
  The PapDashboard bridge forwards the question with `task:`/`qref:`
  correlation tokens leading the body; the new AnswerPoller (runs under
  `--alert-url` in `tq worker` and `tq agent-pool`) polls answered
  questions back (watermark cursor, bootstrap-at-now, at-least-once) and
  the store's `RecordAnswer` injects the ruling into the payload
  (`answered` array), clears NotBefore, and appends
  `task.question-answered`. The resumed run sees "Answers from the owner"
  rendered into its prompt; `tq show` renders a questions section.
  Re-asking converges on the same ref (pending re-arms the marker,
  answered is a no-op). Store sentinels `ErrEmptyAnswerRef` /
  `ErrEmptyAnswer` added to the queue contract + facades. Deliberate gap:
  no prompt teaches `tq ask` yet — agent ask-policy needs an owner
  ruling. (`internal/executor/question.go`, `internal/worker/worker.go`,
  `internal/bridge/papdashboard/answers.go`, `internal/queue/*/sqlite.go`
  + `postgres.go`, `cmd/tq/ask.go`; design:
  `docs/planning/archived/2026-09-06_decision-question-fanout.md`)
- **`tq session list` + `tq session close --dry-run`**: `session list`
  surfaces OPEN sessions (an `session.opened` fact with no matching
  `session.closed`) for crash recovery — which interactive session never
  got its close-out. `session close --dry-run` previews the exact
  close-out plan (attributed `Crush-Session:` trailer commits, the review
  and status tasks that would be minted) WITHOUT enqueueing anything,
  so an operator can verify attribution before spending close-out
  budget. (`cmd/tq/session.go`)
- **Session forensics surfaces**: the `session.closed` fact's detail now
  records the AllowDirty decision and the attributed review range
  (`from..to` SHAs) alongside the minted lineage, so the fact answers
  "why did close tolerate a dirty tree / which commits did the reviewer
  see" without re-deriving them from payloads. `tq facts --type` filters
  by comma-separated fact types (e.g. `--type
  session.opened,session.closed`), and `tq show session:<id>` renders
  the synthetic identity's forensics (opened/closed details, attributed
  commits, minted review/status tasks, full fact trail) without needing
  a task row — unknown session IDs degrade to a graceful no-facts error.
  (`internal/session/session.go`, `cmd/tq/main.go`)
### Changed
- **Status-append dedup + cap (re-dispatch loop fix)**: the status
  task's TODO_LIST.md append contract now requires a DEDUP CHECK against
  the file's existing unchecked items before appending (a merely reworded
  duplicate mints a fresh dedup key and a fresh paid dispatch: the
  2026-09-11 75-commit review measured single tasks re-fired up to 5x
  with 36 of the 75 commits being close-outs), caps new appends at 10 (down
  from ~50), and permits evidence-backed `[x]` ticks of items whose work
  already landed, with ticking the ONLY allowed edit to existing lines
  (work done but never ticked was the proven LOST-signal root cause: a
  fix recorded in a report vanished between report and TODO append and
  re-fired). The rules are pinned by the status prompt-contract test.
  (`internal/executor/status.go`)
### Added
- **`tq crush` session wrapper (close-out trigger #2, the no-hook
  fallback)**: `tq crush [flags] [crush args...]` runs a crush session with
  inherited stdio while teeing its output, and on the child's exit — clean
  OR crashed — runs the same replay-safe `tq session close` (shared
  `runSessionClose` flow), minting the review + status close-out over the
  session's footer commits. Session id: `--id` > `$CRUSH_SESSION_ID` > a
  scan of the child output; with no id anywhere, nothing is closed and no
  database is opened. The child's exit code is preserved and
  SIGINT/SIGTERM are forwarded. (`cmd/tq/crush.go`, pinned by
  `cmd/tq/crush_test.go`)
- **Verify-evidence sidecar for failed verifies**: when a task's verify
  turn fails, the FULL verify output (combined stdout + stderr) is
  persisted to `$TQ_LOG_DIR/<task-id>.log` (0600) and the `task.failed`
  journal fact carries a 512-byte tail excerpt plus the sidecar path, so
  diagnosis no longer truncates at the fact's tail while the raw bytes
  stay on disk. The agent-output sidecar (`writeOutputSidecar`) now runs
  the body through the secrets-in-logs redaction pass first, and two
  sweep helpers (`SweepSidecars` by age, `SweepSidecarsByBytes` by dir
  budget) bound retention. (`internal/executor/sidecar.go`,
  `internal/executor/agent.go`)
- **Dangling-SHA citation check on harvested task text**: harvest now
  probes every SHA-like token (7-40 lowercase hex, word-bounded, deduped)
  in generated task payloads via
  `git merge-base --is-ancestor <sha> HEAD` against the payload's repo.
  Proven-dangling SHAs (pre-rebase/history-rewrite leftovers) get a
  `CITATION CHECK` warning block appended to the task prompt telling the
  working session to re-resolve them before relying on them — annotate
  and enqueue, never deny (a deny would starve the item forever since
  nothing rewrites the source TODO automatically). Unresolvable tokens,
  repo-less payloads, and missing git stay silent skips: the check
  annotates, it never blocks. Wired into all three payload builders
  (single, batch, and drift catch-up via the shared `buildPayload` path).
  (`internal/harvest/citation.go`, `internal/harvest/harvest.go`,
  `internal/harvest/drift.go`; 4 tests incl. a real temp-git-repo
  commit→amend dangle fixture)
- **Health dashboard on `tq serve` (`/health` + JSON probes)**: the server
  now mounts `github.com/larsartmann/go-health-dashboard` (v0.8.1) — a
  live severity-grouped view of derived queue health next to the
  conventional `/healthz`/`/readyz`/`/startupz` probes. The checks are the
  store-backed `tq doctor` subset (database, worker heartbeats, expired
  leases, DLQ depth) evaluated on a shared 5s cache; readiness 503s only
  on a failing store, startup latches after the first successful
  evaluation. Every health route sits behind the existing token gate (no
  unauthenticated oracle), the Datastar SDK ships same-origin under the
  page's own nonce'd CSP (`'unsafe-eval'` confined to `/health*`), and the
  CSS build scans the library's module so the page renders themed.
  (`internal/webui/health.go`, guardrail + unit tests, webui smoke
  assertions)
- **ratelimit-e2e second-claim pin (16-00 report f37)**: the smoke's stub
  reset timestamp is now computed ~5 s into the future (was a frozen past
  date, which silently degraded the park to the 15 min fallback as days
  advanced), making the park window (reset + 30 s claim grace) assertable
  in smoke time. Two new assertions through the real binary: a worker
  claim issued INSIDE the window reaches no agent (stub-invocation count
  stays 1, task stays pending, attempts stay 0), and after the window
  expires the re-claim fires exactly once more (count 2) — the second
  claim provably happens only after `not_before`.
- **CI resilience set (transient-foreign-break retry + burst-cancel +
  honest red reporting)**: `scripts/ci-local.sh` wraps its tree-reading
  Go gates in `with_transient_retry` (45s×3 polls, env-overridable via
  `TRANSIENT_POLL_SECS`/`TRANSIENT_MAX_POLLS`), so a red gate caused by a
  concurrent session's mid-edit tree fails with "concurrent edit in
  flight" context instead of a mystery break; nix steps stay unwrapped
  (they measure the staged tree). `scripts/check-transient-retry.sh`
  pins the helper's shipped semantics as a ci-local step (negative-proven
  against broken extractions). `ci.yml` gains a `concurrency` group with
  `cancel-in-progress` so daemon burst-pushes supersede instead of
  queueing duplicate runs; `check-ci.sh` distinguishes a red run whose
  commit predates the local tree ("pushing a fix? Bypass consciously with
  CI_CHECK=off") from a red master that IS your tree; `check-go-mods.sh`
  retries each module's `go mod verify` once with an observable WARN,
  absorbing the shared-module-cache write flake.
- **Durable self-test pin for ci-local's transient-retry wrapper**:
  `scripts/check-transient-retry.sh` (01-46 report f2) sed-extracts the
  SHIPPED `with_transient_retry` helper from `scripts/ci-local.sh` and
  exercises its real behavior — marker-guarded extraction (a rotted sed
  range fails loudly instead of pinning the wrong text), shipped 45s×3
  default budget, first-try success, heal-on-retry through the compound
  `bash -c` module-loop shape, poll exhaustion (3 polls, then the
  "concurrent edit in flight" context fail), and the
  `TRANSIENT_MAX_POLLS=0` escape hatch. Wired as a ci-local step BEFORE
  the Go gates; sub-second (`TRANSIENT_POLL_SECS=0`). The authoring-time
  /tmp functional test this replaces verified the shipped bytes once and
  protected nothing going forward. Smoke-side wrapper extension still
  awaits the owner runtime-budget ruling (01-46 §g3).
- **`tq doctor --hygiene` stale-pin audit + claim-time re-resolution**: the audit
  compares every PENDING agent task's enqueue-time `.tq-verify` pin against the repo's
  CURRENT gate ladder (`.tq-verify` file, else auto-detect) with a three-way verdict —
  match / latent (a file now overrides the pin) / STALE PIN WILL FIRE — retiring the
  stale-payload audit class (09-39 report f2/f3). `--reresolve-verify` on
  `tq worker --agents` and `tq agent-pool` makes claim-time resolution ignore
  enqueue-time pins entirely. Warn-level by design; repair of stored payloads is a
  non-goal (enqueue immutability).
- **`task.AllStatuses()` facade export**: the status enum list is exported once from
  `internal/task` (a function, so no caller can mutate it) with a hardcoded-oracle pin
  test; the webui and httpapi twin lists are deleted and both stats surfaces + board
  columns range the export. Shipped in the v0.3.0 tags of `task/` and
  `internal/task/`.
- **HTTP API hardening (`tq api`)**: the production write API now matches
  the dashboard's write-surface hardening (03-05 report f2/f3). Every
  response carries `X-Content-Type-Options: nosniff` (auth failures
  included), and three failed bearer auths from one client IP lock that
  client out of ALL routes for 60 s (429 + `Retry-After`) — a successful
  auth resets the strikes. Bounded-memory per-IP strike map mirrors the
  dashboard's CSRF limiter (idle prune + least-recently-active eviction;
  a live lockout survives both). Security model documented in SECURITY.md.
- **Secrets-in-logs redaction (`--redact`, default ON) + journal secret
  scan**: agent output tails can carry provider tokens into evidence
  facts, worker logs and sidecar files (17-21 report #18, 20-58 f33).
  Every tail is now masked through one redaction pass (`tailBytes`;
  depbump's line-based `tailOutput` delegates to it,
  `internal/executor/redact.go`) BEFORE the cut — provider-token shapes
  (sk-/sk-ant-/sk-proj-, ghp_/github_pat_, AKIA/ASIA, AIza, xoxb, bearer
  and auth headers, secret-shaped key=value assignments) become
  `[REDACTED]` in failure evidence, result-detail verify tails, the error
  text that embeds tails, and both sidecar writers (full-output logs and
  verify-failure evidence). Opt-out is per pool/worker
  (`--redact=false` / `$TQ_REDACT=false`) for raw-output debugging; a
  redaction false positive only mangles a debug tail, a miss persists a
  live credential. The audit half: `tq audit --journal` additionally
  reports `SECRET EVIDENCE` rows (fact seq/task/type/field/locations,
  never the secret itself; a location is a distinct secret site —
  overlapping pattern spans merge, so one `Authorization: Bearer …` line
  counts once) for stored facts whose error/detail still
  carries a token-shaped string — facts written before the pass shipped
  are findable via `tq show <id>`. Executor facade gained `RedactSecrets`,
  `SecretHits`, `RedactMarker` (parity-gated).
- **Deterministic dependency-upgrade pipeline (`depbump` executor +
  `--dep-sweep` pool sweeper)**: `internal/executor/depbump.go` applies
  exact-version bumps in one repo — baseline gate, `go get` under go.work
  quarantine, tidy/vendor/templ fixups, pin re-check, build+test verify,
  conventional commit, dir-prefixed annotated tag (push opt-in). Git
  scope honesty is load-bearing: add/checkout fatal on pathspecs matching
  nothing, so templ globs join the stage scope per-glob via `ls-files`
  and rollback restores CONCRETE tracked paths + cleans untracked
  leftovers on a detached context; a re-bump that stages nothing
  succeeds (idempotent — racing tasks must not dead-letter). The
  `internal/depsweep` sweeper (`--dep-sweep{,-bin,-dir,-interval,-push,
  -unreleased}`, default OFF) turns a project-dependency-graph
  `update-plan --format json` into wave-ordered depbump tasks chained by
  the plan's DAG (stale builds → release tasks, consumers → exact-pin
  bump tasks); trap rows (downgrades, `-dev`, never-released, suggested
  majors) surface as skips; deduped `depsweep:*`, machine-band priority,
  budget-gated. Unit + sqlite-integration tested; fixture-verified
  planner JSON contract (both sides pinned by tests); first live pool
  run pending the rollout ruling.
- **Anchored review findings (review-pipeline hardening)**: every
  `request_changes` finding must quote the verbatim text it attaches to
  (`anchor`) and is commit-anchored (`commit_sha`, backfilled from the
  review payload when the model omits it). The queue-side re-anchoring
  pre-flight rejects bare positions ("lines 12-18", "x.go:34", "12-18")
  at verdict-parse time — the attempt fails while the reviewer can still
  re-file. Fix prompts carry the anchor, the finding's sha, and a
  dangling-commit disposition rule (`git cat-file -e` first; anchor gone =
  finding no longer applies), plus the single-footer ruling (exactly one
  `Task-Queue-ID` per commit, the fix ticket's own).
- **Orphaned-guard audit gate (`scripts/check-guard-wiring.sh`, wired into
  ci-local)**: every `scripts/check-*.sh` and `scripts/smoke/*.sh` must be
  referenced by ci-local.sh, ci.yml, or flake.nix — a guard nothing runs
  ships nothing (the check-webui-css failure mode, generalized into a
  gate per the 15-39 report audit). Found and resolved three orphaned
  smokes (multi-repo, papdashboard-e2e, ratelimit-e2e — now gating
  ci-local steps) and one dead duplicate (`check-lint-baseline.sh`,
  superseded by `lint-baseline.sh --check`, deleted).
- **Journal-drift audit (`tq audit --journal`)**: rebuilds task state by
  replaying the fact journal and diffs it against the `tasks` table
  projection (status, attempts, priority, dedup key) — read-only operator
  command, no repair mode, never a hard gate on task state (2026-09-14 O5
  ruling). An advisory ci-local smoke (`scripts/smoke/journal-drift.sh`)
  runs it over a hermetic seeded fixture: a truthful lifecycle projection
  must report no drift, and a corrupted tasks table must surface all four
  diffed fields. The report carries per-field `coverage` counts (text +
  JSON): fields the journal never recorded — priority/dedup key on facts
  written before enrichment — are excluded from the diff by design, and
  the counts make that honesty visible instead of silently under-reporting.
  The fact-shape contracts the replay depends on (enqueue detail carries
  project/type/priority/dedup key with an explicit zero priority; rescue
  re-emits `task.enqueued` with the rescue marker) are pinned in BOTH
  backend suites (sqlite store tests, postgres conformance battery).
- **Batched harvest (`--batch-items N`, default off)**: one agent task can
  now carry a run of up to N adjacent open items from the same TODO_LIST.md
  section — ONE session works them in order (fewer cold sessions, more done
  per provider rate-limit window, per-item cost amortized). Deterministic
  `batch:` dedup key over the sorted member set (reorders don't fork, member
  edits do); payload timeout scales per member; batch priority = max over
  members; prune-stale cancels a pending batch only when EVERY member is
  stale; `tq audit` resolves member items to their batch task (per-item
  catch-ups unchanged). A batch counts as ONE task against `--max-per-tick`
  and the daily budget. The web UI detail page leads with the full member
  list. `--batch-items` clamps to 0..10 (context-explosion guard).
- **Agent backlog grant (prompt contract, both single and batch templates)**:
  work agents MAY append newly-discovered follow-up work as NEW unchecked
  TODO_LIST.md items instead of doing it in the run — the queue's existing
  pacing, budget and priority gates own admission (unlike direct
  `tq enqueue`, which would bypass the mint gates). Never an item describing
  the task's own work. Design + rejected alternatives (warm-session chaining,
  in-run claim loop, direct enqueue):
  docs/planning/archived/2026-09-14_batched-harvest-agent-power.md.

### Changed
- **Agent outcomes are DERIVED, not self-reported** (owner ruling
  2026-09-14: "figure out what an agent session did without them needing
  to report back"). After verify, the executor derives the run's commits
  via the `Task-Queue-ID` git footer (the trailer scanner moved from
  internal/session into the executor module), the changed files via
  `git diff-tree`, and session usage (cost/tokens/messages) via
  `go-crush-data` (new read-only executor dependency). `AgentResult` gains
  `commits` + `session_*` fields; `files_changed`/`commit_sha` are now
  derived (a legacy `TQ_RESULT` stdout line still fills gaps for in-flight
  tasks). No prompt teaches the self-report line anymore — a no-op
  re-dispatch derives "zero footer commits" with no sha-semantics ruling
  needed. Design + MCP rejection:
  docs/planning/archived/2026-09-14_derived-outcomes-verdict-channel.md.
- **Verdict channel: `tq verdict` + `$TQ_RESULT_FILE`** replaces the
  stdout `TQ_RESULT:` line as the way verdict-gated tasks (review, status,
  dlqfix, prioritize) report their structured result. runAgent hands every
  agent process a per-run temp file via the `TQ_RESULT_FILE` env; `tq
  verdict '<json>'` validates and writes it; the executor appends it to
  the run output as the LAST `TQ_RESULT:` line, so the file outranks any
  stdout line. The stdout line stays honored as a legacy fallback
  (in-flight pool tasks, stub smokes). The close-out turn no longer asks
  agents to re-emit a result line.
- **`tq verdict` CLI verb** (agent-facing): records a task's structured
  result into `$TQ_RESULT_FILE`; validates JSON; no database access, no
  `TQ_DB` coupling. Outside a queue task it fails with guidance.
- The default work/catch-up/cqa-fix prompts were slimmed: AGENTS.md is
  auto-loaded by crush (the "Read AGENTS.md first" step was dead tokens),
  and the self-report step is gone (see above).
- **Dashboard visual identity: "instrument pass" redesign** of `tq serve`
  (markup + theme tokens only, zero behavior changes). The generic
  SaaS-kit chrome — floating card islands, ALL-CAPS eyebrows, ghost
  header on a bare page top — is replaced with an instrument-panel
  identity: a hull-dark sticky topbar carrying brand + theme toggle in
  BOTH themes (the old header vanished against the light page), a
  paper-gray light ground, the three remaining `display.Card` islands on
  the dashboard swapped for full-bleed seam panels (`tq-panel` with
  transparent table heads), and eyebrows retired for quiet terminal
  labels (`tq-label`, one grouped rule also retuning the kicker/settled/
  payload labels). A semantic `tq-fault` action line appears under the
  status nowband only when DEAD > 0, linking straight to the DLQ.
  `internal/webui/theme.css` owns every token; the templ-components
  adoption table (and its bidirectional guard tests) records the
  reshuffle.
- `scripts/build-webui-css.sh` resolves the templ-components module dir
  with `go list -m -mod=mod` (vendor/ fallback) — in vendor mode plain
  `go list -m` prints an empty Dir and the Tailwind build silently
  scanned `/tmp`.
### Fixed
- **Health routes carry the task dashboard's full hardening**: the
  `/health*` CSP override used the library's `RecommendedCSP` verbatim,
  silently dropping `frame-ancestors`/`form-action` entirely and
  downgrading `base-uri` to `'self'` — the override now composes the
  missing directives in and strips the laxer `base-uri` (CSP is
  first-occurrence-wins, so a pure append would be ignored). `/health`
  and `/health/sse` also send `X-Robots-Tag: noindex`, giving them the
  same crawler defense as the task pages' robots meta (the library head
  offers no injection point; pinned by the extended
  `TestHealthDashboardPage`).
- **Dashboard write-lockout strikes map is bounded against rotating source IPs**:
  the CSRF limiter pruned strike entries only when the same client contacted a write
  route again, so a source rotating IPs grew the map without limit. Past a 1024-key cap,
  entries idle past the keep horizon are swept globally and the least-recently-active
  are evicted; live lockouts survive both unless every entry is locked. The `tq api`
  bearer-auth limiter ships the same bound. Pinned by
  `TestWriteRateLimitBoundedAgainstRotatingIPs`.
- **`executor.ResultLine`/`ExtractResultPayload` now actually read the
  LAST `TQ_RESULT:` line** as every doc comment promised: the regex scan
  used `FindStringSubmatch`, which returns the FIRST match — the exact
  inversion of the documented last-line-wins contract (invisible until a
  second line could legitimately appear; pinned by
  `TestVerdictFileOutranksStdoutLine`).
- `scripts/smoke/status-loop.sh` referenced an unset `REPO_ROOT` when
  `TQ_BIN` was not provided (every sibling smoke defines it) — the smoke
  could not run from source.
### Known issues
- **v0.3.0 regression: `go install github.com/larsartmann/go-taskqueue/cmd/tq@vX.Y.Z`
  fails** ("module providing named packages contains one or more replace
  directives") — the root module's dev-time relative replaces (the ADR-0011
  local-dev decision) make the published root module un-installable at a
  version. v0.2.0 installed cleanly because its root carried no replaces.
  Caught by release.sh's clean-room step AFTER the tag was pushed (tags are
  immutable). Library consumption (`go get` of any facade or internal
  module) is unaffected and proxy-verified. Binary workarounds: build from
  clone (`go build ./cmd/tq`) or nix. Fix under consideration: move the
  binary to its own replace-free module.

## [v0.3.0] - 2026-09-13
### Fixed
- **`postgres.OpenWithPool` no longer closes the caller's pool on
  `Store.Close`** (found live, 2026-09-13: the first `TQ_TEST_POSTGRES` run
  against a real cluster failed `TestPostgresOpenWithPool`). Pools handed
  in via `OpenWithPool` are caller-owned; only pools the store opened via
  `Open` are released by `Close`. CI's postgres service job runs the test;
  the local proof is the throwaway-initdb recipe in the facade plan T10.
- **go-cqrs-lite journal adapter events carried an empty encoding stamp**,
  so every downstream `event.DecodePayloadAuto` — the decode path
  projections, watermill bridges, and metaengine use — failed with
  `codec.ErrUnknownEncoding`. `factEvent` now builds events through
  `event.New` with `WithCodec(codec.JSONCodec{})`, which stamps `json`
  onto the event (payload bytes are unchanged), and pins
  `WithSchemaVersion(1)` explicitly. Found by a `cqrs-lint` pass whose
  deprecated-API framing hid the real defect; pinned by
  `TestPayloadDecodesThroughLibraryAPI` (2026-09-13).
- **Review prompts no longer stamp the review's own task id into the quoted
  work contract**: the reviewer prompt resolves the quoted `{{TASK_ID}}`
  placeholder to the REVIEWED task's id (what the work agent actually saw)
  and gains an explicit queue-cross-reference criterion for footer-bearing
  contracts. Previously `runAgent`'s blanket substitution resolved the
  quoted placeholder to the REVIEW task's id, so diligent reviewers flagged
  the work run's correct `Task-Queue-ID` commit footer as a foreign id and
  rejected sound changes (2026-09-12 Hermes cron review). Fix-task prompts
  resolve the quoted original the same way and now carry an explicit
  own-footer instruction (`{{TASK_ID}}` resolves to the fix task's id at
  run time).
- **`scripts/release.sh` gates could print GREEN after a failed nix
  build**: a command substitution inside an env-prefix assignment
  (`TQ_BIN="$(nix build …)/bin/tq" step`) does not abort under `set -e` —
  the substitution's failure vanished and the gate read the step's exit
  status, so a dead `nix build` still ended in "GATES GREEN". The
  out-path is now captured in a standalone assignment, which does abort.
  Found by the first live fixture execution of the release flow
  (round-12 T14).
- **`tq version` printed `dev` for nix-built binaries**: the flake built
  with Go's default flags and never passed `-ldflags "-X
  main.version=…"`, so release binaries could not be told apart from
  scratch builds. `flake.nix` now threads the flake version through
  `buildFlagsArray` (2026-09-12).
- **Dashboard filter links URL-escape their query strings and cap query
  length**: `QueryString` escapes metacharacters (`&`, `#`, `%`, spaces)
  so a project named `a&b` can no longer corrupt the link or smuggle
  markup into `href` s, and `parseFilter` clamps the `query` parameter to
  200 chars (2026-09-12).
- **Dashboard and write-API stats surfaces pinned to one wire contract**: `tq serve`'s
  `/api/stats` and `tq api`'s `/api/v1/stats` computed the same payload through two
  independent paths (dashboard keyed by HTML badge labels; API emitted raw GROUP BY rows
  that dropped zero-count statuses), so the shape could drift silently. Both now derive
  keys from the task status list and always emit all five statuses plus total;
  `TestStatsSurfacesAgree` pins the payloads equal over one seeded store and locks the
  disjoint route namespaces (`/api/v1/*` vs `/api/*`).
- **Root module now builds against the local postgres backend**: the
  `internal/queue/postgres` require had no relative `replace`, so root builds compiled the
  proxy's tagged copy and local edits to the backend never applied. The replace matches the
  other internal modules' local-dev layout.
- **Executor absorbs the kernel-7.2 `ETXTBSY` flake**: `execve` of a freshly
  written binary intermittently returned "text file busy" with no writer
  holding the file (reproduced standalone on kernel 7.2.3 under process
  churn, tmpfs and btrfs alike — temp+rename did NOT fix it). `runAgent` and
  `AgentVersion` now retry ETXTBSY twice (50ms, 100ms); the previously flaky
  stub-agent test set is 40x green.
- **release.sh allowlist could not match nested modules**: after the
  `internal/queue/sqlite` split, the sibling-replace allowlist read the
  legit replace as poison and the require-tag check silently skipped the
  nested module. The gates moved to `scripts/lib/release-gates.sh` with
  fixture-tested positive AND negative paths
  (`scripts/smoke/release-gates.sh`, wired into CI + ci-local).
- `nix flake check --all-systems` failed at eval time on aarch64-darwin
  (`checks.module-eval` used `mkIf`, leaving a dangling option); the check
  now uses `optionalAttrs`.
- **Postgres backend off the vulnerable `golang.org/x/text`**: the module
  still resolved `x/text v0.29.0` (GO-2026-5970, reachable via
  `postgres.Open` → `pgxpool` → `norm.Form`) while every other module sat on
  v0.41.0 — the advisory govulncheck job flagged it on its first CI run.
  Bumped to v0.41.0; `govulncheck ./...` in the module now reports no
  vulnerabilities.
- **The red-master CI trio repaired**: (1) the release-gates smoke cut fixture
  tags without a committer identity, so every CI runner died at `git tag`
  with exit 128 (local hosts masked it with a global git identity) — the tag
  now carries the same `-c user.email/-c user.name` as the fixture commit;
  (2) `TestHarvestConfigFromOptionsExpandsBareRepoNames` asserted POSIX
  string literals and failed windows-latest — inputs and expectations now
  follow the running OS's path rules (separator- and volume-aware
  absolutes); (3) the flake `vendorHash` resynced after the root go.mod
  postgres replace moved the module graph.
- **`examples/fullcore` drain deadline reported deterministically**: the
  drain loop selected on both `ctx.Done()` and the deadline tick, and since
  `Pool.Start` returns only after cancellation both were ready at the
  deadline — Go's random pick let the example exit 0 with no report about
  half the time. The redundant done case is gone; a timeout always produces
  the intended fatal.
- **Two mechanical-rename leaks corrupted user-facing string literals** (both
  fixed within the same morning, before any release): the wrapcheck/varnamelen
  rename sweep changed the webui filter to read `query.Get("query")` while
  every emitter still sends `?q=`, silently deadening the dashboard text
  filter and view-toggle scope with all tests green — restored plus a
  `filterHref`↔`parseFilter` round-trip regression test; the same sweep's
  regex turned `tq dlq --max-attempts` help into "rescued task(store)" —
  restored, and the parent diff swept for further corrupted literals
  (none found).
- Version-surface drift: flake.nix still declared 0.1.0 after the v0.2.0
  release, so nix-built binaries reported the wrong version (now 0.2.0).
- Nightly fuzz campaigns and the Postgres conformance CI job used directory
  package patterns that silently stop matching across module boundaries;
  both now run from inside their module directory.
- `internal/harvest`: the audit and prune sweeps shared an identical
  20-line repo/task-index preamble; extracted into `projectTaskIndex`.
- Sub-module tags `internal/{executor,queue}/v0.2.0` had been re-cut
  locally at the new tree on the false premise they were unpushed; both
  were already published, so the published signed tags were restored
  (tags are immutable once on the remote/proxy — the post-split content
  ships with the next release's module tags, cut automatically by
  `scripts/release.sh`).
- agent-pool harvested nothing under systemd: bare `--repos` names
  resolved against the process working directory (the unit's is the DB
  dir), so every tick skipped every repo as `scan failed`; names now
  expand against `--projects-dir`. The NixOS module's pool unit
  additionally sets an explicit agent-toolchain PATH (new
  `services.tq-agent-pool.agentPath`: hermetic git+go, system and
  per-user profiles, GOBIN) — systemd's default service PATH has no
  git/go/crush, which would have failed every preflight, agent exec and
  verify gate even with the scan fixed.
- The aggregate `harvest: skipped` log cut every reason at the first
  colon, hiding the underlying error (a dead deployment read as a quiet
  one for 20h); groups now carry one full example reason, and scan
  failures log at WARN.

### Added
- `tq enqueue --dedup-key <key>`: idempotent enqueue from the CLI —
  re-enqueueing with the same key returns the stored task unchanged
  (the same semantics harvest and the sweepers already get from
  `task.New.DedupKey`). Makes fan-out sweeps re-runnable from shell:
  an unchanged key set never mints twice.
- `tq enqueue` agent conveniences: `--repo`, `--prompt`, `--prompt-file`,
  `--verify`, `--timeout-minutes`, `--yolo-task` assemble a validated
  `AgentPayload` in code (mutual exclusion with `--payload` enforced,
  prompt source required, `--type agent` implied). Removes the need to
  hand-write payload JSON for one-off agent mints.
- `tq doctor` repo-coverage check: warns when PENDING tasks belong to a
  project whose repo directory is missing under `--projects-dir` — the
  PENDING-forever class (a harvest-driven pool can never claim them;
  moved/renamed/deleted repo). Pool `--repos` coverage is process state
  and not journaled, so directory existence is the one durable signal.
- **Public facade modules (ADR-0016)**: the library core is now importable
  from outside the repo. Seven facade modules — `task`, `journal`, `queue`,
  `queue/sqlite`, `queue/postgres`, `executor`, `worker` (all under
  `github.com/larsartmann/go-taskqueue/…`) — re-export the internal
  implementations via type aliases, pinning the public names while the
  implementations stay internal and free to refactor. Release tooling tags
  facades alongside the internals; the module enumeration in every gate
  (ci-local, ci.yml, flake test loop, check-go-mods, lint-baseline,
  release.sh) now covers the facade dirs. Motivated by the first external
  adoption attempt, which was blocked by the internal-path rule
  (docs/feedback/archived/2026-09-13_external-adoption-blocked-by-internal-paths.md).
- `postgres.OpenWithPool(ctx, pool)` wraps a caller-owned `*pgxpool.Pool`
  into a ready store (schema applied, pool ownership stays with the
  caller) — consumers with an existing pool no longer inherit a second one.
- `docs/references/single-job-type-queue-profile.md`: the minimal durable
  queue profile (PK dedup + visibility-timeout claim + version-guarded
  revive + bounded ladder + dead flag) that adopters otherwise re-derive.
- **Priority system (ADR-0015)**: one 0-100 priority scale with three
  bands — backlog 0-99 (markers, importance, AI scores, keywords), hot
  100-149 (same-session promotion), machine 150+ (operational tasks;
  cqa migrated 80 -> 150). Claim order = stored priority + aging
  (+1 per 3 days waiting, capped +10; constants live once in the queue
  contract, mirrored in both backends and pinned by conformance tests
  run against a live postgres). TODO_LIST items accept trailing
  `— P[1-4]` markers (90/70/50/30; stripped before the dedup hash, so
  marker edits never fork tasks) and `tq harvest`/`tq agent-pool` gain
  `--priority-from importance` (reads each repo's
  `.config/metadata.yaml` importance, default 50; malformed files skip
  the repo) plus keyword bumps (security/critical/urgent...). New
  `task.reprioritized` fact + `Store.UpdatePendingPriority` (PENDING
  only, same-tx evidence, value-idempotent) power `tq reprioritize`
  (dry-run/JSON; also applies unblock bumps: pending tasks whose deps
  ALL completed gain +15 once) and the pool's default-on startup
  repri sweep. `--max-pending-per-repo` turns the queue into a working
  set (cap replaces the legacy one-task-per-repo rule). An explicit
  `importance: 0` pauses a repo from auto-admission. AI batch scorer:
  `priority_scores` cache table (both backends) + `internal/prioritize`
  sweeper (`--prioritize`, default OFF): repos holding unscored backlog
  items mint ONE machine-band batch task (dedup
  `prioritize:<repo>:<hash-of-key-set>`) whose READ-ONLY scorer verdicts
  cache scores and re-rank pending tasks (marker > AI > keyword
  precedence; hot/machine protected; scores clamp to backlog).
  `tq show` gains a priority provenance section (band, cached verdict,
  repri history). Web UI: prio column with band badges, `?band=`
  filter (stored-priority range pushdown in both backends), and the
  aging hint under the active table. Starvation alarm
  `--starvation-after` (oldest pending task past the threshold despite
  aging -> PapDashboard trigger/resolve, dead-pool pattern).
- **go-cqrs-lite journal adapter (`internal/journal/cqrs`, `tq facts
  --cqrs`)**: the fact journal is now consumable as a native
  go-cqrs-lite `event.Journal`/`event.SeekableJournal` (event/v4
  v4.11.0), so projections, `watermill.CatchUpSubscriber`, and SSE
  replay tooling from the go-cqrs-lite ecosystem can read queue facts
  directly. Read-only by contract (writes stay in the queue stores'
  transactions); synthetic sequence-encoded ULIDs mean zero schema
  migration, lexicographic ID order equals Seq order, the zero event ID
  is the journal start, and foreign cursors drain empty (the
  dangling-cursor contract — never a replay). Facts map verbatim
  (`task.*`/`session.*` → event types, task/session stream types, fact
  body JSON as payload, global Seq as Version). Pinned by adapter unit
  tests plus a store-backed integration test through real `sqlite.Store`
  and the CLI render path. PROPRIETARY license adopted by owner
  instruction 2026-09-12 — decision + deferred tiers (per-task
  `EventSource`, watermill bus, branded IDs, idempotency stores) in
  ADR-0014. Lint baseline regenerated deliberately (892 findings, 107
  rows; new-module err113 + repo-wide paralleltest drift).
- **DLQ autopsies — the self-fixing dead-letter queue (`--dlq-fix`)**: when
  an AGENT task dead-letters, the new `internal/dlqfix` sweeper mints ONE
  autopsy task (dedup `dlqfix:<dead-id>`, agent-type deaths only — so a
  dead autopsy can never spawn another) whose second agent diagnoses the
  failure from the journal's own evidence (`FailureEvidence` stage/exit/tail
  + the dead task's original prompt, riding in a self-contained
  `DLQFixPayload`). Strict `TQ_RESULT` verdict contract: `fixed` rescues the
  original with its original attempt budget; `wontfix` (reason REQUIRED)
  dismisses it — a new `Dead → Cancelled` transition with the reason +
  `dismissed_by` recorded on the `task.cancelled` fact (mirrored
  `DismissDead` in sqlite + postgres, conformance-pinned). Operators get the
  same lever as `tq dlq --dismiss ID --reason WHY`. Dispositions are
  idempotent (transition-guarded, race-with-human benign), every mint runs
  under the pool's budget guard, autopsies run the closeout-free agent
  clone and are dirty-tree-capable by default (a dead agent's partial work
  IS evidence), and one watermark cursor (`dlqfix-sweeper`,
  head-bootstrapped, rewindable) drives mint + dispose. Design:
  `docs/planning/archived/2026-09-12_dlq-autopsy-design.md`.
- **Session-close bridge prototype (`tq session begin/close`)**: interactive
  crush sessions can now get the same close-out pool agents get. Begin
  records a `session.opened` journal fact; close attributes the session's
  `Crush-Session: <id>` footer commits (one trailer-scoped `git log` scan),
  directly enqueues ONE review over the commit range and ONE done-prompt
  status task (dedup keys shared with the sweeper namespaces, so replays
  never duplicate work), and appends the `session.closed` fact carrying the
  lineage. Close is enqueue-only — fast enough for a future SessionEnd hook
  (crush PR #3146); the pool does everything else. New `internal/session`
  package, `(*sqlite.Store).AppendFact` as the one sanctioned non-task fact
  write, and the design/tradeoffs doc
  `docs/planning/archived/2026-09-12_session-close-bridge-design.md`. Trigger
  automation, daemon-commit attribution and budget routing remain open
  (documented in the design doc).
- **Session registry triggers + Postgres non-task facts (catch-up for
  2026-09-17/18 work missing entries)**: `tq session ping` refreshes a
  live session's heartbeat and `tq session sweep` quiet-closes unowned
  sessions (replay-safe: re-sweeping never duplicates minted tasks);
  `(*postgres.Store).AppendFact` mirrors sqlite's sanctioned non-task
  fact write, so `session.opened`/`session.closed` land in both backends.
  (`cmd/tq/session.go`, `internal/queue/postgres/postgres.go`)
- **`tq doctor` now diagnoses the Go build environment (2026-09-12)**: a
  new check builds a synthetic `encoding/json/v2` module twice — once with
  the ambient environment and once with `GOEXPERIMENT=jsonv2` — and
  classifies the result. The failure mode it names is the real one that
  burned three pool attempts (2026-09-11, task 000001a08ebf): a
  jsonv2-only repo verified in an environment without the experiment set
  reports "build constraints exclude all Go files" and the fix is the
  environment (`GOEXPERIMENT=jsonv2`), not the repo. Green when either
  build passes; a verdict line states which side failed and why.
- **Project filter UX on the dashboard (2026-09-12)**: an active project
  filter now renders a chips row (all-projects reset, running/pending/dead
  counts, visible-projects cap at 12 with a +N overflow chip), and
  per-project views drop the now-redundant project cells from task rows
  and board cards instead of repeating the filtered value 50 times.
- **Advisory-lint growth gate and version-agreement gate in ci-local
  (2026-09-12)**: `.golangci-baseline.txt` pins the per-module,
  per-linter finding counts of the documented advisory sea (~400
  findings, AGENTS.md); `scripts/lint-baseline.sh --check` fails the gate
  on growth or a new finding class while shrink stays advisory, and
  regeneration is the sanctioned deliberate path for policy-owned
  changes. `scripts/check-version-agreement.sh` pins the flake version
  string, the root `.version` file and the CHANGELOG's latest release
  heading to the same value.
- **Lint-baseline policy regen (2026-09-12, T38 close-out)**: all 21
  growth rows were fixed mechanically (sentinel errors, `t.Parallel()`,
  complexity extractions, renames, line wraps — no suppression), and
  tagliatelle gained a path-scoped exclusion for the machine-payload wire
  surfaces (`internal/executor` payload files, `internal/queue/queue.go`,
  `internal/harvest/reprioritize.go`): those structs are snake_case by
  contract — keys are quoted verbatim in agent prompts (TQ_RESULT lines)
  and persisted in journal facts — while core domain types stay
  camelCase. Baseline regenerated deliberately: 104 module/linter rows,
  850 findings (was 114/892).
- **Fuller agent toolset in the bootstrap managed block**: the headless
  allow list grows from 7 tools to `view ls grep glob edit multiedit write
  bash fetch download todos` — in non-interactive mode unlisted tools are
  denied, so the list IS the agent's toolset; agents can now read web docs
  (fetch, verified empirically headless), pull artifacts (download), batch
  edits (multiedit), and track multi-step work (todos). The block also sets
  `option metrics false`: every headless run previously paid a PostHog
  flush at shutdown (observed "Failed to flush PostHog events" + "shutdown
  timeout exceeded" in dead task tails). Existing repos pick the upgrade up
  on the next `tq bootstrap` run.
- **Worktree-per-agent design doc**
  (`docs/planning/archived/2026-09-12_worktree-per-agent-design.md`): the
  intra-repo parallelism path (claim → dedicated git worktree → verify →
  merge → reap) with the three-layer serial lock named, executor/review/
  rate-limit/daemon contract interactions, a tradeoffs table, and an
  explicit open-questions section (merge policy is the gating owner call).
  Design only — nothing built (02:00 self-review f15).
- **Provider rate-limit regression armor**: the exact Z.ai 429 output of the
  dead-lettered incident task is pinned as testdata; parked-requeue-vs-stale-
  lease contract pinned on sqlite AND postgres conformance; new hermetic
  e2e smoke `scripts/smoke/ratelimit-e2e.sh` (stub 429 agent, real binary,
  scratch DB — asserts the requeue without attempt burn); `FuzzDetectRateLimit`
  campaign with real-provider seeds. The fuzzer and the pins found and fixed
  three real bugs: a `time.Duration` overflow on far-future reset timestamps,
  a timezone-fragile RFC3339 test expectation, and sqlite `Store.Fail`
  missing the lease re-check (a stale owner could append failure facts for a
  task it no longer holds — postgres already had the check).
- **Per-repo rate-limit gates**: a 429 observed in one repo no longer parks
  sibling tasks of other repos in the same pool (the repo's `.crushrc`
  fixes its provider, so repo = provider isolation key).
- **Closeout resume after 429**: a rate-limited CLOSE-OUT turn requeues the
  task without attempt burn and the re-claim resumes at closeout — the paid
  work turn is never re-run because of a provider 429 (in-process registry).
- **HTTP executor 429 classification**: webhook 429s now surface as
  `*executor.RateLimitError` (Retry-After header and body reset honored,
  same no-attempt-burn requeue as agent tasks).
- **Parked-task visibility**: `tq tasks --parked` filter (SQL pushdown on
  both stores), a parked count in `tq stats` (text + JSON), and a `tq
  doctor` parked check — an idle pool with parked tasks diagnoses as
  WAITING, not broken.
- **Task-Queue-ID commit-msg hook**: `scripts/install-pre-commit.sh` also
  installs a commit-msg guard — exactly one well-formed footer per commit,
  catching the malformed/duplicate-footer cross-reference corruption class
  at write time.
- **Commits-per-ID view**: `tq show --commits` scans the task's payload
  repo git log and verdicts MISSING FOOTER / AMBIGUOUS / ok.
- **Master-CI state gate**: `scripts/check-ci.sh` (wired into ci-local.sh)
  fails the pre-push gate when the latest CI run on the branch is red; CI
  workflows now set `GOEXPERIMENT=jsonv2` at workflow level (the missing
  env made CI red while local builds passed via `~/.config/go/env`).
- **CSS drift gate wired into ci-local**: the round-5 `check-webui-css.sh`
  guard (committed `app.css` must byte-equal the tailwind rebuild) existed
  since 2026-09-08 but was wired into NOTHING — unminified or hand-edited
  artifacts shipped to master twice (04aace4, 20d1a69), each breaking the
  minified-CSS a11y test after the fact. It now runs as a ci-local step
  (needs only nix, not a devShell — the rebuild goes through
  `nix run .#webui-css`), failing the pre-push gate while leaving the
  regenerated canonical file in place to commit.
- **Anti-ghost-archive gate for evidence archives**: new
  `scripts/check-ghost-archives.sh` (gated in ci-local + CI) asserts every
  evidence file a `docs/status/assets/*/README.md` promises is actually
  git-tracked. The global `*.log` gitignore plus the auto-commit daemon's
  add-everything sweep can otherwise ship an archive as README-only, losing
  the evidence at the next checkout (the f9 dogfood-archive near-miss, 06-41
  report §d1).
- **Dead-pool detection alert for agent pools**: `tq agent-pool
  --dead-pool-ticks N` (default 3, `0` = off) raises a PapDashboard alert
  when EVERY watched repo scan-fails for N consecutive harvest ticks — the
  pool reads no TODO_LIST at all, so it silently enqueues nothing (the
  2026-09-10 pool-deploy incident stayed invisible for 20h). One
  `alert.triggered` fires per streak via the bridge's new direct
  `NotifyDeadPool` path (harvest skips are process-local observations, not
  journal facts), a WARN is logged even without `--alert-url`, and the
  first tick with a readable repo posts `alert.resolved` and resets the
  streak.
- `examples/fullcore`: the full library embed demo in one file — enqueue, custom + shell
  executors (including a retry proof), a worker pool draining the queue, and the
  sqlite-vs-postgres backend picked at run time from two store imports that both satisfy
  `queue.Store`. Run with `go run ./examples/fullcore` (sqlite) or `--backend postgres`
  against a local test database.
- `gosec` CI job (advisory, mirrors the govulncheck job): gosec v2.29.0 over the root
  module plus every sub-module; the 48 findings it surfaced are triaged FP/by-design with
  per-rule rationale in AGENTS.md, and the two real findings (G114 timeout-less HTTP
  servers in `examples/api` and `examples/sse`) are fixed with `ReadHeaderTimeout`.
- Dashboard responses now carry `Permissions-Policy: camera=(), microphone=(),
  geolocation=()` alongside the strict CSP — device capabilities a task-queue
  dashboard never needs are denied outright, closing the last header gap the
  httputil comparison surfaced.
- `govulncheck` CI job (advisory): scans the root module plus every
  sub-module (disk-derived loop) with a pinned govulncheck; job-level
  `continue-on-error` keeps it non-blocking until the findings baseline is
  triaged. Runner-only — the live vuln DB fetch means it can never run in
  the hermetic nix gates or ci-local.sh.
- `cmdAgentPool` decomposed (652 lines → orchestrator + `cmd/tq/agentpool.go`:
  flag/config parsing, harvest-config assembly, startup banner); the
  agent-family executor registration is one shared helper used by
  `tq worker --agents` too. Live-smoked via `agent-pool --once`.
- Postgres conformance battery extended with the six gaps found in the
  suite-parity diff: dedup keys, watermark monotonic roundtrip, head seq,
  lease-expiry reclaim, exactly-once concurrent claims (the SKIP LOCKED
  proof), and LIKE-metacharacter escaping — all verified against a live
  Postgres 16, not just name-diffed.
- `checks.version-sync` flake check: the nix-built `tq version` output must
  equal the flake's own version attr (kills the 0.1.0-binary-from-0.2.0-flake
  drift class at gate level).
- `scripts/check-go-mods.sh`: go.mod hygiene (portable replaces, pinned
  internal requires), toolchain alignment across all 8 modules, and
  `go mod verify` — one script, wired into both ci.yml and ci-local.sh.
- `nix run .#test` now runs the FULL multi-module suite (root + every
  internal/* module); flake apps carry meta descriptions.
- `HTTPExecutor` gained a test suite (status classification, wire envelope,
  empty-payload validity, malformed-URL permanence) — it was documented
  FULLY_FUNCTIONAL with zero tests.
- Compile-time contract assertions in both store drivers
  (`var _ queue.Store = (*Store)(nil)`).
- README: module map + store-backend picker section; package docs on the
  queue contract module; FEATURES row for the backend split; local-database
  one-liner next to the CI Postgres conformance job.
- `docs/release/RELEASE.md`: the round-2 multi-module release flow as
  `scripts/release.sh` implements it — three-step gate sequence, two-phase
  `--tag`/`--push` with resume, disk-derived `internal/<mod>/vX.Y.Z`
  sub-tag cutting, sibling-replace allowlist with the nested-module lesson.
- `docs/release/VERSION-SURFACES.md`: all seven release-version surfaces
  (flake attr, ldflags, root tag, per-module tags, internal requires,
  CHANGELOG, toolchain) with the gate or manual step that verifies each,
  the manual bump order, and the deliberate coverage gaps.

### Changed
- **The status enum has one canonical list (`task.AllStatuses()`)**: the
  webui `allStatuses` and httpapi `apiStatuses` twin slices are retired;
  the board columns, both `/stats` handlers (dashboard + `/api/v1`) and
  the filter dropdown now range the exported list, so a new Status can no
  longer render as a missing board column or a missing stats key. A pin
  test in `internal/task` hardcodes the expected set as an oracle. No wire
  change; the exported list rides the next `internal/task` sub-module
  re-tag for proxy consumers.
- **CI security scanning is triage-encoded, not ignored (2026-09-12)**:
  the gosec job passes its 14 triaged all-FP classes as `-exclude` rules
  (matching `.golangci.yml`), so a NEW gosec class fails loudly instead of
  drowning in the baseline, and findings land in the job summary with the
  re-triage rule spelled out. govulncheck loses `continue-on-error` on the
  modules it gates and reports a per-module table in the summary.
- **Task detail page renders payloads as content, not escaped JSON** (2026-09-11): the
  `/task/{id}` payload row — previously one break-all escaped-JSON line squeezed into the
  record definition list — is now a type-aware section between the record and the fact
  timeline. Agent tasks show the work item as the lede (prompt-as-lede when the item is
  empty), the executor-contract spec grid (repo, branch, model, verify gate, timeout), the
  prompt contract in a collapsed fold, and the raw payload as pretty JSON in a second
  fold; review/status/`sh` payloads get the same treatment, parsed with the executor's own
  payload structs plus a new exported `executor.CommandFromPayload` so the displayed shell
  line cannot drift from the executed one; unknown or unparseable payloads fall back to
  the raw view. The section is static (payloads are immutable) and sits outside the
  SSE-swapped fragments, so open folds survive live updates. Repeated requeues stop
  stuttering: Error/Detail.reason duplicates on a fact collapse to the fuller text, facts
  carry `(attempt N)`, and ≥2 requeued/failed/released/dead-lettered events aggregate into
  a `retry trail ×N` strip (distinct reasons × counts, loudest first) above the timeline —
  the final dead-letter reason is included, so the page answers "why did it give up?" too.
- **Store backends become driver modules (ADR-0012)**: `internal/queue`
  keeps only the Store contract (deps: task + journal); the SQLite and
  Postgres implementations move to `internal/queue/sqlite` and
  `internal/queue/postgres` in the database/sql driver style
  (`sqlite.Store`/`sqlite.Open`, `postgres.Store`/`postgres.Open` — the
  stuttering old `SQLiteStore`/`OpenSQLite` names are retired). The two
  backends share seven micro-helpers, mirrored one-for-one per the
  ADR-0007 conformance philosophy. CI gates, hygiene audits and release
  tag-cutting are now disk-derived over all internal modules, so the
  Postgres backend stays gated and tagged even though its CLI wiring is
  still on the ROADMAP; the root module drops pgx entirely.
- **Multi-module split (ADR-0011)**: the library core — `internal/task`,
  `internal/journal`, `internal/queue`, `internal/executor`,
  `internal/worker` — is now five sub-modules (import paths unchanged;
  app layer stays in the root module). The layer DAG is compiler-enforced;
  every CI gate gained a per-module `GOWORK=off` counterpart. Requires point
  at real subdirectory tags (`internal/*/v0.2.0`, cut with the split) so
  `go install` keeps working; relative `replace` directives serve local dev.
- All `errors.As` call sites migrated to the Go 1.26 generic
  `errors.AsType[E]`; sentinel `errors.Is` matches deliberately kept.
- `scripts/release.sh` now allows exactly the sibling-relative sub-module
  replaces, verifies every internal require has its subdirectory tag before
  a release, and cuts/pushes the internal tags with the release.
- The agent pool's default verify command for Go repos walks nested
  `go.mod` files, so multi-module repos verify for real (a `find -execdir`
  variant was rejected: it swallows inner exit codes).
- **`--task-closeout`** (2026-09-10): every agent task gets a SECOND
  conversation turn — the owner's brutal self-review + status-report
  prompt (`executor.DefaultCloseoutPrompt`), answered by the same agent
  session before verify runs. The work turn switches to `--verbose` so the
  session id can be extracted (`ExtractSessionID` also matches the crush
  verbose marker now); the closeout resumes that exact session (`--continue`
  would race across concurrent pool agents) and must end by re-emitting the
  work turn's `TQ_RESULT` line (the gate reads the last one). Per-task
  reports land at `docs/status/<ts>_task-<id>.md`.
- **Status sweeper = docs-health pass** (2026-09-10): the `--status-every`
  done-prompt now mandates the docs-health skill: read every 2026-* status
  report, reconcile TODO_LIST/CHANGELOG/AGENTS/README/ROADMAP/FEATURES with
  what the window actually shipped, archive fully-done reports into
  `docs/status/archived/`, and verify claims against code; the scope rule
  still forbids touching code/config.
- **Advisory lint baseline shrunk: wrapcheck and varnamelen triaged to
  zero.** House policy encoded in `.golangci.yml` (stdlib idioms,
  internal-package seams, test files, idiomatic short names) and the
  genuinely vague call-site variables renamed — the baseline shrank via
  policy plus renames, not suppressions.
- The CI advisory lint step now runs golangci-lint over the root module AND
  every `internal/*` sub-module (disk-derived loop), mirroring ci-local.sh —
  module-local findings stopped being invisible to CI when the split landed.

### Removed
- Deprecated pre-convergence aliases `executor.CrushPayload`,
  `executor.RenderCrushPayload`, `executor.TaskTypeCrush` (zero in-repo
  users; ships with the next `internal/executor` version tag — the
  published v0.2.0 tag is immutable and stays at its release tree).


## [v0.2.0] - 2026-09-09
### Added
- **Self-cleaning pool relaunches + absent-item prune policy** (2026-09-09):
  `--prune-stale` now also cancels pending harvested tasks whose item text
  is gone from TODO_LIST.md entirely (done-and-deleted per the docs
  convention, or reworded — which arms a new key and a new task), guarded
  by harvest provenance (payload dedup key; `catchup:` prefixes stripped)
  so external work is never touched. `tq agent-pool` runs one prune sweep
  synchronously before any actor starts (`--prune-stale=false` opts out) —
  synchronous because the worker's first claim would race an in-actor
  sweep and promote cancellable zombies to running. E2e pins the
  zero-zombie relaunch.
- **Write-route rate limiting** (2026-09-09): three failed CSRF tokens lock
  the offending client IP out of both admin write POSTs for 60s (429 before
  CSRF runs; reads unlimited; success resets the strikes), smoke-asserted
  in `scripts/smoke/webui.sh`.
- **`tq facts --json` / `--detail`** (2026-09-09): machine-readable fact
  list and per-fact full non-truncating detail rendering below each line —
  multi-line verify tails stay intact and greppable.
- **`tq stats --json` `journal_head`** + honest budget labeling (2026-09-09):
  JSON parity with the text output's journal watermark; the budget line is
  labeled `(all projects)` whenever `--project` scopes the table.
- **`Filter.Since` SQL pushdown** (2026-09-09): inclusive `created_at`
  window in both stores (`pgWhere` extracted; CountTasks shares it),
  `tq tasks --since` rides the pushdown instead of a CLI-side filter.
- **`RequeueEvidence` on `task.requeued` facts** (2026-09-09): structured
  `{reason, retry_in_ms}` detail in both stores (was a plain error string).
- **Docs-honesty guards** (2026-09-09): `scripts/check-todo-list.sh`
  (unblocked owner-gated items fail), `scripts/check-features-roadmap.sh`
  (seed shipped-vs-planned contradictions; caught D80/D90 still listed as
  raw ideas in ROADMAP on its first run), a DATE-column check in
  `check-status-index.sh`, and `scripts/install-pre-commit.sh` wiring both
  into a local pre-commit hook; all run in `ci-local.sh`.
- **Bootstrap parity + passthrough** (2026-09-09): `--repo-interval`,
  `--dlq-backoff`, `--log-dir-max-age`, `--log-dir-max-bytes` flow through
  `tq bootstrap` into pool args and the generated `pool.conf`; the dry-run
  now reports truthful crushrc change state (it always claimed "changed").

### Changed
- **Dirty-tree preflight requeues escalate** (2026-09-09): consecutive
  refusals double the base backoff (capped at 15m) with ±20% jitter so a
  sustained-dirty repo stops bouncing at the base delay, and the per-task
  refusal log is rate-limited to once per minute. `agent-pool` also
  `MkdirAll` s its `--log-dir` at startup instead of warning on the first
  sweep.
- **One status-color table + shared empty states + shared banner consts**
  (2026-09-09): badge and board-accent colors come from the same
  `statusColorTable`; the task table and board share one empty-state
  helper; the serve banner text is a `webui` const shared by the CLI print
  and the e2e parser (twice nearly broken by string drift).
- **Journal browser opens at the live tail** (2026-09-09): `/api/facts`
  gains a `after=-N` tail window and the browser's "load older" now pages
  backward from the newest facts (prepending), instead of forward from
  seq 0 while labeled "older".
- **Postgres exhausted-path fact detail fixed** (2026-09-09): the final
  `task.failed` fact classified as `transient` (SQLite says `exhausted`)
  and the dead-letter fact carried no class detail — both now match the
  SQLite store.

### Fixed
- **CI flakes deflaked** (2026-09-09): `TestHeartbeatExtendsLease` (40ms
  lease expired before the first heartbeat on slow runners; now 500ms) and
  `TestConcurrentClientsRace` (100ms SSE collect window deadlined during
  dial under `-race`; now 500ms) — the two recurring red-master causes.
- **Filter form no longer drops an active sort** (hidden `sort` input),
  the screenshots script's detail URL uses a real task id (was a JSON
  fragment), the fmtAge client/server parity is pinned by test, the ghost
  `webui-css-drift-check` reference is gone, and the dead
  `PostgresStore.migrateOnOpenFail` field is deleted (round-5 defect
  batch, 2026-09-09).

- **Admin writes in the dashboard — `tq serve --allow-writes`** (2026-09-09):
  an opt-in control layer (`$TQ_SERVE_WRITES=1`) registering exactly two
  CSRF-guarded routes — `POST /task/{id}/cancel` (pending → direct cancel
  with reason; running → cooperative `CancelRunning`) and
  `POST /task/{id}/rescue` (`RescueDead`, fresh budget). Forms embed a
  `tq_csrf` cookie-backed token verified constant-time (forged → 403), open
  as native `<details>` reason forms (zero JS under the CSP), and appear as
  row/detail affordances (stop/cancel/rescue); a banner states
  writes-enabled. Live-verified over real HTTP (a scratch task cancelled
  end-to-end, reason on the `task.cancelled` fact). Read-only remains the
  default; enqueue-from-UI and bulk actions stay out of scope.
- **LAN dashboard hardening + redesign** (2026-09-09): `?token=` now issues
  an `HttpOnly SameSite=Lax` session cookie (`tq_token`) so subresources
  (CSS/JS/favicon/SSE) authenticate; the CSP moved to a per-request 128-bit
  nonce regime (`script-src 'self' 'nonce-…'`, never `unsafe-inline`); the
  ghosted `app.js` SSE client (silently dropped by the templ-components
  sweep) is restored and pinned by test; the overview gained an always-dark
  instrument band (RUNNING/PENDING/DEAD/COMPLETED/CANCELLED ledger
  segments) and a two-tier ACTIVE NOW/settled task table; unknown task ids
  get a styled 404 through the layout.

- **`tq tasks` list view** (2026-09-09): one row per task with
  `--project/--status/--type/--since DUR/--limit/--json` — reconstructing a
  completion window stops requiring raw sqlite reads (21:40 §e7). Full IDs
  (they are the `tq show`/`tq cancel` handle), newest first, attempts and a
  last-error excerpt per row.
- **`tq harvest --prune-stale`** (2026-09-09): cancels PENDING queue tasks
  whose TODO_LIST item is now `[x]` (dedup-key match) so a pool relaunch
  never inherits zombies; the reason lands on the `task.cancelled` fact.
  Running tasks are reported only (a cooperative stop stays an operator
  `tq cancel --force` decision); dead ones are listed for the DLQ flow.
  `--dry-run` and `--json` honored.
- **Failure evidence on `task.failed` facts** (2026-09-09): executors
  publish `FailureEvidence{stage, exit_code, tail}` (agent run, agent
  verify — whose output tail was previously discarded on error — and sh
  command) and both stores append it to the failed-attempt fact — a failed
  task is debuggable from the journal alone instead of an empty `{}`.
- **`Task-Queue-ID` commit footer contract** (2026-09-09): the agent,
  catch-up and status prompt contracts tell agents to end commit messages
  with `Task-Queue-ID: {{TASK_ID}}`; the executor resolves the placeholder
  at run time (the queue ID does not exist when the harvester renders the
  prompt), so `git log` and `tq facts` cross-reference.
- **`tq show`/`tq cancel` accept task-ID prefixes** (2026-09-09): a unique
  ULID prefix resolves; an ambiguous one names its candidates instead of
  guessing.
- **`tq stats --json` aggregate + budget spend** (2026-09-09): `--json`
  emits `{by_status, by_project, budget{spent_today,cap}, consumer_lag}`
  for scripts and dashboards (the raw task list is `tq tasks --json` now),
  and the text output always shows `budget today N/M enqueued` (compare
  against a cap with `--daily-budget N`).
- **Sidecar byte budget — `agent-pool --log-dir-max-bytes`** (2026-09-09):
  caps the total size of the `--log-dir` sidecar directory (oldest `*.log`
  deleted first each tick; `$TQ_LOG_DIR_MAX_BYTES`). Closes the round-6
  retention item's open half — age sweeps cannot bound a high-traffic dir.
- **Postgres conformance battery** (2026-09-09): `TestPostgresConformance`
  runs the full queue semantics (DAG gating, delay/priority order, retry
  ladder with evidence, permanent dead-letter, requeue, cancel reasons,
  heartbeat, filter/list/count, bounded fact reads) against the Postgres
  store in CI's `-run TestPostgres` job. Also fixed a divergence it
  caught: `FactsForTask(limit>0)` returned the FIRST n facts on both
  stores while the interface documents the MOST RECENT n — both now read
  the tail and return it ascending.
- **`scripts/smoke/bootstrap-install.sh`** (2026-09-09): asserts
  `tq bootstrap --install` renders the unit + pool.conf into a fake
  `$HOME` with stubbed systemctl/loginctl and never touches the host;
  wired into ci-local.sh.
- **`scripts/check-status-index.sh`** (2026-09-09): ci-local fails when a
  `docs/status/*.md` report is missing from the index; every report is now
  indexed exactly (10 more stragglers beyond the five known were found).
- **Nightly fuzz campaign rotation** (2026-09-09): `scripts/fuzz/nightly.sh`
  rotates over every fuzz target (`FuzzParseRepo` +
  `FuzzExtractResultPayload`) and the nightly workflow commits both seed
  corpora.
- **ADR-0010: journal retention stance** (2026-09-09): compaction stays
  operator-owned and manual, the CLI surface waits for real demand, the
  retention floor becomes first-class observability when it lands.

- `tq serve --auth-token` / `$TQ_SERVE_TOKEN`: token auth for the
  dashboard, plan W16. Non-loopback binds are now default-deny —
  `webui.Config.Validate` (enforced by `Server.Run` and the CLI) refuses to
  start on addresses that bind beyond loopback (including the empty host
  `:port` and non-`localhost` hostnames) without a token, because the
  read-only dashboard still renders every task payload and error tail.
  With a token set, a constant-time middleware guards every route (pages,
  `/api/*`, `/static/`, SSE): requests present it as `Authorization:
  Bearer <token>` or `?token=<token>` (EventSource cannot set headers, so
  the client JS forwards the page's `token` param to `/api/events`), and
  failures get a 401 with a `WWW-Authenticate: Bearer` challenge.
  `--verbose` access logs redact the `token` query parameter so the
  credential never lands in logs. Loopback serves without a token are
  unchanged (ADR-0003 amendment; smoke-asserted in
  `scripts/smoke/webui.sh`).
- Nightly fuzz job (`.github/workflows/fuzz.yml`): a 60s `FuzzParseRepo`
  campaign (`scripts/fuzz/nightly.sh`, runnable locally with a custom
  fuzztime) whose coverage-interesting inputs are synced into the committed
  seed corpus under `internal/harvest/testdata/fuzz` and pushed back to
  master by the workflow — corpus growth no longer depends on session
  memory (every committed seed also runs as a test case on each
  `go test`). The initial batch: 165 seeds from ~2.2M executions. The
  script runs under a private `GOCACHE` because on shared-cache mounts the
  fuzz corpus never lands; a crasher found by a campaign stays a red job
  (content dumped to the log) and is never committed.
- `FuzzExtractResultPayload` (`internal/executor/result_fuzz_test.go`): the
  `TQ_RESULT:` regex + JSON decode parse fully untrusted agent output, so they
  now have a fuzz target (never panics, deterministic, `ok` implies a marker
  line) with a committed 183-input seed corpus under
  `internal/executor/testdata/fuzz/FuzzExtractResultPayload` — initial 60s
  campaign: ~6.3M execs, zero findings; every seed also runs as a test case
  on each `go test`.
- Lint annotations for new findings: golangci-lint v2 emits no GitHub
  annotation commands (the v1 `github-actions` output format is gone), so
  the advisory lint run never actually surfaced findings as annotations —
  and the ~400-finding baseline would exceed GitHub's 10-warnings-per-step
  cap anyway. A new CI step (`scripts/lint-annotations.sh`, mirrored in
  `ci-local.sh`) re-runs the same binary and config scoped to
  `--new-from-rev` and emits findings on changed lines as `::warning`
  annotations, so regressions a commit introduces show up on green runs
  (verified empirically on v2.13.2: default output produces zero annotation
  commands even with `GITHUB_ACTIONS=true`).
- `tq serve --verbose`: per-request access logging (method, path, status,
  duration) via slog at Info level on the default logger (stderr). The
  wrapper forwards `Flush`, so SSE streaming through it is unchanged; SSE
  connections log once, when the stream closes. Off by default.

- Live web dashboard: `tq serve` (default `127.0.0.1:8090`, read-only)
  renders status cards, a live task table, the DLQ, per-project chips and
  the fact feed as server-rendered fragments pushed over SSE. A single
  journal tailer coalesces change bursts; every client gets a full
  snapshot on connect and after each burst (reconnect-safe), with URL
  filters/search (`?project=&status=&q=`) and per-task detail pages at
  `/task/{id}` (`internal/webui`; decision record:
  [docs/adr/0003-web-ui-architecture.md](docs/adr/0003-web-ui-architecture.md),
  execution plan:
  [docs/planning/archived/2026-09-07_16-25_SUPERB-PLAN-ROUND3-LIVE-WEB-UI.md](docs/planning/archived/2026-09-07_16-25_SUPERB-PLAN-ROUND3-LIVE-WEB-UI.md);
  smoke: `scripts/smoke/webui.sh`).
- Deferred-bundle seeds (plan C27): structured result self-report from
  agents (`TQ_RESULT:` line → `files_changed`/`commit_sha` in the result
  detail), full-output sidecar logs (`TQ_LOG_DIR`), `tq harvest --json` and
  `--repo-subset` glob, `tq dlq --rescue-all --older-than`, a guard that
  refuses `--projects-dir /` or the home directory with remediation, and a
  PoC server (`examples/api`: enqueue endpoint, Prometheus `/metrics`, live
  stats page) next to the SSE stream PoC (`examples/sse`) and the
  PR-mode/worktree PoC scripts; sketches for the rest in
  `docs/planning/archived/2026-09-06_deferred-bundle-seeds.md`
- Tooling policy decided and enforced: golangci-lint wired into CI
  (`.golangci.yml` with errcheck exclusions for idiomatic deferred Close and
  HTTP body/rows Close), dprint joins the flake devShell and the living docs
  are formatted with it; CONTRIBUTING lists all local gates
- Operator documentation set: `docs/DOMAIN_LANGUAGE.md` (the ubiquitous
  language: task, fact, claim, lease, tick, drift, catch-up, …), ADR-0002
  (agent-pool autonomy, pacing, budgets and drain semantics), and SECURITY.md
  (trust model, blast radius of agent `bash`, hardening checklist)
- The pool prints an autonomy warning at start under `--yolo`: agents may
  run shell commands unsandboxed per repo `.crushrc`, with pointers to the
  budget caps that bound the blast radius
- Windows/i18n hygiene: `GOOS=windows` build + vet is now a CI gate; golden
  dedup-key vectors pin non-ASCII item hashing (CJK, emoji, Unicode
  whitespace collapsing) and keys are proven independent of path spelling,
  so harvesting a repo via relative or absolute paths never double-enqueues
- Docs-drift auditor (`tq audit`): compares repos' TODO_LIST.md checkboxes
  with terminal task states and repairs the drift harvest can't see — work
  an agent completed but never ticked off gets a dedup-keyed catch-up task
  (armed once, re-audits never pile up); hand-ticked items with unfinished
  tasks are reported for the operator to cancel
- `tq top`: live per-project view over the journal — pending/running/done/
  dead counts, the last run duration and the active run's elapsed time
  (`--once`, `--json`, `--interval`; repaints on terminals)
- Task result detail: completed agent tasks record the crush session id and
  the verify output tail in the `task.completed` fact; `tq show TASK_ID`
  renders the task together with its full fact trail, so an operator can
  trace exactly what an agent did and how the work was proven
- End-to-end CLI suite (`internal/e2e`): builds the real `tq` binary and
  drives `agent-pool --once` as a subprocess with a stub agent — the full
  harvest → claim → work → verify → complete loop is proven from outside the
  process, in CI, at zero API cost
- Property test for harvest dedup keys (stable under whitespace reflow,
  distinct across repos with identical item text) and a fuzz harness for the
  TODO parser (CRLF, BOM, nesting — 1.8M executions, zero findings)
- Chaos test: a worker SIGKILLed mid-task is reclaimed via lease expiry and
  the work completes exactly once in the journal
- Cost ceilings for unattended pools: `--daily-budget` (max enqueues per
  calendar day, projected from the journal), `--budget-cmd` (your own
  accounting vetoes each tick), `--repo-interval` (per-repo enqueue gap),
  `--dlq-backoff` (pauses poisoned repos whose recent work all died)
- `tq agent-pool --once`: one harvest tick, drain, exit — cron/timer
  friendly, with a systemd user unit in `deploy/systemd/`
- Preflight refusals: `executor.PreflightError` + `Store.Requeue` — a dirty
  tree or missing autonomy config requeues a task WITHOUT burning an
  attempt (claimable again after a delay); the autonomy probe also accepts
  a user-global crush config
- Verify strategy: the repo's `.tq-verify` file wins over payload and
  auto-detection; auto-detection adds Makefile, flake.nix and Cargo repos;
  the harvester pins a repo's `.tq-verify` command into every payload
- `--model` on `tq harvest` / `tq agent-pool`: pin the crush model in every
  harvested agent payload
- The web dashboard (`tq serve`) got a full visual redesign on
  `github.com/larsartmann/templ-components` v1.14: steel-navy/cyan
  "ledger & lamp" theme (`internal/webui/theme.css`), JetBrains Mono
  identity face (embedded OFL woff2 subsets), tone-iconed stat cards that
  link into filtered views, library tables/badges/empty states, a restyled
  DLQ and fact feed, and a task detail page with definition list + error
  alert. Dark/light mode with a header toggle. New dev command
  `nix run .#webui-css` recompiles the Tailwind v4 stylesheet into the
  committed, embedded `internal/webui/static/app.css`. The SSE fragment
  architecture (ADR-0003) and all container/element id contracts are
  unchanged.
### Changed
- **Web UI task trail surfaces cancellation reasons** (2026-09-09): a
  `task.cancelled` fact carrying `{"reason": ...}` renders `— <reason>` in
  the detail timeline, so a withdrawn task answers "why" inline.

- **Board view — `tq serve` kanban projection** (2026-09-09): `/?view=board`
  swaps the task table for a read-only kanban board — one column per
  lifecycle status (pending → running → completed, with dead/cancelled
  exits), status-colored column rules matching the badge hue language,
  newest 25 cards per column (live ages, readiness countdowns, lease
  owners, dead-card attempt/error tails), true per-status counts, and a
  "+N older" link into the status-filtered table when a column truncates.
  The view rides the URL like every other filter (project/query apply; a
  status filter is dropped on the board — columns ARE the statuses), the
  table/board toggle sits in the tasks heading, `app.js` forwards `view`
  to `/api/events` so SSE snapshots render the on-screen projection, and
  the board reuses the `#frag-table` container so the swap protocol is
  unchanged. Zero new routes (read-only guardrail untouched); drag-and-
  drop card movement is queue mutation and stays behind the future
  `--allow-writes` gate (ADR-0003 Phase D). Covered by `board_test.go`
  and the webui smoke script.
- **NixOS module — `flake.nixosModules.default` / `deploy/nixos/tq-agent-pool.nix`**
  (2026-09-08, ROUND8 A1-A6): declares `services.tq-agent-pool` (enable,
  package, user, dbPath, `poolSettings` → flat `key = value` pool.conf with
  flag > env > file precedence, `extraArgs`, and a `serve` sub-module for
  the read-only dashboard) with the drain invariants baked in
  (`KillSignal=SIGINT`, `KillMode=process`, `TimeoutStopSec=45min`,
  `ProtectSystem=full`, no ProtectHome restriction — agents write/commit
  inside `$HOME`). Pool dbPaths outside `/var/lib` get a
  `RequiresMountsFor` mount gate (bank-sync pattern). A
  `checks.module-eval` flake check instantiates the module on both the
  default and the deployment shape so option typos fail `nix flake check`.
  Deployed on evo-x2 via SystemNix (see that repo's `docs/services/tq.md`).
- **Daemon-backed repo discovery — `tq harvest` / `tq agent-pool --discovery-addr`**
  (2026-09-08): point the harvester's repo enumeration at a
  project-discovery-daemon (`POST /v1/discover` over a unix socket, `unix://`
  prefix, or host:port; env `TQ_DISCOVERY_ADDR`) instead of the depth-1
  TODO_LIST scan, so discovery cost is amortized daemon-side and
  activity/exclusion/language filters apply. The response mapping is
  contract-identical to the scan: project paths become harvestable repos
  (absolute, deduplicated, gated on the todo file, sorted). Additive by
  contract — the scan stays the default (zero external services), and an
  unreachable or erroring daemon costs ONE warning per tick plus the local
  scan fallback; a tick never fails because of discovery. `--repo-subset`
  filters the daemon result too.
- **Cancel reasons — `tq cancel <task-id> --reason "<why>"`**
  (2026-09-08): a non-empty reason is stored as `{"reason": ...}` in the
  `task.cancelled` fact's detail, so cancellations are no longer
  forensics-blind. The pending path records it directly; the cooperative
  `--force` path rides it on the `task.cancel-requested` fact and both
  finalizers (worker `CancelOwned`, lease-expiry reclaim) carry it onto the
  final `task.cancelled` fact next to `cooperative: true`. An empty reason
  keeps the detail empty. The documented `cancel <id> --reason why` order
  parses too (flags are hoisted ahead of positionals; `Store.Cancel` /
  `CancelRunning` take the reason, SQLite + Postgres).
- **Automated done-prompt loop — `tq agent-pool --status-every N`**
  (2026-09-08): every N completed agent tasks per project mint ONE `status`
  task (watermarked `status-sweeper`, same cursor semantics as the review
  sweeper; the window is derived from queue state, so restarts never
  desynchronize it). The status agent runs the done prompt: a full status
  report at `docs/status/<YYYY-MM-DD_HH-MM>_<name>.md` (done / partial /
  not started / broken / improvements / up to 50 next items / up to 3
  questions) AND appends the next items to the repo's TODO_LIST.md —
  questions as `— BLOCKED:` items the harvester skips until a human answers
  — closing the loop back into harvest. Mechanical contract:
  `TQ_RESULT: {"report":"...","next_items":N}` naming an existing,
  repo-relative report file (path escapes refused; misses are retryable).
  Loop safety: only `agent` completions count (status tasks never report on
  themselves), one report in flight per project, every enqueue
  budget-gated. The executor is registered in every agent-capable pool
  (`agent-pool`, `tq worker --agents`), so pools without the flag still
  carry status tasks minted elsewhere. Ops: `tq watermarks show/set
  status-sweeper`.
- **Journal-consumer watermarks** (2026-09-08): a `watermarks` side table
  gives every journal consumer a durable cursor — `Store.Watermark` /
  `SaveWatermark` with a monotonic upsert (a save can never lower the
  stored seq; SQLite and Postgres), admin `ListWatermarks`/`SetWatermark`
  (forced rewind) kept off the interface. The papdashboard bridge
  checkpoints after each accepted batch (a pending checkpoint gates
  forwarding; a checkpoint failure is a forward failure and heals on
  restart), `startWatermark` resolves FromSeq > persisted > head so first
  runs bootstrap at head instead of replaying history, and the volatile
  `alerted` map is gone — `alert.resolved` correlation derives from the
  task's fact trail via `FactsForTask`, so resolve-after-restart works.
  The review and status sweepers checkpoint the same way
  (`review-sweeper`/`status-sweeper`), so pool-downtime gaps are caught
  up instead of skipped. Pinned by a restart battery: zero-loss
  mid-stream restart with identical idempotency keys,
  checkpoint-failure gating, FromSeq precedence, resolve-after-restart
  (`internal/bridge/papdashboard/restart_test.go`). Ops: `tq watermarks
  show/set` (`show` prints lag vs head; `set CONSUMER SEQ` is the
  deliberate re-delivery escape hatch after a fix).
- **Journal subscription policy (ADR-0009) + `internal/consumer`
  dispatcher** (2026-09-08): consumer classes now have decided contracts
  — exact consumers (bridges, workers) require in-order at-least-once
  delivery with block-not-drop slow-consumer semantics; signal consumers
  (dashboards) may skip. The dispatcher polls `Store` bounded reads with
  a per-subscriber cursor (deliberately OFF the `Store` interface;
  notify-after-commit is the v2 upgrade path), and `journal.Journal` is
  demoted to a test double. Compaction readiness is codified: a consumer
  resyncs loudly from the retention floor — never from a seq-gap guess.
  Observability: `tq stats` gained a consumer-lag table (watermark vs
  `HeadSeq`) and `tq serve` logs reconnect lag (`head − Last-Event-ID`).
- **Actor rollout (`internal/runactor`)** (2026-09-08): `serve`,
  `worker` and `agent-pool` are composed from a run.Group (errgroup +
  CancelCause): named actors with first-exit cancel, LIFO `OnShutdown`
  teardown (the store is registered first so it closes last), and
  `InterruptOn` (second signal exits 130). Task execution contexts are
  detached via `ExecutionScope` (`WithTimeout(WithoutCancel(parent))`)
  and stay bounded only by `--task-timeout` — a Ctrl-C still lets
  in-flight agents finish and record their outcome. One deliberate
  behavior change: a bridge startup failure now fails the command
  (exit 1) instead of running bridge-less. Pinned by a real-binary
  SIGTERM e2e (`internal/e2e/shutdown_test.go`): the in-flight claimed
  task completes, the bridge watermark is ≥ the dead-letter fact seq,
  and SSE closes before exit 0.
- **Review verdicts in the web UI** (2026-09-08): completed review tasks
  surface their outcome — an approve/request_changes badge in the task
  table's status cell and a findings card (title + severity) on the task
  detail page, read best-effort from the completion fact; pages without
  finished reviews render exactly as before
  (`TestReviewVerdictBadgeAndFindings`).
- **Status-loop hardening** (2026-09-08): the `status` executor now runs
  the repo verify gate after the report contract (`StatusPayload.Verify`,
  resolved `.tq-verify` file → payload → auto-detect like agent tasks —
  the reporter commits, so a broken tree fails the attempt), and the done
  prompt states a hard scope rule (report + append-only TODO_LIST.md +
  own commit; report-don't-fix). Minted payloads are richer and more
  robust: every window entry carries its own commit + files (read from
  the task's completion fact) and the raw TODO_LIST item
  (`AgentPayload.Item`, pinned by the harvester) instead of the prompt
  template's first line; the sweeper propagates the pool's
  `--allow-dirty` stance and `--task-timeout` budget into the payload
  (`RequireClean`/`TimeoutMinutes`), so real repos — effectively always
  dirty under concurrent agents — are not deadlocked by the preflight or
  starved by the 15m executor default. End-to-end coverage:
  `scripts/smoke/status-loop.sh` (stub-agent: mint → status run → report
  → TODO_LIST append → harvest re-arm → dedup holds), wired into
  `ci-local.sh`.
- **Status results on every ops surface** (2026-09-08): completed status
  tasks render a "status: report +N next" badge in the web UI table and
  a report card (next-items badge, repo-relative report path, log path)
  on the detail page (`TestStatusResultBadgeAndCard`); `tq show` decodes
  the completion detail into a typed `result` (AgentResult /
  ReviewResult / StatusResult by task type); `tq doctor` checks
  `review-sweeper`/`status-sweeper` watermark liveness — a cursor behind
  the journal head warns that the sweeper is not running
  (`doctorWatermarkLiveness`).
- **Sidecar retention** (2026-09-08): `tq agent-pool --log-dir-max-age`
  (env `TQ_LOG_DIR_MAX_AGE`, default off) sweeps `TQ_LOG_DIR` of `*.log`
  output logs older than the age once per tick — live tasks' logs are
  kept and non-`.log` files are never touched (`executor.SweepSidecars`).
- **`tq bootstrap` — one command from zero to a running agent pool** (2026-09-08):
  per repo it validates the checkout, pins the verify contract into
  `.tq-verify` (auto-detected or `--verify name=cmd`), writes a managed
  autonomy+model block into the repo's `.crushrc` (markers bracket the block;
  user content outside is never touched; `--model` + `--reasoning xhigh`
  default pins the provider/model for unattended runs), commits exactly those
  files (never pushes), previews the harvest, then delegates to
  `tq agent-pool` — or `--install` renders the systemd user unit +
  `~/.config/tq/pool.conf` and enables linger, or `--no-run`/`--dry-run`
  exit after ensuring. Idempotent by design.
- **Full output sidecars**: `tq agent-pool --log-dir DIR` (or a
  `log-dir =` config key, or `$TQ_LOG_DIR`; flag > env > file) writes each
  task's complete agent + verify output to `DIR/<task-id>.log` (0600) and
  records the path in the result detail. `tq bootstrap` enables it by
  default at `~/.local/state/tq/logs` — daemon pools need their logs.
- **Reasoning-effort fix (bootstrap)**: bootstrap no longer composes
  `--model` into the pool args or pool.conf — a payload model makes the
  executor pass `crush run -m`, which resets reasoning effort to the
  provider default (verified via crush debug telemetry: with `-m` the
  effort telemetry is empty, without it the `.crushrc` slot's effort
  applies). The repo `.crushrc` managed block (model +
  `--reasoning-effort xhigh` by default) is the single carrier; agent runs
  and interactive crush both honor it.
- **Wave-4 slices**: `tq version` reports the build (ldflags-injected
  release version in nix builds, VCS revision from build info in
  go-builds); the `sh` executor gained resource guards
  (`CommandExecutor.MemoryLimitMB` via ulimit, `Nice` for scheduling
  priority - POSIX-wrapped before exec so limits bind the payload's
  whole tree); an e2e pins `tq audit --json` and `tq top --json` against
  a seeded database; and docs/planning/archived/2026-09-08_round5-m23-feature-designs.md
  records the v0.3 design sketches (cron via time-bucketed dedup keys,
  per-repo budgets as a grouped fact projection, retry-policy payloads,
  DAG templates as enqueue sugar, session chains as a payload convention,
  generalized project concurrency, webhooks and /metrics as bridges).
- **Production write API (ADR-0008)**: `tq api` serves non-Go producers
  with POST /api/v1/tasks, GET /api/v1/stats, and GET /api/v1/healthz
  behind a MANDATORY bearer token (no loopback exemption - this surface
  exists to be exposed). Validation errors are actionable JSON
  {error, fix} documents, request bodies are capped at 1 MiB, dedup keys
  ride through for webhook-style at-least-once producers, and the
  payload passes verbatim to the executor contract. The ADR also records
  the fencing-token design (lease generations; deferred until a real
  double-write makes the observability worth the schema change) and the
  consumer-group claim-path sketch (a WHERE clause, not a router).
- **Postgres store, first slice (ADR-0007)**: `queue.OpenPostgres` is a
  semantic twin of the SQLite store over jackc/pgx (pure Go, CGO stays
  off) - same tables, same facts-in-transaction invariant, same dedup and
  cancel semantics, with claims via SELECT ... FOR UPDATE SKIP LOCKED so
  workers across machines lock disjoint rows instead of queueing behind
  one writer. Verified against a real cluster: a lifecycle conformance
  test (enqueue/dedup/claim/lease/cancel/retry/dead-letter/rescue/orphan/
  facts), a parallel-claim exclusivity hammer (no task claimed twice),
  and an env-gated baseline: claim+complete ~838/s at 1k depth vs
  SQLite's ~234/s at 10k depth (re-measure at equal depth before quoting
  ratios). CI grows a postgres:16 service job; the SQLite suite stays
  the default gate.
- **Web UI a11y + QA pack**: a skip-to-content link (screen-reader first
  tab stop), the connection lamp is now a polite live region
  (role=status) so connection loss is announced, and a test pins the
  a11y chrome plus the committed CSS's prefers-reduced-motion handling.
  scripts/webui-screenshots.sh renders light + dark + detail pages via
  headless chromium (fails clearly where no browser exists - this host
  class has none), and scripts/check-webui-css.sh guards the committed
  stylesheet against tailwind-rebuild drift.
- **Dashboard metrics + journal browser**: the overview gains a journal
  watermark stat card (the seq every SSE/bridge consumer resumes from)
  and two pure-SVG charts - a fact-rate sparkline (facts per 5-minute
  slice of the last hour) and a time-to-complete histogram (queue wait +
  run, honestly labeled, bucketed 1m/5m/15m/60m). GET /api/facts?after=
  pages forward through the whole journal in seq order, and a collapsible
  browser under the live feed uses it to scroll through history (lazy,
  no-JS safe). The M13 adoption guard caught AreaChart being undocumented
  within one test run - the table is updated.
- **Dashboard interactions pack**: the task table's age and attempts
  columns are server-side sortable (allowlisted ORDER BY pushdown; header
  links cycle none -> desc -> asc -> none, aria-sort announced); project
  names link to /project/{name}, a shareable dashboard pinned to one
  project through the same filter/sort/pagination pipeline; every fact
  line in the journal feed links to its task's detail page (a thin
  linked variant of the library Scrollback, which renders plain text
  only); truncated error cells expand on click; relative ages keep
  ticking between SSE bursts via data-age attributes; and "?" opens a
  keyboard-shortcut overlay (built via the CSSOM to stay inside the
  strict CSP).
- **Journal compaction design + prototype (ADR-0006)**: the facts log
  gains a hot-cold split - `SQLiteStore.ArchiveFactsBefore` moves the
  fact trails of TERMINAL tasks (whole trail or nothing, never splitting
  a task) into `facts_archive` in one transaction, records the high-water
  mark in `journal_meta`, and `ArchiveSummary` reports hot/archived
  counts. Projections are untouched: a test proves tasks, `Facts()`, and
  the watermark all survive archiving, and that a second pass moves
  nothing. Deletion and seq-granular splits were rejected in the ADR;
  the `tq journal compact --before` command sketch rides with it.
- **Queue health pack**: stranded Running tasks (expired lease, nobody
  reclaimed) can now be recorded in the journal - `tq doctor
  --mark-orphans` appends an idempotent `task.orphaned` fact per task
  (owner + lease-expiry detail) without touching task state, and the
  stuck-queue check points at the flag. The heartbeat cadence contract is
  pinned by a test (default lease/4, tighter than the planned lease/3,
  configurable via Config.Heartbeat). A multi-process contention e2e
  drives two worker processes plus a facts reader against one DB and
  proves exactly-once completion. A 10k-op baseline test measures SQLite
  throughput for the record: enqueue ~28.5k tasks/s, claim+complete
  ~234/s at 10k pending depth (claim cost grows with queue depth - the
  number to beat in the Postgres slice).
- **Pool ops pack**: `--max-concurrent-agents N` caps agent processes
  MACHINE-WIDE across every tq pool on the host (flock'd slot files in
  $TMPDIR/tq-agent-slots; a SIGKILLed pool releases its slots via the
  kernel - verified by a serialization test); `--repo-timeout
  name=duration` pins per-repo agent-task ceilings into harvested
  payloads (big repos get long ladders, quick ones stay tight); and the
  pool probes the agent binary's `--version` at startup so a missing
  crush is a warning before the first task, not a dead-letter after it.
  A new chaos test SIGKILLs an `agent-pool --once` mid-drain and proves
  the restarted pool reclaims the expired lease, finishes the work, and
  leaves exactly one completion in the journal. (Model pin and daily
  budget VALUE choices stay owner-gated; the propagation mechanisms are
  covered by flag and payload tests.)
- **Dogfood ops pack**: `tq agent-pool` can now forward alerts
  (`--alert-url`/`--alert-api-key`, env `TQ_PAP_URL`/`TQ_PAP_API_KEY`) -
  previously only `tq worker` could. The PapDashboard bridge additionally
  mirrors `--daily-budget`: the day the cap is reached exactly one
  warning alert fires (synthetic aggregate `agent-pool-budget-<date>`,
  idempotent by fact seq) and the first enqueue of the next day resolves
  it. `scripts/tq-session-status.sh` prints every live pool/worker/serve
  process with uptime, DB path, serve addr, and journal freshness. An
  audit of the dogfooding agent commits found no self-modification
  violations and green verify tails on all recent completions
  (docs/status/archived/2026-09-08_16-20_round5-m14-dogfood-ops.md).
- **Hygiene pack**: the JetBrains Mono font subsets now ship with their
  SIL OFL 1.1 license (`internal/webui/static/fonts/OFL.txt`); a guard
  test cross-checks the AGENTS.md templ-components adoption table against
  the actual template sources in both directions (its first run caught
  `ThemeScript` listed but unused, and nine icons in use but unlisted);
  table tests pin every webui mapping helper (status badges, fact tones,
  id tails, timestamps, detail items, status hrefs, row classes); the
  duplicated harvest no-repos error became the `harvest.ErrNoRepos`
  sentinel, empty-type enqueue failures became `queue.ErrEmptyType`, and
  the dead `factBadgeClass` helper was removed.
- **Release runner**: `scripts/release.sh vX.Y.Z [--tag|--push]`
  codifies the v0.1.0 release checklist into one command - the full
  ci-local gate suite, go.mod hygiene (no replace/pseudo-versions),
  CHANGELOG-section checks, an annotated tag cut from the CHANGELOG,
  module-proxy + clean-room `go get` verification, and a pre-release
  GitHub Release. The safe default runs the gates only; pushing and
  publishing stay behind explicit flags. The docs also got a truth pass:
  FEATURES gained design-system, Windows-CI, and pool `--config` rows,
  and CONTRIBUTING documents the committed-web-CSS build step.
- **Platform honesty for Windows + the nix sandbox**: POSIX-only test
  suites now carry `//go:build unix` (agent/review shell-stub suites, the
  worker stub-agent test split into its own file) and `internal/e2e` grew
  a `!unix` placeholder so `go test ./...` stays green on Windows. CI
  gained a `test-windows` job that runs the remaining suites on
  `windows-latest` (POSIX suites drop out via the tags; no `-race` there,
  race coverage stays on Linux). `nix flake check --all-systems` passes
  at eval time for all pinned systems, and the release smoke now runs the
  nix-built binary through `scripts/smoke/webui.sh`. The nix sandbox also
  caught a hermeticity bug: `tq doctor`'s healthy-DB test implicitly
  required `crush` on PATH and now points the agent-binary check at the
  test binary itself.
- **`tq doctor`** answers "why is nothing happening?" in one command:
  SQLite integrity + WAL mode, queue mix with expired-lease detection,
  worker liveness (no heartbeats while work waits = FAIL), budget spend
  against `--daily-budget`, the agent binary on PATH, and per-repo
  autonomy files via `--repos`. Human table by default, `--json` for
  scripts; exit 1 on failing checks so cron/systemd can alert on it.
- **Cooperative cancel of running tasks** (`tq cancel --force`,
  ADR-0005): the request is a `task.cancel-requested` fact — the journal
  is the flag, no schema change. The executing worker observes it at its
  next heartbeat, kills the whole process tree (the `sh` executor now
  sets a process group like the agent one), and finalizes Running ->
  Cancelled without burning the attempt. A crashed worker's expired
  lease finalizes the cancel at reclaim instead of re-executing the
  task. Plain `tq cancel` on a running task refuses with the --force
  remedy. Verified mid-run by an e2e subprocess test (30s sleep stopped
  within a heartbeat) plus store and worker race tests.
- **Live task detail pages**: `/task/{id}` now updates in place over a
  task-scoped SSE stream (`GET /task/{id}/events`). The record card
  (`#frag-detail`) and fact timeline (`#frag-timeline`) re-render on every
  journal burst using the same subscribe → snapshot → tick protocol and
  watermark-id resume semantics as the dashboard stream; the connection
  lamp and no-JS fallback carry over unchanged. Unknown task ids get a
  404 before the stream opens. `app.js` routes detail pages to the
  task-scoped endpoint (token still rides the query for EventSource).
- **Budget + retry visibility in the dashboard** (`tq serve`): a budget
  stat card ("spent/cap" for today, green/amber/red by 75%/100% of the
  daily cap) appears whenever the pool runs with `--daily-budget`, and
  the task table gains a "ready" column showing when a pending task
  becomes claimable ("in 12m", "ready", empty when immediately
  claimable; exact `notBefore` on the tooltip).
- **Agent reviews**: `tq agent-pool --review` gives every completed agent
  task one review by a second headless agent (`internal/review` sweeper +
  a `review` executor in `internal/executor`). The reviewer reads the
  original item, the reported commit and changed files, and must end its
  output with a parseable `TQ_RESULT` verdict (`approve` or
  `request_changes` with actionable findings) — the verdict lands in the
  completion fact detail, visible via `tq show`. `--review-autofix` mints
  a deduped agent fix task per finding, closing the loop. Loop safety is
  structural (reviews are never reviewed; one review per task via dedup)
  plus budgetary (review enqueues count against `--daily-budget`).
  Reviewed end-to-end by a stub-agent smoke: agent → review
  (request_changes) → fix task → re-review (approve) → clean `--once`
  drain.

- The dashboard task table paginates in SQL: `?page=` (clamped, 200 rows
  per page) with a prev/next pager and a "page N of M — K matching tasks"
  line driven by a new `Store.CountTasks` pushdown that shares the exact
  WHERE builder with List. Table order moved into SQL as
  `Filter.SeverityOrder` (dead, running, pending, cancelled, completed;
  newest first within a status), so page boundaries are deterministic and
  the in-memory re-sort is gone. Measured at 100k tasks + 100k facts:
  page query 18ms, count 1.5ms, LIKE search count 36ms, fact feed 0.2ms,
  per-task trail 0.05ms — pinned by `TestLoadSnapshotScaleAt100k`
  (skipped under -short and -race) with ceilings that fail on any O(N)
  regression.

- The dashboard now sends strict security headers on every response,
  including auth rejections: `Content-Security-Policy` (default-src 'none',
  self-only styles/scripts, no inline, no framing, no form action),
  `Referrer-Policy: no-referrer`, `X-Content-Type-Options: nosniff` and
  `X-Frame-Options: DENY`. The HTTP route table became data
  (`routeBindings`) so a new read-only guardrail test fails the build the
  moment anyone registers a mutating handler — the dashboard's "stale
  dashboard, never journal corruption" guarantee is now enforced, not
  aspirational. ADR-0003 records the headers and the Phase D
  `--allow-writes` pre-design (capability flag + token-on-loopback +
  per-route CSRF) for whenever writes are seriously proposed. The webui
  smoke script asserts the headers.

- The agent pool is now a first-class service: `tq agent-pool --config
  <file>` (or `$TQ_POOL_CONFIG`) loads flat `key=value` settings with
  flag-name keys applied to every flag not given explicitly — precedence
  flag > environment > file > default, unknown keys fail loudly. The
  shipped `deploy/systemd/tq-agent-pool.service` unit gained a
  conservative hardening profile (NoNewPrivileges, ProtectSystem=full,
  kernel/cgroup namespace isolation, RestrictSUIDSGID, LockPersonality)
  that still lets agents write repos and reach the network, plus
  install/linger instructions so the pool survives reboots instead of
  dying with the terminal session.

- Task search is a SQL filter, not a scan: `queue.Filter` gained `Query`
  (case-insensitive substring over id, type, project, payload, lease
  owner, last error — pushed into escaped SQL LIKE) and `Offset`
  (pagination), and the dashboard's status counters and per-project
  overview chips now come from two GROUP BY projections
  (`Store.StatusCounts` / `Store.ProjectCounts`) instead of walking
  every task in memory per burst. `%`, `_` and `\` in search boxes now
  match literally.

- Every journal read is now bounded or cursor-based, so the dashboard,
  `tq top`, the papdashboard bridge and the daily-budget guard stay O(1)
  per tick as the journal grows past 100k facts. `queue.Store.Facts` takes
  a limit, `LastFacts` feeds the webui fact feed (last 50, not the whole
  journal per 500ms burst), `HeadSeq` resolves tailer/bridge watermarks
  without loading history, `FactsForTask` serves task detail trails via
  the (task_id, seq) index, and `CountFacts` pushes the budget
  spent-today count into SQL. `tq show <id>` uses the indexed trail read;
  `tq top` frames read the most recent 5,000 facts. The papdashboard
  bridge drains backlogs in batches of 500 while keeping its
  retry-unsafe-forward guarantee (a failed forward still stops the drain
  and retries from the last forwarded seq).

- All three agent prompts (harvest work item, drift catch-up, cqa fix task)
  now teach the `TQ_RESULT:` self-report line, so pool agents fill in
  `files_changed`/`commit_sha` in `tq show` instead of leaving the structured
  result empty; every prompt also forbids editing `.crushrc`/`.tq-verify`
  (self-modifying autonomy was an accepted risk in the dogfood plan), grants
  explicit commit permission, and the cqa prompt forbids scanner-gaming
  (weakened tests, blanket suppressions). Contract-pinning tests parse the
  taught `TQ_RESULT:` example with the executor's real parser, so prompt and
  parser cannot drift silently.
- The CI lint step (golangci-lint) is advisory (`continue-on-error`): the
  enabled linter set carries a ~400-finding repo-wide baseline that kept
  master permanently red and buried real signal. The full run is log-only;
  the hard gates are vet, gofmt, tests, the web UI smoke and the
  doc-reference check. Generated `*_templ.go` output is excluded
  from lint and from the treefmt/gofumpt gate (`templ fmt` owns the
  `.templ` sources); CLI dispatch (`main`), `cmdAudit` and the papdashboard
  watermark startup were cleaned up where the baseline pointed at real
  complexity/context bugs.

- ADR-0004's cordis adoption trigger T3 ("maturity verified locally") is
  now evidence-backed instead of vendor-claimed: the cordis Go port's test
  suite ran locally in the fork at the exact commit the ADR assessed
  (`61ec9f9`) — 5/5 packages race-clean under `-race`, 86.2% total
  statement coverage, 176 PASS / 0 FAIL / 0 SKIP (`loader` weakest at
  74.6%). The framework-free verdict is unchanged: gates T1/T2/T4/T5
  remain open. Record and reproducibility commands:
  `docs/planning/archived/2026-09-08_cordis-test-suite-verification.md`.
### Fixed
- **Budget guard now gates EVERY minting pass** (2026-09-09): the agent
  pool's review/status sweepers, cqa ingest, and the `--once` drain sweeps
  never checked the daily budget — a completion inside the same tick could
  spend the last slot and still mint status/review tasks past the cap,
  contradicting SECURITY.md's "caps EVERY enqueue incl. status-minted".
  Each pass now re-checks `guard.Check` and skips with a logged reason
  (pinned end-to-end by `TestBudgetCapsStatusMintedEnqueues`).
- **Deflaked `TestRestartMidStreamLosesZeroFacts`** (2026-09-09): bridge
  A's crash window widened (200ms poll could pre-checkpoint seq 549 before
  the cancel) and the wait deadline raised for loaded `-race` machines.

- `scripts/smoke/papdashboard-e2e.sh` real-dashboard mode no longer
collides with a locally running pap-raw-server on the fixed port 18099:
the mode now derives an ephemeral port and liveness-checks the dashboard
before driving it.

- A filtered dashboard view was clobbered by the next live tick: the client
  opened `/api/events` bare, so every SSE snapshot rendered the unfiltered
  page-1 table. The page's filter query (`project`, `status`, `q`, `page`)
  now rides the EventSource URL (merged with the auth `token` param), so
  live updates and reconnects restore the same filtered projection; the
  server already honored the params (`parseFilter`), pinned by
  `TestStreamSnapshotHonorsFilter`
- Items marked `— BLOCKED: <reason>` in a TODO_LIST.md are now skipped by
  the harvester instead of being enqueued as fresh agent tasks. The marker
  was part of the documented agent contract (the prompt tells agents to
  append it when they cannot finish an item) and of the backlog file's own
  header, but no code honored it — and because the marker changes the item
  text, it even re-armed a fresh dedup key on every blocked attempt
- `tq agent-pool --once` hung after draining: the pool stopped but the
  process waited for a signal, because `Start` only returns when the
  caller's context is done — the drain watcher now cancels it too
- Two processes opening a brand-new queue database raced the schema writes
  and the loser failed with SQLITE_BUSY; the migration now retries with a
  bounded backoff (always converges on `IF NOT EXISTS` DDL)
- A task claim racing shutdown logged a spurious "claim failed" error

## [0.1.0] - 2026-09-06

### Added

- **Agent pool**: `tq agent-pool` runs a self-managing loop — periodic
  harvest of repos' TODO_LIST.md backlogs into dedup-keyed `agent` tasks,
  worked by a pool of headless crush agents with an enforced verify gate
  (build + tests), clean-tree protection, per-repo pacing and cost caps
- `tq harvest` command: idempotent backlog ingestion (`--dry-run`,
  `--max-per-tick`, `--allow-dirty`)
- `agent` executor (`internal/executor/agent.go`): runs crush headlessly per
  task, process-group kill on timeout, output tails in errors
- Idempotent enqueue via `DedupKey` (partial unique index, legacy-DB
  migration) — repeated harvests never double-enqueue
- CQA bridge (`internal/bridge/cqa`): Code-Quality-Agent scan findings become
  per-file agent fix tasks (`--cqa-url` on `tq agent-pool`)
- PapDashboard bridge (`internal/bridge/papdashboard`): dead-lettered tasks
  raise alerts; rescues resolve them (`--alert-url` on `tq worker`)
- Permanent-vs-transient error classes: `executor.PermanentError` marks
  failures retrying can never fix (bad payload, missing repo, dirty tree,
  missing autonomy, unknown task type, non-zero sh exit, permanent HTTP
  statuses); the worker dead-letters them after ONE attempt instead of
  burning the retry budget — for agent tasks every retry is real money
- Store-level per-project claim exclusivity (`queue.WithProjectExclusivity`,
  `tq worker/agent-pool --project-exclusive`): across ALL pools and processes
  sharing the database, a project never has two running tasks at once — the
  per-repo serialization guarantee for multi-pool agent setups
- CI reliability bundle: nix build + flake check job, TODO_LIST
  harvest-parse guard, and a ghost-reference check that fails when a living
  doc cites a repo path that does not exist

### Changed

- `tq enqueue --type sh` accepts a raw shell line as `--payload` (previously
  JSON-only, contradicting the README quickstart): non-JSON payloads are
  wrapped as JSON strings; the `sh` executor unwraps all three payload shapes
  (raw text, JSON string, `{"cmd":...}`)
- Agent autonomy is granted per-repo, not per-flag: `crush run` has no
  `--yolo` flag (v0.92: "Unknown flag: --yolo"), so `--yolo` now requests
  the repo's own `.crushrc` permissions model — yolo tasks on repos without
  a project-local crush config fail fast with remediation guidance instead
  of stalling headless runs on permission prompts

### Deprecated

### Removed

### Fixed

- Worker pool executed every task under the 30-second drain context created
  at pool start: any task claimed after 30 seconds of uptime ran with an
  already-expired context, its Complete/Fail write failed with
  "context deadline exceeded", and the task was stuck `running` forever.
  Tasks (execution, heartbeats, terminal writes) now run under a
  shutdown-surviving context bounded only by `--task-timeout`; graceful stop
  lets in-flight agents finish and record their outcome. Pinned by a
  long-task regression test (fails on revert) and a de-flaked shutdown test
- `--yolo` injected a nonexistent flag into every autonomous agent run (all
  yolo tasks failed instantly with "Unknown flag: --yolo"); the agent argv
  is now pinned by a contract regression test so flag placement cannot
  silently regress again
- Test-only: removed invalid `_ = t.Cleanup(...)` / single-value Enqueue
  assignments that broke compilation of queue and worker test files
- `nix build` failed with a vendor-hash mismatch after the go.sum bump
  (modernc.org/libc v1.75.7); `vendorHash` re-pinned via the fakeHash dance,
  `nix build` and `nix flake check` verified green

### Security

