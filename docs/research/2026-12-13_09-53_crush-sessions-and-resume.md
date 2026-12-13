# Crush sessions: how they work and how to resume them (headless)

**Date:** 2026-12-13 (source read and live experiments the same day: first pass
05:10-06:50 CET on v0.105.0, then the v1.0.0 re-runs, the server-mode rows and
L1 until 11:54 CET).
**Source:** `charmbracelet/crush` (<https://github.com/charmbracelet/crush>) @ `v1.0.0`
(`4ffa23c99ecc5d125c5770605bbe2999f10dd9f0`, the host binary from S4 on) and `v0.105.0`
(`b4d24ca9f82ed347d2cb09c00ccc68e078b7d928`, the host binary for S1-S3) (Go,
FSL-1.1-MIT). Code-read: shallow clones of both tags; line numbers below are v1.0.0
unless the row names v0.105.0. Plus live experiments against both binaries (table
below). Files read: `internal/session`, `internal/db` (connect, sessions, messages,
datadirlock), `internal/agent` (agent.go, settle.go, shared_models.go,
coordinator.go, hooks.go), `internal/app` (app.go, hooks.go), `internal/cmd`
(run.go, session.go, root.go, server.go), `internal/backend`, `internal/hooks`,
`internal/shell`, `internal/log`, `internal/projects`, `docs/reference/03-cli-reference.md`,
`docs/integrations/hooks/02-execution.md`, `docs/integrations/hooks/05-reference.md`,
`docs/advanced/01-sessions.md`.
**Companion notes:** `2026-10-16_03-52_crush-client-server-mode-review.md`,
`2026-11-23_00-32_crush-v0.102.0-channels-and-server-hardening.md`.
**stale_after:** 2027-03-13. crush moved v0.102.0 to v1.0.0 in three weeks; the
resume contract (CLI flags, error wordings, queue semantics) is unpinned upstream
and is likely to shift within one quarter. A past date means: re-read the cited
lines before relying on the row.

## Why crush is worth reading

Crush is the layer below tq: every agent task is one `crush run`, and the
rate-limit recovery audit (docs/status/2026-12-12_17-38_rate-limit-session-recovery-audit.md)
left one question open that only crush can answer: what exactly happens when tq
passes `--session <id>`, and what happens when that session is gone. Upstream
documents the TUI (`-s`, `-C`, ctrl+s) and says nothing about headless resume,
storage, or failure wordings. This note closes that gap from source and from live
runs, so the follow-up work (session id as a journal fact, a session-lost failure
class) builds on verified ground.

## How a crush session works

1. **Storage.** A session is one row of table `sessions` in a SQLite database at
   `<data-dir>/crush.db`; the default data dir is `.crush` under the project cwd.
   The connection is WAL with `busy_timeout` 30000 and one open connection. The
   global registry `~/.local/share/crush/projects.json` maps project path to data
   dir (`{"projects":[{"path","data_dir","last_accessed"}]}`). Sessions are scoped
   to the data dir: the same id is invisible from another cwd (live S6, T4).
2. **Identity.** crush mints the id (`uuid.New().String()`); no CLI surface accepts
   a caller-chosen id. Subagent turns get child sessions named
   `<messageID>$$<toolCallID>` with `parent_session_id` set. `CreateTitleSession`
   exists but has no caller in either version. `crush session list --json` prints
   `id` as a 16-hex XXH3 hash of the UUID plus the `uuid` itself; every
   session-accepting flag takes UUID, full hash, or an unambiguous hash prefix.
3. **Contents.** Messages (role, per-message provider and model, created/finished
   timestamps at second resolution, a parts JSON array of text, reasoning,
   tool_call, tool_result and finish parts), plus session-level title, usage
   counters, todos and compaction pointers (`summary_message_id`, plus
   `summary_cut_message_id` in v1.0.0). A compacted session resumes from its summary onward.
4. **Persistence timing.** The user message and an empty assistant row carrying
   the attempted provider and model are written BEFORE the first provider request;
   in-flight stream updates are debounced by 33 ms. Consequences, all observed:
   a run killed before its first token still leaves a resumable session; a session
   whose every attempt failed contains only user prompts on the wire (live S2); a
   cancelled attempt still pins the session to the model it tried (live S3).
5. **Ordering.** A session is reloaded with `ORDER BY created_at ASC` and no
   tie-breaker. Measured read-only on this repo's real DB (SQLite 3.54.0): 192,087
   adjacent pairs, 52.3% share a second, zero inversions of insertion order. No
   misordering observed; none is guaranteed either.
6. **Locking.** A local `crush run` opens the DB without the data-dir lock; the
   server takes an flock on `<data-dir>/crush.lock` and writes `{pid, version,
   started_at}` into it. The lock file outlives the process (flock, not file
   existence): a leftover `crush.lock` means nothing. Local runs worked while a
   server held the lock (live S2'/S3').
7. **Retention.** The only `DELETE FROM sessions` is `DeleteSession`, which also
   removes descendants, messages and file history. No sweeper exists. Real DB:
   7.35 GiB, 1,831 sessions (1,589 root, 242 child) from 2026-09-06 to today;
   docs/problems/crush-session-store-growth.md measured 6.3 GiB and 1,656
   sessions for the same store on 2026-11-17.
8. **Logging.** `<data-dir>/logs/crush.log` is a lumberjack file: 10 MB per file,
   unlimited backups, 30 days.

## How to learn a session id (headless)

| Channel                                         | When it carries the id                                                                                                                                                                                                                                                                      |
| ----------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| stderr with `--verbose`                         | Always: `INFO Created session for non-interactive run session_id=<uuid>` or the `Continuing session` twin (local and thin client). tq parses this line.                                                                                                                                     |
| `<data-dir>/logs/crush.log` without `--verbose` | Always: the same two slog lines go to the file when stderr is not a verbose sink (live N1). `--verbose` swaps the default logger to stderr only, so the file gets nothing then. The real project log holds 48 `Continuing session` lines written by v0.105.0 and older.                     |
| `SessionStart` hook (local mode)                | Fresh: `source: "startup"`. Resume: `source: "resume"`. Stdin JSON carries `session_id`, `cwd`, `source`; the env gets `CRUSH_SESSION_ID` (live H1/H2).                                                                                                                                     |
| `SessionStart` hook (server mode)               | Startup only, fired by the server (live T1). A server-routed resume fires no hook (live T2).                                                                                                                                                                                                |
| Custom tools and plugins                        | Env `CRUSH_SESSION_ID` (source-read only).                                                                                                                                                                                                                                                  |
| Post hoc                                        | `crush session list --json`, `crush session last --json` (same selection as `--continue`: newest by `updated_at`, child sessions included), `crush session show <id>`, server API `GET /v1/workspaces/{id}/sessions` (`id`, `parent_session_id`, `is_busy`, `attached_clients`), or the DB. |
| The agent's own bash tool                       | Nothing. Tool shells get `CRUSH=1`, `AGENT=crush`, `AI_AGENT=crush` and whatever the parent process exported (this session's shell showed `CRUSH_SPAWNED_SERVER=1`); no session id.                                                                                                         |

## How to resume one

```bash
crush run --verbose --cwd <same repo> --session <uuid|hash|prefix> -- "<prompt>"   # local
crush run -H unix:///path/to.sock --verbose --cwd <same repo> --session <id> -- "<prompt>"   # thin client
```

- `--session` and `--continue` are mutually exclusive. `--continue` means "most
  recently updated session": local mode runs `ORDER BY updated_at DESC LIMIT 1`
  with no parent filter, so it can land on a subagent child (live S8). Never use
  it from automation.
- Resolution order: exact UUID, then full hash, then a unique hash prefix; an
  ambiguous prefix lists the candidates and fails.
- Resume appends ONE new user message. Rows are replayed from the summary onward;
  assistant rows with no text, reasoning or tool call are dropped from the wire;
  tool results are re-attached right after the assistant message that called them;
  a tool call with no result gets a synthetic one ("tool call was interrupted and
  did not produce a result, you may retry this call if the result is still
  needed"), with `WARN Injecting synthetic tool result for orphaned tool call`.
- stdout of a resumed run holds only the new reply (live S2: `RESUMED-OK`).
- Model: sticky. The provider and model of the session's last assistant row win
  while still offered, even when that row is an error row; `--model` overrides
  (stderr `Overriding large model for non-interactive run`); otherwise the config
  default (live S3, S3').
- Retry inside crush: 3 retries at 5 s, 10 s, 20 s on 408, 409, 429, 5xx and
  transport errors, each logged as `WARN Provider request failed, retrying
  retry_delay=… status_code=…`; then `Agent stream returned error … *fantasy.RetryError`,
  exit 1, about 36 s after the first call (live S1).

### Failure modes (all exit before any provider call unless stated)

| Situation                                           | Exit                | stderr (verbatim shape)                                                                       |
| --------------------------------------------------- | ------------------- | --------------------------------------------------------------------------------------------- |
| Unknown id, local                                   | 1                   | `Session not found: <id>.`                                                                    |
| Unknown id, thin client                             | 1                   | `Session "<id>" not found.`                                                                   |
| Id lives in another cwd or data dir                 | 1                   | same two wordings (a thin client against another cwd creates a second workspace)              |
| `--session <subagent child id>`                     | 1                   | `cannot continue an agent tool session: <id>`                                                 |
| `--session <child session id>`                      | 1                   | `cannot continue a child session: <id>`                                                       |
| Ambiguous hash prefix                               | 1                   | `session ID '<prefix>' is ambiguous (N matches)` / local: a candidate list                    |
| Provider 429 after the internal retries             | 1                   | `Agent stream returned error error="retry error: too many requests: …"`                       |
| SIGTERM mid-run                                     | 143                 | `Settling a tool call that will never be answered …`; settle rows ARE persisted               |
| SIGKILL mid-run                                     | 137                 | nothing; the DB keeps a dangling tool call, repaired in memory on resume                      |
| Thin client interrupted                             | 124 under `timeout` | the client cancels the server-side run with a 5 s budget; a queued second prompt dies with it |
| Thin client whose prompt was queued, then cancelled | 1                   | `agent run was cancelled on the server before it completed`                                   |

There is no silent fresh fallback anywhere: a lost or wrong session always fails
loudly with a distinct message and zero spend.

### Server mode differences (live T1-T5)

- A prompt for a BUSY session is queued, not refused: the API shows `is_busy: true`,
  `attached_clients: 2`, `GET …/agent/sessions/{sid}/prompts/queued` returns `1`, the
  second client prints nothing and waits for the active turn (30 s observed,
  the remainder of the first run's tool call), then runs. Cancelling the active
  turn also discards queued prompts: the waiting client exits 1 with
  `agent run was cancelled on the server before it completed` and its prompt
  never enters the transcript.
- `crush server` started explicitly keeps running and keeps workspaces open, unless
  `CRUSH_SPAWNED_SERVER` is set: then it behaves like an on-demand server and
  exits after the 60 s idle timeout (`Server idle, shutting down...`). An agent
  shell inherits that variable, so a server spawned from inside an agent run dies
  after one idle minute.
- Shutdown removes the socket and leaves `crush.lock` and `<socket>.lock` behind.
- `crush usage` cannot help a rate-limit park: no provider declares a usage
  endpoint (`crush usage zai`: `provider zai declares no usage endpoint`, exit 1).

### Local mode has no session guard (live L1)

Two `crush run` processes on one session run at once: nothing queues and
nothing locks. B started while A's tool call was in flight; B's context build
saw A's open tool call and injected the synthetic "interrupted" result for it
(`WARN Injecting synthetic tool result for orphaned tool call tool_call_id=call_mock_17`),
so B's model was told A's call had failed. The stored transcript interleaves
the two turns (A user, A tool call, B user, B tool call, A result, A reply,
B result, B reply), and B's stdout ended with A's reply as well
(`RESUMED-OKRESUMED-OK`): the printer marks the replies stored at run start as
shown and, after the run, prints every stored reply the events did not
deliver, including another process's.

## Source-verified citations

| #  | Path (`<repo>@<sha>`, verified 2026-12-13)                                                                                                                               | What it actually says                                                                                                                                                                                                                     |
| -- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1  | `crush@v1.0.0 internal/config/config.go` (line 30)                                                                                                                       | `defaultDataDirectory = ".crush"`.                                                                                                                                                                                                        |
| 2  | `crush@v1.0.0 internal/db/connect.go` (lines 22-28, 150, 273)                                                                                                            | `journal_mode: WAL`, `busy_timeout: 30000`, `SetMaxOpenConns(1)`.                                                                                                                                                                         |
| 3  | `crush@v1.0.0 internal/projects/projects.go` (lines 17-33)                                                                                                               | `projects.json`; `Project{Path "path", DataDir "data_dir", LastAccessed "last_accessed"}` under `{"projects": […]}`.                                                                                                                      |
| 4  | `crush@v1.0.0 internal/session/session.go` (lines 115-117); v0.105.0 (lines 105-107); `internal/server/proto.go` (line 450); `internal/backend/session.go` (lines 16-22) | `Create` sets `ID: uuid.New().String()`. The server's create-session request carries a title only: `backend.CreateSession(ctx, id, args.Title)`.                                                                                          |
| 5  | `crush@v1.0.0 internal/session/session.go` (lines 28-33)                                                                                                                 | `HashID` is the XXH3 hash of the session UUID as hex.                                                                                                                                                                                     |
| 6  | `crush@v1.0.0 internal/session/session.go` (lines 509-524)                                                                                                               | Agent tool session ids are `messageID$$toolCallID`; `IsAgentToolSession` tests that shape.                                                                                                                                                |
| 7  | `crush@v1.0.0 internal/session/session.go` (lines 80, 143)                                                                                                               | `CreateTitleSession` is declared and defined; a tree grep finds no caller.                                                                                                                                                                |
| 8  | `crush@v1.0.0 internal/session/session.go` (lines 157-182); `internal/db/sessions.sql.go` (lines 149-160)                                                                | `Delete` lists descendants explicitly ("Sub-agent sessions point at their parent without a foreign key").                                                                                                                                 |
| 9  | `crush@v1.0.0 internal/db/sessions.sql.go` (lines 80-81)                                                                                                                 | The only `DELETE FROM sessions` in the tree.                                                                                                                                                                                              |
| 10 | `crush@v1.0.0 internal/db/messages.sql.go` (line 219)                                                                                                                    | Session messages load `ORDER BY created_at ASC`, no tie-breaker.                                                                                                                                                                          |
| 11 | `crush@v1.0.0 internal/agent/agent.go` (lines 701-713)                                                                                                                   | `createUserMessage`, then an assistant row with `Role: Assistant`, empty parts, model and provider, before the model call.                                                                                                                |
| 12 | `crush@v1.0.0 internal/message/message.go` (lines 21, 302, 358, 420)                                                                                                     | `defaultUpdateDebounce = 33 * time.Millisecond`; `Create`, `Update`, `Flush`.                                                                                                                                                             |
| 13 | `crush@v1.0.0 internal/agent/agent.go` (lines 2323-2347); v0.105.0 (lines 1896-1919)                                                                                     | Context build: drops an assistant row with no tool calls, text or reasoning ("cancelled before it returned anything"); tool results are emitted right after their assistant message.                                                      |
| 14 | `crush@v1.0.0 internal/agent/settle.go` (lines 17-23, 33-43)                                                                                                             | The synthetic tool-result strings; `toolResultsForCalls` logs "Injecting synthetic tool result for orphaned tool call".                                                                                                                   |
| 15 | `crush@v1.0.0 internal/agent/shared_models.go` (lines 155-224)                                                                                                           | `sessionSelection`, `lastReplyModel`, `modelForSession`: the last reply's model is sticky while offered.                                                                                                                                  |
| 16 | `crush@v1.0.0 internal/agent/agent.go` (lines 1255-1256); v0.105.0 (lines 1187-1188)                                                                                     | `OnRetry` logs `Provider request failed, retrying` with the delay.                                                                                                                                                                        |
| 17 | `charm.land/fantasy@v0.48.4 retry.go` (lines 113-119) and `errors.go` (lines 99-112), both identical to v0.48.3                                                          | `DefaultRetryOptions`: `MaxRetries: 3`, `InitialDelayIn: 5000ms`, `BackoffFactor: 2.0`; retryable: unexpected EOF, transport errors, a retry header, 408, 409, 429, `>= 500`.                                                             |
| 18 | `crush@v1.0.0 internal/cmd/root.go` (line 86)                                                                                                                            | `MarkFlagsMutuallyExclusive("session", "continue")`.                                                                                                                                                                                      |
| 19 | `crush@v1.0.0 internal/cmd/session.go` (lines 291-334)                                                                                                                   | `resolveSessionID`: UUID, then hash, then prefix; zero matches: `session not found: %s`; several: a candidate list.                                                                                                                       |
| 20 | `crush@v1.0.0 internal/app/hooks.go` (lines 22-59)                                                                                                                       | `CreateSession` fires SessionStart `startup`; `resolveSession` refuses agent-tool and child sessions, `session not found: %s`, `--continue` is `GetLast`, and a resumed session fires SessionStart `resume`.                              |
| 21 | `crush@v1.0.0 internal/db/sessions.sql.go` (lines 90-97); v0.105.0 (lines 87-94)                                                                                         | `GetLastSession`: `ORDER BY updated_at DESC`, no parent filter.                                                                                                                                                                           |
| 22 | `crush@v1.0.0 internal/cmd/run.go` (lines 146-148, 165-167)                                                                                                              | `--verbose` replaces the default logger with an stderr-only one.                                                                                                                                                                          |
| 23 | `crush@v1.0.0 internal/cmd/run.go` (lines 285-287); `internal/app/app.go` (lines 452-454)                                                                                | `slog.Info("Continuing session for non-interactive run", "session_id", …)` and the `Created session` twin.                                                                                                                                |
| 24 | `crush@v1.0.0 internal/cmd/run.go` (lines 795-853)                                                                                                                       | Thin client: `session not found: %s`, `cannot continue a child session: %s`, `session %q not found`; `--continue` scans for the newest `UpdatedAt`.                                                                                       |
| 25 | `crush@v1.0.0 internal/cmd/run.go` (lines 328-341, 408)                                                                                                                  | An interrupted client cancels the server-side run with a 5 s budget; `agent run was cancelled on the server before it completed`.                                                                                                         |
| 26 | `crush@v1.0.0 internal/agent/agent.go` (lines 884-896, 650-661, 3086-3089)                                                                                               | A prompt for a session with an active turn is queued; `clearQueueAndNotify` publishes a cancelled RunComplete for queued prompts "so callers waiting on those RunIDs (e.g. `crush run`) are not left hanging"; `Cancel` clears the queue. |
| 27 | `crush@v1.0.0 internal/cmd/session.go` (lines 275-280)                                                                                                                   | `sessionJSON`: `id`, `uuid`, `title`, `created`, `modified`.                                                                                                                                                                              |
| 28 | `crush@v1.0.0 internal/hooks/input.go` (lines 28-30, 88); `internal/agent/tools/custom.go` (line 313)                                                                    | Hook stdin carries `hook_event_name`, `cwd`; hooks and custom tools get `CRUSH_SESSION_ID=<id>` in the env.                                                                                                                               |
| 29 | `crush@v1.0.0 internal/shell/shell.go` (lines 46-52)                                                                                                                     | `CrushEnvMarkers`: `CRUSH=1`, `AGENT=crush`, `AI_AGENT=crush`, "set on every shell it spawns".                                                                                                                                            |
| 30 | `crush@v1.0.0 internal/cmd/root.go` (lines 548, 69, 395-396); `internal/backend/backend.go` (line 554); `internal/db/datadirlock.go` (lines 23-43)                       | Local run: `db.Connect(ctx, cfg.Options.DataDirectory)` without the lock; server: `WithDataDirLock(true)`; lock file `crush.lock` with pid, version, started_at; `CRUSH_SPAWNED_SERVER`, `CRUSH_CLIENT_SERVER`, `-H` select client mode.  |
| 31 | `crush@v1.0.0 internal/cmd/server.go` (lines 83-89); `internal/config/config.go` (line 639)                                                                              | Explicit `crush server`: `DisableIdleShutdown` and `DisableWorkspaceAutoClose` unless spawned; `server_idle_timeout` default 60.                                                                                                          |
| 32 | `crush@v1.0.0 internal/log/log.go` (lines 27-60, 101-103)                                                                                                                | File handler always attached to the default logger; lumberjack `MaxSize: 10` MB, `MaxBackups: 0`, `MaxAge: 30` days.                                                                                                                      |
| 33 | `crush@v1.0.0 internal/agent/agent.go` (lines 2416-2427)                                                                                                                 | "Read only the tail a compacted session actually sends", from `SummaryMessageID` or `SummaryCutMessageID`.                                                                                                                                |
| 34 | `crush@v1.0.0 docs/reference/03-cli-reference.md` (lines 19-20)                                                                                                          | `-C, --continue`: "Continue the most recent session"; `-s, --session <id>`: "Continue a previous session by ID".                                                                                                                          |
| 35 | `crush@v1.0.0 docs/integrations/hooks/05-reference.md` (lines 123-124)                                                                                                   | `"source": "startup"` with the comment `"startup" \| "resume" (SessionStart). Resume means --continue or --last.`                                                                                                                         |
| 36 | `crush@v1.0.0 docs/advanced/01-sessions.md` (lines 8-45)                                                                                                                 | Documents workspace sharing, `IsBusy`, `AttachedClients`; no word on headless resume, storage or failure wording.                                                                                                                         |
| 37 | `crush@v1.0.0 internal/session/session.go` (lines 223-231)                                                                                                               | `GetLast` returns `GetLastSession`: the newest session by `updated_at`, no parent filter. This is what `crush session last` prints.                                                                                                       |
| 38 | `crush@v1.0.0 internal/app/run_output.go` (lines 46-61, 121-134)                                                                                                         | In a continued session the stored replies count as printed; after the run `flush` reads the session's messages from the store and prints what the events did not deliver.                                                                 |

## Live experiments

Setup: isolated home (`CRUSH_GLOBAL_CONFIG`, `CRUSH_GLOBAL_DATA`, `XDG_STATE_HOME`,
`XDG_CACHE_HOME` under `~/.cache/crush-session-research/exp`), a minimal `crushrc`
with provider `tqtest` pointing at an OpenAI-compatible mock (`mock.py`, modes
429, text, tool_echo, tool_sleep, agent; every request body logged), workspaces
`work/` and `work2/`. Scratch and captures: `~/.cache/crush-session-research/`
(`exp/` scripts, `exp/evidence/` captures, `src/` and `src-v1.0.0/` the clones).

| Id    | Binary   | Action                                                         | Observed                                                                                                                                                                                                                                                                            |
| ----- | -------- | -------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| S1    | v0.105.0 | fresh run, mock answers 429                                    | exit 1 after 35 s; 4 provider calls; WARN retries at 5 s, 10 s, 20 s; `*fantasy.RetryError`. DB afterwards: session row, user message, assistant row `finish(error): Too Many Requests`.                                                                                            |
| S2    | v1.0.0   | resume that session, mock healthy                              | exit 0; wire = system, system-reminder, then user rows only: the same prompt twice (plus later ones), no assistant row. stdout holds only `RESUMED-OK`. Local resume fires SessionStart (`Hook completed event=SessionStart`).                                                      |
| S3    | v1.0.0   | config default m-old, session's last assistant row m-new       | without `--model`: wire `model=m-new`; with `--model tqtest/m-old`: wire `model=m-old`. First pass on v0.105.0 showed the same; its captures were overwritten by this rerun.                                                                                                        |
| S4    | v1.0.0   | SIGKILL during a tool call, then resume                        | exit 137; DB keeps the user row and the assistant tool call with no result. Resume: exit 0, `WARN Injecting synthetic tool result for orphaned tool call`, the wire carries a tool message with the "interrupted" text.                                                             |
| S5    | v1.0.0   | SIGTERM during a tool call                                     | exit 143; `WARN Settling a tool call that will never be answered … reason="Error: user cancelled assistant tool calling"`; persisted rows `finish(canceled): User canceled request` and an error tool result. A `timeout 120` kill leaves the same rows.                            |
| S6    | v1.0.0   | unknown UUID; other cwd; hash prefix                           | unknown: exit 1 `Session not found: 00000000-0000-4000-8000-000000000000.`, zero provider calls. Other cwd: exit 1 `Session not found`. Prefix `d65cbdc4`: exit 0.                                                                                                                  |
| S7    | v1.0.0   | `session list --json`, `session last --json`                   | list: array of `{id (16 hex), uuid, title, created, modified}`, newest first. last: `{meta: {…, cost, prompt_tokens, completion_tokens}, messages: […]}`.                                                                                                                           |
| S8    | v1.0.0   | `--continue` after a subagent run; then `--session <child id>` | `--continue` resumed the subagent child (`…$$call_mock_11`), exit 0. The explicit child id: exit 1 `cannot continue an agent tool session: …`.                                                                                                                                      |
| H1/H2 | v1.0.0   | SessionStart hook on fresh and resumed run                     | stdin `{"event":"SessionStart","hook_event_name":"SessionStart","session_id":"…","cwd":"…","source":"startup"}` then `"source":"resume"` for the same id; env `CRUSH_SESSION_ID` set.                                                                                               |
| N1    | v1.0.0   | quiet run (no `--verbose`)                                     | stderr empty, exit 0; project log gained `Created session for non-interactive run session_id=e30962a2-…`.                                                                                                                                                                           |
| T1    | v1.0.0   | thin client, fresh, isolated `crush server`                    | `Created session … session_id=38a779df-…`; SessionStart fired by the server. API lists the session with `is_busy`, `attached_clients`, `parent_session_id`.                                                                                                                         |
| T2    | v1.0.0   | thin client, resume                                            | `Continuing session …`; no SessionStart hook.                                                                                                                                                                                                                                       |
| T3/T4 | v1.0.0   | thin client: unknown id; other cwd                             | both exit 1 `Session "<id>" not found.`, zero provider calls; the other cwd became a second workspace.                                                                                                                                                                              |
| T5    | v1.0.0   | two thin clients on one session                                | queued (`prompts/queued` = 1); after the first turn: second ran, both exit 0, transcript in order. With the first client killed: second exit 1 `Agent run was cancelled on the server before it completed.`, its prompt never in the transcript.                                    |
| L1    | v1.0.0   | two local runs on one session at once                          | no queue, no lock: B's first provider call went out while A's tool ran; B logged `WARN Injecting synthetic tool result for orphaned tool call tool_call_id=call_mock_17` for A's open call; both exit 0; transcript interleaved; B's stdout `RESUMED-OKRESUMED-OK` (A's reply too). |
| U     | v1.0.0   | `crush usage`, `crush usage zai`                               | `No provider declares a usage endpoint.`; `provider zai declares no usage endpoint`, exit 1.                                                                                                                                                                                        |

## Production evidence (read-only, this repo's real crush DB)

`realdb.py` and `realdb2.py` open `/home/lars/projects/go-taskqueue/.crush/crush.db`
with `mode=ro` (12.7 s; outputs in `exp/evidence/realdb-*.txt`). Definition: a
"usage-limit session" is a root session with at least one assistant finish whose
reason is `error` and whose message contains `Too Many Requests`.

| Month   | Answered later in the same session | Never answered; a newer session has the identical first prompt | Neither |
| ------- | ---------------------------------- | -------------------------------------------------------------- | ------- |
| 2026-09 | 33                                 | 36                                                             | 4       |
| 2026-10 | 25                                 | 56                                                             | 8       |
| 2026-11 | 30                                 | 1                                                              | 45      |
| 2026-12 | 5                                  | 0                                                              | 1       |

- 244 usage-limit root sessions. 93 were answered later in the same session
  (delay min 43 s, median 1,020 s, max 64,066 s): resume after a 429 works at
  scale, in production.
- 93 were re-run from scratch in a newer session with the identical first prompt
  (gap min 41 s, median 1,616 s; 60 under one hour), 92 of them in September and
  October. An identical prompt is an upper bound: periodic sweepers re-enqueue
  identical prompts too.
- 58 hit the limit and show neither. That is the population the recovery audit
  asked about; what happened to them is not in the crush DB.
- 259 first prompts are carried by more than one root session (996 distinct
  prompts for 1,589 sessions): prompt text does not identify a session.

## Lesson table: what crush does, where tq stands

| # | Lesson                                                                           | crush (verified)                                                                                             | tq before                                                                                                                                                       | tq now / action                                                                                                                                                                                                                                                                     |
| - | -------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1 | The session id exists before the first provider call, in two durable stores      | DB row and `Created session … session_id=` in the project log (rows 11, 23, 32; N1)                          | parsed from verbose stderr into a log-dir sidecar trailer (`ExtractSessionID`, internal/executor/result.go:354; `retrySession`, internal/executor/agent.go:673) | **ROADMAP.** The id is recordable as a journal fact at claim time; the owner ruled it should be one. Not implemented here.                                                                                                                                                          |
| 2 | A lost session fails loudly and for free                                         | exit 1, distinct stderr, zero provider calls (S6, T3, T4; rows 19-25)                                        | no matcher for any of the wordings: a lost session is a plain failed turn that burns an attempt, and the next retry resumes the same missing id                 | **ADOPT.** Add a session-lost failure class matching `Session not found:`, `Session "<id>" not found`, `cannot continue a`; fall back to a fresh session, no burn.                                                                                                                  |
| 3 | Resuming a session that never got a token is a fresh run plus a duplicate prompt | S2: the wire carries the prompt twice and nothing else                                                       | the ladder resumes on every park (`retrySession`)                                                                                                               | **ALIGNED, with a cost.** Resume pays only when the dead attempt made progress. Worth one fact (first token seen) before deciding.                                                                                                                                                  |
| 4 | A resumed session keeps its model                                                | sticky to the last assistant row's model, even an error row (S3; row 15)                                     | `--model` is passed only when the payload names one (internal/executor/agent.go:881)                                                                            | **GAP.** If the owner switches the repo `.crushrc` model to escape an exhausted window, the resumed run ignores it and hits the same wall. Pass the configured model on resume, or go fresh.                                                                                        |
| 5 | `--continue` can land on a subagent child                                        | S8; rows 20, 21, 24                                                                                          | already avoided for the race reason (internal/executor/agent.go:869)                                                                                            | **ALIGNED.**                                                                                                                                                                                                                                                                        |
| 6 | A busy session queues the second prompt, and a cancel kills the queue            | T5; row 26. Local mode: no guard at all (L1; row 38)                                                         | per-repo exclusivity prevents two work turns on one session                                                                                                     | **ALIGNED.** Closeout turns resume the same session; they already run after the work turn. A queued closeout would wait silently, never double-run. In local mode a second run on the same session is unguarded: it interleaves the transcript and can print the other run's reply. |
| 7 | Every kill shape leaves a resumable session                                      | rows persisted before the provider call; SIGTERM settles, SIGKILL dangles and is repaired on resume (S4, S5) | the ladder resumes after parks and burned retries                                                                                                               | **ALIGNED.**                                                                                                                                                                                                                                                                        |
| 8 | No quota endpoint for zai                                                        | `crush usage zai` exits 1 (U)                                                                                | reset time parsed from the provider message                                                                                                                     | **ALIGNED.** Nothing better exists in v1.0.0.                                                                                                                                                                                                                                       |
| 9 | An agent shell inherits `CRUSH_SPAWNED_SERVER=1`                                 | an explicit `crush server` started there idles out after 60 s (row 31)                                       | the keeper boots the server from the pool process, not from an agent shell                                                                                      | **ALIGNED.** Relevant only if a run ever spawns its own server.                                                                                                                                                                                                                     |

tq-side observations not acted on:

- `ExtractSessionID` tries the line-anchored `session: <id>` pattern over the
  whole body first and the `Created session` line second (internal/executor/result.go:355).
  An agent output line that starts with `session:` would outrank the authoritative
  sidecar trailer appended after it.
- The comment at internal/executor/agent.go:868 says quiet runs "never expose
  their session id anywhere". On stderr that holds; the project log has it (N1).

Tracked: TODO_LIST.md section "Crush session resume follow-ups" carries seven
rows, every one BLOCKED on the owner's go-ahead (the 2026-12-12 ruling was
research first). The audit report's 20 open §f items are routed to those rows.

## Rejected / not applicable

- **Choose the session id.** Not possible through the CLI; the server API also
  mints it. tq cannot pre-assign a task id as session id.
- **Fork or export a session.** No subcommand exists (`list`, `last`, `show`,
  `rename`, `delete`).
- **Resume across repos or data dirs.** Refused as not found by design.
- **Ask the provider when the window resets.** No usage endpoint for zai.
- **Trust prompt text to find a session.** 259 prompts live in more than one
  root session in the real DB.
- **`--continue` in automation.** Unsafe (S8).

## Not verified

- Whether the 58 "neither" sessions were parked, burned, or retried under a
  changed prompt: the crush DB cannot say; it needs the tq journal.
- TUI resume (ctrl+s, `crush -s`) was not exercised; only read.
- Custom-tool and plugin delivery of `CRUSH_SESSION_ID` is source-read only.
- Prompt-caching cost of a resume: not measured.
- The first-pass S2/S3 captures on v0.105.0 were overwritten; v1.0.0 carries the
  kept evidence. `shared_models.go` (the stickiness rule) is byte-identical in
  both tags; `settle.go` differs in 24 lines, but the cited synthetic-result
  strings sit at the same lines in both.

## Verification trail

- **Acquisition.** `git clone --depth 1 --branch v0.105.0` and `--branch v1.0.0`
  of `git@github.com:charmbracelet/crush.git` into
  `~/.cache/crush-session-research/src` and `src-v1.0.0` (2026-12-13). fantasy
  retry defaults read from the host module cache
  (`/mnt/buildcache/go-mod/charm.land/fantasy@v0.48.4`), diffed against v0.48.3:
  `retry.go` and `errors.go` identical.
- **Live runs.** Host binaries `/nix/store/…-crush-0.105.0` (S1-S3) and
  `/nix/store/…-crush-1.0.0` (S4 onward; the host was upgraded mid-session).
  Every capture named in the experiments table is under
  `~/.cache/crush-session-research/exp/evidence/` (`*.err`, `*.rc`, `*.wire.txt`,
  `*.db.txt`, `realdb-*.txt`, `orderties-real-db.txt`, `quiet-run-project-log.jsonl`).
- **Production reads.** `realdb.py`, `realdb2.py`, `orderties.py` opened the real
  DB with `mode=ro` and `PRAGMA query_only=1`; nothing was written outside
  `~/.cache/crush-session-research/`. One stray log directory that the first
  server attempt wrote under `~/.cache/crush/` (cache dir not yet isolated) was
  trashed after the run.
- **Cite-then-verify.** Every upstream row above was re-read in the v1.0.0 clone
  on 2026-12-13 with `grep -n` before writing; three numbers from memory were
  wrong and are corrected here: the resolver lives in `internal/cmd/session.go`
  (not `root.go`), `HashID` is XXH3 (not sha256), and the data-dir lock lives in
  `internal/db/` (not `internal/cmd/`).
- tq-side claims verified against the working tree the same window:
  internal/executor/result.go:350, internal/executor/result.go:371,
  internal/executor/agent.go:673, internal/executor/agent.go:703,
  internal/executor/agent.go:875, internal/executor/agent.go:886; no matcher for
  crush's not-found wordings exists (`grep -rn -i 'session not found|cannot continue'`
  over `internal` and `cmd`: zero hits).
- Gates run on this note: `./scripts/check-cite-drift.sh docs/research/2026-12-13_09-53_crush-sessions-and-resume.md`
  and `./scripts/check-research-note-shape.sh` (results in the session report).
