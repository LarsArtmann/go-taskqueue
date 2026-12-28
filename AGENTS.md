# go-taskqueue — Agent Guide

Projects-aware task queue / worker pool for Go — see README.md.

**STATUS: v0.4.2 pushed; supersession local; concurrent agents** — re-read files,
re-run tests; uncommitted changes: read, judge, build on, never revert (size: TestAgentsDocSizeGuard)

**READER ROUTE — your lanes only**: executors → §Payload contracts +
§Conventions; review/dlqfix/status → §Conventions + §Operational contracts; gate
runners → §Commands + §Known Issues; store/queue → §Store invariants;
platform/docs → §Relation to other projects. Scan §Known Issues first;
per-package maps: doc comments.

## Commands

```bash
./scripts/ci-local.sh # pre-push gate; foreign breaks retry 45sx3
  # TRANSIENT_MAX_POLLS=0: NO retry (pinned); nix/check-ci/daemon-attribution
  # unwrapped. Battery preflight: agents-size + dead-exports --self-test +
  # module test + facade-parity + ROOT vet + quiet tree. Comparability
  # removal: zero-literal AND named-var == greps + ROOT-test
  # compile.
./scripts/root-gate.sh # root verify gate; ONE retry on known-flaky
./scripts/lint-baseline.sh --check --clean-cache # opt-in; regen ALWAYS cleans
nix build # nix run .#test; .#webui-css
./scripts/fuzz/nightly.sh
TQ_CHROME_BIN wires browser gates: axe a11y + render budget (Go) + scripts/webui-shot.sh
buildflow -s cqrs-lint --format finding # ad-hoc go-cqrs-lite usage lint (BuildFlow NOT adopted otherwise); policy: .cqrs-lint.json — locked F004/F005 owner-waived until 2027-06-01 (F003 retired 2026-12-12), line-level false positives carry inline cqrs-lint:ignore cites
```

- **Multi-module repo (ADR-0011)**: `internal/{task,journal,queue,
  executor,worker}` + `queue/{sqlite,postgres}` + `internal/journal/
  cqrs` sub-modules; `internal/{readmodel,composition,retryx,dlqbackoff}` own
  modules (S4 root; cmd/tq pins the release floor); root = app layer. `cmd/tq`
  replace-free (ADR-0017), built via `scripts/build-tq.sh` (devmod shim);
  `./...` skips nested modules; per-module gate:

```bash
for m in $(find internal task journal queue executor worker -name go.mod -printf '%h\n'|sort); do (cd "$m" && GOEXPERIMENT=jsonv2 GOWORK=off go build ./... && GOWORK=off go vet ./... && GOWORK=off go test ./... -count=1)||exit 1; done
./scripts/test-cmd-tq.sh   # cmd/tq module gate (CMD_TQ_OS=windows cross-compile)
```

**Public facades (ADR-0016):** `task/ journal/ queue/ executor/ worker/`
re-export internals via type aliases — the only external import surface;
in-repo code imports `internal/…` (driver facades retired 2026-11-23).
Facades: require (real tag) + relative replace; tests import internals, never
sibling facades; parity via `check-facade-parity.sh` BEFORE staging;
`OpenWithPool` pools CALLER-OWNED. No root go.work — replace-only
(exception: tracked `cmd/tq/go.work`, ADR-0017); a module `go`-directive bump
bumps its `go` line (`go work edit -go=<ver>`) in the same change — stale
lines fail every cmd/tq go command. Release flow: docs/release/.

Smokes (CI-safe): `scripts/smoke/` (shared scratch-repo factory
`scripts/smoke/_lib.sh`; bootstrap-install/release-gates unmigrated —
flag-only git identity is load-bearing). Utility-script regression pins:
scratch-repo e2e bar — stub external tools on PATH (`rg`, `tq`), never
pin production state (08-57 §b). Guards: check-*.sh (cite-drift, research-note-shape) + release-gates + lint-baseline;
`new-module.sh <dir> [deps…]` scaffolds go.mods.

## Architecture

Facts-first: every state change is an immutable fact in an append-only journal;
queue views, retry state and the DLQ are projections. Claim exclusivity = lease
TTL + expiry reclaim. Vocabulary: docs/DOMAIN_LANGUAGE.md.

| Package                                 | Purpose                                                                                                                                         |
| --------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------- |
| `internal/task`                         | Task record, Status, sentinels                                                                                                                  |
| `internal/journal`                      | Fact types + append-only Journal                                                                                                                |
| `internal/journal/cqrs`                 | Read-only go-cqrs-lite adapter (ADR-0014)                                                                                                       |
| `internal/queue`                        | Store contract, Filter, Queue facade, Waker                                                                                                     |
| `internal/queue/{sqlite,postgres}`      | Thin v4-adapter drivers; conform suite: `internal/queue/companion/conform`                                                                      |
| `internal/queue/{sqlitev4,postgresv4}`  | tq Store over the go-cqrs-lite queue engines                                                                                                    |
| `internal/queue/companion`              | Shared tq surfaces: reads, watermarks, scores, exclusivity                                                                                      |
| `internal/{readmodel,composition}`      | S3 projection `<db>.readmodel.db` (`--read-model` ON) + S4 root: `system.New`, `ProjectionRuntime`                                              |
| `internal/retryx`                       | Shared transient-retry file ops (Windows sharing violations)                                                                                    |
| `internal/worker`                       | Claim → heartbeat → execute loop; requeue ladder                                                                                                |
| `internal/bridge`                       | papdashboard + cqa bridges → fix tasks                                                                                                          |
| `internal/executor`                     | sh/HTTP/agent/review/status executors + registry                                                                                                |
| `internal/harvest`                      | TODO_LIST.md → tasks; drift audit; prune-stale                                                                                                  |
| `internal/budget`                       | Daily-cap + session-usage projections                                                                                                           |
| `internal/{dlqfix,review,status}`       | DLQ autopsies (`--dlq-fix`); review sweeper (`--review-autofix`); done-prompt sweeper (`--status-every`)                                        |
| `internal/dlqbackoff`                   | Own module: poisoned-repo backoff fold shared by `pool-health`, `tq dlq`, webui                                                                 |
| `internal/prioritize`                   | AI batch scorer (`--prioritize`), priority_scores cache                                                                                         |
| `internal/depsweep`                     | Dependency-upgrade sweeper `--dep-sweep`                                                                                                        |
| `internal/docsgates`                    | docs-gates bridge sweeper `--docs-gates`: FAIL gate → agent fix task (dedup `docs-gates:<repo>:<gate>`, watermark `docsgates-bridge`)           |
| `internal/watermark`                    | Durable journal cursor shared by the sweepers                                                                                                   |
| `internal/consumer`                     | Journal dispatcher, per-subscriber cursors (ADR-0009)                                                                                           |
| `internal/runactor`                     | run.Group actors, LIFO shutdown, InterruptOn                                                                                                    |
| `internal/webui`                        | Live dashboard (`tq serve`): tailer→hub→SSE (ADR-0003); bounded surfaces = DLQ window (newest 25 + "showing N of M" ledger link) + active strip |
| `internal/httpapi`+`httpauth`/`lockout` | Machine API (`tq api`): token-mandatory, nosniff, lockout, 3-strikes                                                                            |
| `internal/incident`                     | Error reports → fix tasks (ADR-0021)                                                                                                            |

### Store invariants

- **Single serialized writer**: `sqlitev4.Open` = ONE shared `*sql.DB`
  (MaxOpenConns(1), WAL, busy_timeout) ridden by engine AND companion — never
  a second write pool; never drop the `RowsAffected()` re-checks. The
  projection home elects separately: the `.fold-lock` flock every folding
  readmodel Open must win — a loser mounts read-only (no fold, no checkpoint);
  the stale zero-byte sidecar is steady state.
- **One deployment description (ADR-0022)**: `config.Deployment` is the only
  store-opening input — flags resolve via `config.FromFlags` (ONE TQ_SQLITE_SYNC
  reader), openers take the struct, pragma literals live ONLY in config; ONE
  engine per sqlite home — no second write pool or pragma copy.
- **SQLite IO policy**: steady-state handles run at the configured sync tier
  (NORMAL = checkpoint fsync, lost-tail-tolerant); migrations stay FULL. Claim
  probes use partial RUNNING-only indexes (companion.Migrate), never history;
  idle loops back off.
- **Task contexts survive pool shutdown** (bounded only by
  `--task-timeout`).
- **Facts in the same tx as state**, or it didn't happen.
- **Additive-growth contract for detail structs** (OKF v0.2 §11): a new
  journal-detail field is OPTIONAL, documents its ABSENCE meaning, and gets a
  legacy fallback read — never required nor a second writer.
- **Unix-milli timestamps**: stored times are ms-granular — never assume
  sub-ms completion order; sorts need deterministic non-time tiebreaks or
  set-wise assertions.

### Payload contracts (code owns detail)

- **`sh`**: payload is the shell line (raw / JSON string / `{"cmd":…}`).
- **`agent` worktrees** (`--worktrees`, OFF): branch `tq/<task-id>`;
  review-approve auto-merges + reaps remnants.
- **`agent`**: `AgentPayload` (repo, prompt, verify, timeout). Verify: exit 0,
  ENV-SELF-CONTAINED (verifies carry `GOEXPERIMENT=jsonv2` — agents never
  edit their own gate). Model+effort ONLY in the repo `.crushrc` managed
  block. `--task-closeout` resumes the EXACT session for its a)-g) report
  (`docs/status/tasks/<ts>_task-<id>.md`). The gate sees its run (`TQ_TASK_ID`,
  `TQ_RUN_DIR`, `TQ_BASE_REV`) and may start through `--verify-wrapper` (own
  cgroup; the baseline probe rides it too).
- **Derived outcomes**: the queue derives what a run did — commits via ONE
  `Task-Queue-ID` footer as LAST trailer (attribution above it is invisible;
  the hook rejects), files via `git diff-tree`, usage via go-crush-data — never
  a stdout self-report.
- **Verdict channel**: paid turns record via `tq verdict '<json>'` into
  `$TQ_RESULT_FILE` (file > stdout, last-wins); prompts bake the `--file` rails
  (verdict + ask — routed bash tools see only SERVER env, crush#4210; never
  drop). `-H` sans CRUSH_CLIENT_SERVER=1 is silently LOCAL.
- **channels plan** (unbuilt; contract TAG-verified v0.102.0, 2026-11-23;
  `mcp add --channel` official): `tq mcp` pushes work via
  `notifications/claude/channel`; `channel_reply` replaces the file scrape;
  docs: 2026-10-16_01-11 plan (bootstrap `channel_enabled`) +
  2026-11-23_00-32.
- **Calibration dataset**: every paid run appends ONE `CalibrationRow`
  (raw verdict-channel body + `Verify`/`Attestation` join keys + derived
  outcome counts + session usage) to `$TQ_LOG_DIR/calibration.jsonl`
  (`internal/executor/calibration.go`); best-effort — no TQ_LOG_DIR, no
  dataset. Rules tune FROM this data, not by feel. Reader `tq calibration`;
  failed attempts append verdict-less rows with the stamped class; the
  pool tick keeps a 64 MiB tail.
- **Batched harvest** (`--batch-items` 5, section-scoped; `--jev`:
  effort-sized runs, RAISE-only timeouts): items chunk to N or effort
  budget → one task (`batch:` sorted-key dedup; denied don't fork; one
  task per gate; unset `--task-timeout` scales); direct `tq enqueue`
  forbidden; prompts grant it (OUTCOME contracts: rails only, AGENTS.md
  owns rules).
- **`review`/`dlqfix`/`status`/`prioritize`/`depbump`**: verdict-gated or
  deterministic turns on the closeout-free agent clone; usage derived for ALL
  paid turns; findings commit-anchored (verbatim `anchor` or REJECTED); dead
  agent tasks mint ONE autopsy (`dlqfix:<id>`); gate-artifact death with
  shipped-proof auto-dismisses (`executor.IsGateArtifactDeath`).
  depbump gomod sync delegates on BuildFlow-covered repos (`.buildflow.yml` +
  binary present) to `buildflow -s gomod-check --fix`, else hand-rolled
  tidy/vendor; `nix-hash-fix --fix` NEVER delegated (barred until BuildFlow #88).
- **Session-close bridge**: `tq session begin/close` + `tq crush`; close
  scans `Crush-Session:` trailers → ONE review + ONE status task.
- **PapDashboard questions**: `tq ask --task <id>` parks without attempt
  burn; the AnswerPoller routes answers home. Dispatched runs route via
  `TQ_ASK_DB` (pool-injected; TQ_DB denylist-stripped; ask-only, precedence
  --db > TQ_DB > TQ_ASK_DB > ./tasks.db).
- **Idempotent enqueue**: `DedupKey` re-enqueue returns the stored task;
  COMPLETED keys refused (`ErrTaskDone`); cancelled/dead keys still
  suppress (escape: edit the item).
- **Rate limits (429)**: `executor.DetectRateLimit`; requeue WITHOUT burn
  (jittered wait, fallback 15min cap 6h); per-repo gates fast-refuse siblings;
  closeout 429 arms `closeoutPending` resume; the provider RIDES the requeue
  evidence (`RequeueEvidence.provider`, `tq tasks --parked`).
  **Network outage park** (2026-11-17): DNS/no-route deaths
  (`executor.NetworkOutageError`) requeue class `network`, no burn, ladder;
  retries RESUME the same session (failed runs write the sidecar `session:`
  trailer the ladder reads; work turns always `--verbose`).
  **Env-requeue breaker**: env requeues carry `requeue_class`; 3 consecutive
  burn an attempt + escalate (`env-streak`) — never uncap. Dirty-tree
  preflight refusals EXEMPT (`ErrDirtyTree`): ladder, NO burn.
- **Secrets redaction** (default ON): every output tail passes
  `internal/executor/redact.go`; `tq audit --journal` reports SECRET
  EVIDENCE rows. Growth: ONE `secretPatterns` entry + fake-shape sample in
  `redact_test.go` (gosec); ONE shared table test, windows-gated. Counts =
  distinct secret LOCATIONS; back-to-back zero-separator tokens merge —
  distinct counts need a non-token separator.
- **Enqueued-fact snapshots are THIN** (`{project,type}`;
  `Caps.EnqueuedSnapshot=false` pinned in conform suites).
- **Unknown keys ≠ a newer contract**: unknown detail/payload KEYS are
  ignored, but a greater payload `V` is REFUSED — a misparsed execution
  payload runs the WRONG ACTION (`payload_test.go` pins both halves).
- **Verify receipts**: each gate run records `executor.VerifyReceipt` +
  its `AttestVerify` verdict on BOTH paths; surfaced by `tq show`/`tq dlq`
  as `verify=<verdict>`.

### Operational contracts

- **SQLite migrations** in `migrate()`: schema const → pragma + ALTER
  for legacy DBs → indexes AFTER the column exists.
- **Watermarks**: checkpoint AFTER the batch's last accepted fact; a failed
  checkpoint gates forwarding; `tq watermarks show/set`; replay is seq-derived
  (idempotent).
- **Priority (ADR-0015)**: claim order = STORED priority + aging (3d/pt,
  cap 10); stored value never mutates; markers `— P[1-4]` stripped before
  the dedup hash; ONE ladder (marker > AI > keyword); probes enter
  `--priority ≥90`. **Signals, never scores**: an AI score is a SCHEDULING
  signal, never a trust tier or authority grant — trust derives only from
  verification facts (the receipt's attestation).
- **Failure-evidence surface**: `tq dlq --evidence-stage <spec>` filters the
  DLQ by the failed fact's Stage/VerifyStage/Class plus gate-env/gate-dead/
  gate-slow aliases — comma-separated, `!`-negation; `tq show` renders a
  `failure` JSON section; `tq dlq` rows + webui timeline carry an
  `evidence=` suffix (ONE matcher: `executor.MatchesEvidenceStageSet`).
- **Claim-time budget gate**: paid turns block once the daily cap/budget-cmd
  is spent — class `budget`, no burn, parked to midnight (cap) / 15m (cmd),
  outside env-streak. Claim checks run CHEAP-FIRST (budget → preflight →
  executor).
- **prune-stale**: cancels PENDING tasks whose item is `[x]` or gone;
  pools sweep at start.

## Conventions

- Table-driven tests, plain `testing`; sentinels in `internal/task/errors.go`.
- **No absolute verification phrases**: write "verified <date> by <method>"
  plus the PASS history — never "nothing here rests on a subagent summary".
- **Claims carry citations** (gate run or SHA; never a running gate);
  filter-scope claims cite file:line or a pin.
- **Two-tick convention for verify-before-filing rows**: TWO unchecked
  items (rebuild repro; file upstream) so NOT-reproducible ticks row
  one — never a fused RESOLVED-WITHOUT-FILING row.
- **Verify-window battery**: cheap HEAD gates (check-doc-refs, root
  build+vet, check-dead-sha-refs, date-named report) + one fresh delta;
  expensive gates inherit a same-HEAD report; nested-module claims
  need in-module `GOWORK=off` tests; root-parsed-file closeouts cite
  ROOT rc. Re-dispatch: `scripts/redispatch-brief.sh`
  (dry-run first; `--stamp-residue`); rc TO A FILE (no PIPESTATUS); `-v` + PASS
  COUNT for conform `-run`. **Premise-check first**: RUN a batch item's
  premise gate BEFORE planning.
  **Observe-first for pinning**: CAPTURE live output and pin what was
  observed — assertion-first pinning burned three windows.- **Gate receipts**: a report's "N ok / M fail" count is `grep -c '^ok:'`
  over a CAPTURED gate-output file — never counted in context or from a
  summary line.
- **Fleet convention — countable gate summaries are PINNED, not
  advisory**: every countable sibling gate (check-script-syntax, check-go-mods, check-dead-exports, check-guard-wiring, check-stub-shebang, check-tick-claims, gosec)
  carries `--self-test` pinning its summary format + a negative-path
  counter battery via an env hook; wired into ci-local; new gates too.
  GROWING a countable gate updates its summary pins in the SAME COMMIT
  (a gate whose output grew while its pins stayed put is a lying pin).
- **Crush PreToolUse hooks** (`scripts/hooks/`, `--self-test`):
  `tq-bash-guard` (^bash$) denies the paid-trap classes (PIPESTATUS,
  `printf %.0s`, ERE bracket `\t/\d`, unscoped `gofmt`, smokes w/o `TQ_DB=`,
  force-push, `filter-branch`, redirect→`*.go`) and advises TQ_DB/unset/
  multi-tail/chained-`&`/stale vendor/GOCACHE/GOWORK/nix/dirty-tree-gate rows;
  `tq-edit-advice`: per-path notes (templ, TODO_LIST, AGENTS size,
  CHANGELOG O14, go.mod floor, docs/status creation). Hatches in deny
  messages (force-push hatchless); smoke rule is command-position.
- docs/status reports follow the a)-g) skeleton; indexed on creation
  (`check-status-index.sh`; daemon bypasses hooks — AMEND MANEUVER for
  daemon folds); ONE index-row write point (top cluster); CHANGELOG append-only; record `tq verdict` before session end
  (report without verdict = half-closeout).
- **Dry-run-first for doc/index mutation scripts**: one-off
  AGENTS/TODO_LIST/status-index sweeps print computed rows first; the FIRST
  filter runs against a copy of the real file shape (wrong filter = free
  to print, fatal to run).
- **Harvested-row dedup is greps-with-receipts**: a "deduped" claim runs
  domain-noun greps (the finding's SUBJECT words, not the report's
  vocabulary) BOTH directions — new nouns vs live rows AND live nouns vs
  the new row — printing term + hit count; `check-todo-list.sh` WARNs
  without a receipt (57b76be6 header: 13 rows claimed, zero greps).
- **Closeout TICK-AUDIT**: before the FINAL commit of any batch, grep
  TODO_LIST.md for each verbatim batch anchor; finished rows must read
  `- [x]` — landed + unchecked = paid round-trip.
- **Tick-claims cite the tick commit**: non-report ticks cite the tick
  commit; WARN gate `check-tick-claims.sh` (non-HEAD-ancestor cites WARN — never cite an UNPUSHED sha without
  an `old→new` fork record; amending orphans it, 02-56 class).
- **O14 CHANGELOG policy**: `[Unreleased]` carries OPERATOR-VISIBLE changes
  only — repo-internal tooling and non-operator rows go in the `### Internal`
  subsection at the release section's bottom, never Added/Changed/Fixed;
  behavior changes get an explicit `(BEHAVIOR CHANGE for …)` flag
  (`scripts/check-release-docs.sh`).
- **Clock-first filenames**: run `date +%Y-%m-%d_%H-%M` BEFORE
  composing a `<ts>_<slug>` filename — a guessed timestamp lies.
- **Edit→commit→battery ordering**: stage+commit BEFORE running anything
  (daemon sweeps <60 s, footer-less, take STAGED files too); after ANY commit
  re-read `git log -1 --format='%(trailers:key=Task-Queue-ID,valueonly)'` —
  EMPTY output = an in-flight daemon sweep landed between your edits (heal
  while the unpushed window is open). Fold only while
  local-only + contiguous + exactly-mine (`scripts/commit-task.sh <id>
  <subject> <file>…`). In MULTI-STEP git surgery the tree must be CLEAN
  between steps, not "nothing left to stage" — modified-unstaged AND
  untracked files are daemon-food (mid-sequence sweeps break span
  contiguity).
- **Prompt-content changes are dedup-invisible when daemon-folded**:
  re-dispatch dedup scans footer-bearing commits only — prompt-const work
  in a footer-less chore sweep is invisible to it.
  `scripts/check-prompt-const-folds.sh` (e0b1fc4f) catches the fold AFTER
  it lands; never tick a prompt-content row off the guard alone.
- Tab-bearing insertions go through python-heredoc replace — free-text
  edit glues tabs into comments as literal `\t`.
- Pure-Go deps only (`CGO_ENABLED=0`); Go 1.26+ idioms deliberate
  (`errors.AsType[E]`, `SplitSeq`, `for range n`) — don't undo.
- Retry loops use `github.com/larsartmann/go-retry` (supervisor loops and
  persisted domain backoff exempt).
- **Executor shared seams — never hand-roll**: `decodePayload[T]`,
  `recordRunOutcome`, `executor.Excerpt`, `prepareRepo`, `payloadTimeout`;
  mirror clones gated STRICT by `check-mirror-clones.sh` (shared surface
  `internal/queue/companion`); art-dupl residuals accepted ONLY where named
  here. Templ markup cannot carry Go-comment accepts — the HTML-comment
  directive ships in page output (art-dupl#9, open); templ twins (layout
  mobile/desktop, fragments card-badge rows) intentional. `art-dupl:accept`
  suppresses only a few lines ABOVE the clone's first line. 11-13 `-t 1`
  sweep verdicts: docs/status report (canonical 9 groups accepted,
  micro-idiom tail accepted by class). Extraction triggers: a third
  doctor pending-listing check → shared helper; a third executor
  payload-validation site (review/status)
  → shared validator; a fifth QueryContext rows-scan site in
  `internal/queue/companion/reads.go` → `scanInto` helper (2026-09-30_09-15 §f11-13).
- POSIX-only suites carry `//go:build unix`; tests hermetic (nix checkPhase
  lacks host tools).
- Generated `*_templ.go` + minified `app.css` COMMITTED; after template
  edits run `templ generate` (nix shell ONLY — host templ 0.3.1123 skews
  go.mod's 0.3.1100; `check-templ-header.sh` rejects drifted headers)
  - `nix run .#webui-css` (REPO ROOT).
- Web UI uses templ-components (guard-pinned; table
  internal/webui/ADOPTION.md); REJECTED display.Eyebrow,
  KanbanBoard, errorpage, icons.Render.
- `TODO_LIST.md` machine-consumed: `- [ ]`, one per line, never tables;
  `— BLOCKED: <reason>`; items agent-executable (`check-todo-list.sh`);
  DONE-row notes collapse to ONE note + latest-report pointer.
- Docs formatting MANUAL (dprint on demand). Evidence archives:
  `scripts/archive-evidence.sh` (gated by `check-ghost-archives.sh`);
  `git check-ignore -v` BEFORE copying evidence in.

## Known Issues

- **Pool-service IO attribution lies**: cgroup `io.stat` counts
  agent-children build traffic, never the queue (its sda DB: 5 MB cumulative;
  verified 2026-11-17); `/proc/<tgid>/io` folds dying children's totals.
- **Concurrent agents commit constantly** (auto-commit daemon): re-run
  `go test ./... -race` before declaring success; never generate Go source via
  heredocs; /tmp fixtures (gated trees are daemon-food). Footer-less sweeps
  heal via `scripts/heal-daemon-sweep.sh [--repo|--from|--retitle|--fold-below] <id>`
  (unpushed only; backup on failure; `--self-test` pins rails): REFUSES
  non-contiguous spans; a PARENT-naming refusal = terminator shape — run its
  `--from`; tail-runs `check-footer-attribution.sh <id>` (rerun after ANY
  later rebuild); fallback = amend the unpushed HEAD once `git show --stat`
  proves it mine. Full DAG rebuild: `scripts/rebuild-lineage.sh <id> --mine 2,3`
  (`--self-test`). A session that grows AGENTS.md resets the size budget
  (the `agentsDocMaxBytes` twin) IN THE SAME CHANGE — a tripped agents-size
  gate is foreign-growth attribution, never a prune.
- **TestExactlyOnceUnderConcurrency is load-flaky** and
  **TestSelfManagingLoop is load-flaky** (build storms at clean parents):
  rerun before attributing; ride KNOWN_FLAKY (lib/verify-retry.sh).
- **Agent shells: TQ_DB denylist-stripped** (`TQ_ASK_DB` = ask-only) — scratch
  smokes MUST still export TQ_DB=<scratch>.
- **Session shell hazards**: no `PIPESTATUS`; bare `unset VAR` leaks to
  children (`env -u VAR`); multi-file `tail` fails; zero-repeat `printf`
  format yields empty; chained `&` backgrounds the wrong span; `kill` cannot
  signal LIVE pids (rc=2) — python3 `os.kill`. POSIX ERE: `\t` in a grep
  bracket class is a literal `t` — use `[[:space:]]`/`[[:alnum:]]`, never `\t`/`\d`.
- **vendor/ deleted 2026-11-23 — NEVER `go mod vendor`** (re-plants the
  stale-tree class); dep-bump tidy gate: `check-gomod-sync.sh`.
- **GOEXPERIMENT/GOTOOLCHAIN**: ci-local exports jsonv2; CI setup-go + go.mod
  floors + flake tarball PINNED IN LOCKSTEP (1.27.4); NEVER lower a `go`
  directive (`check-go-mods.sh`).
- **`fetch` empty ≠ URL dead** (tool mismatch) — retry `download`.
- **Host GOCACHE/GOROOT hazards**: gates run `GOCACHE=/tmp/go-build-cache`
  (host symlink → /nix/store ENOSPCs); "package X is not in std" +
  `$GOMODCACHE/toolchain@…` GOROOT = corrupt extraction (chmod -R u+w + trash).
- **golangci-lint is advisory** (~1.4k baseline, growth gated by
  `scripts/lint-baseline.sh --check`); hard gates: vet+gofmt+tests; regen only
  green after `golangci-lint cache clean`; gosec triaged via `check-gosec.sh` —
  a NEW finding is a new class needing fresh triage.
- **`tq serve`/`tq api` security**: loopback + read-only default; writes
  CSRF+lockout-guarded; non-loopback needs `--auth-token`; no new write
  endpoint without it.
- **templ + cmd/tq LSP diagnostics are false positives — never "fix" them;
  cmd/tq `GOWORK=off` build/test fails at HEAD** — trust the CLI gates
  (go.work or `scripts/test-cmd-tq.sh`).
- **erraudit**: HARD gate `scripts/check-erraudit.sh` — ruled flags live
  there (`--max` dev-build-only; CI pin v0.7.0 rejects it), run from EACH
  module root (`lint` REJECTS `--modules`/`--violations-only`). `legacy_as`
  → `errors.AsType` (done); `legacy_is` sites KEEP `errors.Is` +
  `//nolint:legacyerrors // <reason>` on the call line (gate passes
  `--no-suppress`; never run `nolint-audit --fix` — deletes honored tokens).
  `generic_return` (~197 sites/24 modules): OWNER-RULED ADOPT — gate keeps
  `--disable generic_return` until it lands. Wiring:
  gate + ci-local HARD; CI = `--self-test` only (repo PRIVATE).
  Bugs: github.com/larsartmann/erraudit.
- **VendorHash drift**: after a go.mod change run
  `nix build .#checks.x86_64-linux.vendor-hash` and copy `got:` into flake.nix.
- **New module + unpushed tag = replace in EVERY graph loader**: a fresh
  module's unpushed-tag require 404s the proxy — add the replace to root,
  every facade/internal loader, cmd/tq/go.work, AND examples/embed.
- **readmodel schema drift crash-loops the fold** (planned tables get no
  column migration; converge snapshots divergent homes aside): quarantine
  `<db>.readmodel.db*` + restart.
- **History policy**: NEVER reword/amend/rebase PUSHED commits
  (force-push denied by the bash guard).
- **Kernel ETXTBSY**: fresh-binary execve intermittently fails — exec via
  `execWithTransientRetry`.
- **templ-components sibling pins**: a pseudo-version in a dep's root go.mod
  passes local builds but kills consumer graph loads (Nix FOD) — `grep -r 00010101`
  the dep before blaming the flake/vendorHash.
- **gofmt gates are SCOPED to non-gitignored files**
  (`executor.ScopedGofmtStage`, doctor `gofmt:<repo>`; recipe in the
  tq-bash-guard deny): unscoped re-plants the vendor-gofmt death class
  (94% of DLQ) — grep the FULL verify log before attributing.
- **Flakes see only git-tracked files** — `git add` before `nix build`.

## Relation to other projects

- **go-cqrs-lite IS the platform (ADR-0019)**: adopted in
  `{sqlitev4,postgresv4}` + `companion`; `internal/journal/cqrs` PROPRIETARY,
  read-only — never extend or import below root. `internal/queue/sqlite.Open`
  backward-auto-upgrades legacy pre-flip DBs in place (snapshot
  `<db>.legacy-*.bak`, verify, restore on mismatch; absent tables
  tolerated); refuse via `TQ_NO_AUTO_UPGRADE=1`; manual replay:
  `go run ./replay` (internal/queue/sqlitev4).
- **PapDashboard bridge**: `--alert-url/--alert-api-key`; dead letters raise
  `alert.triggered`, completions resolve; `NotifyDeadPool` = direct dead-pool
  path; pool detectors add worker-death, frozen-sweepers, budget-all-day.
- **go-health-dashboard** (MIT): ADOPTED — `/health` inside the token
  gate, tq CSS, same-origin Datastar, trend/export + alert relay
  (`--alert-url`). **httputil** NOT adopted (MIT v1.5.0+; fleet verdicts
  `docs/review/libs/` 11-11: latest, cqrs wave landed, server_timing
  trial MOUNTED); go-nix-helpers flake-input.
- **docs-gates (ADOPTED 2026-11-06)**: `.docs-gates.json` + ci-local gate
  `scripts/check-docs-gates.sh` (battery `run --json`; absent binary →
  SKIP rc=0). Doctrine: audit-all SKIPPED (corpus archaeology stays
  sweep-only); annotate ON since docs-gates v0.5.0's `annotate_corpus:
  "unarchived"` knob (2026-11-23) — the unarchived corpus is judged
  under the `annotate_max` ratchet (pinned at the measured 144;
  history-locked archive strikes stay out); cadence = pileup tripwire
  (280/75d vs pbx 15/21). A new report's §f must harvest into TODO_LIST
  or carry a fresh:skip comment, else the gate trips.
- **BuildFlow**: deliberately NOT covered (no `.buildflow.yml`) —
  ci-local + flake own quality here. Ad-hoc steps only (`-s gomod-check
  --fix`; `-s nix-hash-fix --fix` barred by the #88 Known Issue).
  depsweep/depbump are orthogonal to `buildflow update` (first-party
  release DAG, not third-party bumps).
