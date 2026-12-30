# ADR-0025: Session lineage is journal state

Date: 2026-12-30 (owner ruling 2026-12-12; landed from the 2026-12-30
go-ahead on the "Crush session resume follow-ups" batch)
Status: Accepted
Depends on: ADR-0001 (facts-first), ADR-0016 (facades); evidence base:
docs/research/2026-12-13_09-53_crush-sessions-and-resume.md and
docs/status/2026-12-12_17-38_rate-limit-session-recovery-audit.md §f.

## Context

Before this ADR, which crush session an attempt ran in lived in exactly
two places, both of them fragile: the verbose stderr line the executor
parsed into the `$TQ_LOG_DIR/<task-id>.log` sidecar (a file that a
log-dir sweep, a tmpfs log dir, or a missing `TQ_LOG_DIR` erases), and —
for the owed close-out — an in-process `sync.Map` that an executor
restart forgets entirely. The 2026-12-12 rate-limit recovery audit's
core finding was that recovery correctness rested on those files: a
pool whose log dir vanished mid-window degraded every resume to a fresh
session silently — double-paid work turns, lost closeouts, the
DNS-outage session spam of 2026-11-17. The owner ruled on 2026-12-12
that the session id must be journal state ("session lineage must become
journal fact"), and the 2026-12-13 crush research proved the id exists
BEFORE the first provider call, so recording it costs nothing extra.

## Decision

The crush session id of an attempt is a field on the facts, not on the
filesystem or the heap:

1. **`task.requeued`** carries the session in `RequeueEvidence.Session`
   (additive, optional — absent when the attempt opened no session or
   the fact predates the field; legacy readers treat absence as
   "unknown"). The worker stamps it from the executor sink; the
   closeout resume marker (`resume_closeout`) rides the same evidence.
2. **`task.failed` / `task.dead-lettered`** carry the same field on
   `FailureEvidence.Session`, filled by the worker when the executor's
   own evidence names none — DLQ autopsies see lineage without a
   sidecar read.
3. **Consumers read the journal FIRST**, the sidecar second, fresh
   third: the retry ladder (`retrySession`), the owed-closeout resume
   (`loadPendingCloseout` — the in-process map is a hot cache written
   at arm time, never the source of truth), and the DLQ autopsy reader.
   A restart is a cold cache, not amnesia: every resume decision the
   process state could make, the facts can remake.
4. **Rendering is derived, never stored**: `tq show` exposes the
   lineage as a `sessions` section (and `tq show --sessions` as one
   line per hop); `tq tasks --parked` names the session each parked row
   resumes. The sidecar trailer stays authoritative over sidecar body
   prose — the journal outranks both.

The conform suite pins the store half (`TestRequeueFactCarriesSession`,
`TestRequeueFactCarriesResumeCloseout`); the executor tests pin the
ladder order and the restart-mid-window regressions (work turn and
closeout).

## Consequences

- Recovery no longer depends on log-dir files or process lifetime; the
  2026-12-12 audit's silent-downgrade class (sidecar write fails, tmpfs
  log dir, restart mid-window) is dead by construction.
- Facts grow one optional string per requeue/failure — the
  additive-growth contract (OKF v0.2 §11) covers legacy facts, which
  read back as "unknown" and fall through to the sidecar.
- The sidecar remains useful (full output forensics) but is no longer
  load-bearing for resume; log-dir sweeps can run aggressively.
- Multi-pool deployments sharing one DB inherit the lineage for free:
  any pool's worker can resume any task's session, because the facts
  are the one shared store.
- `tq show`/`tq tasks` JSON surfaces gain additive fields; the text
  surface gains one hint line per parked row.
