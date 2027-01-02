# Rate-Limit Session Recovery Audit — owner question + ruling

**Date:** 2026-12-12 17:38 CET · **Session:** interactive owner session (no TQ task) · **HEAD at report time:** `723f0896`

**Scope line — what this report VERIFIED:** every code claim below was
verified 2026-12-12 by grep + file read at HEAD `723f0896`
(`internal/executor/ratelimit.go`, `internal/executor/agent.go`,
`internal/worker/worker.go`, `internal/queue/queue.go`, testdata incident
fixture). What it did NOT verify: no runtime reproduction of a 429 park,
no journal forensics of the actual 2026-12-07 18:04 window (no DB was
named; owner directed no unrelated research), no tests executed (zero
code touched — read-only session), and production behavior claims
(`tq tasks --parked` rendering, pool-health lanes) are doc-cited from
AGENTS.md/DOMAIN_LANGUAGE.md, not code-verified this session.

**Owner ruling received mid-session (2026-12-12, verbatim):**

> "The session id is not a fact. <-- it fucking SHOULD BE!?!?!!!!"

That ruling converts this audit's central finding from observation into
mandated work: session lineage must become journal state. It is §f item
1 and the subject of §g question 3's ADR.

## Background

Owner asked why go-taskqueue recovers badly from
`Usage limit reached for 5 hour. Your limit will reset at 2026-12-07 18:04:09`
(Z.ai exhaustion shape). The park mechanics themselves are sound and
tested: `DetectRateLimit` parses the reset instant (+30s grace, capped
6h, 15min default when unparseable — `ratelimit.go:65-107,142-174`),
the worker requeues with no attempt burn and a jittered `not_before`
(`worker.go:912-951`), and the idle poll cap (2s) means a matured park
is re-claimed within seconds of the reset. The problem is not the park.
It is what the re-claim finds — or doesn't.

## Root cause (verified at HEAD)

Recovery state lives in THREE stores with wildly different lifetimes,
and a 5-hour window is exactly the span in which the two ephemeral ones
die while the durable one survives:

1. **The session id is not a fact (owner-ruled defect).**
   `RequeueEvidence` carries reason/retry_in/resume_closeout/class/
   provider — no session (`queue.go:430-436`). The only session link is
   the `session:` trailer appended to `$TQ_LOG_DIR/<task-id>.log`,
   written best-effort with errors swallowed (`agent.go:703-718`). Any
   log-dir loss (cleanup, reboot of tmpfs, a second pool process with a
   different `TQ_LOG_DIR`) or one failed write silently downgrades the
   re-claim to a FRESH session: the paid work turn re-runs from scratch
   at full price. The facts-first doctrine has exactly one exception,
   at the worst possible place.
2. **Closeout resume is process memory.** `closeoutPending` is a
   `sync.Map` (`agent.go:178-182`); the code comment admits "an executor
   restart forgets it — the fallback is the old full re-run"
   (`agent.go:800-805`). A close-out 429 during a 5h window almost
   guarantees a restart (deploy/reboot/keeper), so the owed close-out
   becomes a duplicate paid work turn.
3. **The per-repo rate-limit gate is process memory**
   (`rateLimitUntil` + `rateLimitGates`, `agent.go:160-176`). After a
   restart every parked task re-probes with a full crush spawn —
   including crush's own 5s/10s/20s internal retry ladder before the
   429 surfaces (testdata/ratelimit_incident_000001a08edf.txt) — then
   re-parks. Converges, expensively.
4. **The `attempts > 1` session cutoff cannot distinguish burn+park
   from burn+burn** (`agent.go:673-675`). One earlier burned failure,
   then a 429 park: the re-claim sees attempts=2 and mints a fresh
   session even though the park burned nothing and the session was
   healthy — contradicting the glossary's own rule that attempts count
   BURNED failures only.

Secondary: detection is regex-over-stdout after crush's internal ladder
dies, so output-shape drift downgrades 429s to plain failures that DO
burn attempts and dead-letter (`ratelimit.go:91-107`); the reset
timestamp parses as host-local wall clock with no zone
(`ratelimit.go:151`), so a provider reporting another TZ parks off by
the offset.

## a) FULLY DONE

- Root-cause audit of the 5-hour usage-limit recovery path, delivered
  in chat with file:line citations for all four structural causes plus
  two secondary risks. Verified 2026-12-12 by grep/read at `723f0896`.
- Confirmed what is NOT broken (park math, no-burn contract, jitter,
  idle-poll recovery latency ≤2s after reset) so the fix does not
  rewrite working machinery.
- Owner ruling received and recorded (header of this report); fix
  direction identified (§f 1-13).

## b) PARTIALLY DONE

- The durable-fix direction: one chat sentence ("ride the session id on
  the requeue fact — one journal field per the additive-growth
  contract"). No ADR, no design doc, no field shape agreed, no code.
- Self-critique captured: see §d confession about the
  `session.opened`/`session.closed` precedent I failed to check while
  answering.

## c) NOT STARTED

Everything downstream of the diagnosis:

- Session lineage as journal fact (owner-ruled, §f 1-10).
- Durable closeout resume across restarts (§f 11-13).
- Fact-derived per-repo rate-limit gate (§f 14-16).
- Park-aware session ladder (§f 17-19).
- Provider-TZ handling, detection-drift guards, calibration columns
  (§f 20-25).
- Observability, tests, docs, ops checks, harvest (§f 26-50).

## d) TOTALLY FUCKED UP

- Nothing in the repo: the session touched zero files before this
  report. No code, no tests, no docs — nothing to have broken.
- Confession (the audit's own blind spot): the glossary ALREADY has a
  session-fact precedent — `session.opened`/`session.closed`
  observations for interactive sessions (`tq session begin/close`,
  DOMAIN_LANGUAGE.md Session bridge row). My claim "the session id is
  not a fact" was true for POOL runs but I answered without checking
  whether the existing session-fact family could simply be extended,
  which is the likeliest shape of the fix. The owner's ruling arrived
  before the codebase could teach me this.
- Honest unknown (not fucked up, but unresolved): WHICH failure mode
  actually bit in production around 2026-12-07 — fresh-session re-runs
  (cost), re-probe storms (delay), or plain stalls — is unverified.
  The journal would answer it (§g question 1).

## e) WHAT WE SHOULD IMPROVE

1. **Make session lineage a fact** (owner ruling). Recovery must be a
   projection over the journal like every other view, never a sidecar
   read. The additive-growth contract (OKF v0.2 §11) already defines
   the mechanics: optional field, documented absence meaning, legacy
   fallback read.
2. **Persist closeout intent** on the requeue evidence — `ResumeCloseout`
   already rides the fact; the owed session + prompt state should ride
   with it so restarts resume at closeout instead of re-running.
3. **Derive the gate from facts, not memory** — the rate-limit park
   facts are already journaled; arming at claim time from the journal
   makes the gate survive restarts and work across multiple pools.
4. **Fix the session ladder's blind spot** — parks must not advance the
   fresh-session cutoff; the ladder should distinguish burned retries
   from parks explicitly (the data to do so lands with §e.1).
5. **Harden detection** — pin the live provider shapes (golden tests
   from testdata), record parse outcomes in calibration rows, and stop
   trusting host-local wall clocks for provider resets.
6. **Forensics before tuning** — read the real journal for the
   2026-12-07 window so the fix targets the failure mode that actually
   occurred, not the plausible one.

## f) 50 things to get done next

P0 — session lineage as a fact (owner-ruled):

1. Add `session` (lineage session id) to `RequeueEvidence`
   (additive-growth: optional, documented absence, legacy fallback).
2. Executor passes the pinned/extracted session into the worker's
   rate-limit requeue (and network/question/crush-server parks — same
   evidence struct).
   **→ routed to TODO_LIST Crush session resume follow-ups section, the "Record the crush session id as a journal fact" row**
3. `retrySession` reads the journal first (latest requeue evidence for
   the task), sidecar second, none → fresh.
   **→ routed to TODO_LIST Crush session resume follow-ups section, the "Record the crush session id as a journal fact" row**
4. Mirror the field onto `task.dead-lettered` evidence so DLQ autopsies
   see lineage.
5. Conform-suite pin for the new evidence field (pattern:
   `Caps.EnqueuedSnapshot=false`).
6. Regression: sidecar write fails / log dir absent → session still
   recovers via journal (kills the silent-downgrade class).
   **→ routed to TODO_LIST Crush session resume follow-ups section, the "Record the crush session id as a journal fact" row**
7. Regression: pool restart mid-window → re-claim resumes the session.
   **→ routed to TODO_LIST Crush session resume follow-ups section, the "Record the crush session id as a journal fact" row**
8. `tq show` retry trail renders the session lineage per hop.
   **→ routed to TODO_LIST Crush session resume follow-ups section, the "Record the crush session id as a journal fact" row**
9. `tq tasks --parked` shows the resume session per parked row.
   **→ routed to TODO_LIST Crush session resume follow-ups section, the "Record the crush session id as a journal fact" row**
10. ADR: "session lineage is journal state" (cross-link glossary
    Session resume row + owner ruling 2026-12-12 verbatim).

Closeout durability:

11. Extend requeue evidence with the owed closeout's session so
    `resumePendingCloseout` reads it from facts, not `sync.Map`.
    **→ routed to TODO_LIST Crush session resume follow-ups section, the "Record the crush session id as a journal fact" row**
12. Keep the in-process map as a hot cache only (write-through from
    facts); restart = cold cache, no behavior change.
    **→ routed to TODO_LIST Crush session resume follow-ups section, the "Record the crush session id as a journal fact" row**
13. Test: closeout 429 → restart → re-claim resumes the close-out turn,
    never the work turn.
    **→ routed to TODO_LIST Crush session resume follow-ups section, the "Record the crush session id as a journal fact" row**

Fact-derived gate:

14. Arm the per-repo gate at claim time from the newest
    `class=rate-limit` requeue fact per repo (cheap-first order
    preserved: budget → gate → preflight → executor).
15. Delete/retire the in-process `rateLimitGates` as the source of
    truth (keep as cache); multi-pool deployments stop double-probing.
16. Pin: gate fast-refuse still logs `RequeueClassRateLimitGate` with
    zero spawns.

Session ladder:

17. Re-derive the fresh-session cutoff from BURNED counts only:
    parks (any no-burn class) must not advance it — write the
    observe-first regression test BEFORE the change (convention:
    capture live behavior, then pin).
18. Payload-pinned session stays the belt-and-braces override; document
    precedence in DOMAIN_LANGUAGE.md Session resume row.
19. Decide and pin: second BURNED retry after parks goes fresh (existing
    intent) — add the table-driven test that was never written.
    **→ routed to TODO_LIST Crush session resume follow-ups section, the "Resume a parked task's session only when the dead attempt made progress" row**

Detection & parsing:

20. Golden tests for every live provider shape (Z.ai WARN line,
    synthetic.new insufficient_quota, JSON reset_at) from testdata +
    the 2026-12-07 verbatim string.
21. Fuzz corpus growth from real incidents (FuzzDetectRateLimit seeds).
22. Calibration rows: add reset-parse outcome column
    (parsed/unparsed/capped) so wait-cap rules tune from data.
    **→ routed to TODO_LIST Crush session resume follow-ups section, the "Rate-limit observability from the audit" row**
23. Provider-TZ: verify what TZ Z.ai's reset string is actually in
    (agent-host-local is today's assumption) and pin it in a test;
    consider parsing with the provider's zone when discoverable.
24. Document/pin the >6h cap probe-then-repark behavior; evaluate
    raising the cap for known 5h-window providers.
25. Stampede test: N-hundred parked tasks re-entering at reset ± jitter
    (±5% cap ±1min) — prove no lockstep reclaim.

Observability:

26. pool-health lane: rate-limit parks per repo per window (counts from
    facts once #1 lands).
    **→ routed to TODO_LIST Crush session resume follow-ups section, the "Rate-limit observability from the audit" row**
27. `tq show` failure section: class + reset instant + lineage session.
28. `tq calibration` filter by `requeue_class=rate-limit`.
    **→ routed to TODO_LIST Crush session resume follow-ups section, the "Rate-limit observability from the audit" row**
29. Alert relay: repo parked > N hours emits a detector event (existing
    dead-pool path).
30. Dashboard: parked strip shows "until <reset instant>" not raw
    `not_before`.

Tests (beyond the regressions above):

31. Table-driven: attempts=1 burn + park → resume (not fresh).
    **→ routed to TODO_LIST Crush session resume follow-ups section, the "Resume a parked task's session only when the dead attempt made progress" row**
32. Table-driven: attempts=2 burns → fresh (pin current intent).
    **→ routed to TODO_LIST Crush session resume follow-ups section, the "Resume a parked task's session only when the dead attempt made progress" row**
33. Windows-gated redaction test stays green for sidecars with session
    trailers.
    **→ routed to TODO_LIST Crush session resume follow-ups section, the "prefers the first `session:` line of the whole body" row**
34. Test fast-refuse siblings carry `Provider` tag when the output
    carried one (16-00 f35 path).
35. Restart-amnesia suite: one test per in-process state (gate,
    closeout, session) proving the fact-derived equivalent.

Docs:

36. DOMAIN_LANGUAGE.md: Session resume row — lineage is a fact; add
    "Session lineage" if coined as its own term.
37. AGENTS.md payload-contracts: update the session-resume bullet
    (journal-first, sidecar fallback).
38. README operator note: what survives a pool restart mid-window.
    **→ routed to TODO_LIST Crush session resume follow-ups section, the "Record the crush session id as a journal fact" row**
39. platform-divergence-ledger entry if the evidence-field shape
    diverges from go-cqrs-lite conventions.
40. CHANGELOG `[Unreleased]` operator row (BEHAVIOR CHANGE: recovery no
    longer depends on log-dir files).

Ops / forensics:

41. Inspect the live journal for the 2026-12-07 13:04→18:04 window:
    count rate-limit parks vs fresh-session completions (answers §g1).
42. Verify the pool host's `$TQ_LOG_DIR` is not tmpfs; if it is, move
    it to a persistent path (still keep #1 as the real fix).
43. Check for multi-pool deployments sharing one DB (gate derivation
    changes their behavior — better, but confirm).
44. Watermark sanity: sweepers consumed the park facts of the incident
    window (replay idempotence spot-check).

Follow-through ritual:

45. docs-health HARVEST: route §f into TODO_LIST.md (P0 items) /
    ROADMAP.md (brainstorm tail) — required after this report lands.
46. Facade parity aliases for any new export; erraudit + lint battery
    per module after implementation.
    **→ routed to TODO_LIST Crush session resume follow-ups section, the "Record the crush session id as a journal fact" row**
47. Decide fact shape formally in the ADR: evidence field (my
    recommendation) vs extending the `session.*` fact family — the
    glossary's interactive-session precedent suggests the latter is
    already half-built.
48. Re-run ci-local + conform suites; tick rows with commit cites.
    **→ routed to TODO_LIST Crush session resume follow-ups section, the "Record the crush session id as a journal fact" row**
49. Record the ruling's implementation date in the ADR decision block
    (ruling → shipped linkage).
    **→ routed to TODO_LIST Crush session resume follow-ups section, the "Record the crush session id as a journal fact" row**
50. Closeout tick-audit: grep this report's §f anchors before the final
    commit of the implementing batch (convention: landed + unchecked =
    paid round-trip).

Items 1-13 are the P0 spine (one additive field + its readers);
14-50 are hardening, tests, docs, and ops — most are ROADMAP fuel
until the spine lands.

## g) Questions I cannot figure out myself

1. **Which live DB/journal holds the 2026-12-07 window?** I want to
   count what actually happened (parks that resumed with a fresh
   session vs re-probe storms vs stalls vs dead letters) before writing
   the ADR, so the fix targets the observed failure mode. Name the DB
   (or host/pool) and I will run the forensics as the ADR's evidence
   section.
2. **Is one-pool-per-machine still the deployment norm?** The in-process
   gate and closeout map are justified by that assumption
   (`agent.go:160-167`). If pools now share a DB across processes or
   hosts, fact-derived gates/closeout (§f 11-16) become correctness
   fixes, not just durability polish — which changes the ADR's urgency.
   ~~3. **Desired contract when a resumed `--session <id>` points at a
   session crush no longer has** (server restarted, workspace/session
   reaped across the 5h window): silently fall back to a fresh session,
   or surface a distinct "session lost" outcome class so the journal
   can distinguish "context lost, work re-run" from "context kept"?
   This determines whether the resume path needs a crush-side probe or
   can trust `--session` blindly.~~ — RESOLVED 2027-01-01: answered by the
   research note's failure-wording table
   ([2026-12-13_09-53_crush-sessions-and-resume.md](../research/2026-12-13_09-53_crush-sessions-and-resume.md),
   "Failure modes (all exit before any provider call unless stated)",
   live S6/T3/T4 on v1.0.0): an absent `--session <id>` exits 1 with a
   distinct stderr and ZERO provider calls — `Session not found: <id>.`
   local, `Session "<id>" not found.` thin client, `cannot continue an
   agent tool session:` / `cannot continue a child session:` for
   subagent/child ids — and crush has no silent fresh fallback anywhere
   ("a lost or wrong session always fails loudly with a distinct message
   and zero spend"), so the resume path needs no crush-side probe. The
   ruling went with the distinct class, not a silent fallback:
   `internal/executor/sessionlost.go` matches these wordings on the
   exit-1 zero-provider-call path and falls back to a fresh session
   without burning an attempt (research lesson 2, verdict ADOPT;
   session-lost class shipped 2026-12-31).

## Self-review (what I forgot / could do better)

- **Forgot:** the `session.opened`/`session.closed` precedent (see §d
  confession). The fix may be an extension of an existing fact family,
  not a new field on requeue evidence alone — §f 47 defers the shape to
  the ADR because of it.
- **Could have done better:** grounded the diagnosis empirically (one
  journal query) instead of answering purely from code; ran the
  existing ratelimit/worker tests to confirm the green baseline even in
  a read-only session.
- **Still to improve:** convert this audit into ADR + P0 implementation
  the moment §g answers arrive; the diagnosis is complete but the code
  still loses paid context on every restart-within-a-window today.
