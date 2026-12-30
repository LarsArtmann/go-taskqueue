// Command tq is the CLI for go-taskqueue: enqueue work, run workers, inspect
// the queue, and replay the journal.
package main

import (
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"path"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/larsartmann/go-cqrs-lite/system/v4"
	"github.com/larsartmann/go-taskqueue/internal/bridge/cqa"
	"github.com/larsartmann/go-taskqueue/internal/bridge/papdashboard"
	"github.com/larsartmann/go-taskqueue/internal/budget"
	"github.com/larsartmann/go-taskqueue/internal/composition"
	"github.com/larsartmann/go-taskqueue/internal/config"
	"github.com/larsartmann/go-taskqueue/internal/depsweep"
	"github.com/larsartmann/go-taskqueue/internal/dlqbackoff"
	"github.com/larsartmann/go-taskqueue/internal/dlqfix"
	"github.com/larsartmann/go-taskqueue/internal/docsgates"
	"github.com/larsartmann/go-taskqueue/internal/executor"
	"github.com/larsartmann/go-taskqueue/internal/harvest"
	"github.com/larsartmann/go-taskqueue/internal/httpapi"
	"github.com/larsartmann/go-taskqueue/internal/incident"
	"github.com/larsartmann/go-taskqueue/internal/journal"
	"github.com/larsartmann/go-taskqueue/internal/journal/cqrs"
	"github.com/larsartmann/go-taskqueue/internal/lockout"
	"github.com/larsartmann/go-taskqueue/internal/prioritize"
	"github.com/larsartmann/go-taskqueue/internal/queue"
	"github.com/larsartmann/go-taskqueue/internal/queue/sqlite"
	"github.com/larsartmann/go-taskqueue/internal/readmodel"
	"github.com/larsartmann/go-taskqueue/internal/review"
	"github.com/larsartmann/go-taskqueue/internal/runactor"
	"github.com/larsartmann/go-taskqueue/internal/session"
	"github.com/larsartmann/go-taskqueue/internal/status"
	"github.com/larsartmann/go-taskqueue/internal/task"
	"github.com/larsartmann/go-taskqueue/internal/webui"
	"github.com/larsartmann/go-taskqueue/internal/worker"
)

const usage = `tq — projects-aware task work queue

Usage:
  tq enqueue --type TYPE [--project P] [--payload JSON] [--deps id,...] [--priority N]
            [--max-attempts N] [--delay DUR] [--db PATH]
  tq worker [--concurrency N] [--agents [--yolo] [--reresolve-verify] [--verify-wrapper CMD]]
           [--db PATH] [--store PATH|DSN] [--poll DUR] [--lease DUR]
           [--task-timeout DUR] [--alert-url URL [--alert-api-key K]]
  tq harvest --projects-dir DIR [--repos a,b] [--max-per-tick N] [--allow-dirty]
            [--prune-stale] [--dry-run] [--db PATH]
  tq bootstrap [repos...] [--agents N] [--model M] [--reasoning R] [--verify n=cmd]
              [--install | --once | --dry-run] [--daily-budget N] [--db PATH] [--mcp]
             (one command from zero to a running agent pool: ensures .crushrc
              autonomy + .tq-verify, commits them, previews the harvest,
              then runs agent-pool — or installs the systemd unit)
  tq agent-pool --projects-dir DIR [--repos a,b] [--interval DUR] [--concurrency N]
               [--yolo] [--reresolve-verify] [--verify-wrapper CMD] [--max-per-tick N] [--task-timeout DUR]
               [--cqa-url URL [--cqa-owner ID] [--cqa-token T]] [--db PATH] [--store PATH|DSN]
  tq stats [--project P] [--status S] [--daily-budget N] [--read-model] [--since DUR] [--db PATH] [--json]   (--read-model is the default; --read-model=false reads the store; --since adds the windowed session-volume band)
  tq tasks [--project P] [--status S] [--type T] [--since DUR] [--limit N] [--count] [--json] [--db PATH]
  tq audit --projects-dir DIR [--repos a,b] [--todo-file F] [--type T]
          [--max-attempts N] [--dry-run] [--json] [--db PATH]
  tq doctor [--json] [--hygiene] [--daily-budget N] [--repos a,b] [--service-unit UNIT] [--db PATH]
  tq pool-health [--since DUR] [--json] [--db PATH]   (per-repo liveness from the journal: outcome counts, skip streaks, harvest recency; advisory, exit 0)
  tq top [--interval DUR] [--once] [--json] [--db PATH]
  tq show TASK_ID [--db PATH]   (a unique ID prefix works)
  tq dlq [--db PATH] [--rescue TASK_ID [--max-attempts N]] [--dismiss TASK_ID [--reason WHY]]
tq cancel TASK_ID [--force] [--reason WHY] [--db PATH]   (--force: cooperative cancel of a running task)
  tq facts [--db PATH] [--after SEQ] [--type T,T] [--cqrs]
  tq tail [-f] [--db PATH] [--after SEQ]
  tq watermarks show [--db PATH]   (journal consumer cursors)
  tq watermarks set CONSUMER SEQ [--db PATH]   (rewind = safe replay)
  tq incidents [--json] [--db PATH]   (folded error incidents: occurrences, status, fix tasks)
  tq crush [--bin BIN] [--repo DIR] [--project P] [--summary TEXT]
           [--allow-dirty] [--db PATH] [--id ID] -- <crush args...>
                  (wrap a crush session: on exit — clean or crashed — runs
                  the replay-safe session close; the session id comes from
                  $CRUSH_SESSION_ID or the child's output)
  tq session begin --id ID [--repo DIR] [--project P] [--db PATH]
                  (record an interactive session's opening; default id $CRUSH_SESSION_ID)
  tq session close --id ID [--repo DIR] [--project P] [--summary TEXT]
                  [--allow-dirty] [--dry-run] [--db PATH]   (attribute the
                  session's Crush-Session-footer commits; enqueues one review
                  + one status task over them — the pool does the rest;
                  --dry-run previews the attributed commits without touching
                  the database)
  tq session list [--db PATH]   (open sessions: begun but never closed —
                  the crash-recovery surface)
  tq session ping [--id ID] [--cwd DIR] [--registry FILE]
                  (PreToolUse hook: append {id, cwd, last_seen} to the
                  session registry; default id $CRUSH_SESSION_ID)
  tq session sweep [--registry FILE] [--stale-after DUR] [--allow-dirty]
                  [--summary TEXT] [--db PATH]   (close every registry
                  session that is quiet and no longer owned by a live crush
                  process; replay-safe via the close dedup keys)
  tq serve [--addr ADDR] [--auth-token TOKEN] [--db PATH] [--store PATH|DSN] [--poll DUR] [--verbose] [--read-model] [--daily-budget N] [--dlq-backoff DUR] [--crush-server SOCKET] [--alert-url URL] [--health-metrics]   (--read-model default; =false uses the hand journal tailer)
  tq mcp [--db PATH]   (stdio MCP server: read-only task/queue/DLQ tools over JSON-RPC 2.0)
  tq api [--addr ADDR] --auth-token TOKEN [--db PATH] [--store PATH|DSN] [--read-model]   (write API: POST /api/v1/tasks; --read-model default; repeated bad tokens lock the client IP: 429 + Retry-After)
  tq verdict '<json>'   (agent-facing: record this task's structured result
                  into $TQ_RESULT_FILE; validates JSON, no database access)
  tq ask --task <id> [--type info|approval|confirmation|input]
        [--expires 72h] [--options a,b,c] 'question'
                  (agent-facing: ask the owner; records the question, parks
                  the task via $TQ_QUESTION_FILE until the answer arrives)
  tq answer --task <id> [--ref QREF] 'ruling' [--db PATH]
                  (owner-facing: rule on an open question from the terminal
                  when the dashboard runs read-only; the ref is derived when
                  exactly one question is open — tq show renders each ref)
  tq calibration [--log-dir DIR] [--json]   (verdict→outcome dataset summary)
  tq version

Default database: $TQ_DB or ./tasks.db (--store on worker/serve/api/agent-pool also takes postgres:// DSNs; postgres is wired but not yet gate-verified)
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}

	commands := map[string]func([]string) error{
		"bootstrap":    cmdBootstrap,
		"calibration":  cmdCalibration,
		"enqueue":      cmdEnqueue,
		"ask":          cmdAsk,
		"answer":       cmdAnswer,
		"worker":       cmdWorker,
		"harvest":      cmdHarvest,
		"reprioritize": cmdReprioritize,
		"verdict":      cmdVerdict,
		"agent-pool":   cmdAgentPool,
		"stats":        cmdStats,
		"tasks":        cmdTasks,
		"audit":        cmdAudit,
		"pool-health":  cmdPoolHealth,
		"doctor":       cmdDoctor,
		"top":          cmdTop,
		"show":         cmdShow,
		"dlq":          cmdDLQ,
		"cancel":       cmdCancel,
		"park":         cmdPark,
		"facts":        cmdFacts,
		"tail":         cmdTail,
		"watermarks":   cmdWatermarks,
		"session":      cmdSession,
		"crush":        cmdCrush,
		"serve":        cmdServe,
		"mcp":          cmdMCP,
		"version":      cmdVersion,
		"api":          cmdAPI,
		"incidents":    cmdIncidents,
	}

	switch name := os.Args[1]; name {
	case "-h", "--help", "help":
		fmt.Print(usage)
	default:
		cmd, ok := commands[name]
		if !ok {
			fmt.Fprintf(os.Stderr, "tq: unknown command %q\n\n%s", name, usage)
			os.Exit(2)
		}

		if err := cmd(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "tq: %v\n", err)
			os.Exit(1)
		}
	}
}

func defaultDB() string {
	if p := os.Getenv("TQ_DB"); p != "" {
		return p
	}

	return "tasks.db"
}

// askChannelDB returns the journal path to hand dispatched agents under
// TQ_ASK_DB (the owner-question channel — AgentExecutor.AskDB): the
// sqlite path for sqlite pools; empty for postgres (the ask fallback's
// mustOpenDB is sqlite-only, so a DSN there would mislead).
func askChannelDB(d config.Deployment) string {
	if d.Driver != config.DriverSQLite {
		return ""
	}

	return d.DBPath
}

func mustOpenDB(path string) *sqlite.Store {
	return mustOpenDBOpts(path)
}

func mustOpenDBOpts(path string, opts ...sqlite.StoreOption) *sqlite.Store {
	store, err := sqlite.Open(path, opts...)
	if err != nil {
		fmt.Fprintf(os.Stderr, "tq: open db: %v\n", err)
		os.Exit(1)
	}

	return store
}

func dbFlag(fs *flag.FlagSet) *string {
	return fs.String("db", "", "database path (default $TQ_DB or ./tasks.db)")
}

// readModelFlag registers the shared --read-model switch; name and
// default live here so every serving command stays in lockstep, the
// usage line stays per-command. Default TRUE since the S3 flip
// (ADR-0019 endgame P2): the metaengine projection is the read side;
// --read-model=false falls back to the queue store's own reads.
func readModelFlag(fs *flag.FlagSet, usage string) *bool {
	return fs.Bool("read-model", true, usage)
}

func resolveDB(v string) string {
	if v != "" {
		return v
	}

	return defaultDB()
}

// storeFlag registers the shared --store switch for the long-running
// surfaces (serve/api/worker/agent-pool): the value is a sqlite file
// path (bare) or a postgres:// DSN — config.FromFlags parses it into
// the ONE deployment description. Precedence over --db is explicit:
// --store wins when set; --db keeps its exact legacy meaning (sqlite
// file path) for every other command and as the fallback.
func storeFlag(fs *flag.FlagSet) *string {
	return fs.String(
		"store",
		"",
		"where state lives: sqlite path or postgres:// DSN (default: --db, $TQ_DB, ./tasks.db)",
	)
}

// resolveDeployment builds the ONE deployment description for a
// long-running command: --store value first, else the legacy --db /
// $TQ_DB / ./tasks.db chain (a bare path stays a sqlite deployment).
// The TQ_SQLITE_SYNC merge happens inside FromFlags — the ONE env
// reader — so the returned struct is fully resolved.
func resolveDeployment(storeVal, dbVal string, readModel bool) (config.Deployment, error) {
	v := storeVal
	if v == "" {
		v = resolveDB(dbVal)
	}

	return config.FromFlags(v, readModel)
}

// mustOpenStore opens the queue store for the deployment (the ONE
// store-opening input). Postgres is wired but documented-gated: no live
// instance verifies the driver end-to-end yet (owner question pending),
// so it refuses with the pointer instead of half-serving.
func mustOpenStore(d config.Deployment, opts ...sqlite.StoreOption) *sqlite.Store {
	if d.Driver == config.DriverPostgres {
		fmt.Fprintln(
			os.Stderr,
			"tq: postgres --store is wired but not yet gate-verified against a live instance (owner question pending, see docs/status/2026-10-10_03-06_*.md §g); a sqlite path is the supported store today",
		)
		os.Exit(1)
	}

	store, err := sqlite.OpenWithDeployment(d, opts...)
	if err != nil {
		fmt.Fprintf(os.Stderr, "tq: open db: %v\n", err)
		os.Exit(1)
	}

	return store
}

// mustDeploymentFromDB builds the ONE deployment for a --db-only
// command (doctor, audit): the legacy path chain through the ONE
// constructor (FromFlags merges TQ_SQLITE_SYNC). Postgres DSNs refuse
// up front — these surfaces inspect the embedded sqlite journal and
// have no remote-store path yet (owner question pending).
func mustDeploymentFromDB(dbVal string) config.Deployment {
	d, err := resolveDeployment("", dbVal, true)
	if err != nil {
		fmt.Fprintf(os.Stderr, "tq: %v\n", err)
		os.Exit(1)
	}

	if d.Driver == config.DriverPostgres {
		fmt.Fprintln(
			os.Stderr,
			"tq: this command inspects the embedded sqlite journal; postgres stores are not yet verified (owner question pending, see docs/status/2026-10-10_03-06_*.md §g)",
		)
		os.Exit(1)
	}

	return d
}

func splitRepos(spec string) []string {
	var repos []string

	for r := range strings.SplitSeq(spec, ",") {
		if r = strings.TrimSpace(r); r != "" {
			repos = append(repos, r)
		}
	}

	return repos
}

// expandRepoSpecs makes --repos entries cwd-independent for the interactive
// sweep commands (harvest, audit, doctor, reprioritize): absolute paths and
// relative paths that exist against the working directory pass through,
// while anything else joins the projects dir — so a bare repo name ("alpha")
// resolves there instead of becoming <cwd>/alpha when the sweep Abs()es it
// (doctor stats the joined path directly).
//
// Policy ruling (TODO 112, 2026-10-01): this is the INTERACTIVE policy —
// a human's cwd is meaningful, so an existing cwd-relative path wins.
// SERVICE contexts resolve differently by design: the agent-pool option
// parse (agentpool.go) and the executor payload resolution
// (executor.resolveRepoDir, which backs `tq worker`) join the projects dir
// UNCONDITIONALLY (never cwd) because the systemd pool's cwd is
// untrustworthy. bootstrap.resolveRepos applies this interactive policy
// (cwd-first, hard stat errors). Specs that resolve nowhere are left
// as-is: the sweeps report them per-repo as scan failures.
func expandRepoSpecs(projectsDir string, specs []string) []string {
	expanded := make([]string, len(specs))
	for i, spec := range specs {
		if !filepath.IsAbs(spec) {
			if _, err := os.Stat(spec); err != nil && projectsDir != "" {
				spec = filepath.Join(projectsDir, spec)
			}
		}

		expanded[i] = spec
	}

	return expanded
}

func cmdEnqueue(args []string) error {
	fs := flag.NewFlagSet("enqueue", flag.ExitOnError)
	project := fs.String("project", "", "project the task belongs to")
	taskType := fs.String("type", "", "task type (required)")
	payload := fs.String("payload", "", "JSON payload (or @file)")
	deps := fs.String("deps", "", "comma-separated dependency task IDs")
	priority := fs.Int("priority", 0, "higher claims first")
	maxAttempts := fs.Int("max-attempts", 0, "default 3")
	delay := fs.Duration("delay", 0, "delay before claimable (e.g. 30s, 5m)")
	dedupKey := fs.String(
		"dedup-key",
		"",
		"idempotency key: re-enqueueing with the same key returns the stored task unchanged (harvest/sweeper semantics)",
	)
	forceRedispatch := fs.Bool(
		"force-redispatch",
		false,
		"mint even when the done-check proves this dispatch re-verifies landed work "+
			"(deliberate verify-only re-dispatch windows; O4 escape hatch)",
	)
	repoFlag := fs.String(
		"repo",
		"",
		"agent convenience: repository the agent works in (name resolved against the executor's projects dir, "+
			"or an absolute path; implies --type agent)",
	)
	promptText := fs.String("prompt", "", "agent convenience: inline prompt text")
	promptFile := fs.String("prompt-file", "", "agent convenience: file with the prompt text")
	verifyCmd := fs.String(
		"verify",
		"",
		"agent convenience: shell command that must exit 0 after the run (empty = auto-detect)",
	)
	timeoutMin := fs.Int("timeout-minutes", 0, "agent convenience: cap for agent run + verify (default 30)")
	yoloTask := fs.Bool(
		"yolo-task",
		false,
		"agent convenience: request autonomy — fails fast if the repo has no .crushrc permission grant",
	)
	wait := fs.Bool(
		"wait",
		false,
		"block until the task reaches a terminal status, streaming its journal facts to the terminal (cron one-shots)",
	)
	waitTimeout := fs.Duration("timeout", 0, "with --wait: give up after this long (0 = wait forever)")

	db := dbFlag(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}

	var payloadJSON json.RawMessage

	if agentConvenienceRequested(*repoFlag, *promptText, *promptFile, *verifyCmd, *timeoutMin, *yoloTask) {
		raw, err := buildAgentConveniencePayload(payloadFlags{
			repo:       *repoFlag,
			promptText: *promptText,
			promptFile: *promptFile,
			verify:     *verifyCmd,
			timeoutMin: *timeoutMin,
			yolo:       *yoloTask,
			rawPayload: *payload,
		})
		if err != nil {
			return err
		}

		if *taskType == "" {
			*taskType = executor.TaskTypeAgent
		}

		payloadJSON = raw
	}

	if *taskType == "" {
		return errors.New("--type is required")
	}

	if *payload != "" {
		raw := []byte(*payload)
		if after, ok := strings.CutPrefix(*payload, "@"); ok {
			b, err := os.ReadFile(after)
			if err != nil {
				return fmt.Errorf("read payload file: %w", err)
			}

			raw = b
		}

		if !json.Valid(raw) {
			// The shell path takes the payload as the command line itself
			// (tq enqueue --type sh --payload 'echo hi'), so wrap a non-JSON
			// payload as a JSON string instead of rejecting it. The stored
			// payload is always valid JSON.
			if *taskType != "sh" {
				return fmt.Errorf("payload is not valid JSON: %s", raw)
			}

			wrapped, err := json.Marshal(string(raw))
			if err != nil {
				return fmt.Errorf("wrap payload: %w", err)
			}

			raw = wrapped
		}

		payloadJSON = raw
	}

	newTask := task.New{
		Project:     *project,
		Type:        *taskType,
		Payload:     payloadJSON,
		Priority:    *priority,
		MaxAttempts: *maxAttempts,
		NotBefore:   time.Now().Add(*delay),
		DedupKey:    *dedupKey,
	}

	for d := range strings.SplitSeq(*deps, ",") {
		if d = strings.TrimSpace(d); d != "" {
			newTask.Deps = append(newTask.Deps, task.ID(d))
		}
	}

	// Production-DB trap guard (2026-09-10 live enqueue): agent shells inherit
	// TQ_DB pointing at the production journal; a bare `tq enqueue` must say so.
	// Dispatched-shell variant (2026-11-14): TQ_DB is denylist-stripped there,
	// so the fallback silently picks ./tasks.db — the dispatched-shell marker
	// ($TQ_RESULT_FILE, absent from non-paid shells) names the resolved db.
	if *db == "" {
		if p := os.Getenv("TQ_DB"); p != "" {
			fmt.Fprintf(
				os.Stderr,
				"tq enqueue: warning: $TQ_DB is set (%s) — this enqueue targets that database, "+
					"not ./tasks.db (pass --db to override)\n",
				p,
			)
		} else if os.Getenv("TQ_RESULT_FILE") != "" {
			fmt.Fprintf(
				os.Stderr,
				"tq enqueue: warning: dispatched shell ($TQ_RESULT_FILE set, TQ_DB stripped) — "+
					"this enqueue targets the cwd fallback ./tasks.db, not the dispatching queue's journal "+
					"(direct enqueue is forbidden for dispatched work; pass --db to override)\n",
			)
		}
	}

	// Mint-time done gate (O4): the candidate is checked against repo-side
	// done signals (cured fix tickets, closed TODO rows, cited closeout
	// reports) BEFORE any store write, so a re-dispatch of landed work is
	// refused at mint instead of burning a paid verify-only lap.
	if !*forceRedispatch {
		gate := harvest.New(nil, harvest.Config{ProjectsDir: defaultProjectsDir()})
		if err := gate.RedispatchCheck(context.Background(), newTask); err != nil {
			return fmt.Errorf("%w\n(pass --force-redispatch to mint a verify-only re-dispatch anyway)", err)
		}
	}

	s := mustOpenDB(resolveDB(*db))
	defer s.Close()

	t, err := queue.New(s).Enqueue(context.Background(), newTask)
	if err != nil {
		return err
	}

	fmt.Println(t.ID)

	if *wait {
		return waitForTask(context.Background(), s, t.ID, *waitTimeout)
	}

	return nil
}

// waitForTask blocks until the task reaches a terminal status, printing each
// new journal fact as it lands (seq-ordered, never re-printed) to os.Stdout.
func waitForTask(ctx context.Context, s *sqlite.Store, id task.ID, timeout time.Duration) error {
	return waitForTaskTo(ctx, s, id, timeout, os.Stdout)
}

// waitForTaskTo is waitForTask with the writer parameterized: --wait tests
// run t.Parallel and stream into a bytes.Buffer, never a captureStdout
// window over the process-global os.Stdout (the showTaskJSON pattern).
func waitForTaskTo(ctx context.Context, s *sqlite.Store, id task.ID, timeout time.Duration, w io.Writer) error {
	if timeout > 0 {
		var cancel context.CancelFunc

		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	lastSeq := int64(0)

	for {
		facts, err := s.FactsForTask(ctx, id.String(), 0)
		if err != nil {
			return fmt.Errorf("stream facts for %s: %w", id, err)
		}

		for _, f := range facts {
			if f.Seq > lastSeq {
				fmt.Fprintln(w, formatFact(f))
				lastSeq = f.Seq
			}
		}

		t, err := s.Get(ctx, id)
		if err != nil {
			return fmt.Errorf("load %s: %w", id, err)
		}

		if task.Terminal(t.Status) {
			fmt.Fprintf(w, "task %s: %s\n", t.ID, t.Status)

			if t.Status != task.Completed {
				return fmt.Errorf("task %s finished %s", t.ID, t.Status)
			}

			return nil
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("timed out after %s waiting for task %s (status %s)", timeout, id, t.Status)
		case <-time.After(250 * time.Millisecond):
		}
	}
}

// payloadFlags carries the agent-convenience flag values into
// buildAgentConveniencePayload.
type payloadFlags struct {
	repo       string
	promptText string
	promptFile string
	verify     string
	timeoutMin int
	yolo       bool
	rawPayload string
}

// agentConvenienceRequested reports whether any --repo/--prompt* agent
// convenience flag was set (the payload is then assembled in code instead
// of passed as raw JSON).
func agentConvenienceRequested(repo, promptText, promptFile, verify string, timeoutMin int, yolo bool) bool {
	return repo != "" || promptText != "" || promptFile != "" || verify != "" || timeoutMin > 0 || yolo
}

// buildAgentConveniencePayload assembles an executor.AgentPayload from the
// convenience flags, failing fast on conflicts and missing prompt sources.
func buildAgentConveniencePayload(f payloadFlags) (json.RawMessage, error) {
	if f.rawPayload != "" {
		return nil, errors.New(
			"--payload cannot be combined with the agent convenience flags " +
				"(--repo/--prompt/--prompt-file/--verify/--timeout-minutes/--yolo-task)",
		)
	}

	if f.repo == "" {
		return nil, errors.New("--repo is required with the agent convenience flags")
	}

	prompt := f.promptText

	if f.promptFile != "" {
		if prompt != "" {
			return nil, errors.New("--prompt and --prompt-file are mutually exclusive")
		}

		b, err := os.ReadFile(f.promptFile)
		if err != nil {
			return nil, fmt.Errorf("read prompt file: %w", err)
		}

		prompt = string(b)
	}

	if strings.TrimSpace(prompt) == "" {
		return nil, errors.New("agent task needs a prompt (--prompt or --prompt-file)")
	}

	raw, err := json.Marshal(executor.AgentPayload{
		Repo:           f.repo,
		Prompt:         prompt,
		Verify:         f.verify,
		TimeoutMinutes: f.timeoutMin,
		Yolo:           f.yolo,
	})
	if err != nil {
		return nil, fmt.Errorf("encode agent payload: %w", err)
	}

	return raw, nil
}

// workerOpts holds every cmdWorker flag's parsed value; newWorkerFlagSet
// registers them — one seam, so flag_parity_test derives the registered
// worker surface from the real FlagSet instead of a hand list.
type workerOpts struct {
	conc            *int
	poll            *time.Duration
	lease           *time.Duration
	timeout         *time.Duration
	owner           *string
	agents          *bool
	yolo            *bool
	reresolveVerify *bool
	verifyWrapper   *string
	exclusive       *bool
	projectsDir     *string
	alertURL        *string
	alertKey        *string
	alertPoll       *time.Duration
	once            *bool
	redact          *bool
	db              *string
	store           *string
}

// newWorkerFlagSet builds the worker flag set with every flag registered
// exactly as cmdWorker has always presented them (defaults include the
// env fallbacks).
func newWorkerFlagSet() (*flag.FlagSet, *workerOpts) {
	fs := flag.NewFlagSet("worker", flag.ExitOnError)
	o := &workerOpts{}
	o.conc = fs.Int("concurrency", 2, "parallel executions")
	o.poll = fs.Duration("poll", 250*time.Millisecond, "idle poll interval")
	o.lease = fs.Duration("lease", 2*time.Minute, "claim lease length")
	o.timeout = fs.Duration("task-timeout", 10*time.Minute, "per-task timeout (use e.g. 45m with --agents)")
	o.owner = fs.String("owner", "", "lease owner identity")
	o.agents = fs.Bool(
		"agents",
		false,
		"enable the 'agent' executor: runs a headless AI agent (crush) per task — OPT-IN",
	)
	o.yolo = fs.Bool("yolo", false, "with --agents: agents auto-accept all permissions (operator decision)")
	o.reresolveVerify = fs.Bool(
		"reresolve-verify",
		false,
		"with --agents: ignore each payload's enqueue-time verify pin and resolve the gate at claim time (.tq-verify file, then auto-detect) — a verify-contract change can no longer fire stale pins at queued tasks",
	)
	o.verifyWrapper = fs.String(
		"verify-wrapper",
		"",
		"with --agents: start every verify gate and its baseline probe through this command line "+
			"(split on whitespace, {task} = the task id and <id>-baseline for the probe; "+
			"the gate's sh -c <verify> follows) — a worker that bounds its own memory keeps a "+
			"heavy gate from taking it down",
	)
	o.exclusive = fs.Bool(
		"project-exclusive",
		false,
		"never run two tasks of the same project at once across ALL pools sharing this DB (enable it on every pool)",
	)
	o.projectsDir = fs.String(
		"projects-dir",
		defaultProjectsDir(),
		"root dir for relative repo names in agent payloads",
	)
	o.alertURL = fs.String(
		"alert-url",
		os.Getenv("TQ_PAP_URL"),
		"PapDashboard base URL: dead-lettered tasks raise alerts there (e.g. http://localhost:8080)",
	)
	o.alertKey = fs.String("alert-api-key", os.Getenv("TQ_PAP_API_KEY"), "PapDashboard API key (Bearer)")
	o.alertPoll = fs.Duration("alert-poll", 5*time.Second, "journal tail interval for alert forwarding")
	o.once = fs.Bool(
		"once",
		false,
		"run until the claimable queue is drained, then exit (scripts/tests; parity with agent-pool --once)",
	)
	o.redact = fs.Bool(
		"redact",
		os.Getenv("TQ_REDACT") != "false",
		"mask provider-token-shaped secrets in output tails before they reach facts, logs and sidecars ($TQ_REDACT; --redact=false keeps raw output for debugging)",
	)
	o.db = dbFlag(fs)
	o.store = storeFlag(fs)

	return fs, o
}

func cmdWorker(args []string) error {
	fs, o := newWorkerFlagSet()
	if err := fs.Parse(args); err != nil {
		return err
	}

	conc, poll, lease, timeout := o.conc, o.poll, o.lease, o.timeout
	owner, agents, yolo, reresolveVerify := o.owner, o.agents, o.yolo, o.reresolveVerify
	verifyWrapper := o.verifyWrapper
	exclusive, projectsDir := o.exclusive, o.projectsDir
	alertURL, alertKey, alertPoll := o.alertURL, o.alertKey, o.alertPoll
	once, redact, db, storeVal := o.once, o.redact, o.db, o.store

	// The executor's redaction pass reads the env at execution time; the
	// flag must reach it regardless of how it was set (parity with TQ_LOG_DIR).
	_ = os.Setenv("TQ_REDACT", strconv.FormatBool(*redact))

	deployment, err := resolveDeployment(*storeVal, *db, false)
	if err != nil {
		return err
	}

	var opts []sqlite.StoreOption
	if *exclusive {
		opts = append(opts, sqlite.WithProjectExclusivity())
	}

	store := mustOpenStore(deployment, opts...)

	// The "sh" executor with empty template runs the payload itself as the
	// shell line ({"cmd":...} JSON is unwrapped). This keeps the CLI path
	// trivially usable while Go users register their own executors.
	reg := executor.NewRegistry()
	reg.Register("sh", executor.NewCommandExecutor(""))

	if *agents {
		fmt.Fprintln(
			os.Stderr,
			"tq: --agents: autonomous agent execution enabled (headless crush; dirty repos are skipped; verify is enforced)",
		)

		registerAgentExecutors(
			reg,
			&executor.AgentExecutor{
				ProjectsDir:     *projectsDir,
				Yolo:            *yolo,
				ReresolveVerify: *reresolveVerify,
				VerifyWrapper:   *verifyWrapper,
			},
		)
	}

	// Claim-wake seam (M7): silent wiring — the store's Notify channel
	// (queue.Waker) makes idle loops re-claim immediately after
	// PENDING-landing commits; polls stay the degraded (and
	// cross-process) fallback.

	pool := worker.New(store, worker.Config{
		Owner:        *owner,
		Concurrency:  *conc,
		PollInterval: *poll,
		Lease:        *lease,
		TaskTimeout:  *timeout,
		Executors:    reg,
		Wake:         store.Notify(),
	}, nil)

	// One signal story (runactor): interrupt cancels the pool loop and the
	// bridge; in-flight tasks finish under their own execution scope
	// (bounded only by --task-timeout); teardown closes the store AFTER
	// everything has stopped, so bridge checkpoints always land.
	g := runactor.New(context.Background())
	g.InterruptOn(os.Interrupt, syscall.SIGTERM)
	g.OnShutdown(func() error { return store.Close() })

	if *alertURL != "" {
		bridge := papdashboard.New(store, store, papdashboard.Config{
			Endpoint:     *alertURL,
			APIKey:       *alertKey,
			PollInterval: *alertPoll,
		})

		g.Go("alert-bridge", func(ctx context.Context) error { return bridge.Run(ctx) })

		// The producer half of the questions loop: answered questions flow
		// back and unblock the parked tasks that asked them.
		poller := papdashboard.NewAnswerPoller(store, store, papdashboard.AnswerConfig{
			Endpoint: *alertURL,
			APIKey:   *alertKey,
			Interval: *alertPoll,
		})

		g.Go("answer-poller", func(ctx context.Context) error { return poller.Run(ctx) })

		fmt.Fprintf(os.Stderr, "tq: forwarding dead letters and questions to %s\n", *alertURL)
	}

	if *once {
		// Timer-friendly mode (parity with agent-pool --once): as soon as
		// this pool has nothing in flight and no claimable work left, end
		// the group — Start returns once ctx is done, so Stop alone would
		// leave the process hanging until the next signal. Work claimed by
		// OTHER pools, or gated by a future NotBefore, is left for them /
		// for the next --once run.
		g.Go("once-drain", func(ctx context.Context) error {
			queue := queue.New(store)

			for {
				select {
				case <-ctx.Done():
					return nil
				case <-time.After(*poll):
					if pool.InFlight() == 0 && !hasClaimableWork(ctx, queue, pool.Owner(), *poll) {
						pool.Stop()

						return nil
					}
				}
			}
		})
	}

	g.Go("pool", func(ctx context.Context) error { return pool.Start(ctx) })

	return g.Run()
}

// defaultProjectsDir resolves the agent projects root: $TQ_PROJECTS_DIR or
// ~/projects.
func defaultProjectsDir() string {
	if d := os.Getenv("TQ_PROJECTS_DIR"); d != "" {
		return d
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}

	return filepath.Join(home, "projects")
}

// defaultLogDir is where agent output sidecars land unless overridden:
// full stdout + verify output per task, in the XDG state dir (logs are
// state, not config — they may be deleted without breaking anything).
func defaultLogDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}

	return filepath.Join(home, ".local", "state", "tq", "logs")
}

func cmdHarvest(args []string) error {
	fs := flag.NewFlagSet("harvest", flag.ExitOnError)
	projectsDir := fs.String(
		"projects-dir",
		defaultProjectsDir(),
		"dir containing repos with TODO_LIST.md (default $TQ_PROJECTS_DIR or ~/projects)",
	)
	repos := fs.String(
		"repos",
		"",
		"comma-separated repo dirs; bare names resolve against --projects-dir (overrides --projects-dir)",
	)
	todoFile := fs.String("todo-file", harvest.DefaultTodoFile, "backlog file name inside each repo")
	taskType := fs.String("type", harvest.DefaultType, "task type to enqueue")
	maxPerTick := fs.Int("max-per-tick", harvest.DefaultMaxPerTick, "max new agent tasks per run (cost throttle)")
	priority := fs.Int("priority", 0, "priority for enqueued tasks")
	maxAttempts := fs.Int("max-attempts", 0, "attempt budget (0 = store default)")
	allowDirty := fs.Bool("allow-dirty", false, "let agents run in repos with uncommitted changes (default: refuse)")
	model := fs.String(
		"model",
		"",
		"crush model override (e.g. anthropic/claude-sonnet-4-5) written into every harvested agent payload",
	)
	repoSubset := fs.String(
		"repo-subset",
		"",
		"glob filter on repo names discovered under --projects-dir (e.g. 'go-*'); ignored with --repos",
	)
	discoveryAddr := fs.String(
		"discovery-addr",
		os.Getenv("TQ_DISCOVERY_ADDR"),
		"project-discovery-daemon endpoint for repo discovery INSTEAD of the local scan: unix socket (/run/project-discovery/daemon.sock, unix:// ok) or host:port; unreachable daemon = warning + local scan fallback ($TQ_DISCOVERY_ADDR)",
	)
	dryRun := fs.Bool("dry-run", false, "report what would be enqueued, change nothing")
	sameSessionPriority := fs.Int(
		"same-session-priority",
		0,
		"enqueue harvested items whose text references /tmp paths at this priority (hot: work them this session, the files will not survive); 0 disables",
	)
	priorityFrom := fs.String(
		"priority-from",
		"",
		`resolve harvested priorities from each repo's .config/metadata.yaml importance (0-100, default 50) plus keyword bumps, clamped to the backlog band; "importance" enables, empty keeps the flat --priority (markers and hot promotion apply either way; ADR-0015)`,
	)
	maxPendingPerRepo := fs.Int(
		"max-pending-per-repo",
		0,
		"cap how many PENDING tasks one repo may hold in the queue (0 = legacy: any pending/running task holds the repo). The queue becomes the working set; TODO_LIST.md is the warehouse; admission resumes as claims drain",
	)
	asJSON := fs.Bool("json", false, "JSON output of the harvest result")
	pruneStale := fs.Bool(
		"prune-stale",
		false,
		"cancel PENDING queue tasks whose TODO_LIST item is now [x] (dedup-key match) instead of harvesting, so a pool relaunch never inherits zombies; running tasks are only reported (use tq cancel for a cooperative stop)",
	)

	db := dbFlag(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}

	if *priorityFrom != "" && *priorityFrom != priorityFromImportance {
		return fmt.Errorf(`--priority-from: want %q or empty, got %q`, priorityFromImportance, *priorityFrom)
	}

	if *projectsDir == "" && *repos == "" {
		return errors.New("no repos: pass --repos or --projects-dir (or set $TQ_PROJECTS_DIR)")
	}

	if err := checkProjectsDir(*projectsDir); err != nil {
		return err
	}

	cfg := harvest.Config{
		ProjectsDir:         *projectsDir,
		DiscoveryAddr:       *discoveryAddr,
		Log:                 slog.Default(),
		TodoFile:            *todoFile,
		Type:                *taskType,
		MaxPerTick:          *maxPerTick,
		Priority:            *priority,
		MaxAttempts:         *maxAttempts,
		Model:               *model,
		SameSessionPriority: *sameSessionPriority,
		UseImportance:       *priorityFrom == priorityFromImportance,
		MaxPendingPerRepo:   *maxPendingPerRepo,
		DryRun:              *dryRun,
	}

	if *allowDirty {
		no := false
		cfg.RequireClean = &no
	}

	// --repos overrides --projects-dir; --repo-subset filters the discovered set.
	if err := resolveHarvestRepos(&cfg, *projectsDir, *repos, *repoSubset); err != nil {
		return err
	}

	store := mustOpenDB(resolveDB(*db))
	defer store.Close()

	if *pruneStale {
		pruned, err := harvest.New(queue.New(store), cfg).PruneStale(context.Background())
		if err != nil {
			return err
		}

		if *asJSON {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")

			return enc.Encode(pruned)
		}

		printPruneResult(pruned, *dryRun)

		return nil
	}

	res, err := harvest.New(queue.New(store), cfg).Run(context.Background())
	if err != nil {
		return err
	}

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")

		return enc.Encode(res)
	}

	printHarvestResult(res)
	printHarvestLines(res, *dryRun)

	return nil
}

// resolveHarvestRepos applies the --repos / --repo-subset flag pair to the
// harvest config. Both empty leaves ProjectsDir as-is (discover every repo);
// --repos wins over --projects-dir, --repo-subset filters discovered repos
// (daemon-backed when --discovery-addr is set, same fallback as the ticks).
func resolveHarvestRepos(cfg *harvest.Config, projectsDir, repos, subset string) error {
	if repos != "" {
		cfg.ProjectsDir = ""
		cfg.Repos = expandRepoSpecs(projectsDir, splitRepos(repos))

		return nil
	}

	if subset == "" {
		return nil
	}

	found, err := harvest.DiscoverReposFor(context.Background(), cfg.DiscoveryAddr, projectsDir, cfg.TodoFile, cfg.Log)
	if err != nil {
		return fmt.Errorf("discover repos: %w", err)
	}

	for _, r := range found {
		if ok, _ := path.Match(subset, filepath.Base(r)); ok {
			cfg.Repos = append(cfg.Repos, r)
		}
	}

	if len(cfg.Repos) == 0 {
		return fmt.Errorf("--repo-subset %q matched no repos under %s", subset, projectsDir)
	}

	return nil
}

// printHarvestLines prints one line per enqueued and skipped backlog item.
func printHarvestLines(res harvest.Result, dryRun bool) {
	for _, enqueued := range res.Enqueued {
		id := enqueued.TaskID.String()
		if dryRun {
			id = "(dry-run)"
		}

		fmt.Printf("ENQUEUED  %-24s %s  %s%s\n", enqueued.Item.RepoName, enqueued.Item.Text, id, hotMark(enqueued.Hot))
	}

	for _, sk := range res.Skipped {
		fmt.Printf("SKIP      %-24s %s  — %s\n", sk.Item.RepoName, sk.Item.Text, sk.Reason)
	}
}

// hotMark renders the /tmp hot marker for harvest output.
func hotMark(hot bool) string {
	if hot {
		return "  [hot:/tmp]"
	}

	return ""
}

// printPruneResult renders a --prune-stale pass: cancelled zombies first
// (ticked item, or item text gone from the file), then running/dead
// stale-item tasks the sweep deliberately does not touch.
func printPruneResult(res harvest.PruneResult, dryRun bool) {
	verb := "CANCELLED "
	if dryRun {
		verb = "WOULD-CANCEL"
	}

	for _, c := range res.Cancelled {
		fmt.Printf("%s  %-24s %s  %s\n", verb, c.Item.RepoName, pruneItemText(c.Item, c.Why), c.TaskID)
	}

	for _, r := range res.Running {
		fmt.Printf(
			"RUNNING   %-24s %s  %s  — cooperative stop is an operator decision (tq cancel)\n",
			r.Item.RepoName,
			pruneItemText(r.Item, r.Why),
			r.TaskID,
		)
	}

	for _, d := range res.Dead {
		fmt.Printf(
			"DEAD      %-24s %s  %s  — already terminal (tq dlq --rescue to retry)\n",
			d.Item.RepoName,
			pruneItemText(d.Item, d.Why),
			d.TaskID,
		)
	}

	for _, f := range res.ScanFailures {
		fmt.Printf("SKIP      %s  — %s\n", f.Repo, f.Reason)
	}

	fmt.Printf("%d repo(s): %d cancelled, %d running, %d dead\n",
		res.Repos, len(res.Cancelled), len(res.Running), len(res.Dead))
}

// pruneItemText renders a pruned task's item for the report lines: the text
// when it still exists, the dedup key when the item is gone from the file.
func pruneItemText(it harvest.Item, why harvest.PruneWhy) string {
	if why == harvest.PruneAbsent {
		return "(" + it.Key + " — item text no longer in file)"
	}

	return it.Text
}

// cmdAgentPool is the self-managing loop in one process: it repeatedly
// harvests TODO_LIST.md backlogs into the queue (paced: one in-flight item
// per repo), optionally ingests Code-Quality-Agent scan findings as fix
// tasks, and runs a worker pool whose "agent" executor drives headless crush
// agents that do the work, verify it, and close the loop in the todo file.
// Ctrl-C drains gracefully, like tq worker.
// budgetCmdRequeueWait re-parks budget-command-blocked claims: the command
// is the spend authority and its reset time is unknowable, so blocked tasks
// poll back on a fixed cooldown instead of waiting for midnight.
const budgetCmdRequeueWait = 15 * time.Minute

// budgetClaimGate adapts the enqueue-side budget guard into the pool's
// claim-time gate (a paid turn must not start on a spent budget, even when
// the task was enqueued before the cap bit): a spent daily cap parks
// blocked tasks until the next local midnight, when the enqueued-today
// projection resets; a refusing budget command re-polls on a fixed
// cooldown.
func budgetClaimGate(
	guard budget.Guard,
	src budget.FactSource,
	budgetCmd string,
) func(context.Context) (bool, string, time.Duration) {
	return func(ctx context.Context) (bool, string, time.Duration) {
		ok, reason := guard.Check(ctx, src)
		if ok {
			return false, "", 0
		}

		if budgetCmd != "" {
			return true, reason, budgetCmdRequeueWait
		}

		return true, reason, time.Until(budget.NextMidnight(time.Now()))
	}
}

func cmdAgentPool(args []string) error {
	poolOpts, err := parseAgentPoolOptions(args)
	if err != nil {
		return err
	}

	cfg, err := harvestConfigFromOptions(poolOpts)
	if err != nil {
		return err
	}

	var storeOpts []sqlite.StoreOption
	if poolOpts.exclusive {
		storeOpts = append(storeOpts, sqlite.WithProjectExclusivity())
	}

	deployment, err := resolveDeployment(poolOpts.store, poolOpts.db, false)
	if err != nil {
		return err
	}

	store := mustOpenStore(deployment, storeOpts...)
	defer store.Close()

	taskQueue := queue.New(store)

	agentExec := &executor.AgentExecutor{
		ProjectsDir:     poolOpts.projectsDir,
		Yolo:            poolOpts.yolo,
		MaxConcurrent:   poolOpts.maxAgents,
		ReresolveVerify: poolOpts.reresolveVerify,
		VerifyWrapper:   poolOpts.verifyWrapper,
		Worktrees:       poolOpts.worktrees,
		CrushServer:     poolOpts.crushServer,
		// TQ_ASK_DB injection (the dispatched ask channel — see
		// AgentExecutor.AskDB): sqlite pools hand the journal path; the
		// denylist keeps TQ_DB itself stripped, so enqueue stays dead in
		// agent shells while the question channel routes home.
		AskDB: askChannelDB(deployment),
	}
	if poolOpts.closeout {
		agentExec.CloseoutPrompt = executor.DefaultCloseoutPrompt
	}

	reg := executor.NewRegistry()
	reg.Register("sh", executor.NewCommandExecutor(""))
	registerAgentExecutors(reg, agentExec)

	// depbump is deterministic (no model): every pool drains such tasks
	// wherever they were minted (carry parity with the agent family). The
	// pool unit env carries no GOEXPERIMENT, so hand it to every go
	// command the executor spawns (the env lie that burned agent verifies,
	// 2026-09-11 task 000001a08ebf).
	reg.Register(executor.TaskTypeDepBump, &executor.DepBumpExecutor{
		ProjectsDir: poolOpts.projectsDir,
		ExtraEnv:    []string{executor.GoEnvExperiment},
	})

	printAgentPoolBanner(poolOpts)

	// One signal story (runactor): interrupt cancels the pool loop, the
	// tick actor and the bridge; in-flight agent tasks finish under their
	// own execution scope (bounded only by --task-timeout); teardown closes
	// the store AFTER everything stopped, so bridge checkpoints always land.
	g := runactor.New(context.Background())
	g.InterruptOn(os.Interrupt, syscall.SIGTERM)
	g.OnShutdown(func() error { return store.Close() })

	ctx := g.Ctx()

	// L1 seam (--crush-server): one shared `crush server` per pool, torn
	// down with the run.Group. Started BEFORE any run can claim, so a thin
	// client never races a missing socket; the flag's rollback is unset.
	if poolOpts.crushServer != "" {
		serverBin := agentExec.Binary()

		g.Go("crush-server", func(ctx context.Context) error {
			return runCrushServerActor(ctx, serverBin, poolOpts.crushServer)
		})
	}

	var alertBridge *papdashboard.Bridge

	if poolOpts.alertURL != "" {
		alertBridge = papdashboard.New(store, store, papdashboard.Config{
			Endpoint:     poolOpts.alertURL,
			APIKey:       poolOpts.alertKey,
			PollInterval: poolOpts.alertPoll,
			// Mirror the pool'store cap so the day it bites, an alert fires (and
			// resolves itself when the window rolls over).
			DailyBudget: poolOpts.dailyBudget,
		})

		g.Go("alert-bridge", func(ctx context.Context) error { return alertBridge.Run(ctx) })

		// The producer half of the questions loop: answers recorded on
		// PapDashboard flow back and unblock the parked agent tasks.
		answerPoller := papdashboard.NewAnswerPoller(store, store, papdashboard.AnswerConfig{
			Endpoint: poolOpts.alertURL,
			APIKey:   poolOpts.alertKey,
			Interval: poolOpts.alertPoll,
		})

		g.Go("answer-poller", func(ctx context.Context) error { return answerPoller.Run(ctx) })

		fmt.Fprintf(os.Stderr, "tq: agent-pool: forwarding dead letters + budget exhaustion to %s\n", poolOpts.alertURL)
	}

	log := slog.Default()
	cfg.Log = log
	// One BudgetCmd exec per DefaultCmdCacheTTL process-wide: the harvest
	// gate and the claim gate share the armed guard's verdict cache (M7,
	// paperclip-aftermath plan) instead of shelling out per claim.
	guard := budget.Guard{
		DailyCap:        poolOpts.dailyBudget,
		DailyCostCapUSD: poolOpts.dailyCostCap,
		BudgetCmd:       poolOpts.budgetCmd,
	}.WithCmdCache(budget.DefaultCmdCacheTTL)
	harvester := harvest.New(taskQueue, cfg)

	// Dead-pool detection (02:00 f6): the skip log makes a blind pool loud
	// on the FIRST tick; the detector decides when it has STAYED blind — N
	// consecutive all-repos scan-failed ticks — and raises (then resolves)
	// a PapDashboard alert, so the incident surfaces outside journald too.
	deadPool := &deadPoolDetector{ticks: poolOpts.deadPoolTicks}
	deadPool.notify = func(triggered bool, repos int, example string, streak int) bool {
		if triggered {
			log.Warn("dead pool: every repo scan-failed", "ticks", streak, "repos", repos, "example", example)
		} else {
			log.Info("dead pool resolved", "repos", repos)
		}

		if alertBridge == nil {
			return true
		}

		if err := alertBridge.NotifyDeadPool(ctx, triggered, repos, example, streak); err != nil {
			log.Error("dead-pool alert failed", "triggered", triggered, "err", err)

			return false
		}

		return true
	}

	// Starvation alarm (ADR-0015 companion): the oldest PENDING task waiting
	// past the threshold despite the aging bonus means the backlog outgrows
	// the drain - surfaced outside journald like dead-pool, resolved the first
	// tick back under the threshold.
	starvation := &starvationDetector{after: poolOpts.starveAfter}
	starvation.notify = func(triggered bool, oldestWait time.Duration, taskID string, pending int) bool {
		if triggered {
			log.Warn("starvation: oldest pending task beyond threshold",
				"task", taskID, "waited", oldestWait.Round(time.Minute), "pending", pending)
		} else {
			log.Info("starvation resolved", "pending", pending)
		}

		if alertBridge == nil {
			return true
		}

		if err := alertBridge.NotifyStarvation(ctx, triggered, oldestWait, taskID, pending); err != nil {
			log.Error("starvation alert failed", "triggered", triggered, "err", err)

			return false
		}

		return true
	}

	// Startup zombie sweep, SYNCHRONOUSLY before any actor starts: the
	// worker'store first claim would otherwise race the sweep and turn
	// cancellable zombies into running tasks (observed in the e2e). One
	// pass, then never again; --prune-stale=false disables it for operators
	// who want relaunches to inherit everything.
	if poolOpts.pruneStale {
		res, err := harvester.PruneStale(ctx)
		if err != nil {
			log.Warn("startup prune-stale failed", "err", err)
		} else {
			for _, cancelled := range res.Cancelled {
				log.Warn(
					"startup prune: cancelled stale task",
					"repo",
					cancelled.Item.RepoName,
					"why",
					cancelled.Why,
					"item",
					pruneItemText(cancelled.Item, cancelled.Why),
					"task",
					cancelled.TaskID.String(),
				)
			}

			for _, r := range res.Running {
				log.Warn("startup prune: stale item task already running (left alone)",
					"repo", r.Item.RepoName, "why", r.Why, "task", r.TaskID.String())
			}

			for _, f := range res.ScanFailures {
				log.Warn("startup prune: repo skipped", "repo", f.Repo, "reason", f.Reason)
			}
		}
	}

	// Startup reprioritize sweep, same pre-actor slot as prune-stale
	// (ADR-0015 §5): marker edits and importance changes reach PENDING
	// tasks on every pool relaunch. Value-idempotent — same-value
	// resolutions write nothing — and free (local SQL, no agent spend).
	if poolOpts.reprioritize {
		changes, failures := harvester.Reprioritize(ctx, false)
		for _, change := range changes {
			log.Info("startup reprioritize",
				"task", change.TaskID.String(),
				"old", change.OldPriority,
				"new", change.NewPriority,
				"source", string(change.Source),
				"item", change.ItemText,
			)
		}

		for _, f := range failures {
			log.Warn("startup reprioritize: repo skipped", "reason", f)
		}

		// Unblock bump (ADR-0015) rides the same sweep: PENDING tasks whose
		// deps ALL completed gain the queue-level lift, once, band-protected.
		unblocked, err := taskQueue.BumpUnblocked(ctx, false)
		if err != nil {
			log.Warn("startup unblock bump failed", "err", err)
		}

		for _, bump := range unblocked {
			log.Info("startup unblock bump",
				"task", bump.TaskID.String(),
				"old", bump.OldPriority,
				"new", bump.NewPriority,
				"deps", bump.CompletedDeps,
			)
		}
	}

	var cqaBridge *cqa.Bridge
	if poolOpts.cqaURL != "" {
		cqaBridge = cqa.New(cqa.Config{
			BaseURL:     poolOpts.cqaURL,
			Token:       poolOpts.cqaToken,
			OwnerID:     poolOpts.cqaOwner,
			ProjectsDir: poolOpts.projectsDir,
		})
	}

	var sweeper *review.Sweeper

	if poolOpts.doReview {
		var err error

		sweeper, err = review.NewSweeper(ctx, store, review.SweeperConfig{
			Model:       poolOpts.model,
			Autofix:     poolOpts.reviewAutofix,
			ProjectsDir: poolOpts.projectsDir,
			Log:         log,
		})
		if err != nil {
			return fmt.Errorf("review sweeper: %w", err)
		}
	}

	var statusSweeper *status.Sweeper

	if poolOpts.statusEvery > 0 {
		var err error

		statusSweeper, err = status.NewSweeper(ctx, store, status.SweeperConfig{
			Every:       poolOpts.statusEvery,
			MinInterval: poolOpts.statusMinGap,
			Model:       poolOpts.model,
			Log:         log,
			AllowDirty:  poolOpts.allowDirty,
			TaskTimeout: poolOpts.timeout,
		})
		if err != nil {
			return fmt.Errorf("status sweeper: %w", err)
		}
	}

	var dlqfixSweeper *dlqfix.Sweeper

	if poolOpts.dlqFix {
		var err error

		dlqfixSweeper, err = dlqfix.NewSweeper(ctx, store, dlqfix.SweeperConfig{
			Model:   poolOpts.model,
			Log:     log,
			Scanner: executor.GitLogScanner{},
		})
		if err != nil {
			return fmt.Errorf("dlqfix sweeper: %w", err)
		}
	}

	var incidentPolicy *incident.Policy

	{
		var err error

		// Unconditional (ADR-0021): recording observations is journal-only
		// cost; the minted fix tasks still ride every autonomy gate
		// (agent pool flags, per-repo .tq-agents, budgets, exclusivity).
		incidentPolicy, err = incident.NewPolicy(ctx, store, store, incident.PolicyConfig{Log: log})
		if err != nil {
			return fmt.Errorf("incident policy: %w", err)
		}
	}

	var prioritizeSweeper *prioritize.Sweeper

	if poolOpts.prioritize {
		var err error

		prioritizeSweeper, err = prioritize.NewSweeper(ctx, store, prioritize.SweeperConfig{
			Model:      poolOpts.model,
			Yolo:       poolOpts.yolo,
			AllowDirty: poolOpts.allowDirty,
			BootMint:   true,
			Log:        log,
		})
		if err != nil {
			return fmt.Errorf("prioritize sweeper: %w", err)
		}
	}

	// depsweep turns the depgraph plan into depbump tasks on an interval
	// (dedup makes every pass idempotent; a zero interval disables even the
	// startup sweep). depbump tasks are deterministic, but the documented
	// cap is "EVERY enqueue clears the budget guard" — mintPass it anyway.
	var depSweeper *depsweep.Sweeper

	depSweepDir := poolOpts.depSweepDir
	if depSweepDir == "" {
		depSweepDir = poolOpts.projectsDir
	}

	if poolOpts.depSweep && poolOpts.depSweepEvery > 0 {
		depSweeper = depsweep.NewSweeper(store, depsweep.SweeperConfig{
			Source: depsweep.DepgraphSource{
				Bin: poolOpts.depSweepBin,
				Dir: depSweepDir,
			},
			PushReleases:      poolOpts.depSweepPush,
			IncludeUnreleased: poolOpts.depSweepUnrel,
			Log:               log,
		})

		fmt.Fprintf(os.Stderr,
			"tq: agent-pool: dep-sweep every %s (planner %s, dir %s, push=%t)\n",
			poolOpts.depSweepEvery, poolOpts.depSweepBin, depSweepDir, poolOpts.depSweepPush)
	}

	var docsGatesBridge *docsgates.Bridge

	if poolOpts.docsGates && poolOpts.docsGatesEvery > 0 {
		repoNames := strings.Split(poolOpts.docsGatesRepos, ",")
		repos := make([]docsgates.Repo, 0, len(repoNames))

		for _, name := range repoNames {
			name = strings.TrimSpace(name)
			if name == "" {
				continue
			}

			repos = append(repos, docsgates.Repo{
				Name: name,
				Dir:  filepath.Join(poolOpts.projectsDir, name),
			})
		}

		if len(repos) == 0 {
			return errors.New("tq: agent-pool: --docs-gates needs --docs-gates-repos (comma-separated repo names)")
		}

		docsGatesBridge = docsgates.NewBridge(docsgates.BridgeConfig{
			Store: store,
			Bin:   poolOpts.docsGatesBin,
			Repos: repos,
			Log:   log,
		})

		names := make([]string, 0, len(repos))
		for _, r := range repos {
			names = append(names, r.Name)
		}

		fmt.Fprintf(os.Stderr,
			"tq: agent-pool: docs-gates every %s (repos %s)\n",
			poolOpts.docsGatesEvery, strings.Join(names, ","))
	}

	// Pool-liveness pack (B10): the pool is the one process that ticks
	// forever, so it surfaces what only a long-running observer can see —
	// the durable projection worker-death marker (B9.3; postgres pools
	// carry no sqlite sidecar, the detector no-ops there) and armed
	// sweepers whose cursors stand still while the journal head advances.
	workerDeath := &workerDeathDetector{dbPath: deployment.DBPath}
	workerDeath.notify = func(triggered bool, projection string, failedAt time.Time) bool {
		if triggered {
			log.Warn("projection worker died: restart budget exhausted",
				"projection", projection, "failed_at", failedAt)
		} else {
			log.Info("projection worker death cleared")
		}

		if alertBridge == nil {
			return true
		}

		if err := alertBridge.NotifyWorkerExhausted(ctx, triggered, projection, failedAt); err != nil {
			log.Error("worker-death alert failed", "triggered", triggered, "err", err)

			return false
		}

		return true
	}

	// Only ARMED consumers are watched: a nil sweeper never runs by
	// design, and the incident policy sweeps unconditionally (ADR-0021).
	// The streak knob reuses --dead-pool-ticks: both alarms are "N
	// consecutive bad liveness ticks" (0 disables both).
	armedSweepers := []string{incident.ConsumerKey}
	if sweeper != nil {
		armedSweepers = append(armedSweepers, review.ConsumerKey)
	}

	if statusSweeper != nil {
		armedSweepers = append(armedSweepers, status.ConsumerKey)
	}

	if dlqfixSweeper != nil {
		armedSweepers = append(armedSweepers, dlqfix.ConsumerKey)
	}

	if prioritizeSweeper != nil {
		armedSweepers = append(armedSweepers, prioritize.ConsumerKey)
	}

	frozenSweepers := &frozenSweepersDetector{
		ticks:  poolOpts.deadPoolTicks,
		watch:  armedSweepers,
		last:   map[string]int64{},
		streak: map[string]int{},
	}
	frozenSweepers.notify = func(triggered bool, frozen []string, streak int) bool {
		if triggered {
			log.Warn("sweepers frozen: cursors stood still while the journal advanced",
				"consumers", strings.Join(frozen, ","), "ticks", streak)
		} else {
			log.Info("sweepers resumed")
		}

		if alertBridge == nil {
			return true
		}

		if err := alertBridge.NotifySweepersFrozen(ctx, triggered, frozen, streak); err != nil {
			log.Error("frozen-sweepers alert failed", "triggered", triggered, "err", err)

			return false
		}

		return true
	}

	lastDepSweep := time.Time{} // zero: the first tick sweeps immediately
	lastDocsGates := time.Time{}

	// mintPass gates one budget-consuming pass: EVERY enqueue (harvested,
	// review, status, CQA) must clear the guard immediately before it — a
	// completion inside the same tick can spend the last slot after an
	// earlier check passed, and the documented cap is "EVERY enqueue"
	// (SECURITY.md). Returns false when the guard refused.
	mintPass := func(name string, mint func()) bool {
		if ok, reason := guard.Check(ctx, store); !ok {
			log.Warn("budget: skipping "+name, "reason", reason)

			return false
		}

		mint()

		return true
	}

	// skipLogExamples remembers the last logged example per skip class:
	// a class is logged only on first sight or when its example changes,
	// so a steady state does not flood journald every tick.
	skipLogExamples := map[string]string{}

	runTick := func() {
		// Two-writer policy first: park pending tasks behind live owner
		// sessions BEFORE anything claims (the churn loop never starts).
		if poolOpts.ownerSessPark {
			parkBehindOwnerSessions(ctx, store, poolOpts.projectsDir, poolOpts.ownerSessHold, log)
		}

		// Sidecar retention: sweep aged logs before new work so a
		// long-running pool'store output directory cannot grow forever.
		if poolOpts.logDir != "" && poolOpts.logDirMaxAge > 0 {
			if removed, err := executor.SweepSidecars(poolOpts.logDir, poolOpts.logDirMaxAge); err != nil {
				log.Warn("sidecar sweep failed", "err", err)
			} else if removed > 0 {
				log.Info("sidecar sweep", "removed", removed, "dir", poolOpts.logDir)
			}
		}

		// Byte-budget retention: age alone cannot bound a high-traffic dir.
		if poolOpts.logDir != "" && poolOpts.logDirMaxBytes > 0 {
			if removed, err := executor.SweepSidecarsByBytes(poolOpts.logDir, poolOpts.logDirMaxBytes); err != nil {
				log.Warn("sidecar byte sweep failed", "err", err)
			} else if removed > 0 {
				log.Info("sidecar byte sweep", "removed", removed, "dir", poolOpts.logDir)
			}
		}

		// Calibration dataset retention: the JSONL is not a *.log, so the
		// sweeps above never touch it — trim it to its own byte cap so a
		// long-lived pool cannot grow it forever (oldest rows drop first;
		// the tuning surface reads the freshest evidence).
		if poolOpts.logDir != "" {
			if trimmed, err := executor.TrimCalibrationDataset(
				poolOpts.logDir,
				executor.CalibrationMaxBytes,
			); err != nil {
				log.Warn("calibration trim failed", "err", err)
			} else if trimmed {
				log.Info("calibration trim", "dir", poolOpts.logDir, "cap_bytes", executor.CalibrationMaxBytes)
			}
		}

		if !mintPass("harvest tick", func() {
			res, err := harvester.Run(ctx)
			if err != nil {
				log.Error("harvest failed", "err", err)
			} else {
				for _, enqueued := range res.Enqueued {
					log.Info(
						"harvest: enqueued",
						"repo",
						enqueued.Item.RepoName,
						"item",
						enqueued.Item.Text,
						"task",
						enqueued.TaskID.String(),
					)
				}

				for class, g := range groupedSkips(res.Skipped) {
					if prev, seen := skipLogExamples[class]; seen && prev == g.example {
						continue
					}

					skipLogExamples[class] = g.example
					if class == harvest.ReasonScanFailed {
						// A scan failure means the pool cannot see a repo at
						// all — surface the full reason, not just the class,
						// or a dead deployment reads as a quiet one.
						log.Warn("harvest: skipped", "reason", class, "count", g.count, "example", g.example)

						continue
					}

					log.Info("harvest: skipped", "reason", class, "count", g.count, "example", g.example)
				}

				log.Info("harvest tick done", "repos", res.Repos, "items", res.Items,
					"enqueued", len(res.Enqueued), "skipped", len(res.Skipped))

				deadPool.observe(res)
				observeStarvation(ctx, store, starvation)
				workerDeath.observe()
				frozenSweepers.observe(ctx, store)

				for _, line := range executor.ReapWorktreeOrphans(poolOpts.projectsDir, worktreeInFlight(ctx, store, agentExec)) {
					log.Info("worktree reaper: removed orphan", "target", line)
				}
			}
		}) {
			return
		}

		if sweeper != nil {
			mintPass("review sweep", func() {
				stats, err := sweeper.Sweep(ctx)
				if err != nil {
					log.Error("review sweep failed", "err", err)
				} else if stats.ReviewsEnqueued > 0 || stats.FixesEnqueued > 0 || stats.Skipped > 0 {
					log.Info("review sweep done", "facts", stats.Facts,
						"reviews", stats.ReviewsEnqueued, "known", stats.ReviewsKnown,
						"fixes", stats.FixesEnqueued, "skipped", stats.Skipped)
				}
			})
		}

		mintPass("incident sweep", func() {
			stats, err := incidentPolicy.Sweep(ctx)
			if err != nil {
				log.Error("incident sweep failed", "err", err)
			} else if stats.TasksMinted > 0 || stats.Regressions > 0 || stats.Skipped > 0 {
				log.Info("incident sweep done", "facts", stats.Facts,
					"minted", stats.TasksMinted, "occurrences", stats.Occurrences,
					"regressions", stats.Regressions, "known", stats.Known, "skipped", stats.Skipped)
			}
		})

		if statusSweeper != nil {
			mintPass("status sweep", func() {
				stats, err := statusSweeper.Sweep(ctx)
				if err != nil {
					log.Error("status sweep failed", "err", err)
				} else if stats.ReportsEnqueued > 0 || stats.Skipped > 0 {
					log.Info("status sweep done", "facts", stats.Facts,
						"reports", stats.ReportsEnqueued, "known", stats.ReportsKnown, "skipped", stats.Skipped)
				}
			})
		}

		if dlqfixSweeper != nil {
			mintPass("dlq-fix sweep", func() {
				stats, err := dlqfixSweeper.Sweep(ctx)
				if err != nil {
					log.Error("dlq-fix sweep failed", "err", err)
				} else if stats.FixesEnqueued > 0 || stats.Rescued > 0 || stats.Dismissed > 0 || stats.Skipped > 0 {
					log.Info("dlq-fix sweep done", "facts", stats.Facts,
						"autopsies", stats.FixesEnqueued, "known", stats.FixesKnown,
						"rescued", stats.Rescued, "dismissed", stats.Dismissed, "skipped", stats.Skipped)
				}
			})
		}

		if prioritizeSweeper != nil {
			mintPass("prioritize sweep", func() {
				stats, err := prioritizeSweeper.Sweep(ctx)
				if err != nil {
					log.Error("prioritize sweep failed", "err", err)
				} else if stats.BatchesEnqueued > 0 || stats.VerdictsCached > 0 || stats.Skipped > 0 {
					log.Info("prioritize sweep done", "facts", stats.Facts,
						"batches", stats.BatchesEnqueued, "known", stats.BatchesKnown,
						"verdicts", stats.VerdictsCached, "reprioritized", stats.TasksReprioritized,
						"pruned", stats.CachePruned,
						"skipped", stats.Skipped)
				}
			})
		}

		if depSweeper != nil && time.Since(lastDepSweep) >= poolOpts.depSweepEvery {
			lastDepSweep = time.Now()

			mintPass("dep sweep", func() {
				stats, err := depSweeper.Sweep(ctx)
				if err != nil {
					log.Error("dep sweep failed", "err", err)
				} else if stats.Minted > 0 || stats.Known > 0 || len(stats.Skips) > 0 {
					log.Info(
						"dep sweep done",
						"minted",
						stats.Minted,
						"known",
						stats.Known,
						"skipped",
						len(stats.Skips),
					)
				}
			})
		}

		if docsGatesBridge != nil && time.Since(lastDocsGates) >= poolOpts.docsGatesEvery {
			lastDocsGates = time.Now()

			mintPass("docs-gates sweep", func() {
				stats, err := docsGatesBridge.Sweep(ctx)
				if err != nil {
					log.Error("docs-gates sweep failed", "err", err)
				} else if stats.Minted > 0 || stats.Known > 0 {
					log.Info("docs-gates sweep done",
						"repos", stats.Repos,
						"failed", stats.Failed,
						"minted", stats.Minted,
						"known", stats.Known,
						"skipped", stats.Skipped)
				}
			})
		}

		if cqaBridge == nil {
			return
		}

		mintPass("cqa ingest", func() {
			fixTasks, err := cqaBridge.Collect(ctx)
			if err != nil {
				log.Error("cqa ingest failed", "err", err)

				return
			}

			fresh := 0

			for _, fixTask := range fixTasks {
				got, err := taskQueue.Enqueue(ctx, fixTask.Template)
				if err != nil {
					log.Error("cqa enqueue failed", "key", fixTask.Template.DedupKey, "err", err)

					continue
				}

				if got.Attempts == 0 && got.Status == task.Pending {
					fresh++

					log.Info(
						"cqa: enqueued fix task",
						"repo",
						fixTask.Project,
						"file",
						fixTask.File,
						"issues",
						len(fixTask.Issues),
						"task",
						got.ID.String(),
					)
				}
			}

			if len(fixTasks) > 0 {
				log.Info("cqa tick done", "files", len(fixTasks), "new", fresh)
			}
		})
	}

	var watchTriggers <-chan struct{}

	// Watch-driven harvest trigger: with a daemon addr, subscribe its
	// GET /v1/watch SSE stream so a repo change (an agent commit carrying
	// its TODO_LIST edit) harvests within seconds instead of waiting for
	// --interval. Additive by contract: the ticker below stays the fallback
	// heartbeat and a nil trigger channel blocks its select case forever,
	// so a dead watch stream degrades to interval-only harvesting.
	if poolOpts.discoveryAddr != "" && !poolOpts.once {
		watcher := harvest.NewWatcher(harvest.WatchConfig{
			Addr:          poolOpts.discoveryAddr,
			ProjectsDir:   cfg.ProjectsDir,
			Repos:         cfg.Repos,
			RepoIntervals: cfg.RepoIntervals,
			Log:           log,
		})
		watchTriggers = watcher.Triggers()

		g.Go("discovery-watch", func(ctx context.Context) error { return watcher.Run(ctx) })

		fmt.Fprintf(
			os.Stderr,
			"tq: agent-pool: watch-driven harvest triggers from %s (interval %s stays the fallback)\n",
			poolOpts.discoveryAddr,
			poolOpts.interval,
		)
	}

	// firstTickDone closes once the startup tick's sweeps (harvest,
	// incident, prioritize, dep) have returned: the once-drain must not
	// decide "nothing to do" while that tick is still minting the very
	// work the drain exists to run (a mid-sweep stop killed the planner
	// subprocess and lost the batch).
	firstTickDone := make(chan struct{})

	g.Go("tick", func(ctx context.Context) error {
		runTick()
		close(firstTickDone)

		if poolOpts.once {
			// The once-drain actor decides when the group ends; this actor
			// must not return before that (a clean return would end it).
			<-ctx.Done()

			return nil
		}

		ticker := time.NewTicker(poolOpts.interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return nil
			case <-ticker.C:
				runTick()
			case <-watchTriggers:
				runTick()
			}
		}
	})

	// Claim-time done gate (docs/planning/2026-10-06_18-50 dispatch-done-
	// preflight-gate): the harvester's repo-aware signals decide whether a
	// claimed task is provably already done; nil keeps historical dispatch.
	var donePreflight func(context.Context, task.Task) (bool, string)
	if poolOpts.donePreflight {
		donePreflight = harvester.DonePreflight

		fmt.Fprintln(
			os.Stderr,
			"tq: agent-pool: done-preflight armed (re-fires of landed work complete without an agent run)",
		)
	}

	// Two-writer policy (C15.3): each tick, before harvest, park the
	// pending tasks of repos with a live owner session — claims never
	// race the owner's live worktree.
	if poolOpts.ownerSessPark {
		fmt.Fprintf(
			os.Stderr,
			"tq: agent-pool: owner-session park armed — repos with a live owner session hold pending tasks in %s parks\n",
			poolOpts.ownerSessHold,
		)
	}

	// Claim-wake seam (M7): the store fires after PENDING-landing commits
	// (queue.Waker), so idle loops re-claim in milliseconds instead of
	// waiting out the poll ladder; polls stay the degraded (and
	// cross-process) fallback.
	fmt.Fprintln(
		os.Stderr,
		"tq: agent-pool: claim-wake armed (store commits re-claim immediately; polls stay the fallback)",
	)

	wake := store.Notify()

	pool := worker.New(store, worker.Config{
		Owner:         poolOpts.owner,
		Concurrency:   poolOpts.conc,
		PollInterval:  poolOpts.poll,
		Lease:         poolOpts.lease,
		TaskTimeout:   poolOpts.timeout,
		Executors:     reg,
		Budget:        budgetClaimGate(guard, store, poolOpts.budgetCmd),
		DonePreflight: donePreflight,
		Wake:          wake,
	}, log)

	if poolOpts.once {
		// Timer-friendly mode: as soon as this pool has nothing in flight
		// and no claimable work left, end the group — Start only returns
		// once ctx is done, so Stop alone would leave the process hanging
		// until the next signal. Work claimed by OTHER pools, or gated by a
		// future NotBefore, is left for them / for the next --once run.
		g.Go("once-drain", func(ctx context.Context) error {
			// The startup tick mints this drain's work; deciding before it
			// returned can stop the pool mid-sweep (the once-drain race).
			select {
			case <-ctx.Done():
				return nil
			case <-firstTickDone:
			}

			for {
				select {
				case <-ctx.Done():
					return nil
				case <-time.After(poolOpts.poll):
					// Sweep before the drain check so reviews and status reports
					// of work this drain just completed run in the SAME --once
					// process (idempotent; dedup keeps repeat sweeps free).
					mintPass("drain sweep", func() {
						if sweeper != nil {
							if _, err := sweeper.Sweep(ctx); err != nil {
								log.Error("review sweep failed", "err", err)
							}
						}

						if statusSweeper != nil {
							if _, err := statusSweeper.Sweep(ctx); err != nil {
								log.Error("status sweep failed", "err", err)
							}
						}
					})

					if pool.InFlight() == 0 && !hasClaimableWork(ctx, taskQueue, pool.Owner(), poolOpts.poll) {
						pool.Stop()

						return nil
					}
				}
			}
		})
	}

	g.Go("pool", func(ctx context.Context) error { return pool.Start(ctx) })

	return g.Run()
}

// hasClaimableWork reports whether any task is running under this owner or
// pending and due soon — the drain condition for `tq agent-pool --once`.
// Tasks owned by other pools or scheduled for later do not block the exit.
func hasClaimableWork(ctx context.Context, q *queue.Queue, owner string, poll time.Duration) bool {
	tasks, err := q.List(ctx, queue.Filter{})
	if err != nil {
		return true // fail safe: keep draining rather than exit early
	}

	dueSoon := time.Now().Add(2 * poll)

	for _, t := range tasks {
		if t.Status == task.Running && t.LeaseOwner == owner {
			return true
		}

		if t.Status == task.Pending && !t.NotBefore.After(dueSoon) {
			return true
		}
	}

	return false
}

func repoRootDesc(projectsDir, repos string) string {
	if repos != "" {
		return repos
	}

	return projectsDir
}

// groupedSkips counts skip reasons by their stable class (text before ':').
type skipClass struct {
	count   int
	example string
}

func groupedSkips(skips []harvest.Skipped) map[string]skipClass {
	groups := make(map[string]skipClass)

	for _, skip := range skips {
		class := skip.Reason
		if before, _, ok := strings.Cut(skip.Reason, ":"); ok {
			class = before
		}

		g := groups[class]

		g.count++
		if g.example == "" {
			g.example = truncateSkipReason(skip.Reason)
		}

		groups[class] = g
	}

	return groups
}

func truncateSkipReason(reason string) string {
	const maxLen = 200

	return truncate(reason, maxLen)
}

func printHarvestResult(res harvest.Result) {
	fmt.Printf("tq: harvest: %d repos, %d open items, %d newly enqueued, %d skipped\n",
		res.Repos, res.Items, len(res.Enqueued), len(res.Skipped))
}

// sessionVolume reads the interactive-session lifecycle totals (03-28 §f20):
// opened vs closed session facts, all-time or within the window starting at
// since (zero time = the whole journal).
func sessionVolume(ctx context.Context, store queue.Store, since time.Time) (int64, int64, error) {
	opened, err := store.CountFacts(ctx, journal.SessionOpened, since)
	if err != nil {
		return 0, 0, err
	}

	closed, err := store.CountFacts(ctx, journal.SessionClosed, since)
	if err != nil {
		return 0, 0, err
	}

	return opened, closed, nil
}

// printSessionVolume renders the lifecycle totals; silent while no session
// was ever opened (bare stores stay uncluttered). A non-zero window prints
// the band line beside the all-time totals.
func printSessionVolume(opened, closed int64, windowedOpened, windowedClosed int64, window time.Duration) {
	if opened > 0 {
		fmt.Printf("sessions     %6d opened / %d closed\n", opened, closed)
	}

	if window > 0 && (windowedOpened > 0 || windowedClosed > 0) {
		fmt.Printf("sessions(%s) %d opened / %d closed\n", window, windowedOpened, windowedClosed)
	}
}

func cmdStats(args []string) error {
	fs := flag.NewFlagSet("stats", flag.ExitOnError)
	project := fs.String("project", "", "filter by project")
	status := fs.String("status", "", "filter by status")
	dailyBudget := fs.Int(
		"daily-budget",
		0,
		"agent pool daily enqueue cap to compare today'store spend against (0 = spend shown without a cap)",
	)
	asJSON := fs.Bool("json", false, "JSON output of the stats aggregate (counts, budget, consumer lag)")
	readModel := readModelFlag(
		fs,
		"read the status tallies from the ADR-0019 S3 metaengine projection beside the db (<db>.readmodel.db); default ON — pass --read-model=false to read the queue store directly",
	)

	db := dbFlag(fs)

	since := fs.Duration(
		"since",
		0,
		"window for the session volume band (e.g. 168h for 7d; 0 = all-time totals only)",
	)
	if err := fs.Parse(args); err != nil {
		return err
	}

	dbPath := resolveDB(*db)

	store := mustOpenDB(dbPath)
	defer store.Close()

	ctx := context.Background()

	filter := queue.Filter{}
	if *project != "" {
		filter.Project = project
	}

	if *status != "" {
		st := task.Status(*status)
		filter.Status = &st
	}

	var (
		byStatus  map[string]int
		byProject map[string]map[string]int
	)

	if *readModel {
		// Row 79 — DELIBERATE per-surface exception to the
		// NewProjectionRuntime seam: stats is a LIGHT reader (no fold, no
		// host, no DLQ sidecar), and mounting the full runtime would
		// contend for the projection home's fold lock (a bounded 5s wait)
		// just to read tallies. The self-open stays; the seam owns every
		// surface that FOLDS.
		m, err := readmodel.Open(ctx, readmodel.PathFor(dbPath), store, readmodel.WithDurableCursor())
		if err != nil {
			return err
		}

		defer func() { _ = m.Close() }()

		if err := m.CatchUp(ctx); err != nil {
			return err
		}

		rfilter := readmodel.TaskFilter{Project: filter.Project}
		if filter.Status != nil {
			rfilter.Status = readmodel.StringPtr(string(*filter.Status))
		}

		byStatus, byProject, err = m.Stats(ctx, rfilter)
		if err != nil {
			return err
		}

		// Row 685: a read-only mount (the fold lock is held elsewhere —
		// serve runs) silently serves a possibly-lagging projection; the
		// stats BODY carries the note so operators see it without reading
		// stderr logs.
		if m.ReadOnly() {
			health := m.ProjectionHealth(ctx)
			fmt.Fprintf(
				os.Stderr,
				"projection: read-only mount (fold lock held elsewhere), cursor %d fact(s) behind the journal head\n",
				health.Lag,
			)
		}
	} else {
		var err error

		byStatus, byProject, err = storeStats(ctx, store, filter)
		if err != nil {
			return err
		}
	}

	// Parked = rate-limit parked (pending with a future not_before) — the
	// "11 tasks parked until 19:40" one-glance count (13:29 report f11/f49).
	parked := true

	parkedCount, err := store.CountTasks(ctx, queue.Filter{Project: filter.Project, Parked: &parked})
	if err != nil {
		return err
	}

	head, err := store.HeadSeq(ctx)
	if err != nil {
		return err
	}

	spent := budget.Guard{DailyCap: *dailyBudget}.SpentToday(ctx, store)
	usage := (budget.Guard{}).UsageToday(ctx, store)

	// Open sessions: begun and never closed — the crash-recovery count
	// (03-28 §f9). Read-only observation; closing stays an explicit operator
	// ruling (tq session close / sweep).
	openSessions, err := session.List(ctx, store)
	if err != nil {
		return err
	}

	// Session volume (03-28 §f20): totals over the interactive-session
	// lifecycle facts, alongside the open-session lamp above.
	sessionsOpened, sessionsClosed, err := sessionVolume(ctx, store, time.Time{})
	if err != nil {
		return err
	}

	var windowedOpened, windowedClosed int64
	if *since > 0 {
		windowedOpened, windowedClosed, err = sessionVolume(ctx, store, time.Now().Add(-*since))
		if err != nil {
			return err
		}
	}

	// Loop suspects (P4): tasks whose claim count crossed the anomaly
	// line. The 04-27 diagnosis burned two days of budget on one 164-claim
	// task before anyone looked; this is the one-glance flag for that class.
	suspects := claimSuspects(ctx, store, filter.Project)

	// Verify-deaths by stage (row 797): which verify-gate stage kills
	// runs, from one bounded fact-tail read — the DLQ prompt's
	// verify_stage knowledge surfaced as a stats counter.
	verifyDeaths := verifyDeathsByStage(ctx, store)

	budgetJSON := budgetView{SpentToday: spent, Cap: *dailyBudget}
	if usage.Runs > 0 {
		budgetJSON.SessionUsage = &budgetUsageView{
			Runs:             usage.Runs,
			CostUSD:          usage.CostUSD,
			PromptTokens:     usage.PromptTokens,
			CompletionTokens: usage.CompletionTokens,
			Messages:         usage.Messages,
		}
	}

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")

		return enc.Encode(statsPayload{
			ByStatus:              byStatus,
			ByProject:             byProject,
			Budget:                budgetJSON,
			Lag:                   consumerLag(ctx, store),
			JournalHead:           head,
			Parked:                parkedCount,
			OpenSessions:          len(openSessions),
			SessionsOpened:        int(sessionsOpened),
			SessionsClosed:        int(sessionsClosed),
			ClaimAnomalies:        suspects,
			ClaimAnomalyThreshold: claimAnomalyThreshold,
			VerifyDeathsByStage:   verifyDeaths,
		})
	}

	printStats(byStatus, byProject, *project == "")

	if parkedCount > 0 {
		fmt.Printf("parked       %6d (rate-limit requeues waiting out their window)\n", parkedCount)
	}

	if len(suspects) > 0 {
		fmt.Printf(
			"loop suspects %2d (tasks with more than %d claims: churn class)\n",
			len(suspects),
			claimAnomalyThreshold,
		)

		for _, suspect := range suspects {
			fmt.Printf("              %s  %d claims\n", suspect.ID, suspect.Claims)
		}
	}

	if len(verifyDeaths) > 0 {
		stages := make([]string, 0, len(verifyDeaths))
		for stage := range verifyDeaths {
			stages = append(stages, stage)
		}

		sort.Strings(stages)

		parts := make([]string, 0, len(stages))
		for _, stage := range stages {
			parts = append(parts, fmt.Sprintf("%s=%d", stage, verifyDeaths[stage]))
		}

		fmt.Printf("verify deaths  %s (by gate stage, recent fact window)\n", strings.Join(parts, " "))
	}

	if len(openSessions) > 0 {
		fmt.Printf("open sessions %5d (began, never closed — tq session list)\n", len(openSessions))
	}

	printSessionVolume(sessionsOpened, sessionsClosed, windowedOpened, windowedClosed, *since)

	printBudgetSpend(spent, *dailyBudget, usage, *project != "")
	printConsumerLag(store)

	return nil
}

// statsPayload is the --json shape of `tq stats`: the aggregates a script or
// dashboard consumes, never the raw task list (that is `tq tasks --json`).
type statsPayload struct {
	ByStatus              map[string]int            `json:"by_status"`
	ByProject             map[string]map[string]int `json:"by_project,omitempty"`
	Budget                budgetView                `json:"budget"`
	Lag                   []consumerLagEntry        `json:"consumer_lag,omitempty"`
	JournalHead           int64                     `json:"journal_head"`
	Parked                int                       `json:"parked,omitempty"`
	OpenSessions          int                       `json:"open_sessions,omitempty"`
	SessionsOpened        int                       `json:"sessions_opened,omitempty"`
	SessionsClosed        int                       `json:"sessions_closed,omitempty"`
	ClaimAnomalies        []claimSuspect            `json:"claim_anomalies,omitempty"`
	ClaimAnomalyThreshold int                       `json:"claim_anomaly_threshold,omitempty"`
	// VerifyDeathsByStage counts recent task.failed facts carrying a
	// structured verify stage (gofmt/test/e2e-timeout/run) — the
	// which-gate-stage-kills-runs counter over the bounded fact tail
	// (row 797); absent when the window carries none.
	VerifyDeathsByStage map[string]int `json:"verify_deaths_by_stage,omitempty"`
}

// verifyDeathsByStage counts recent verify-gate attempt deaths by their
// structured verify stage from ONE bounded journal tail read
// (factTailLimit) — not per-task trails. Any task.failed fact carrying a
// non-empty FailureEvidence.VerifyStage is a verify-gate death by
// construction (only SetVerifyFailureEvidence stamps the field); legacy
// facts without structured evidence skip. Best-effort: a read failure
// yields nil (stats still renders).
func verifyDeathsByStage(ctx context.Context, store *sqlite.Store) map[string]int {
	facts, err := store.LastFacts(ctx, factTailLimit)
	if err != nil {
		return nil
	}

	out := map[string]int{}

	for _, fact := range facts {
		if fact.Type != journal.Failed {
			continue
		}

		var evidence executor.FailureEvidence
		if err := json.Unmarshal(fact.Detail, &evidence); err != nil || evidence.VerifyStage == "" {
			continue
		}

		out[evidence.VerifyStage]++
	}

	if len(out) == 0 {
		return nil
	}

	return out
}

// claimAnomalyThreshold mirrors queue.ClaimAnomalyThreshold for the stats
// surface: cmd/tq is replace-free (ADR-0017) and resolves internal/* from
// the last published tag, so the canonical const cannot be imported here
// yet. TestStatsLoopSuspects pins the twins equal under the devmod shim;
// import the canonical const the day a release re-pins the module.
const claimAnomalyThreshold = 20

// claimSuspect is one loop-suspect row: a task whose claim count crossed
// claimAnomalyThreshold (the churn class behind P1).
type claimSuspect struct {
	ID     string `json:"id"`
	Claims int    `json:"claims"`
}

// claimSuspects lists tasks whose claim count exceeds the anomaly line,
// worst first, capped at 10 rows: the P4 detection surface in `tq stats`.
// The status filter is deliberately ignored; a scoped view must not hide
// churn. Census cost is ONE grouped query (Store.ClaimCounts) — the
// per-task facts walk retired with the C16.4 flip.
func claimSuspects(ctx context.Context, store *sqlite.Store, project *string) []claimSuspect {
	counts, err := store.ClaimCounts(ctx)
	if err != nil {
		return nil
	}

	tasks, err := store.List(ctx, queue.Filter{Project: project})
	if err != nil {
		return nil
	}

	suspects := make([]claimSuspect, 0, 4)

	for _, t := range tasks {
		claims := counts[t.ID.String()]
		if claims <= claimAnomalyThreshold {
			continue
		}

		suspects = append(suspects, claimSuspect{ID: t.ID.String(), Claims: claims})
	}

	sort.Slice(suspects, func(i, j int) bool { return suspects[i].Claims > suspects[j].Claims })

	if len(suspects) > 10 {
		suspects = suspects[:10]
	}

	return suspects
}

type budgetView struct {
	SpentToday   int              `json:"spent_today"`
	Cap          int              `json:"cap,omitempty"`
	SessionUsage *budgetUsageView `json:"session_usage,omitempty"`
}

// budgetUsageView is the derived session-usage projection (tokens/cost
// summed from the day's completion facts), omitted while no completion
// carried usage — same presence convention as open_sessions.
type budgetUsageView struct {
	Runs             int     `json:"runs"`
	CostUSD          float64 `json:"cost_usd"`
	PromptTokens     int64   `json:"prompt_tokens"`
	CompletionTokens int64   `json:"completion_tokens"`
	Messages         int     `json:"messages"`
}

type consumerLagEntry struct {
	Consumer string `json:"consumer"`
	Seq      int64  `json:"seq"`
	Lag      int64  `json:"lag"`
}

// consumerLag collects the persisted journal-consumer cursors with their lag
// behind the head (ADR-0009'store observability surface) for the JSON payload.
func consumerLag(ctx context.Context, store *sqlite.Store) []consumerLagEntry {
	entries, err := store.ListWatermarks(ctx)
	if err != nil || len(entries) == 0 {
		return nil
	}

	head, err := store.HeadSeq(ctx)
	if err != nil {
		return nil
	}

	out := make([]consumerLagEntry, 0, len(entries))
	for _, e := range entries {
		out = append(out, consumerLagEntry{Consumer: e.Consumer, Seq: e.Seq, Lag: max(head-e.Seq, 0)})
	}

	return out
}

// printBudgetSpend surfaces the daily-budget projection in the CLI (the web
// UI has a budget card; the text output had nothing). Spent counts today's
// task.enqueued facts — the same projection the pool's budget guard uses.
// The count is always journal-wide, so a scoped table labels the line to
// keep the numbers honest. Usage (when any completion carried derived
// session data) adds the token/cost axis the task count cannot see.
func printBudgetSpend(spent, cap int, usage budget.SessionUsage, scoped bool) {
	label := "budget today"
	if scoped {
		label = "budget today (all projects)"
	}

	if cap > 0 {
		fmt.Printf("\n%s  %d/%d enqueued\n", label, spent, cap)
	} else {
		fmt.Printf("\n%s  %d enqueued (pass --daily-budget N to compare against a cap)\n", label, spent)
	}

	if usage.Runs > 0 {
		fmt.Printf("  %s\n", usage)
	}
}

// printConsumerLag renders the persisted journal-consumer cursors with
// their lag behind the head (ADR-0009's observability surface) — the first
// place to look when a bridge or sweeper looks quiet.
func printConsumerLag(store *sqlite.Store) {
	ctx := context.Background()

	entries, err := store.ListWatermarks(ctx)
	if err != nil || len(entries) == 0 {
		return
	}

	head, err := store.HeadSeq(ctx)
	if err != nil {
		return
	}

	fmt.Println("\nconsumer lag (journal head:", head, ")")

	for _, e := range entries {
		fmt.Printf("  %-52s seq %-8d lag %d\n", e.Consumer, e.Seq, max(head-e.Seq, 0))
	}
}

// narrowCounts narrows a grouped count map to the filter's status: a
// nil status keeps every group, otherwise only the named one survives.
func narrowCounts[K ~string](counts map[K]int, status *task.Status) map[string]int {
	out := make(map[string]int, len(counts))

	for key, n := range counts {
		if status != nil && string(key) != string(*status) {
			continue
		}

		out[string(key)] = n
	}

	return out
}

// storeStats reads the store's GROUP BY count surfaces and narrows them
// to the filter in Go — the pushdowns are O(groups), so narrowing the
// grouped maps beats any filtered re-query. This is the
// --read-model=false escape hatch; the default path reads the projection
// counters (readmodel.Model.Stats).
func storeStats(
	ctx context.Context,
	store *sqlite.Store,
	filter queue.Filter,
) (map[string]int, map[string]map[string]int, error) {
	statusCounts, err := store.StatusCounts(ctx)
	if err != nil {
		return nil, nil, err
	}

	projectCounts, err := store.ProjectCounts(ctx)
	if err != nil {
		return nil, nil, err
	}

	byStatus := narrowCounts(statusCounts, filter.Status)

	byProject := map[string]map[string]int{}

	for project, counts := range projectCounts {
		if filter.Project != nil && project != *filter.Project {
			continue
		}

		if row := narrowCounts(counts, filter.Status); len(row) > 0 {
			byProject[project] = row
		}
	}

	return byStatus, byProject, nil
}

// printStats renders the status table and, when scoped (project filter
// empty), the per-project breakdown.
func printStats(byStatus map[string]int, byProject map[string]map[string]int, scoped bool) {
	fmt.Printf("%-12s %6s\n", "STATUS", "COUNT")

	for _, st := range []string{"pending", "running", "completed", "dead", "cancelled"} {
		if c, ok := byStatus[st]; ok {
			fmt.Printf("%-12s %6d\n", st, c)
		}
	}

	if !scoped || len(byProject) == 0 {
		return
	}

	fmt.Println()
	fmt.Printf("%-28s %8s %8s %8s %8s %8s\n", "PROJECT", "pending", "running", "done", "dead", "cancld")

	projects := make([]string, 0, len(byProject))
	for p := range byProject {
		projects = append(projects, p)
	}

	sort.Strings(projects)

	for _, p := range projects {
		m := byProject[p]
		fmt.Printf("%-28s %8d %8d %8d %8d %8d\n", p,
			m["pending"], m["running"], m["completed"], m["dead"], m["cancelled"])
	}
}

// livenessView is the `tq show` lease-staleness surface (05-30 report c3):
// a running task whose lease expired is a crash-reclaim candidate, and a
// future not_before is a parked task — both look identical to a stalled
// queue from the outside without this.
type livenessView struct {
	LeaseOwner   string `json:"leaseOwner,omitempty"`
	LeaseExpires string `json:"leaseExpires,omitempty"`
	LeaseStale   bool   `json:"leaseStale"`
	NotBefore    string `json:"notBefore,omitempty"`
	Parked       bool   `json:"parked"`
}

func buildLivenessView(t task.Task) livenessView {
	now := time.Now()
	v := livenessView{LeaseOwner: t.LeaseOwner}

	if t.LeaseExpires != nil {
		v.LeaseExpires = t.LeaseExpires.UTC().Format(time.RFC3339)
		v.LeaseStale = now.After(*t.LeaseExpires)
	}

	if !t.NotBefore.IsZero() && t.NotBefore.After(now) {
		v.Parked = true
		v.NotBefore = t.NotBefore.UTC().Format(time.RFC3339)
	}

	return v
}

func cmdShow(args []string) error {
	fs := flag.NewFlagSet("show", flag.ExitOnError)
	commits := fs.Bool(
		"commits",
		false,
		"also scan the task's repo git log for Task-Queue-ID footer commits: 0 = missing footer, >1 = normal (work + close-out), AMBIGUOUS only when a commit also references a FOREIGN task ID; folded_here lists footer-less daemon commits claimed by adjacency, with their changed files (flag order: tq show ID --commits)",
	)
	sessions := fs.Bool(
		"sessions",
		false,
		"print only the task's crush-session lineage (one line per session the fact trail names, first-seen order) instead of the full JSON (flag order: tq show ID --sessions)",
	)

	db := dbFlag(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}

	if fs.NArg() != 1 {
		return errors.New("usage: tq show TASK_ID (a unique prefix works)")
	}

	store := mustOpenDB(resolveDB(*db))
	defer store.Close()

	ctx := context.Background()

	if strings.HasPrefix(fs.Arg(0), "session:") {
		return showSessionView(ctx, store, fs.Arg(0))
	}

	t, err := resolveTask(ctx, store, fs.Arg(0))
	if err != nil {
		// Dispatched-shell trap guard (the 2026-11-09 ask class, mirrored
		// for show): TQ_DB is denylist-stripped from agent shells, so a
		// bare `tq show` silently resolves ./tasks.db and reports
		// "no task" for an id that lives in the dispatching queue. Name
		// the resolved db whenever the fallback (not an explicit --db or
		// TQ_DB) chose it.
		if *db == "" && os.Getenv("TQ_DB") == "" {
			return fmt.Errorf(
				"%w (resolved db: %s — in a dispatched agent shell TQ_DB is stripped, so this is the cwd fallback, likely not the dispatching queue's journal)",
				err,
				resolveDB(*db),
			)
		}

		return err
	}

	// The lineage-only view: sessionLineageLines renders one line per
	// session the fact trail names — the one-glance answer to "which crush
	// sessions did this task's attempts run in, and where did the trail
	// leave each one?".
	if *sessions {
		trail, err := store.FactsForTask(ctx, t.ID.String(), 0)
		if err != nil {
			return err
		}

		for _, line := range sessionLineageLines(sessionLineage(trail)) {
			fmt.Fprintln(os.Stdout, line)
		}

		return nil
	}

	return showTaskJSON(ctx, store, os.Stdout, t, *commits)
}

// showTaskJSON renders one task's full show wire (task, fact trail,
// failure/verify evidence, window, questions, priority, liveness) to w.
// The writer is a parameter so JSON tests need no process-global os.Stdout
// capture: a t.Parallel sibling writing during a global capture window
// corrupted the JSON stream (order-dependence proven at 105c1cb6→0960e857).
func showTaskJSON(ctx context.Context, store *sqlite.Store, w io.Writer, t task.Task, withCommits bool) error {
	// The fact trail carries the structured result detail of completed
	// agent tasks (session id, verify tail).
	trail, err := store.FactsForTask(ctx, t.ID.String(), 0)
	if err != nil {
		return err
	}

	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")

	var (
		commitView  any
		failureView *failureEvidenceView
		sessions    []sessionStop
	)

	if withCommits {
		commitView = commitsForTask(t)
	}

	failureView = buildFailureEvidenceView(ctx, store, t.ID)
	sessions = sessionLineage(trail)

	return enc.Encode(struct {
		Task      task.Task            `json:"task"`
		Facts     []journal.Fact       `json:"facts,omitempty"`
		Result    any                  `json:"result,omitempty"`
		Commits   any                  `json:"commits,omitempty"`
		Failure   *failureEvidenceView `json:"failure,omitempty"`
		Verify    *verifyReceiptView   `json:"verify,omitempty"`
		Window    []statusWindowView   `json:"window,omitempty"`
		Questions []questionView       `json:"questions,omitempty"`
		Priority  priorityProvenance   `json:"priority"`
		Liveness  livenessView         `json:"liveness"`
		Sessions  []sessionStop        `json:"sessions,omitempty"`
	}{
		t, trail, resultDetail(t, trail), commitView, failureView,
		buildVerifyReceiptView(trail), statusWindowFor(t),
		buildQuestionView(trail), buildPriorityProvenance(ctx, store, t, trail), buildLivenessView(t),
		sessions,
	})
}

// statusWindowView is one entry of tq show's status-window section: a
// completed agent task the status report covers, with the per-entry
// outcome (item, commit, files) and the closeout report path the sweeper
// pinned — the JSON answer to "where did this run's report land?".
type statusWindowView struct {
	TaskID      string   `json:"task_id"`
	Item        string   `json:"item,omitempty"`
	Commit      string   `json:"commit,omitempty"`
	Files       []string `json:"files,omitempty"`
	CompletedAt string   `json:"completed_at,omitempty"`
	Report      string   `json:"report,omitempty"`
}

// statusWindowFor decodes a status task's payload into the show view;
// non-status tasks (or a payload that no longer parses) show no window —
// the raw task payload remains the exact record.
func statusWindowFor(t task.Task) []statusWindowView {
	if t.Type != executor.TaskTypeStatus {
		return nil
	}

	var sp executor.StatusPayload
	if err := json.Unmarshal(t.Payload, &sp); err != nil {
		return nil
	}

	window := make([]statusWindowView, 0, len(sp.Completed))
	for _, c := range sp.Completed {
		window = append(window, statusWindowView{
			TaskID:      c.TaskID,
			Item:        c.Item,
			Commit:      c.Commit,
			Files:       c.Files,
			CompletedAt: c.CompletedAt,
			Report:      c.Report,
		})
	}

	return window
}

// showSessionView renders the journal trail of a session's synthetic
// identity (`tq show session:<id>`): the opened/closed facts with their
// decoded details, the attributed commits, and the minted task lineage —
// without requiring a task row to exist.
func showSessionView(ctx context.Context, store *sqlite.Store, arg string) error {
	trail, err := store.FactsForTask(ctx, arg, 0)
	if err != nil {
		return err
	}

	if len(trail) == 0 {
		return fmt.Errorf("no session facts for %q (never begun, or the id is wrong)", arg)
	}

	var opened *session.OpenDetail

	var closed *session.CloseDetail

	for i := range trail {
		switch trail[i].Type {
		case journal.SessionOpened:
			var d session.OpenDetail
			if json.Unmarshal(trail[i].Detail, &d) == nil {
				opened = &d
			}
		case journal.SessionClosed:
			var d session.CloseDetail
			if json.Unmarshal(trail[i].Detail, &d) == nil {
				closed = &d
			}
		}
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")

	return enc.Encode(struct {
		Session string               `json:"session"`
		Opened  *session.OpenDetail  `json:"opened,omitempty"`
		Closed  *session.CloseDetail `json:"closed,omitempty"`
		Facts   []journal.Fact       `json:"facts"`
	}{arg, opened, closed, trail})
}

// questionView is one entry of tq show's questions section: a question
// the task asked (PapDashboard questions) and whether the owner's ruling
// has landed. Open questions are the answer to "why is this task parked?".
type questionView struct {
	Ref       string   `json:"ref"`
	Type      string   `json:"type,omitempty"`
	Question  string   `json:"question"`
	Options   []string `json:"options,omitempty"`
	AskedAt   string   `json:"askedAt,omitempty"`
	ExpiresAt string   `json:"expiresAt,omitempty"`
	Answered  bool     `json:"answered"`
	Answer    string   `json:"answer,omitempty"`
}

// buildQuestionView pairs asked and answered facts by ref — one view per
// question, in asked order (an answered fact without a matching ask still
// shows: the journal is the truth, not the pairing).
func buildQuestionView(trail []journal.Fact) []questionView {
	byRef := map[string]*questionView{}

	order := []string{}

	for _, fact := range trail {
		switch fact.Type {
		case journal.QuestionAsked:
			var d queue.QuestionAskedDetail
			if err := json.Unmarshal(fact.Detail, &d); err != nil || d.Ref == "" {
				continue
			}

			if _, seen := byRef[d.Ref]; seen {
				continue
			}

			v := &questionView{
				Ref: d.Ref, Type: d.Type, Question: d.Question, Options: d.Options,
				AskedAt: fact.Time.UTC().Format(time.RFC3339),
			}
			if d.ExpiresAt > 0 {
				v.ExpiresAt = time.UnixMilli(d.ExpiresAt).UTC().Format(time.RFC3339)
			}

			byRef[d.Ref] = v
			order = append(order, d.Ref)
		case journal.QuestionAnswered:
			var d queue.QuestionAnsweredDetail
			if err := json.Unmarshal(fact.Detail, &d); err != nil || d.Ref == "" {
				continue
			}

			v, seen := byRef[d.Ref]
			if !seen {
				v = &questionView{Ref: d.Ref, Question: d.Question}

				byRef[d.Ref] = v
				order = append(order, d.Ref)
			}

			v.Answered = true
			v.Answer = d.Answer
		}
	}

	if len(order) == 0 {
		return nil
	}

	out := make([]questionView, 0, len(order))
	for _, ref := range order {
		out = append(out, *byRef[ref])
	}

	return out
}

// priorityProvenance is the `tq show` priority section (ADR-0015): what
// the task's priority is, which band it sits in, the cached AI verdict
// behind it (when the item was ever scored), and its reprioritization
// history — the answer to "why is this task ranked here?".
type priorityProvenance struct {
	Current      int                  `json:"current"`
	Band         string               `json:"band"`
	ItemKey      string               `json:"itemKey,omitempty"`
	MarkerLevel  int                  `json:"markerLevel,omitempty"`
	CachedScore  *queue.PriorityScore `json:"cachedScore,omitempty"`
	RepriHistory []repriEvent         `json:"repriHistory,omitempty"`
}

// repriEvent is one distilled task.reprioritized fact.
type repriEvent struct {
	At     string `json:"at"`
	Old    int    `json:"old"`
	New    int    `json:"new"`
	Source string `json:"source"`
	Reason string `json:"reason,omitempty"`
}

// buildPriorityProvenance reads the task's priority story through the
// shared harvest builder and projects it into the `tq show` JSON section.
func buildPriorityProvenance(
	ctx context.Context,
	store *sqlite.Store,
	t task.Task,
	trail []journal.Fact,
) priorityProvenance {
	story := harvest.BuildProvenance(ctx, store, t, trail)

	out := priorityProvenance{
		Current:     story.Current,
		Band:        story.Band,
		ItemKey:     story.ItemKey,
		MarkerLevel: story.MarkerLevel,
		CachedScore: story.Score,
	}

	for _, event := range story.History {
		out.RepriHistory = append(out.RepriHistory, repriEvent{
			At:     event.At.UTC().Format(time.RFC3339),
			Old:    event.Old,
			New:    event.New,
			Source: event.Source,
			Reason: event.Reason,
		})
	}

	return out
}

// commitHit is one git commit carrying the task's Task-Queue-ID footer.
type commitHit struct {
	SHA     string `json:"sha"`
	Author  string `json:"author"`
	Date    string `json:"date"`
	Subject string `json:"subject"`
}

// daemonCommitSubject matches the auto-commit daemon's subject line — the
// only footer-less commits the fold view will claim. Anything else is a
// human commit and stays silent.
var daemonCommitSubject = regexp.MustCompile(`^chore: auto-commit \d+ changed file\(s\) \(heuristic\)$`)

// foldedCommit is a footer-less daemon commit attributed to this task by
// adjacency: it sits directly above or below a footer-bearing work commit,
// so the daemon folded work files into it (the 147bd17 shape).
type foldedCommit struct {
	commitHit

	Relation string   `json:"relation"`
	Files    []string `json:"files,omitempty"`
}

// gitChangedFiles lists one commit's changed paths (the derived-outcome
// diff-tree view); a read failure yields nil — the fold stays listed,
// just without files.
func gitChangedFiles(repo, sha string) []string {
	out, err := exec.Command("git", "-C", repo, "diff-tree", "--no-commit-id", "--name-only", "-r", "--root", sha).
		Output()
	if err != nil {
		return nil
	}

	var files []string

	for line := range strings.SplitSeq(string(out), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			files = append(files, line)
		}
	}

	return files
}

// gitCommitMeta reads one commit's identity fields via `git show -s`;
// ok is false for missing revs (root-commit parent, detached-HEAD child).
func gitCommitMeta(repo, rev string) (commitHit, bool) {
	cmd := exec.Command("git", "-C", repo, "show", "-s",
		"--pretty=format:%H%x09%an%x09%aI%x09%s", rev)

	out, err := cmd.Output()
	if err != nil {
		return commitHit{}, false
	}

	parts := strings.SplitN(strings.TrimSpace(string(out)), "\t", 4)
	if len(parts) < 4 || parts[0] == "" {
		return commitHit{}, false
	}

	return commitHit{SHA: parts[0], Author: parts[1], Date: parts[2], Subject: parts[3]}, true
}

// gitChildCommit returns the commit directly after sha on the path to HEAD
// (oldest first of the remaining rev-list); ok is false when sha is HEAD
// or not an ancestor of it.
func gitChildCommit(repo, sha string) (commitHit, bool) {
	cmd := exec.Command("git", "-C", repo, "rev-list", "--reverse", sha+"..HEAD")

	out, err := cmd.Output()
	if err != nil {
		return commitHit{}, false
	}

	line, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	if line == "" {
		return commitHit{}, false
	}

	return gitCommitMeta(repo, line)
}

// foldedDaemonCommits surfaces footer-less auto-commit-daemon commits
// ADJACENT to the task's footer-bearing commits (parent or child): the
// daemon folded work files into an unreferenced commit, and the plain
// footer scan would stay silent about the gap. Deduped by sha — a daemon
// commit between two footer commits is one fold, not two.
func foldedDaemonCommits(repo string, hits []commitHit) []foldedCommit {
	seen := make(map[string]bool, len(hits))

	for _, h := range hits {
		seen[h.SHA] = true
	}

	var folded []foldedCommit

	claim := func(meta commitHit, relation string) {
		if seen[meta.SHA] || !daemonCommitSubject.MatchString(meta.Subject) {
			return
		}

		seen[meta.SHA] = true
		folded = append(folded, foldedCommit{
			commitHit: meta,
			Relation:  relation,
			// Changed files make the adjacency claim checkable: a fold that
			// carried unrelated files (a concurrent window's daemon commit, the
			// 552a1383 false positive) is visible at a glance.
			Files: gitChangedFiles(repo, meta.SHA),
		})
	}

	for _, h := range hits {
		if parent, ok := gitCommitMeta(repo, h.SHA+"^"); ok {
			claim(parent, "parent")
		}

		if child, ok := gitChildCommit(repo, h.SHA); ok {
			claim(child, "child")
		}
	}

	return folded
}

// commitsForTask scans the task's repo git log for footer commits (the
// queue↔git cross-reference): count 0 means the footer contract was
// breached (work landed unreferenced); count >1 is the normal work +
// close-out shape, and AMBIGUOUS is reserved for commits that also
// reference a FOREIGN task ID (the f26 three-ID cluster class).
// Footer-less daemon commits adjacent to a footer commit surface as
// "folded here" with their changed files.
// foreignTaskRefs collects the OTHER task IDs named in the hit commits'
// footer blocks: a commit referencing two task IDs is a genuine
// cross-reference conflict; several commits each referencing only this
// task are the normal multi-commit shape.
func foreignTaskRefs(repo string, hits []commitHit, own string) []string {
	seen := map[string]bool{}

	for _, h := range hits {
		out, err := exec.Command("git", "-C", repo, "log", "-1", "--format=%B", h.SHA).Output()
		if err != nil {
			continue
		}

		for line := range strings.SplitSeq(string(out), "\n") {
			id, ok := strings.CutPrefix(strings.TrimSpace(line), "Task-Queue-ID: ")
			if !ok || id == own || seen[id] {
				continue
			}

			seen[id] = true
		}
	}

	ids := make([]string, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}

	slices.Sort(ids)

	return ids
}

func commitsForTask(t task.Task) map[string]any {
	repo := struct {
		Repo string `json:"repo"`
	}{}

	if err := json.Unmarshal(t.Payload, &repo); err != nil || repo.Repo == "" {
		return map[string]any{"note": "no repo in payload — footer scan unavailable"}
	}

	if _, err := os.Stat(filepath.Join(repo.Repo, ".git")); err != nil {
		return map[string]any{"note": "repo not accessible: " + repo.Repo}
	}

	cmd := exec.Command("git", "-C", repo.Repo, "log",
		"--pretty=format:%H%x09%an%x09%aI%x09%s", "--grep", "Task-Queue-ID: "+t.ID.String())

	out, err := cmd.Output()
	if err != nil {
		return map[string]any{"note": "git log failed: " + err.Error()}
	}

	var hits []commitHit

	for line := range strings.SplitSeq(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}

		parts := strings.SplitN(line, "\t", 4)
		for len(parts) < 4 {
			parts = append(parts, "")
		}

		hits = append(hits, commitHit{SHA: parts[0], Author: parts[1], Date: parts[2], Subject: parts[3]})
	}

	verdict := "ok: exactly one footer commit"

	// Foreign references are the genuine conflict class: a commit whose
	// footer block names THIS task and a DIFFERENT one (the f26 three-ID
	// cluster). Plain count>1 is the work + close-out norm and must not
	// cry wolf over it.
	foreign := foreignTaskRefs(repo.Repo, hits, t.ID.String())

	switch {
	case len(foreign) > 0:
		verdict = "AMBIGUOUS: commits also reference foreign task IDs (" + strings.Join(foreign, ", ") + ")"
	case len(hits) == 0:
		verdict = "MISSING FOOTER: no commit references this task ID"
	case len(hits) > 1:
		verdict = fmt.Sprintf("ok: %d footer commits (work + close-out is the norm)", len(hits))
	}

	view := map[string]any{"task_id": t.ID.String(), "count": len(hits), "verdict": verdict, "commits": hits}

	if folded := foldedDaemonCommits(repo.Repo, hits); len(folded) > 0 {
		view["folded_here"] = folded
	}

	return view
}

// resolveTask looks a task up by its full ID, falling back to a UNIQUE
// prefix: 34-char IDs are hostile to hand-typing, and every tq ID is a
// ULID (time-ordered, so prefixes stay unambiguous in practice). An
// ambiguous prefix names its candidates instead of guessing.
func resolveTask(ctx context.Context, store *sqlite.Store, arg string) (task.Task, error) {
	t, err := store.Get(ctx, task.ID(arg))
	if err == nil {
		return t, nil
	}

	if !errors.Is(err, task.ErrNotFound) {
		return task.Task{}, err
	}

	tasks, err := store.List(ctx, queue.Filter{})
	if err != nil {
		return task.Task{}, err
	}

	var candidates []task.Task

	for _, cand := range tasks {
		if strings.HasPrefix(cand.ID.String(), arg) {
			candidates = append(candidates, cand)
		}
	}

	switch len(candidates) {
	case 1:
		return candidates[0], nil
	case 0:
		return task.Task{}, fmt.Errorf("no task with id or prefix %q", arg)
	default:
		ids := make([]string, 0, len(candidates))
		for _, cand := range candidates {
			ids = append(ids, cand.ID.String())
		}

		return task.Task{}, fmt.Errorf("prefix %q matches %d tasks — be more specific: %s",
			arg, len(candidates), strings.Join(ids, ", "))
	}
}

// resultDetail decodes a task'store completion-fact detail into its typed result
// (agent self-report, review verdict, status outcome, or prioritize
// verdicts) so `tq show` answers
// "what did the agent actually do" without eyeballing raw JSON. nil for task
// types without a structured result — the raw facts stay in the output.
func resultDetail(t task.Task, trail []journal.Fact) any {
	for _, first := range slices.Backward(trail) {
		if first.Type != journal.Completed || len(first.Detail) == 0 {
			continue
		}

		switch t.Type {
		case executor.TaskTypeAgent:
			var res executor.AgentResult
			if json.Unmarshal(first.Detail, &res) == nil {
				return res
			}
		case executor.TaskTypeReview:
			var res executor.ReviewResult
			if json.Unmarshal(first.Detail, &res) == nil {
				return res
			}
		case executor.TaskTypeStatus:
			var res executor.StatusResult
			if json.Unmarshal(first.Detail, &res) == nil {
				return res
			}
		case executor.TaskTypePrioritize:
			var res executor.PrioritizeResult
			if json.Unmarshal(first.Detail, &res) == nil {
				return res
			}
		}

		return nil
	}

	return nil
}

// cmdDLQ inspects and rescues the dead-letter queue.
func cmdDLQ(args []string) error {
	return runDLQ(args, os.Stdout)
}

// runDLQ is cmdDLQ with the writer parameterized: JSON/evidence tests run
// t.Parallel and render into a bytes.Buffer instead of a captureStdout
// window — a sibling writing to the process-global os.Stdout during a
// capture window corrupted the stream (the showTaskJSON pattern).
func runDLQ(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("dlq", flag.ExitOnError)
	rescue := fs.String("rescue", "", "re-queue this dead task ID")
	rescueAll := fs.Bool("rescue-all", false, "re-queue EVERY dead task (only after a human decided they can succeed)")
	olderThan := fs.Duration("older-than", 0, "with --rescue-all: only tasks dead for at least this long (e.g. 24h)")
	maxAttempts := fs.Int("max-attempts", 3, "attempt budget for rescued task(s)")
	dismiss := fs.String(
		"dismiss",
		"",
		"cancel this dead task ID with a recorded reason (the same disposition the DLQ-autopsy sweeper makes on a wontfix verdict)",
	)
	// art-dupl:accept subcommand prolog: flag registrations tail + dbFlag + Parse is the uniform command opening.; ruling: docs/status/2026-10-05_16-02_art-dupl-t3-tail-zero-dedup-sweep.md a)3
	reason := fs.String("reason", "", "why the task is dismissed; stored in the cancelled fact detail")
	evidenceStage := fs.String(
		"evidence-stage",
		"",
		"list only dead tasks whose failure evidence names this stage class: comma-separated terms with !-negation (e.g. gate-env,!gate-slow); whitespace around each term is tolerated; a negation-only spec keeps everything the negations miss; each term is the evidence stage (agent, verify, command), the verify-gate stage (gofmt, test, e2e-timeout, run), the retry-taxonomy class, or the gate aliases (gate-env, gate-dead, gate-slow)",
	)
	jsonOut := fs.Bool(
		"json",
		false,
		"emit one JSON summary object ({count,total,evidence_read}) then one JSON object per dead task, instead of the text rows; machine row counting (smokes) reads count instead of grepping row text",
	)
	dlqBackoff := fs.Duration(
		"dlq-backoff",
		0,
		"cross-link rows whose repo is in poisoned-repo DLQ backoff, mirroring `tq pool-health`; defaults to the pool config file's dlq-backoff (see --config), else 0 = off",
	)
	configPath := fs.String(
		"config",
		os.Getenv("TQ_POOL_CONFIG"),
		"pool config file whose dlq-backoff seeds the --dlq-backoff default (other keys are ignored; $TQ_POOL_CONFIG; falls back to the bootstrap default ~/.config/tq/pool.conf when it exists)",
	)

	db := dbFlag(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}

	if err := applyPoolHealthConfigDefault(*configPath, fs, dlqBackoff); err != nil {
		return err
	}

	store := mustOpenDB(resolveDB(*db))
	defer store.Close()

	if *rescueAll {
		_, err := rescueAllDead(context.Background(), store, *olderThan, *maxAttempts)

		return err
	}

	if *rescue != "" {
		if err := store.RescueDead(context.Background(), task.ID(*rescue), *maxAttempts); err != nil {
			return err
		}

		fmt.Fprintf(stdout, "rescued %s\n", *rescue)

		return nil
	}

	if *dismiss != "" {
		if err := store.DismissDead(
			context.Background(),
			task.ID(*dismiss),
			strings.TrimSpace(*reason),
			"operator",
		); err != nil {
			return err
		}

		fmt.Fprintf(
			stdout,
			"dismissed %s  (reason recorded on the cancelled fact)\n",
			*dismiss,
		)

		return nil
	}

	tasks, err := listDead(context.Background(), store)
	if err != nil {
		return err
	}

	total := len(tasks)

	// The evidence= suffix costs one FactsForTask trail read per dead
	// task, so an UNFILTERED listing caps the reads (TODO row 1413): a
	// pathologically large DLQ must not turn every `tq dlq` into N journal
	// scans. A deliberate --evidence-stage filter always reads — the
	// operator asked for class forensics — and says so via evidence_read.
	evidence := make(map[task.ID]executor.FailureEvidence, len(tasks))
	// receipts is the verify receipt twin for the same rows, decoded off the
	// SAME trail read: the row carries both, the read cap stays a cap on IO.
	receipts := make(map[task.ID]*verifyReceiptView, len(tasks))
	evidenceRead := true

	if *evidenceStage != "" || len(tasks) <= dlqEvidenceReadCap {
		for _, dead := range tasks {
			evidence[dead.ID], receipts[dead.ID] = dlqForensicsFor(context.Background(), store, dead.ID)
		}
	} else {
		evidenceRead = false

		fmt.Fprintf(
			os.Stderr,
			"evidence read skipped: %d dead tasks exceeds the %d-row cap; rows render without evidence= (narrow with --evidence-stage)\n",
			len(tasks),
			dlqEvidenceReadCap,
		)
	}

	if *evidenceStage != "" {
		if unknown := executor.UnknownEvidenceTerms(*evidenceStage); len(unknown) > 0 {
			fmt.Fprintf(
				os.Stderr,
				"warning: --evidence-stage term(s) match no known stage/verify-stage/alias: %s — a typo silently matches nothing (known terms: %s)\n",
				strings.Join(unknown, ", "),
				strings.Join(executor.KnownEvidenceTerms(), ", "),
			)
		}

		filtered := make([]task.Task, 0, len(tasks))

		for _, dead := range tasks {
			if executor.MatchesEvidenceStageSet(evidence[dead.ID], dead.LastError, *evidenceStage) {
				filtered = append(filtered, dead)
			}
		}

		tasks = filtered
	}

	// Keep the result in its typed variable: converting a nil *DeadlinesError
	// into an error interface would surface as a non-nil interface holding a
	// nil pointer.
	deadlines, deadlinesErr := dlqbackoff.DeadlinesForStore(context.Background(), store, time.Now(), *dlqBackoff)
	if deadlinesErr != nil {
		return deadlinesErr
	}

	if *jsonOut {
		printDLQJSON(stdout, tasks, total, evidence, receipts, deadlines, evidenceRead)

		return nil
	}

	printDLQ(stdout, tasks, deadlines, evidence, receipts)

	return nil
}

// rescueAllDead re-queues every dead task older than olderThan (all if 0).
func rescueAllDead(ctx context.Context, store *sqlite.Store, olderThan time.Duration, maxAttempts int) (int, error) {
	dead, err := listDead(ctx, store)
	if err != nil {
		return 0, err
	}

	rescued := 0

	for _, t := range dead {
		if olderThan > 0 && time.Since(t.UpdatedAt) < olderThan {
			continue
		}

		if err := store.RescueDead(ctx, t.ID, maxAttempts); err != nil {
			return rescued, fmt.Errorf("rescue %s: %w", t.ID, err)
		}

		fmt.Printf("rescued %s  %s\n", t.ID, t.Project+"/"+t.Type)

		rescued++
	}

	fmt.Printf("rescued %d of %d dead task(s)\n", rescued, len(dead))

	return rescued, nil
}

func listDead(ctx context.Context, s *sqlite.Store) ([]task.Task, error) {
	st := task.Dead

	return s.List(ctx, queue.Filter{Status: &st})
}

// dlqEvidenceReadCap bounds the per-dead-task journal reads an UNFILTERED
// `tq dlq` pays for the evidence= suffix (one FactsForTask trail scan per
// dead task): over the cap the read is skipped entirely with a stderr
// note instead of silently rendering a 10k-dead listing at 10k scans
// (TODO row 1413). --evidence-stage runs always read — filtering IS the
// point of that path.
const dlqEvidenceReadCap = 200

// dlqJSONSummary leads the `tq dlq --json` stream: machine consumers
// count rows from `count` (never grep row text — the smoke fleet's
// row-count contract, TODO row 1416), `total` is the pre-filter dead
// population, and `evidence_read` says whether rows carry evidence at
// all (false = over-cap unfiltered run).
type dlqJSONSummary struct {
	Count        int  `json:"count"`
	Total        int  `json:"total"`
	EvidenceRead bool `json:"evidence_read"`
}

// dlqJSONRow is one dead task in the `tq dlq --json` stream, after the
// dlqJSONSummary lead object.
type dlqJSONRow struct {
	ID              string               `json:"id"`
	Project         string               `json:"project"`
	Type            string               `json:"type"`
	Attempts        int                  `json:"attempts"`
	MaxAttempts     int                  `json:"max_attempts"`
	LastError       string               `json:"last_error,omitempty"`
	UpdatedAt       time.Time            `json:"updated_at"`
	Evidence        *failureEvidenceView `json:"evidence,omitempty"`
	Verify          *verifyReceiptView   `json:"verify,omitempty"`
	DLQBackoffUntil *time.Time           `json:"dlq_backoff_until,omitempty"`
}

func printDLQJSON(
	w io.Writer,
	tasks []task.Task,
	total int,
	evidence map[task.ID]executor.FailureEvidence,
	receipts map[task.ID]*verifyReceiptView,
	dlqBackoff map[string]time.Time,
	evidenceRead bool,
) {
	enc := json.NewEncoder(w)

	_ = enc.Encode(dlqJSONSummary{Count: len(tasks), Total: total, EvidenceRead: evidenceRead})

	for _, t := range tasks {
		row := dlqJSONRow{
			ID:          t.ID.String(),
			Project:     t.Project,
			Type:        t.Type,
			Attempts:    t.Attempts,
			MaxAttempts: t.MaxAttempts,
			LastError:   t.LastError,
			UpdatedAt:   t.UpdatedAt,
			Verify:      receipts[t.ID],
		}

		if ev := evidence[t.ID]; !ev.IsZero() {
			row.Evidence = &failureEvidenceView{
				Stage:        ev.Stage,
				VerifyStage:  ev.VerifyStage,
				Class:        ev.Class,
				ExitCode:     ev.ExitCode,
				Tail:         ev.Tail,
				FilesChanged: ev.FilesChanged,
			}
		}

		if until, ok := dlqBackoff[t.Project]; ok {
			backoff := until
			row.DLQBackoffUntil = &backoff
		}

		_ = enc.Encode(row)
	}
}

func printDLQ(
	w io.Writer,
	tasks []task.Task,
	dlqBackoff map[string]time.Time,
	evidence map[task.ID]executor.FailureEvidence,
	receipts map[task.ID]*verifyReceiptView,
) {
	if len(tasks) == 0 {
		fmt.Fprintln(w, "(empty)")

		return
	}

	for _, t := range tasks {
		row := fmt.Sprintf("%s  %-24s attempts=%d/%d  %s",
			t.ID, t.Project+"/"+t.Type, t.Attempts, t.MaxAttempts, truncate(t.LastError, 80))

		if summary := failureEvidenceSummary(evidence[t.ID], t.LastError); summary != "" {
			row += "  evidence=" + summary
		}

		if suffix := verifySuffix(receipts[t.ID]); suffix != "" {
			row += "  " + suffix
		}

		fmt.Fprintln(w, row)

		if until, ok := dlqBackoff[t.Project]; ok {
			fmt.Fprintf(w, "       ↳ poisoned: repo in DLQ backoff until %s (%s)\n",
				until.Format(time.RFC3339), dlqbackoff.PoisonedAdvice)
		}
	}
}

// partitionFlags moves flag tokens ahead of positional arguments:
// flag.Parse stops at the first positional, so the documented
// `tq cancel <task-id> --reason why` order needs its flags hoisted to
// parse. valued names the flags that consume the following token;
// `--flag=value` forms need no lookahead.
func partitionFlags(args []string, valued map[string]bool) []string {
	var flags, positional []string

	for i := 0; i < len(args); i++ {
		a := args[i]
		if len(a) > 1 && a[0] == '-' {
			flags = append(flags, a)

			name := strings.TrimLeft(a, "-")
			if !strings.Contains(name, "=") && valued[name] && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}

			continue
		}

		positional = append(positional, a)
	}

	return append(flags, positional...)
}

func cmdCancel(args []string) error {
	fs := flag.NewFlagSet("cancel", flag.ExitOnError)

	force := fs.Bool(
		"force",
		false,
		"running tasks: request a cooperative cancel (observed at the worker's next heartbeat)",
	)

	reason := fs.String(
		"reason",
		"",
		"why the task is cancelled; stored in the cancel fact detail for forensics",
	)

	db := dbFlag(fs)
	if err := fs.Parse(partitionFlags(args, map[string]bool{"reason": true, "db": true})); err != nil {
		return err
	}

	if fs.NArg() != 1 {
		return errors.New("usage: tq cancel TASK_ID [--force] [--reason WHY]")
	}

	store := mustOpenDB(resolveDB(*db))
	defer store.Close()

	ctx := context.Background()

	t, err := resolveTask(ctx, store, fs.Arg(0))
	if err != nil {
		return err
	}

	taskID := t.ID

	switch t.Status {
	case task.Pending:
		return store.Cancel(ctx, taskID, *reason)
	case task.Running:
		if !*force {
			return fmt.Errorf(
				"task %s is running; pass --force to request a cooperative cancel (the worker stops it at its next heartbeat)",
				taskID,
			)
		}

		if err := store.CancelRunning(ctx, taskID, *reason); err != nil {
			return err
		}

		fmt.Println("cancel requested; the executing worker will stop the task at its next heartbeat")

		return nil
	default:
		return fmt.Errorf("task %s is %s (terminal); nothing to cancel", taskID, t.Status)
	}
}

// cmdFacts prints journal facts with seq/type filters.
// factJSONView is the `tq facts --json` wire shape: identical fields to
// journal.Fact, but Detail stays embedded JSON (jsontext.Value) — the
// domain fact's Detail is plain bytes since the S2 alias flip, and the
// command's pre-existing base64-free wire format is preserved here.
type factJSONView struct {
	Seq int64 `json:"seq"`
	//cqrs-lint:ignore(C013) render-only JSON view (`tq facts --json`), never stored; Time marshals RFC3339 with offset from unix-milli UTC journal stamps
	Time    time.Time        `json:"time"`
	TaskID  string           `json:"taskId"`
	Type    journal.FactType `json:"type"`
	Owner   string           `json:"owner,omitempty"`
	Attempt int              `json:"attempt,omitempty"`
	Error   string           `json:"error,omitempty"`
	Detail  jsontext.Value   `json:"detail,omitempty"`
}

func factJSONViews(facts []journal.Fact) []factJSONView {
	views := make([]factJSONView, len(facts))
	for i, f := range facts {
		views[i] = factJSONView{
			Seq:     f.Seq,
			Time:    f.Time,
			TaskID:  f.TaskID,
			Type:    f.Type,
			Owner:   f.Owner,
			Attempt: f.Attempt,
			Error:   f.Error,
			Detail:  jsontext.Value(f.Detail),
		}
	}

	return views
}

func cmdFacts(args []string) error {
	fs := flag.NewFlagSet("facts", flag.ExitOnError)
	after := fs.Int64("after", 0, "only facts with seq > this")
	asJSON := fs.Bool("json", false, "JSON output of the fact list (full detail, non-truncating)")
	asCQRS := fs.Bool(
		"cqrs",
		false,
		"render the facts as go-cqrs-lite journal events (JSON array; see internal/journal/cqrs)",
	)
	withDetail := fs.Bool(
		"detail",
		false,
		"print each fact's full detail JSON verbatim below its line (multi-line tails stay intact)",
	)
	withCommits := fs.Bool(
		"commits",
		false,
		"after the fact lines, scan every mentioned task's repo git log for Task-Queue-ID footer commits (the tq show --commits cross-reference, journal-wide)",
	)
	// art-dupl:accept subcommand prolog: flag registrations tail + dbFlag + Parse is the uniform command opening.; ruling: docs/status/2026-10-05_16-02_art-dupl-t3-tail-zero-dedup-sweep.md a)3
	typeFilter := fs.String(
		"type",
		"",
		"only facts of these types (comma-separated, e.g. --type session.opened,session.closed)",
	)

	db := dbFlag(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}

	if *withCommits && (*asJSON || *asCQRS) {
		return errors.New("tq facts --commits renders human output only; drop --json/--cqrs")
	}

	s := mustOpenDB(resolveDB(*db))
	defer s.Close()

	facts, err := s.Facts(context.Background(), *after, 0)
	if err != nil {
		return err
	}

	facts = filterFactsByType(facts, *typeFilter)

	if *asCQRS {
		return printCQRSEvents(facts)
	}

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")

		return enc.Encode(factJSONViews(facts))
	}

	for _, f := range facts {
		fmt.Println(formatFact(f))

		if *withDetail {
			fmt.Println(formatFactDetail(f))
		}
	}

	fmt.Printf("(%d facts)\n", len(facts))

	if *withCommits {
		printFactCommitViews(s, facts)
	}

	return nil
}

// filterFactsByType keeps only facts whose type is named in the
// comma-separated filter (`tq facts --type session.opened,session.closed`).
// An empty filter is a no-op.
func filterFactsByType(facts []journal.Fact, filter string) []journal.Fact {
	if filter == "" {
		return facts
	}

	wanted := make(map[string]bool)

	for typ := range strings.SplitSeq(filter, ",") {
		wanted[strings.TrimSpace(typ)] = true
	}

	return slices.DeleteFunc(facts, func(fact journal.Fact) bool { return !wanted[string(fact.Type)] })
}

// printFactCommitViews runs the footer cross-reference (tq show --commits)
// for every DISTINCT task mentioned in the fact range, first appearance
// order (16-00 report f29: the show-only surface missed the facts-first
// workflow). One git log per task — an explicit operator flag, not a
// default pass.
func printFactCommitViews(s *sqlite.Store, facts []journal.Fact) {
	seen := map[string]bool{}

	var ids []string

	for _, f := range facts {
		if f.TaskID == "" || seen[f.TaskID] {
			continue
		}

		seen[f.TaskID] = true
		ids = append(ids, f.TaskID)
	}

	if len(ids) == 0 {
		return
	}

	fmt.Println()
	fmt.Println("footer cross-reference (Task-Queue-ID commits per task):")

	for _, id := range ids {
		t, err := s.Get(context.Background(), task.ID(id))
		if err != nil {
			fmt.Printf("  %s  (task record gone — synthetic or pruned)\n", id)

			continue
		}

		view := commitsForTask(t)

		verdict, _ := view["verdict"].(string)
		if verdict == "" {
			verdict, _ = view["note"].(string)
		}

		fmt.Printf("  %s  %s\n", id, verdict)
	}
}

// cqrsEventJSON is the wire shape of one go-cqrs-lite journal event as
// rendered by `tq facts --cqrs` (the payload stays raw fact JSON).
type cqrsEventJSON struct {
	ID         string         `json:"id"`
	Type       string         `json:"type"`
	StreamID   string         `json:"streamId"`
	StreamType string         `json:"streamType"`
	Version    uint64         `json:"version"`
	OccurredAt time.Time      `json:"occurredAt"`
	Payload    jsontext.Value `json:"payload"`
}

func printCQRSEvents(facts []journal.Fact) error {
	events, err := cqrs.NewFactJournal(cqrs.NewSliceSource(facts)).ReadAll(context.Background())
	if err != nil {
		return err
	}

	out := make([]cqrsEventJSON, 0, len(events))

	for _, evt := range events {
		out = append(out, cqrsEventJSON{
			ID:         evt.ID().String(),
			Type:       string(evt.Type()),
			StreamID:   evt.StreamID().Get(),
			StreamType: string(evt.StreamType()),
			Version:    uint64(evt.Version()),
			OccurredAt: evt.OccurredAt(),
			Payload:    jsontext.Value(evt.Payload()),
		})
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")

	return enc.Encode(out)
}

// formatFactDetail renders a fact's detail JSON verbatim and non-truncated
// (multi-line verify tails stay intact), aligned under its fact line.
func formatFactDetail(f journal.Fact) string {
	if len(f.Detail) == 0 {
		return "       detail: (none)"
	}

	return "       detail: " + string(f.Detail)
}

// formatFact renders one journal fact for humans. Dead-letter facts carry
// their error class ("permanent" vs "exhausted") in Detail; show it so an
// operator can tell "the task is broken" from "the budget ran out".
func formatFact(fact journal.Fact) string {
	line := fmt.Sprintf("%5d %s %s %-20s %s %s",
		fact.Seq, fact.Time.Format(time.RFC3339), fact.TaskID, fact.Type, fact.Owner, fact.Error)

	var d struct {
		Class  string `json:"class"`
		Effect string `json:"effect"`
	}
	if len(fact.Detail) > 0 && json.Unmarshal(fact.Detail, &d) == nil {
		if d.Class != "" {
			line += " [class=" + d.Class + "]"
		}

		// task.released carries the prior attempt's effect disposition
		// (journal.ReleasedDetail): surface it so a crash-reclaim is
		// distinguishable from a clean re-run at a glance.
		if d.Effect != "" {
			line += " [effect=" + d.Effect + "]"
		}
	}

	return line
}

// cmdWatermarks administers persisted journal-consumer cursors. `show`
// lists every consumer's checkpoint with its lag behind the journal head;
// `set` rewrites one cursor — a rewind forces replay, and the seq-derived
// idempotency keys downstream make replay safe (the bridge re-sends
// bit-identical requests).
func cmdWatermarks(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: tq watermarks show | set CONSUMER SEQ")
	}

	switch args[0] {
	case "show":
		// art-dupl:accept subcommand wiring: per-branch FlagSet + dbFlag + Parse is the no-framework CLI idiom.; ruling: docs/status/2026-10-05_16-02_art-dupl-t3-tail-zero-dedup-sweep.md a)3
		fs := flag.NewFlagSet("watermarks show", flag.ExitOnError)

		db := dbFlag(fs)
		if err := fs.Parse(args[1:]); err != nil {
			// art-dupl:accept subcommand wiring: parse-err + open + defer-Close is the uniform store-command opening.; ruling: docs/status/2026-10-05_16-02_art-dupl-t3-tail-zero-dedup-sweep.md a)3
			return err
		}

		store := mustOpenDB(resolveDB(*db))
		defer store.Close()

		entries, err := store.ListWatermarks(context.Background())
		if err != nil {
			return err
		}

		if len(entries) == 0 {
			fmt.Println("(no watermarks)")

			return nil
		}

		head, err := store.HeadSeq(context.Background())
		if err != nil {
			return err
		}

		for _, entry := range entries {
			lag := max(head-entry.Seq, 0)

			state := fmt.Sprintf("lag %-6d", lag)
			if lag == 0 {
				state = "current "
			}

			fmt.Printf("%-52s %8d  %s  updated %s\n",
				entry.Consumer, entry.Seq, state, time.UnixMilli(entry.UpdatedAt).Format(time.RFC3339))
		}

		// A lagging cursor is ambiguous by design: cursors only advance
		// while their consumer'store process runs, so "lagging" may just mean
		// "off" (entry.g. a status loop disabled via --status-every 0).
		fmt.Println("(a lagging consumer may simply be off — cursors only advance while their process runs)")

		return nil

	case "set":
		// art-dupl:accept subcommand wiring: per-branch FlagSet + dbFlag + Parse is the no-framework CLI idiom.; ruling: docs/status/2026-10-05_16-02_art-dupl-t3-tail-zero-dedup-sweep.md a)3
		fs := flag.NewFlagSet("watermarks set", flag.ExitOnError)

		db := dbFlag(fs)
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}

		rest := fs.Args()
		if len(rest) != 2 {
			return errors.New("usage: tq watermarks set CONSUMER SEQ [--db PATH]")
		}

		seq, err := strconv.ParseInt(rest[1], 10, 64)
		if err != nil || seq < 0 {
			return fmt.Errorf("invalid seq %q: must be a non-negative integer", rest[1])
		}

		store := mustOpenDB(resolveDB(*db))
		defer store.Close()

		if err := store.SetWatermark(context.Background(), rest[0], seq); err != nil {
			return err
		}

		fmt.Printf(
			"watermark %s -> %d (replays facts after this seq on the next consumer start; re-sends are idempotent)\n",
			rest[0],
			seq,
		)

		return nil

	default:
		return fmt.Errorf("unknown watermarks subcommand %q (show | set)", args[0])
	}
}

func cmdTail(args []string) error {
	fs := flag.NewFlagSet("tail", flag.ExitOnError)
	after := fs.Int64("after", 0, "only facts with seq > this")
	follow := fs.Bool("f", false, "follow (live)")

	db := dbFlag(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}

	store := mustOpenDB(resolveDB(*db))
	defer store.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	for {
		facts, err := store.Facts(ctx, *after, 0)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}

			return err
		}

		for _, f := range facts {
			fmt.Println(formatFact(f))
			*after = f.Seq
		}

		if !*follow {
			return nil
		}

		select {
		case <-ctx.Done():
			return nil
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}

	return s[:n] + "…"
}

// cmdAPI runs the production write API (ADR-0008): POST /api/v1/tasks,
// GET /api/v1/stats, token-gated. Unlike `serve` the token is REQUIRED
// (this surface exists to be exposed to other machines).
func cmdAPI(args []string) error {
	fs := flag.NewFlagSet("api", flag.ExitOnError)
	addr := fs.String("addr", "127.0.0.1:8091", "listen address")
	authToken := fs.String("auth-token", os.Getenv("TQ_API_TOKEN"),
		"REQUIRED bearer token for every request (env $TQ_API_TOKEN)")

	readModel := readModelFlag(
		fs,
		"serve GET /api/v1/stats from the ADR-0019 S3 metaengine projection (<db>.readmodel.db); default ON — pass --read-model=false for the queue store",
	)

	db := dbFlag(fs)

	storeVal := storeFlag(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}

	deployment, err := resolveDeployment(*storeVal, *db, *readModel)
	if err != nil {
		return err
	}

	s := mustOpenStore(deployment)
	defer s.Close()

	shutdownTracing, err := setupTracing("tq-api")
	if err != nil {
		return err
	}
	defer func() { _ = flushTracing(shutdownTracing) }()

	server, err := httpapi.New(s, *authToken, nil)
	if err != nil {
		return err
	}

	// Arm the ReportError command (ADR-0021): POST /api/v1/errors clips,
	// validates, fingerprints, and appends error.observed facts; the
	// incident policy in the agent pool reacts to them.
	server.UseErrorRecorder(incident.NewRecorder(s))

	if *readModel {
		if err := server.UseReadModel(context.Background(), deployment); err != nil {
			return err
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	fmt.Fprintf(os.Stderr, "tq: write API on http://%s (token required)\n", *addr)
	// The lockout policy line (row 205): misconfigured producers hit the
	// 429 + Retry-After surface without reading the source — the startup
	// banner names the exact knobs, and every lock also WARNs to stderr.
	fmt.Fprintf(
		os.Stderr,
		"tq: auth lockout: %d failed attempts lock the client IP for %s (429 + Retry-After; resets on a valid token)\n",
		lockout.DefaultMaxHits,
		lockout.DefaultLockout,
	)

	return server.ListenAndServe(
		ctx,
		*addr,
	) //cqrs-lint:ignore(E016) httpapi mounts GET /api/v1/healthz inside the token gate (route-pinned in httpapi tests); stack.Bundle is not part of this architecture
}

// cmdIncidents lists the folded incident read model (ADR-0021): every
// error fingerprint with occurrences, status, and minted fix tasks.
// Read-only — it folds the journal and touches no watermarks.
func cmdIncidents(args []string) error {
	fs := flag.NewFlagSet("incidents", flag.ExitOnError)
	asJSON := fs.Bool("json", false, "JSON output of the incident list")

	db := dbFlag(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}

	s := mustOpenDB(resolveDB(*db))
	defer s.Close()

	state, err := incident.FoldAll(context.Background(), s)
	if err != nil {
		return err
	}

	incidents := state.Incidents()

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")

		return enc.Encode(incidents)
	}

	if len(incidents) == 0 {
		fmt.Println("(no incidents)")

		return nil
	}

	fmt.Printf("%-18s %-14s %5s %4s  %-14s %s\n",
		"FINGERPRINT", "STATUS", "OCC", "REG", "PROJECT", "MESSAGE")

	for _, inc := range incidents {
		msg := inc.Message
		if i := strings.IndexByte(msg, '\n'); i >= 0 {
			msg = msg[:i]
		}

		if len(msg) > 60 {
			msg = msg[:60]
		}

		fmt.Printf("%-18s %-14s %5d %4d  %-14s %s\n",
			inc.Fingerprint, inc.Status, inc.Occurrences, inc.Regressions, inc.Project, msg)

		for _, m := range inc.Mints {
			fmt.Printf("  task %s prio=%d regression=%v outcome=%s\n",
				m.TaskID, m.Priority, m.Regression, firstNonEmpty(m.Outcome, "running"))
		}
	}

	return nil
}

func firstNonEmpty(s, fallback string) string {
	if s == "" {
		return fallback
	}

	return s
}

// version is overridden at build time (-ldflags "-X main.version=...");
// "dev" marks an untagged go-build checkout, where debug.ReadBuildInfo
// still reports the VCS revision.
// priorityFromImportance is the sole --priority-from mode value
// (ADR-0015): markers always apply; it additionally resolves priorities
// from each repo's .config/metadata.yaml importance.
const priorityFromImportance = "importance"

var version = "dev"

// vcsRev is the commit rev injected at nix-build time (-ldflags
// "-X main.vcsRev=..."): the nix build filters .git out of the source, so
// debug.ReadBuildInfo carries no vcs.revision there and the deployed
// binary would otherwise print no rev at all.
var vcsRev = ""

func cmdVersion(args []string) error {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		fmt.Printf("tq %s (no build info)\n", version)

		return nil
	}

	rev := vcsRev

	if rev == "" {
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" && s.Value != "" {
				rev = s.Value
			}
		}
	}

	// The dirty suffix must survive the display cap WHOLE: an unconditional
	// 12-char cut turned "939d98b1-dirty" into "939d98b-dirt" (a suffix that
	// no longer says what it means) and dropped the suffix entirely on long
	// hashes. Cap the hash part, then append the suffix untouched.
	revSuffix := ""
	if i := strings.Index(rev, "-"); i >= 0 {
		revSuffix = rev[i:]
		rev = rev[:i]
	}

	if len(rev) > 12 {
		rev = rev[:12]
	}

	rev += revSuffix

	vcs := ""
	if rev != "" {
		vcs = " (" + rev + ")"
	}

	fmt.Printf("tq %s%s, %s\n", version, vcs, info.GoVersion)

	return nil
}

// projectionPump adapts the composition root's ProjectionRuntime (fields,
// not methods) to the narrow webui.ProjectionPump seam: webui consumes the
// folded model and a Run lifecycle without importing composition.
type projectionPump struct {
	rt *composition.ProjectionRuntime
}

func (p *projectionPump) Model() *readmodel.Model { return p.rt.Model }

func (p *projectionPump) Run(ctx context.Context, notify func(cursor int64)) error {
	defer func() { _ = p.rt.Close() }()

	if p.rt.Host == nil {
		// Read-only mount (the fold lock went to another folder): no host
		// to start and no fold to watch — the model never applies facts,
		// so WatchSeq would never fire. Hold the pump open so the demoted
		// server keeps serving the mounted model's reads until shutdown
		// (nil here was a SIGSEGV: second `tq serve` against a live
		// deployment, smoke auth phase 2026-10-25).
		<-ctx.Done()

		return ctx.Err()
	}

	if err := p.rt.Host.Start(ctx); err != nil {
		return fmt.Errorf("start projection host: %w", err)
	}

	updates := p.rt.Model.WatchSeq(ctx)

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case _, ok := <-updates:
			if !ok {
				return nil
			}

		drain:
			for {
				select {
				case _, ok := <-updates:
					if !ok {
						break drain
					}
				default:
					break drain
				}
			}

			notify(p.rt.Model.JournalCursor())
		}
	}
}

// serveOpts holds every cmdServe flag's parsed value; newServeFlagSet
// registers them and config folds them into the webui.Config — one seam,
// so a flag-name or field-name drift is a compile error and a parse test
// (serve_flags_test.go) pins the whole wiring.
type serveOpts struct {
	addr        *string
	poll        *time.Duration
	verbose     *bool
	authToken   *string
	allowWrites *bool
	readModel   *bool
	dlqBackoff  *time.Duration
	configPath  *string
	dailyBudget *int
	crushServer *string
	alertURL    *string
	alertKey    *string
	metrics     *bool
	store       *string
	db          *string
}

// newServeFlagSet builds the serve flag set with every flag registered
// exactly as cmdServe has always presented them (defaults include the
// env fallbacks).
func newServeFlagSet() (*flag.FlagSet, *serveOpts) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	o := &serveOpts{}
	o.addr = fs.String("addr", webui.DefaultAddr, "listen address (default: localhost only)")
	o.poll = fs.Duration("poll", webui.DefaultPoll, "journal tail interval")
	o.verbose = fs.Bool("verbose", false, "log every HTTP request (method, path, status, duration) to stderr")
	o.authToken = fs.String(
		"auth-token",
		os.Getenv("TQ_SERVE_TOKEN"),
		"require this token on every request (Authorization: Bearer or ?token=); required for non-loopback --addr (env $TQ_SERVE_TOKEN)",
	)
	o.allowWrites = fs.Bool(
		"allow-writes",
		os.Getenv("TQ_SERVE_WRITES") == "1",
		"enable admin actions in the dashboard (cancel pending/running, rescue dead; env $TQ_SERVE_WRITES=1); CSRF-guarded, and non-loopback binds still require --auth-token",
	)
	o.readModel = readModelFlag(
		fs,
		"serve the aggregate reads and live notifications from the ADR-0019 S3 metaengine projection (<db>.readmodel.db); default ON — --read-model=false falls back to the hand journal tailer (row-rich views stay store-backed either way)",
	)
	o.dlqBackoff = fs.Duration(
		"dlq-backoff",
		0,
		"surface repos in poisoned-repo DLQ backoff on the dashboard (nowband chip + panel above the dead-letter queue), mirroring `tq pool-health`; defaults to the pool config file's dlq-backoff (see --config), else 0 = off",
	)
	o.configPath = fs.String(
		"config",
		os.Getenv("TQ_POOL_CONFIG"),
		"pool config file whose dlq-backoff seeds the --dlq-backoff default (other keys are ignored; $TQ_POOL_CONFIG; falls back to the bootstrap default ~/.config/tq/pool.conf when it exists)",
	)
	o.dailyBudget = fs.Int(
		"daily-budget",
		0,
		"daily agent-task cap: when set, the dashboard renders the live budget meter (spent today vs cap) in the stats nowband; 0 = meter hidden",
	)
	o.crushServer = fs.String(
		"crush-server",
		"",
		"unix socket of a running `crush server` to light the live-agents pane (L2 observability, default OFF): /agents/live streams distilled tool events from routed runs into an append-only pane (race-attach with reconnect); can share the agent-pool --crush-server socket; empty = pane hidden and /agents/live serves 503 (docs/planning/2026-10-30_04-43_crush-client-server-relations.md §L2)",
	)
	o.alertURL = fs.String(
		"alert-url",
		os.Getenv("TQ_PAP_URL"),
		"PapDashboard base URL: health status transitions (store down, wedged fold, fold-follower demotion, recovery) raise/resolve alerts there — the same deployment the agent pool's --alert-url targets ($TQ_PAP_URL)",
	)
	o.alertKey = fs.String(
		"alert-api-key",
		os.Getenv("TQ_PAP_API_KEY"),
		"PapDashboard API key for --alert-url (Bearer; $TQ_PAP_API_KEY)",
	)
	o.metrics = fs.Bool(
		"health-metrics",
		false,
		"expose Prometheus series at /health/metrics (read-only; rides the same security headers + auth gate as every health route; default off)",
	)
	o.db = dbFlag(fs)
	o.store = storeFlag(fs)

	return fs, o
}

// config folds the parsed serve flags into the webui.Config; the version
// is passed in so the fold stays pure and testable with an arbitrary
// version (2026-11-13 report §f29).
func (o *serveOpts) config(version string) webui.Config {
	return webui.Config{
		Addr:        *o.addr,
		Poll:        *o.poll,
		Version:     version,
		RequestLog:  *o.verbose,
		AuthToken:   *o.authToken,
		AllowWrites: *o.allowWrites,
		DailyBudget: *o.dailyBudget,
		DLQBackoff:  *o.dlqBackoff,
		CrushServer: *o.crushServer,
		AlertURL:    *o.alertURL,
		AlertAPIKey: *o.alertKey,
		Metrics:     *o.metrics,
	}
}

func cmdServe(args []string) error {
	fs, opts := newServeFlagSet()
	if err := fs.Parse(args); err != nil {
		return err
	}

	if err := applyPoolHealthConfigDefault(*opts.configPath, fs, opts.dlqBackoff); err != nil {
		return err
	}

	deployment, err := resolveDeployment(*opts.store, *opts.db, *opts.readModel)
	if err != nil {
		return err
	}

	dbPath := deployment.DBPath

	store := mustOpenStore(deployment)

	shutdownTracing, err := setupTracing("tq-serve")
	if err != nil {
		_ = store.Close() //cqrs-lint:ignore(C023) failed-open cleanup; the knob error below is the outcome

		return err
	}

	var flushOnce sync.Once

	flushTracingOnce := func() error {
		var err error

		flushOnce.Do(func() { err = flushTracing(shutdownTracing) })

		return err
	}

	defer func() { _ = flushTracingOnce() }()

	var demoted bool

	cfg := opts.config(version)

	if *opts.readModel {
		rt, rtErr := composition.NewProjectionRuntime(context.Background(), store, deployment)
		if rtErr != nil {
			_ = store.Close() //cqrs-lint:ignore(C023) failed-open cleanup; the runtime error below is the outcome

			return rtErr
		}

		demoted = rt.Host == nil

		cfg.ReadModelPath = readmodel.PathFor(dbPath)

		cfg.Pump = &projectionPump{rt: rt}
		defer func() {
			// Audit (CI-red triage batch): the runtime owns the
			// projection-home flock — release it if anything between
			// construction and g.Run() fails instead of riding on
			// process exit to drop the lock. ProjectionRuntime.Close
			// nils its fields, so the serving path's second Close in
			// projectionPump.Run is a no-op.
			_ = rt.Close()
		}()
	}

	if err := cfg.Validate(); err != nil {
		_ = store.Close() //cqrs-lint:ignore(C023) failed-open cleanup; the validation error below is the outcome

		return err
	}

	// ADR-0019 S4 (endgame P4): when the read model serves, the runtime is
	// composed under the go-cqrs-lite system/ root — it owns the
	// projection-home engine (<db>.readmodel.db) and, via GracefulClose,
	// the close ordering AFTER the runactor actors stop (map §4c: adopt
	// per surface; agent-pool keeps its own first-exit semantics).
	var sys *system.System

	if *opts.readModel {
		composed, err := composition.New(context.Background(), deployment)
		if err != nil {
			return err
		}

		sys = composed
	}

	// One signal story (runactor): the interrupt actor cancels the http
	// actor, teardown closes the store after the server has fully stopped.
	g := runactor.New(context.Background())
	g.InterruptOn(os.Interrupt, syscall.SIGTERM)
	g.OnShutdown(func() error {
		flushErr := flushTracingOnce()
		if sys != nil {
			return errors.Join(flushErr, store.Close(), sys.GracefulClose(context.Background()))
		}

		return errors.Join(flushErr, store.Close())
	})

	server := webui.New(store, cfg)

	if demoted {
		server.MarkFoldFollower()
		fmt.Fprintf(os.Stderr, "%s%s%s\n", webui.BannerPrefix, *opts.addr, webui.BannerFoldFollowerSuffix)
	}

	g.Go("http", func(ctx context.Context) error { return server.Run(ctx) })

	if *opts.allowWrites {
		fmt.Fprintf(os.Stderr, "%s%s%s\n", webui.BannerPrefix, *opts.addr, webui.BannerWritesSuffix)
	} else {
		fmt.Fprintf(os.Stderr, "%s%s%s\n", webui.BannerPrefix, *opts.addr, webui.BannerReadOnlySuffix)
	}

	return g.Run()
}
