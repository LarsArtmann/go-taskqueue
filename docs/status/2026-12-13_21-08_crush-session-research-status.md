# Crush session research: status after the research-first ruling

**Date:** 2026-12-13 21:08 CET · **Session:** interactive owner session (no TQ task) · **HEAD at report time:** `d4fb7d2b`
**Created:** 2026-12-13 21:08 CET · interactive owner session (crush) · backlog basis: this session's own work (research note, backlog lines, routing arrows) plus the gate reds it surfaced and did not cause

**Scope line: what this report VERIFIED** (all on 2026-12-13; captures under
`~/.cache/crush-session-research/exp/`, gate receipts in `exp/status/`):

- The deliverable exists and passes its gates at `d4fb7d2b`:
  `docs/research/2026-12-13_09-53_crush-sessions-and-resume.md` (345 lines:
  38 source citations, 15 live-experiment rows, 9 lesson rows).
  `check-cite-drift.sh` on the note plus `docs/research/README.md` rc=0
  (`cite refs ok`); `check-research-note-shape.sh` rc=0; `dprint check` on
  the note rc=0.
- Live behavior: 15 experiment rows against crush v0.105.0 and v1.0.0 (the
  host binary moved from v0.105.0 to v1.0.0 during the session), each on an
  isolated config, data and cache directory with a mock provider (52 logged
  provider requests) and a private unix socket. Every row's stderr, exit
  code, wire capture and DB dump is in `exp/evidence/` (117 files).
- Source: shallow clones of both tags (`v1.0.0` at `4ffa23c9`, `v0.105.0` at
  `b4d24ca9`); every cited line was read in the clone before it entered the
  note.
- Production numbers: read-only opens (`mode=ro`) of this repo's real crush
  DB at 09:32 (12.7 s); outputs `exp/evidence/realdb-go-taskqueue.txt`,
  `realdb2-by-month.txt`, `orderties-real-db.txt`.
- Repo gates at `d4fb7d2b`, before this report landed:
  `check-docs-gates.sh` rc=0 (`10 gate(s), 9 PASS / 1 SKIP / 0 FAIL`),
  `check-todo-list.sh` rc=0, `check-dead-sha-refs.sh` rc=0
  (`2034 baselined, 0 new`), `check-status-index.sh` rc=0.
- After this report's harvest landed (about 21:40; HEAD had moved to
  `2925ccb7` through three daemon commits: the pre-flight ledger file, the
  note's date-line fix, this report): `docs-gates freshness . --land-parity`
  rc=0 (`27 recorded line(s) ... all landed verbatim`);
  `check-docs-gates.sh` rc=0 (`10 gate(s), 9 PASS / 1 SKIP / 0 FAIL`);
  `check-todo-list.sh`, `check-status-index.sh`, `check-dead-sha-refs.sh`,
  `check-cite-drift.sh` (note and research index),
  `check-research-note-shape.sh` and `dprint check` on the note: all rc=0.
- Cleanup: `pgrep -af 'mock.py 51445|exp/supervise.py|exp/server.sock'`
  prints nothing after 21:05.

**What this report did NOT verify:**

- No tq code was changed, so no Go build, test, `ci-local.sh` or
  `root-gate.sh` run backs this session. Every change is Markdown plus one
  `.gitignore` line.
- No real provider was called. What a resume costs against a fresh run
  (cached-input pricing), the TUI resume paths, Windows and multi-user file
  locking are untested (the note's "Not verified" section lists them).
- The 58 usage-limit sessions without a visible recovery: only the crush DB
  side was read; the tq journal was not queried.
- Whether the real pool process inherits `CRUSH_SPAWNED_SERVER` (only this
  interactive shell was observed).
- S2 and S3 on v0.105.0: their first-pass captures were overwritten; those
  two rows rest on v1.0.0 captures.
- Three gates are red at `d4fb7d2b` and were not repaired (§d):
  default-scope `check-cite-drift.sh` rc=1, `check-tick-claims.sh` rc=1,
  `dprint check` on four docs rc=20.
- The gates above were not re-run as one full `ci-local.sh` battery after
  the doc changes; they were run one by one. `check-tick-claims.sh` was not
  re-run after landing (it takes about ten minutes, and the new lines tick
  nothing).

## Background

- Owner instructions, in order: (1) 2026-12-12, "why is 5-hour usage-limit
  recovery so bad" plus the ruling "the session id is not a fact. <-- it
  fucking SHOULD BE"; (2) 2026-12-13, "just research how crush sessions work
  and how to resume them", research first, no ADR or P0 implementation.
- Delivered for (2): the research note. Delivered for (1) on 2026-12-13: the
  backlog rows and the routing arrows that the 2026-12-12 audit report
  lacked.
- The session was cut once for length (11:56 to 21:01) between its last
  experiment and this report.

## a) FULLY DONE

- Research note (the deliverable): what a session is (a row in
  `<data-dir>/crush.db`; the id, the user message and an empty assistant row
  are persisted BEFORE the first provider call, so every kill shape leaves a
  resumable session), the headless id channels, resume mechanics (one
  appended user message, empty or errored assistant rows dropped from the
  wire, a synthetic result for an orphaned tool call, the model sticky to
  the last attempted model), the failure wordings and exit codes, server-mode
  queueing, local-mode concurrency, 38 citations. Landed by the auto-commit
  daemon in `321d5be2` (10:32, first landing) through `d4fb7d2b` (11:56).
- The audit report's open question §g Q3 ("what happens when
  `--session <id>` is gone") answered by experiment: exit 1 with a distinct
  stderr (`Session not found: <id>.` local, `Session "<id>" not found.` thin
  client), zero provider calls, never a silent fresh run (rows S6, T3/T4).
- Production evidence, read-only: 244 usage-limit root sessions; 93 answered
  later in the same session (median 1,020 s), 93 re-run from scratch with an
  identical first prompt (92 of them in September and October), 58 with
  neither.
- Note indexed in `docs/research/README.md` (`8d289ad1`).
- Seven BLOCKED backlog rows under "Crush session resume follow-ups"
  (`67cadad6`, TODO_LIST.md:19-25) and 20 checked routing arrows in the audit
  report's §f (`081f609a`). Together they turned the docs-gates freshness
  FAIL green (9 PASS / 1 SKIP / 0 FAIL at `d4fb7d2b`).
- L1 (two local runs on one session at once) run and captured
  (`exp/evidence/l1a.err`, `l1b.err`, `after-l1.db.txt`) and explained from
  source (`internal/app/run_output.go` lines 46-61 and 121-134): local mode
  has no session guard.
- Experiment environment torn down: mock and supervisor killed at 21:04,
  zero matching processes afterwards.
- The note's date line, stale since the later experiments, corrected while
  writing this report.

## b) PARTIALLY DONE

- Evidence completeness: all 15 rows cite existing captures, but the
  v0.105.0 first-pass captures of S2 and S3 were overwritten, so those two
  rows rest on v1.0.0 captures alone. Open: a v0.105.0 re-capture (the
  binary is still in the nix store). Blocker: none. Effort: S.
- The "58 sessions" question: the crush DB half is done, the tq journal half
  is not started. Blocker: the pool journal is production data
  (`TQ_DB=/mnt/pool/services/tq/tq.db`) and was not queried without
  permission (§g 3). Effort: S.
- Backlog: the seven rows exist, all BLOCKED; six more follow-ups found
  while writing this report are added by this harvest, also BLOCKED. Nothing
  is dispatchable until the owner triages (§g 1).
- Repo gates: green for this session's files; three reds remain that this
  session did not cause (§d).
- The note's "Not verified" list stays open by design: TUI resume, Windows,
  resume cost on a real provider. Each is ROADMAP fuel after this harvest.

## c) NOT STARTED

All held back by the owner's research-first ruling; none deprioritized by me.

- Implementation: session-lost failure class; session id as a journal fact;
  model honored on resume; resume only after progress; `ExtractSessionID`
  precedence; rate-limit observability bundle.
- The ADR or design note for the fact shape (which facts carry the session
  id).
- Docs truth pass: the stale comment at `internal/executor/agent.go:868`
  ("quiet runs never expose their session id anywhere"; quiet runs write it
  to `<data-dir>/logs/crush.log`, row N1) and the glossary's
  `Session resume` row.
- Upstream crush issues (four candidates, ROADMAP after this harvest).
- Inline answer to the audit report's §g Q3 (annotating a historical file
  needs the owner's word).

## d) TOTALLY FUCKED UP

Mine:

- Mock provider and its supervisor kept running for 9 h 16 m after the last
  experiment (port 51445 bound, two processes), because the session was cut
  between the experiment and its cleanup. No data impact. Killed 21:04,
  verified by `pgrep`.
- Something on this host SIGSTOPs long-running background helpers (the mock
  was found in state `T`). Three T5 runs timed out at 120 s each and left
  cancelled rows in a scratch transcript. Root cause unknown; the
  supervisor's SIGCONT is a workaround, not a fix.
- Evidence loss: the v0.105.0 captures of S2 and S3 were overwritten by the
  v1.0.0 re-runs (same file labels). Low severity: v1.0.0 is the host
  binary and the rows say so.
- The first server-mode attempt inherited `CRUSH_SPAWNED_SERVER=1` and the
  default cache directory: the explicit server idled out after 60 s, and
  crush wrote a log directory into the real `~/.cache/crush/` (trashed;
  later runs set `XDG_CACHE_HOME`).
- The 2026-12-12 audit report was written without a harvest, so the
  docs-gates freshness gate was RED from 2026-12-12 17:38 to 2026-12-13
  11:21 (about 17 h 43 m) inside `ci-local.sh`. Fixed by the rows and
  arrows in §a.
- Process shortcut: the 20 arrows were written with a hand-rolled script,
  not the `annotate.go` writer the docs-health skill prescribes. The gate
  accepts them under its checked-arrow rule, but the canonical tool was
  skipped. A first draft of that script would also have tagged numbered
  lines outside §f; a dry-run in a scratch tree caught it before anything
  landed.
- The audit report (this session's earlier phase) is one of the four docs
  `dprint check` rejects.

Not mine, noticed, not repaired:

- `check-cite-drift.sh` at default scope: rc=1, two MISSING FILE findings at
  `TODO_LIST.md:2338` (`metaengine/v4/observability.go:22`) and
  `TODO_LIST.md:2348` (`pkg/policy/violations.go:110`), introduced by
  `bd2354fd` (2026-12-12 12:24). This reddens the pre-push gate.
- `check-tick-claims.sh`: rc=1, 54 WARN against an accepted baseline of 35;
  none of the 54 is in this session's files or in TODO_LIST.md.
- `dprint check`: rc=20 on `README.md`, `TODO_LIST.md`, the audit report and
  `docs/research/README.md`.
- `check-status-index.sh` warns: 426 live index rows against a threshold of
  400; the monthly digest ritual is due.
- `check-todo-list.sh`: 167 advisory warnings (the gate is still ok).
- Working tree at report time: `go.sum`, `cmd/tq/go.work.sum` and
  `examples/embed/go.sum` modified by another process. Left alone.
- Potential, unverified: the pool starts `crush server` with `os.Environ()`
  unfiltered (`cmd/tq/agentpool.go:1269`). An inherited
  `CRUSH_SPAWNED_SERVER=1` turns that explicit server into a 60 s idle-exit
  server (note section "Server mode differences"), defeating the 12 h
  `CRUSH_SERVER_IDLE_TIMEOUT` set on the same line. Whether the real pool
  inherits the variable was not checked.

## e) WHAT WE SHOULD IMPROVE

- Experiment hygiene: label captures with the binary version, and make
  "stop the helpers" the last step of the experiment itself. Cost here: one
  evidence loss and a 9-hour process leak.
- Harvest in the same step as writing a report. Cost here: a red pre-push
  gate for about 18 hours.
- Use the prescribed writer (`annotate.go`, `--dry-run` first) for arrows
  instead of a hand-rolled script.
- Check harvest candidates against the corpus's token boundary before
  landing: 20 ordinary words sit at the generic boundary of this corpus
  (`rows`, `gate`, `repo`, `retry`, `script`, `agent`, `internal`,
  `missing`, `dead`, `wire`, `verify`, `webui`, `readme`, `todo_list`,
  `domain_language`, `keeper`, `bullets` and three more). My first candidate
  set would have flipped 13 historical items to DRIFT; the pre-flight
  caught it and the lines were reworded. This belongs in the docs-health
  harvest guide, not in this repo's AGENTS.md (size budget).
- `.docs-gates-preflight.json` (the tool's land-parity ledger) was not
  git-ignored, and the auto-commit daemon has now committed it twice
  (once before this session, once at 21:23 as `b0f0e8fe`). This session
  added one `.gitignore` line for it and cleared the tracked copy with
  `docs-gates freshness . --clear-stamp`.
- tq's session-id scrape depends on slog wording (`Created session for
  non-interactive run session_id=`); the verbose regex at
  `internal/executor/result.go:371-372` matches `Created session` only, not
  `Continuing session`. Harmless while the ladder already knows the id on a
  resume; the success-path caller on a resumed run was not read.
- The note's date line went stale while the session ran (it said the
  experiments ended at 06:50). Corrected; a long session should re-read its
  deliverable's header before closing.

## f) Up to 50 things to get done next

19 real items, ranked by impact; the list is not padded to 50. Every item is
routed (arrow) to a living backlog line, and every backlog line is BLOCKED
on the owner's triage of this report: the owner ruled research first, and
this session was told to wait for instructions. Impact and effort are
estimates.

P0: a lost or stale session must not cost money.

1. Add the session-lost failure class: a `--session <id>` that crush rejects
   (`Session not found`, `Session "<id>" not found`, `cannot continue a`)
   falls back to a fresh run without burning an attempt. Critical · S · Bug.
   **→ routed to TODO_LIST Crush session resume follow-ups section, the "Add a session-lost failure class for crush resume" row**
2. Record the crush session id as a journal fact (owner ruling 2026-12-12).
   Critical · M · Feature.
   **→ routed to TODO_LIST Crush session resume follow-ups section, the "Record the crush session id as a journal fact" row**
3. Honor the repository's model on a resumed session (crush keeps a session
   on its last attempted model after a `.crushrc` switch, row S3).
   High · S · Bug.
   **→ routed to TODO_LIST Crush session resume follow-ups section, the "Honor the repo model on a resumed session" row**

P1: stop paying for duplicates and blind spots.

4. Resume only when the dead attempt made progress (first token seen); a
   session that never got a token resumes as a fresh run plus a duplicate
   prompt (row S2). High · M · Feature.
   **→ routed to TODO_LIST Crush session resume follow-ups section, the "Resume a parked task's session only when the dead attempt made progress" row**
5. Read the session id from `<data-dir>/logs/crush.log` when a killed run
   left no sidecar line (30-day retention, row N1); this extends the
   journal-first read chain of that row. High · S · Feature.
   **→ routed to TODO_LIST Crush session resume follow-ups section, the "Record the crush session id as a journal fact" row**
6. Contract smoke against the real `crush` binary behind `TQ_CRUSH_BIN`:
   `crush run --session <absent-uuid>` must exit 1 with the pinned wording
   and zero provider calls, so a crush wording change trips the check; this
   pins what that row matches. High · M · Quality.
   **→ routed to TODO_LIST Crush session resume follow-ups section, the "Add a session-lost failure class for crush resume" row**
7. Parse the sidecar trailer before the body in `ExtractSessionID`, and
   confirm the success-path caller on a resumed run (the verbose regex
   matches `Created session` only). Medium · S · Bug.
   **→ routed to TODO_LIST Crush session resume follow-ups section, the "`ExtractSessionID` prefers the first `session:` line of the whole body over the authoritative sidecar trailer" row**
8. Run the tq journal forensics for the 58 usage-limit sessions that show no
   recovery in the crush DB (needs §g 3). Medium · S · Documentation.
   **→ routed to TODO_LIST Crush session resume follow-ups section, the "Forensics from the tq journal for the 58 usage-limit crush sessions that show no recovery in the crush DB" row**
9. Pin the one-process-per-session invariant: local mode has no session lock
   (row L1), so add a regression test that a closeout turn never overlaps a
   work turn on one session. Medium · S · Quality.
   **→ routed to TODO_LIST Crush session resume follow-ups section, the "Pin the one-process-per-session invariant" row**
10. Check the pool's `crush server` environment for `CRUSH_SPAWNED_SERVER`
    and strip it at the spawn (`cmd/tq/agentpool.go:1269` inherits
    `os.Environ()` unfiltered). Medium · S · Bug.
    **→ routed to TODO_LIST Crush session resume follow-ups section, the "Check the environment of the pool actor that boots the shared crush server for `CRUSH_SPAWNED_SERVER`" row**

P2: make the next window visible.

11. Rate-limit observability bundle: reset-parse outcome column, per-repo
    park counts from facts, `tq calibration` filter. Medium · M · Feature.
    **→ routed to TODO_LIST Crush session resume follow-ups section, the "Rate-limit observability from the audit" row**
12. Calibration records also carry `resumed_session` and `prior_first_token`,
    so item 4 tunes from data; merged into the same row. Medium · M ·
    Feature.
    **→ routed to TODO_LIST Crush session resume follow-ups section, the "Rate-limit observability from the audit" row**
13. `tq show` and the web UI render the session lineage once item 2 lands;
    that row already names the retry trail rendering. Medium · M · Feature.
    **→ routed to TODO_LIST Crush session resume follow-ups section, the "Record the crush session id as a journal fact" row**
14. Docs truth pass: the stale comment at `internal/executor/agent.go:868`,
    the glossary's `Session resume` entry, a link to the research note.
    Medium · S · Documentation.
    **→ routed to TODO_LIST Crush session resume follow-ups section, the "Docs truth pass from the crush research" row**
15. File the upstream crush issues, each diagnosis confirmed against crush's
    source first. Medium · M · Documentation.
    **→ routed to ROADMAP Raw ideas section, the "File the upstream crush issues" row**

P3: repo health around this work.

16. Cure the two foreign cite-drift findings that redden the pre-push gate
    (TODO_LIST.md:2338 and :2348). High for the gate · S · Cleanup.
    **→ routed to TODO_LIST Crush session resume follow-ups section, the "Cure the two cite-drift findings" row**
17. Bring `dprint check` back to green for the four docs it rejects. Low ·
    S · Cleanup.
    **→ routed to TODO_LIST Crush session resume follow-ups section, the "Bring `dprint check` back to green" row**
18. Close §g Q3 of the 2026-12-12 audit report inline with the answer from
    the research note. Low · S · Documentation.
    **→ routed to TODO_LIST Crush session resume follow-ups section, the "Close §g Q3 of the 2026-12-12 rate-limit audit inline" row**
19. Decide and build the crush store prune: this repo's crush DB is 7.35 GiB
    with 1,831 sessions, no sweeper exists. Medium · M · Cleanup. The row
    waits on the owner's delete-or-archive ruling (D1).
    **→ routed to TODO_LIST IO-review follow-ups section, the "Implement the crush store prune script" row**

## g) Questions I cannot figure out myself

1. **Which backlog lines get the go-ahead, and in what order?** All 13 lines
   under "Crush session resume follow-ups" are BLOCKED on your word. My
   recommendation, if you want one: item 1 (session-lost class, about an
   hour, stops the paid re-runs on a lost session), then item 2 (the journal
   fact). I cannot know your timing, and you ruled research first.
2. **After a rate-limit park, when the repository's `.crushrc` switched
   model during the exhausted window: should a resumed session follow the
   NEW model, or should the queue go fresh?** Both are defensible. Passing
   the new model keeps the paid context but changes the model mid-session;
   going fresh honors the switch cleanly and pays the prompt again. Crush
   itself keeps the old model (row S3), so doing nothing is also a choice,
   and the wrong default in my view. This is a policy call.
3. **May the 58-session forensics run as a read-only query against the pool
   journal?** The path is `TQ_DB=/mnt/pool/services/tq/tq.db` in my
   environment. It is production data, the answer is not in the crush DB,
   and I did not touch it without your permission.

## Self-review (what I forgot / could do better / still improve)

- **Forgot:** to stop the mock and its supervisor after L1 (9 h 16 m leak);
  to version the capture labels before re-running S2 and S3; to harvest the
  audit report when it was written; to re-read the note's header after the
  later experiments extended the day.
- **Could have done better:** isolate the environment from the first server
  attempt (`CRUSH_SPAWNED_SERVER`, `XDG_CACHE_HOME`); use `annotate.go` for
  the arrows; run the pre-flight token check before composing candidate
  lines instead of after; keep one gate run per claim instead of learning
  the capture format from a failed count (the docs-gates wrapper prints one
  summary line, not `ok:` rows).
- **Still to improve:** the six findings of this report that have no code
  yet (items 5, 6, 9, 10, 11 and 14); the root cause of the SIGSTOPs; the
  three foreign gate reds (yours to assign).

## Harvest ledger (pass artifact, 2026-12-13)

Every disposition below was re-checked against the living docs on
2026-12-13 (premise re-checked 2026-12-13). Dedup receipts before landing
(`grep -c -i -F` over TODO_LIST.md / ROADMAP.md): one-process-per-session
0/0, CRUSH_SPAWNED_SERVER 0/0, dprint check 0/0, cite-drift 1/0 (a done row
about another finding), crush.log 1/0 (a done row), `agent.go:868` 0/0.

- §f 1, 2, 3, 4, 7, 8, 11: existing row (BLOCKED), TODO_LIST.md:19-25.
- §f 5, 13: merged into the journal-fact row (TODO_LIST.md:19); the row text
  is unchanged, the item text carries the extension.
- §f 6: merged into the session-lost row (TODO_LIST.md:20).
- §f 9, 10, 14, 16, 17, 18: new row (BLOCKED on owner triage), same section.
- §f 12: merged into the observability row (TODO_LIST.md:25).
- §f 15: new ROADMAP bullet under "Raw ideas" (upstream issues, four
  candidates).
- §f 19: existing row (BLOCKED on owner decision D1), TODO_LIST.md:58.
- §g 1, 2, 3: ROADMAP "Open questions (owner decisions)", three bullets.
- Not rowed, ROADMAP fuel (five bullets): resume cost on a real provider,
  TUI resume paths, Windows, a context budget for resumes, a checked-in
  experiment driver.
- Declined: a v0.105.0 re-capture of S2 and S3. Reason: v1.0.0 is the host
  binary and the S3 row records that the v0.105.0 first pass agreed. Cheap
  to revive if v0.105.0 matters again.
