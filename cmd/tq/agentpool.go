package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/larsartmann/go-taskqueue/internal/executor"
	"github.com/larsartmann/go-taskqueue/internal/harvest"
	"github.com/larsartmann/go-taskqueue/internal/queue"
	"github.com/larsartmann/go-taskqueue/internal/queue/sqlite"
	"github.com/larsartmann/go-taskqueue/internal/readmodel"
	"github.com/larsartmann/go-taskqueue/internal/task"
)

// agentPoolOptions is the resolved agent-pool configuration: flag values
// after parsing, the --config file merge, and environment fallbacks.
type agentPoolOptions struct {
	db              string
	store           string
	projectsDir     string
	repos           string
	interval        time.Duration
	discoveryAddr   string
	conc            int
	poll            time.Duration
	lease           time.Duration
	timeout         time.Duration
	owner           string
	yolo            bool
	reresolveVerify bool
	verifyWrapper   string
	maxPerTick      int
	batchItems      int
	effortBudget    int
	jev             bool
	jevModel        string
	jevAPIKey       string
	priorityFrom    string
	maxPending      int
	allowDirty      bool
	model           string
	once            bool
	pruneStale      bool
	reprioritize    bool
	exclusive       bool
	dailyBudget     int
	dailyCostCap    float64
	budgetCmd       string
	repoInterval    string
	dlqBackoff      time.Duration
	cqaURL          string
	cqaOwner        string
	cqaToken        string
	doReview        bool
	dlqFix          bool
	donePreflight   bool
	prioritize      bool
	depSweep        bool
	depSweepBin     string
	depSweepDir     string
	depSweepEvery   time.Duration
	depSweepPush    bool
	depSweepUnrel   bool
	docsGates       bool
	docsGatesBin    string
	docsGatesRepos  string
	docsGatesEvery  time.Duration
	alertURL        string
	alertKey        string
	alertPoll       time.Duration
	deadPoolTicks   int
	starveAfter     time.Duration
	repoTimeout     string
	maxAgents       int
	reviewAutofix   bool
	statusEvery     int
	statusMinGap    time.Duration
	closeout        bool
	logDir          string
	logDirMaxAge    time.Duration
	logDirMaxBytes  int64
	ownerSessPark   bool
	ownerSessHold   time.Duration
	worktrees       bool
	crushServer     string
}

// parseAgentPoolOptions owns the agent-pool flag block: define, parse,
// apply the --config file, resolve env fallbacks, and validate. Precedence
// everywhere: flag > env > file.

// batchTimeoutPerItem mirrors the harvest payload's per-member timeout
// scaling (the executor's 30m default; --repo-timeout ladders override per
// repo — raise --task-timeout consciously when a ladder exceeds this).
// Single-sourced from harvest.DefaultBatchTimeoutMinutes so the flat
// effort estimate, the derived effort budget and this ceiling can never
// fork (2026-11-03).
const batchTimeoutPerItem = harvest.DefaultBatchTimeoutMinutes * time.Minute

// agentPoolFlagVals carries the parsed pointers of the agent-pool flag
// set: ONE registration point (newAgentPoolFlagSet) feeds both
// parseAgentPoolOptions and the flag-parity tripwire, so the test's
// registered-flag list is DERIVED from the real surface, never pinned.
type agentPoolFlagVals struct {
	projectsDir       *string
	repos             *string
	interval          *time.Duration
	discoveryAddr     *string
	conc              *int
	poll              *time.Duration
	lease             *time.Duration
	timeout           *time.Duration
	owner             *string
	yolo              *bool
	reresolveVerify   *bool
	verifyWrapper     *string
	maxPerTick        *int
	effortBudget      *int
	jev               *bool
	jevModel          *string
	jevAPIKey         *string
	batchItems        *int
	priorityFrom      *string
	maxPending        *int
	allowDirty        *bool
	model             *string
	once              *bool
	pruneStale        *bool
	reprioritize      *bool
	exclusive         *bool
	dailyBudget       *int
	dailyCostCap      *float64
	budgetCmd         *string
	repoInterval      *string
	dlqBackoff        *time.Duration
	cqaURL            *string
	cqaOwner          *string
	cqaToken          *string
	doReview          *bool
	dlqFix            *bool
	donePreflight     *bool
	ownerSessPark     *bool
	ownerSessHold     *time.Duration
	worktrees         *bool
	crushServer       *string
	prioritize        *bool
	depSweep          *bool
	depSweepBin       *string
	depSweepDir       *string
	depSweepEvery     *time.Duration
	depSweepPush      *bool
	depSweepUnrel     *bool
	docsGates         *bool
	docsGatesBin      *string
	docsGatesRepos    *string
	docsGatesEvery    *time.Duration
	alertURL          *string
	alertKey          *string
	alertPoll         *time.Duration
	starvationAfter   *time.Duration
	deadPoolTicks     *int
	repoTimeout       *string
	maxAgents         *int
	reviewAutofix     *bool
	statusEvery       *int
	statusMinInterval *time.Duration
	closeout          *bool
	logDir            *string
	logDirMaxAge      *time.Duration
	logDirMaxBytes    *int64
	redact            *bool
	configPath        *string
	db                *string
	storeVal          *string
}

// newAgentPoolFlagSet defines the full `tq agent-pool` flag surface:
// the single registration point parseAgentPoolOptions parses with.
func newAgentPoolFlagSet() (*flag.FlagSet, *agentPoolFlagVals) {
	fs := flag.NewFlagSet("agent-pool", flag.ExitOnError)
	v := &agentPoolFlagVals{}
	v.projectsDir = fs.String(
		"projects-dir",
		defaultProjectsDir(),
		"dir containing repos (default $TQ_PROJECTS_DIR or ~/projects)",
	)
	v.repos = fs.String(
		"repos",
		"",
		"comma-separated repo dirs; bare names resolve against --projects-dir, never the working directory (overrides --projects-dir)",
	)
	v.interval = fs.Duration("interval", 5*time.Minute, "harvest cadence")
	v.discoveryAddr = fs.String(
		"discovery-addr",
		os.Getenv("TQ_DISCOVERY_ADDR"),
		"project-discovery-daemon endpoint for repo discovery INSTEAD of the local scan each tick: unix socket (/run/project-discovery/daemon.sock, unix:// ok) or host:port; unreachable daemon = warning + local scan fallback; also subscribes the daemon's /v1/watch SSE stream so repo changes harvest within seconds instead of waiting --interval ($TQ_DISCOVERY_ADDR)",
	)
	v.conc = fs.Int("concurrency", 1, "parallel agents (repos are paced: one in-flight backlog item per repo)")
	v.poll = fs.Duration("poll", 500*time.Millisecond, "idle poll interval")
	v.lease = fs.Duration("lease", 5*time.Minute, "claim lease length (agents are slow; heartbeats keep it alive)")
	v.timeout = fs.Duration(
		"task-timeout",
		45*time.Minute,
		"per-agent timeout (agent run + verify); when unset it scales with --batch-items (30m per member, 45m floor) so per-member batch payload timeouts are not truncated mid-run — set it explicitly to pin",
	)
	v.owner = fs.String("owner", "", "lease owner identity")
	v.yolo = fs.Bool(
		"yolo",
		false,
		"agents auto-accept all permissions — required for unattended pools whose items need writes/commits",
	)
	v.reresolveVerify = fs.Bool(
		"reresolve-verify",
		false,
		"ignore each payload's enqueue-time verify pin and resolve the gate at claim time (.tq-verify file, then auto-detect): a verify-contract change can no longer fire stale pins at queued tasks (tq doctor --hygiene audits the pins)",
	)
	v.verifyWrapper = fs.String(
		"verify-wrapper",
		"",
		"start every verify gate and its baseline probe through this command line: split on whitespace, "+
			"{task} stands for the task id and for the baseline probe <id>-baseline; the gate's "+
			"sh -c <verify> follows as its arguments. A pool that bounds its own memory starts a "+
			"heavy gate outside itself (systemd-run -p MemoryMax=...), so the gate can no longer take "+
			"the pool down; the gate receives TQ_TASK_ID, TQ_RUN_DIR and TQ_BASE_REV",
	)
	v.maxPerTick = fs.Int(
		"max-per-tick",
		harvest.DefaultMaxPerTick,
		"max new agent tasks per harvest tick (cost throttle)",
	)
	v.effortBudget = fs.Int(
		"effort-budget",
		0,
		"cap the summed per-item effort estimates of one batched run, in minutes (0 = batch-items x 30m — exactly the count cap under flat estimates; with --jev the estimates size runs: a 3-hour item ships alone, small items pack together)",
	)
	v.jev = fs.Bool(
		"jev",
		false,
		"effort-aware batching via TypeSafe Jev (default OFF): every harvested item is scored once against a 5-level effort rubric and cached (<db>.effort.json, model-stamped); estimates size runs and may only RAISE payload timeouts; any API failure falls back to flat per-item sizing; WARNING: item texts, section headings, repo name and repo purpose are sent to the TypeSafe API (default https://api.typesafe.ai)",
	)
	v.jevModel = fs.String(
		"jev-model",
		os.Getenv("TQ_JEV_MODEL"),
		"jev: TypeSafe model alias (default jev-latest; $TQ_JEV_MODEL)",
	)
	v.jevAPIKey = fs.String(
		"jev-api-key",
		os.Getenv("TYPESAFE_API_KEY"),
		"jev: TypeSafe API key (Bearer; $TYPESAFE_API_KEY)",
	)
	v.batchItems = fs.Int(
		"batch-items",
		5,
		"group up to this many open TODO_LIST items of one section into ONE agent task (one session works them in order; grouping is section-scoped: a done/blocked/known item between fresh ones no longer forks a batch): fewer cold sessions, more done per provider window; a batch counts as ONE task against --max-per-tick and the daily budget (per-item cost is amortized — raise the gates consciously); payload timeouts scale per item and the unset --task-timeout default scales with this flag; default 5 since 2026-11-03 (3 2026-10-11..2026-11-03, the micro-batch waste fix); 0/1 = off",
	)
	v.priorityFrom = fs.String(
		"priority-from",
		"",
		`resolve harvested priorities from each repo's .config/metadata.yaml importance (0-100, default 50) plus keyword bumps, clamped to the backlog band; "importance" enables, empty keeps flat priority 0 (markers and hot promotion apply either way; ADR-0015)`,
	)
	v.maxPending = fs.Int(
		"max-pending-per-repo",
		0,
		"cap how many PENDING tasks one repo may hold in the queue (0 = legacy: any pending/running task holds the repo); the queue becomes the working set, TODO_LIST.md the warehouse",
	)
	v.allowDirty = fs.Bool("allow-dirty", false, "let agents run in repos with uncommitted changes (default: refuse)")
	v.model = fs.String(
		"model",
		"",
		"RETIRED: the pool refuses this flag — a payload-level model resets crush's reasoning effort; pin model + effort per repo via tq bootstrap (the .crushrc managed block)",
	)
	v.once = fs.Bool("once", false, "run one harvest tick, drain the queue, then exit (cron/timer-friendly)")
	v.pruneStale = fs.Bool(
		"prune-stale",
		true,
		"one zombie sweep before the first harvest tick: cancel PENDING tasks whose TODO_LIST item is now [x] or gone from the file, so a relaunch never inherits stale work (--prune-stale=false to skip)",
	)
	v.reprioritize = fs.Bool(
		"reprioritize",
		true,
		"one priority sweep before the first harvest tick: re-resolve PENDING task priorities from current TODO_LIST markers and (with --priority-from importance) repo metadata; value-idempotent, hot/machine bands protected (--reprioritize=false to skip)",
	)
	v.exclusive = fs.Bool(
		"project-exclusive",
		false,
		"never run two tasks of the same project at once across ALL pools sharing this DB (enable it on every pool)",
	)
	v.dailyBudget = fs.Int(
		"daily-budget",
		0,
		"max agent tasks enqueued per calendar day across all repos (0 = unlimited)",
	)
	v.dailyCostCap = fs.Float64(
		"daily-cost-cap",
		0,
		"cap today's derived agent spend in USD beside the count cap (0 = off): summed from completed runs' session usage, so it stops FURTHER spend once observed spend crosses it; pairs with --daily-budget so cheap days are not starved by a count ceiling (docs/adr/0023-cost-budget-beside-count-cap.md)",
	)
	v.budgetCmd = fs.String(
		"budget-cmd",
		"",
		"checked before each harvest tick: exit 0 = within budget, non-zero skips the tick (output is the reason)",
	)
	v.repoInterval = fs.String(
		"repo-interval",
		"",
		"per-repo minimum gap between new enqueues: name=duration,comma-separated (e.g. big-repo=1h,tiny=5m)",
	)
	v.dlqBackoff = fs.Duration(
		"dlq-backoff",
		0,
		"pause harvesting a repo whose recent work is all dead-lettered for this long (0 = off, e.g. 30m)",
	)
	v.cqaURL = fs.String(
		"cqa-url",
		os.Getenv("CQA_URL"),
		"Code-Quality-Agent API base URL: latest scans' fixable findings become fix tasks each tick",
	)
	v.cqaOwner = fs.String("cqa-owner", os.Getenv("CQA_OWNER_ID"), "CQA owner ID for the projects listing")
	v.cqaToken = fs.String("cqa-token", os.Getenv("CQA_TOKEN"), "CQA bearer token")
	v.doReview = fs.Bool(
		"review",
		false,
		"agent reviews: each completed agent task gets ONE review by a second agent (reviews are never reviewed)",
	)
	v.dlqFix = fs.Bool(
		"dlq-fix",
		false,
		"DLQ autopsies: each dead-lettered AGENT task gets ONE autopsy task by a second agent; a fixed verdict rescues the original, a wontfix verdict dismisses it with the recorded reason (autopsies are never autopsied)",
	)
	v.donePreflight = fs.Bool(
		"done-preflight",
		true,
		"claim-time done gate (default ON): before an agent runs, check the repo for proof the task's work already landed (Task-Queue-ID footer commits, todo item now [x]/gone, fix-ticket rejected-SHA cured, closeout report exists); a done task completes with zero agent spend — kills the re-fire and minted-pre-landing classes (row 34: minted pre-commit, executed 20m after the landing; disable only with a reason)",
	)
	v.ownerSessPark = fs.Bool(
		"owner-session-park",
		true,
		"two-writer policy (default ON): while an owner crush session is live inside a harvested repo (the session registry pinged within the freshness window), that repo's PENDING tasks park for --owner-session-hold instead of claiming into the owner's live worktree — claim/conflict/requeue churn becomes a visible, expiring park that burns no attempt",
	)
	v.ownerSessHold = fs.Duration(
		"owner-session-hold",
		15*time.Minute,
		"owner-session-park: park horizon per tick; parks lapse on their own once the session goes quiet (no unpark sweep)",
	)
	v.worktrees = fs.Bool(
		"worktrees",
		false,
		"worktree-per-agent delivery (default OFF): every agent task runs in a linked checkout on branch tq/<task-id> forked from HEAD — the human's WIP never parks the pool and N tasks of one repo can coexist; committed rails required (.crushrc/.tq-verify uncommitted = permanent refusal); the branch is the delivery until auto-merge lands (worktree-per-agent design, docs/planning/archived/2026-09-12_worktree-per-agent-design.md)",
	)
	v.crushServer = fs.String(
		"crush-server",
		"",
		"route every agent run through a shared crush server on this unix socket (L1 client-server seam, default OFF): the pool starts `crush server --host unix://<socket>` as a lifecycle actor and every run becomes a thin client (args add -H <socket>, env adds CRUSH_CLIENT_SERVER=1); empty = today's in-process runs; rollback = unset the flag (docs/planning/2026-10-30_04-43_crush-client-server-relations.md §L1)",
	)
	v.prioritize = fs.Bool(
		"prioritize",
		false,
		"AI batch scorer: when a repo holds unscored backlog items in the queue, mint ONE prioritize task per repo whose verdicts cache scores and re-rank the pending tasks (marker > AI > keyword precedence, hot/machine bands protected; budget-guarded like every mint)",
	)
	v.depSweep = fs.Bool(
		"dep-sweep",
		false,
		"dependency upgrade sweep: pull the project-dependency-graph release-overview plan and mint deterministic depbump tasks (stale builds release, consumers bump exact pins, plan DAG becomes task deps; majors and never-released modules are skipped to the log — migration is agent/human work)",
	)
	v.depSweepBin = fs.String(
		"dep-sweep-bin",
		"project-dependency-graph",
		"dep-sweep: planner binary (PATH name or absolute)",
	)
	v.depSweepDir = fs.String(
		"dep-sweep-dir",
		"",
		"dep-sweep: projects dir the planner scans (default: --projects-dir)",
	)
	v.depSweepEvery = fs.Duration(
		"dep-sweep-interval",
		15*time.Minute,
		"dep-sweep: re-plan interval (dedup makes shorter intervals free)",
	)
	v.depSweepPush = fs.Bool(
		"dep-sweep-push",
		false,
		"dep-sweep: release tasks also push master+tag (what unblocks consumer bumps via the module proxy); default tags locally and a human pushes",
	)
	v.depSweepUnrel = fs.Bool(
		"dep-sweep-unreleased",
		false,
		"dep-sweep: also release modules whose only work is unreleased feature commits (version decisions from commit analysis; default off)",
	)
	v.docsGates = fs.Bool(
		"docs-gates",
		false,
		"docs-gates bridge sweeper: run `docs-gates run <repo> --json` per listed repo on a timer and mint ONE agent fix task per FAIL gate (dedup docs-gates:<repo>:<gate> makes repeats free; journal watermark cursor docsgates-bridge checkpoints each fully-successful pass)",
	)
	v.docsGatesBin = fs.String(
		"docs-gates-bin",
		"docs-gates",
		"docs-gates: gate binary (PATH name or absolute)",
	)
	v.docsGatesRepos = fs.String(
		"docs-gates-repos",
		"",
		"docs-gates: comma-separated repo names assessed every interval; each resolves against --projects-dir (required with --docs-gates)",
	)
	v.docsGatesEvery = fs.Duration(
		"docs-gates-interval",
		30*time.Minute,
		"docs-gates: sweep interval (dedup makes shorter intervals free)",
	)
	v.alertURL = fs.String(
		"alert-url",
		os.Getenv("TQ_PAP_URL"),
		"PapDashboard base URL: dead-lettered tasks and budget exhaustion raise alerts there (e.g. http://localhost:8080)",
	)
	v.alertKey = fs.String("alert-api-key", os.Getenv("TQ_PAP_API_KEY"), "PapDashboard API key (Bearer)")
	v.alertPoll = fs.Duration("alert-poll", 5*time.Second, "journal tail interval for alert forwarding")
	v.starvationAfter = fs.Duration(
		"starvation-after",
		0,
		"starvation alarm: raise a PapDashboard alert (and WARN log) when the OLDEST pending task has waited longer than this despite the aging bonus — the backlog outgrows the drain; back under the threshold resolves it (0 = off, e.g. 24h)",
	)
	v.deadPoolTicks = fs.Int(
		"dead-pool-ticks",
		3,
		"dead-pool detection: raise a PapDashboard alert (and WARN log) when EVERY watched repo scan-fails this many consecutive harvest ticks; the first tick with a readable repo resolves it (0 = off)",
	)
	v.repoTimeout = fs.String(
		"repo-timeout",
		"",
		"per-repo agent-task timeout ladder: name=duration,comma-separated (e.g. big-repo=60m,tiny=10m; pinned into harvested payloads, repos without an entry keep the 30m default)",
	)
	v.maxAgents = fs.Int(
		"max-concurrent-agents",
		0,
		"cap agent processes MACHINE-WIDE across every tq pool on this host via slot files (0 = uncapped)",
	)
	v.reviewAutofix = fs.Bool(
		"review-autofix",
		false,
		"with --review: a request_changes verdict mints an agent fix task per finding (loop bounded by the budget guard)",
	)
	v.statusEvery = fs.Int(
		"status-every",
		0,
		"automated done-prompt: every N completed agent tasks per project mint one status task that writes a docs/status report and appends next items to TODO_LIST.md (0 = off)",
	)
	v.statusMinInterval = fs.Duration(
		"status-min-interval",
		24*time.Hour,
		"per-project floor between two automated status reports (2026-10-11 ceremony cut: --status-every alone minted 213 reports in one repo; the completion window still accumulates, so the next report after the floor covers everything; 0 = no floor)",
	)
	v.closeout = fs.Bool(
		"task-closeout",
		false,
		"every agent task gets a second conversation turn: the brutal self-review + status report prompt (executor.DefaultCloseoutPrompt), answered by the same agent session before verify runs",
	)
	v.logDir = fs.String(
		"log-dir",
		os.Getenv("TQ_LOG_DIR"),
		"write full agent + verify output sidecars to DIR/<task-id>.log ($TQ_LOG_DIR; empty = off — result detail keeps only a tail). WARNING: sidecars are PLAINTEXT — provider-token-shaped secrets are redacted (--redact) but repo paths and prompt content remain",
	)
	v.logDirMaxAge = fs.Duration(
		"log-dir-max-age",
		0,
		"sweep sidecar logs older than this age from --log-dir each tick (e.g. 168h = 7d; 0 = keep forever; $TQ_LOG_DIR_MAX_AGE)",
	)
	v.logDirMaxBytes = fs.Int64(
		"log-dir-max-bytes",
		0,
		"cap the total size of sidecar logs in --log-dir: oldest *.log files are deleted each tick until the total fits (e.g. 5368709120 = 5GiB; 0 = uncapped; $TQ_LOG_DIR_MAX_BYTES)",
	)
	v.redact = fs.Bool(
		"redact",
		os.Getenv("TQ_REDACT") != "false",
		"mask provider-token-shaped secrets in output tails before they reach facts, logs and sidecars ($TQ_REDACT; --redact=false keeps raw output for debugging)",
	)
	v.configPath = fs.String(
		"config",
		os.Getenv("TQ_POOL_CONFIG"),
		"key=value settings file applied to flags not given on the command line (precedence: flag > env > file; $TQ_POOL_CONFIG)",
	)

	v.db = dbFlag(fs)

	v.storeVal = storeFlag(fs)

	return fs, v
}

func parseAgentPoolOptions(args []string) (agentPoolOptions, error) {
	fs, v := newAgentPoolFlagSet()
	if err := fs.Parse(args); err != nil {
		return agentPoolOptions{}, err
	}

	// Context-explosion guard: a batch shares one session — beyond ~10
	// items the history dwarfs the work and the run dies on the ceiling.
	if *v.batchItems > 10 {
		return agentPoolOptions{}, fmt.Errorf("--batch-items: want 0..10, got %d", *v.batchItems)
	}

	if *v.configPath != "" {
		if err := applyPoolConfigFile(fs, *v.configPath); err != nil {
			return agentPoolOptions{}, err
		}
	}

	// Batch-aware default ceiling (2026-11-03): batched payloads scale their
	// timeout per member (30m each), but the worker's --task-timeout is a hard
	// ceiling ABOVE them — an unset 45m default truncated the 90m payload of a
	// 3-batch mid-run and dead-lettered the whole batch. When the operator
	// pinned nothing (no flag, no config-file line), scale the default with
	// the batch size; anything explicit stays authoritative.
	timeoutExplicit := false

	fs.Visit(func(f *flag.Flag) {
		if f.Name == "task-timeout" {
			timeoutExplicit = true
		}
	})

	if !timeoutExplicit && *v.batchItems > 1 {
		scaled := time.Duration(*v.batchItems) * batchTimeoutPerItem

		// Effort mode can grant a run more than the count ceiling: an
		// explicit --effort-budget fills runs to it, and a Jev-estimated
		// monster item may ask its full clamp alone — cover both so the
		// worker ceiling never truncates what effort sizing granted.
		if *v.effortBudget > 0 {
			scaled = max(scaled, time.Duration(*v.effortBudget)*time.Minute)
		}

		if *v.jev {
			scaled = max(scaled, harvest.MaxEffortMinutes*time.Minute)
		}

		if scaled > *v.timeout {
			*v.timeout = scaled
		}
	}

	// --model retired per the .crushrc ruling (05-29 e4/g2): model + effort
	// live ONLY in the repo .crushrc managed block (the pool always wants
	// max — the catalog renamed xhigh→max) — a payload-level model makes
	// the executor pass `crush run -m`,
	// which RESETS the reasoning effort to the provider default. Checked
	// AFTER the config file so a `model =` line there dies the same death.
	if *v.model != "" {
		return agentPoolOptions{}, errors.New(
			"agent-pool: --model is retired: a payload-level model resets crush's reasoning effort to the provider default; pin model + effort per repo via the .crushrc managed block instead (tq bootstrap --model <provider/model> [--reasoning max])",
		)
	}

	// The sidecar writer reads the env at execution time; a --log-dir (or
	// config-file log-dir) must reach it regardless of how it was set.
	if *v.logDir != "" {
		// Create it up front: the first sidecar sweep would otherwise
		// warn (and a sidecar write could fail) when the dir is new.
		if err := os.MkdirAll(*v.logDir, 0o755); err != nil {
			return agentPoolOptions{}, fmt.Errorf("log dir: %w", err)
		}

		_ = os.Setenv("TQ_LOG_DIR", *v.logDir)
	}

	// Same for the secrets-in-logs pass: the executor reads TQ_REDACT at
	// execution time, so the flag mirrors into the env (flag > env).
	_ = os.Setenv("TQ_REDACT", strconv.FormatBool(*v.redact))

	if envAge := os.Getenv("TQ_LOG_DIR_MAX_AGE"); envAge != "" && *v.logDirMaxAge == 0 {
		if parsed, err := time.ParseDuration(envAge); err == nil {
			*v.logDirMaxAge = parsed
		}
	}

	if envBytes := os.Getenv("TQ_LOG_DIR_MAX_BYTES"); envBytes != "" && *v.logDirMaxBytes == 0 {
		if parsed, err := strconv.ParseInt(envBytes, 10, 64); err == nil {
			*v.logDirMaxBytes = parsed
		}
	}

	if *v.projectsDir == "" && *v.repos == "" {
		return agentPoolOptions{}, errors.New("no repos: pass --repos or --projects-dir (or set $TQ_PROJECTS_DIR)")
	}

	// Fully-absolute --repos entries never touch the projects dir, so a
	// risky (or default) projects root must not block the run.
	if *v.repos == "" || !allReposAbsolute(*v.repos) {
		if err := checkProjectsDir(*v.projectsDir); err != nil {
			return agentPoolOptions{}, err
		}
	}

	return agentPoolOptions{
		db:              *v.db,
		store:           *v.storeVal,
		projectsDir:     *v.projectsDir,
		repos:           *v.repos,
		interval:        *v.interval,
		discoveryAddr:   *v.discoveryAddr,
		conc:            *v.conc,
		poll:            *v.poll,
		lease:           *v.lease,
		timeout:         *v.timeout,
		owner:           *v.owner,
		yolo:            *v.yolo,
		reresolveVerify: *v.reresolveVerify,
		verifyWrapper:   *v.verifyWrapper,
		maxPerTick:      *v.maxPerTick,
		batchItems:      *v.batchItems,
		effortBudget:    *v.effortBudget,
		jev:             *v.jev,
		jevModel:        *v.jevModel,
		jevAPIKey:       *v.jevAPIKey,
		priorityFrom:    *v.priorityFrom,
		maxPending:      *v.maxPending,
		allowDirty:      *v.allowDirty,
		model:           *v.model,
		once:            *v.once,
		pruneStale:      *v.pruneStale,
		reprioritize:    *v.reprioritize,
		exclusive:       *v.exclusive,
		dailyBudget:     *v.dailyBudget,
		dailyCostCap:    *v.dailyCostCap,
		budgetCmd:       *v.budgetCmd,
		repoInterval:    *v.repoInterval,
		dlqBackoff:      *v.dlqBackoff,
		cqaURL:          *v.cqaURL,
		cqaOwner:        *v.cqaOwner,
		cqaToken:        *v.cqaToken,
		doReview:        *v.doReview,
		dlqFix:          *v.dlqFix,
		donePreflight:   *v.donePreflight,
		prioritize:      *v.prioritize,
		depSweep:        *v.depSweep,
		depSweepBin:     *v.depSweepBin,
		depSweepDir:     *v.depSweepDir,
		depSweepEvery:   *v.depSweepEvery,
		depSweepPush:    *v.depSweepPush,
		depSweepUnrel:   *v.depSweepUnrel,
		docsGates:       *v.docsGates,
		docsGatesBin:    *v.docsGatesBin,
		docsGatesRepos:  *v.docsGatesRepos,
		docsGatesEvery:  *v.docsGatesEvery,
		alertURL:        *v.alertURL,
		alertKey:        *v.alertKey,
		alertPoll:       *v.alertPoll,
		deadPoolTicks:   *v.deadPoolTicks,
		starveAfter:     *v.starvationAfter,
		repoTimeout:     *v.repoTimeout,
		maxAgents:       *v.maxAgents,
		reviewAutofix:   *v.reviewAutofix,
		statusEvery:     *v.statusEvery,
		statusMinGap:    *v.statusMinInterval,
		closeout:        *v.closeout,
		logDir:          *v.logDir,
		logDirMaxAge:    *v.logDirMaxAge,
		logDirMaxBytes:  *v.logDirMaxBytes,
		ownerSessPark:   *v.ownerSessPark,
		ownerSessHold:   *v.ownerSessHold,
		worktrees:       *v.worktrees,
		crushServer:     *v.crushServer,
	}, nil
}

// effortBudgetOrDerived reports the effective effort budget in minutes
// for the startup banner (0 derives batch-items x 30m, mirroring the
// harvest default).
func effortBudgetOrDerived(opts agentPoolOptions) int {
	if opts.effortBudget > 0 {
		return opts.effortBudget
	}

	return opts.batchItems * harvest.DefaultBatchTimeoutMinutes
}

// harvestConfigFromOptions assembles the harvester configuration, parsing
// the name=duration ladder flags (--repo-timeout, --repo-interval).
func harvestConfigFromOptions(opts agentPoolOptions) (harvest.Config, error) {
	if opts.priorityFrom != "" && opts.priorityFrom != priorityFromImportance {
		return harvest.Config{}, fmt.Errorf(
			`--priority-from: want %q or empty, got %q`, priorityFromImportance, opts.priorityFrom)
	}

	cfg := harvest.Config{
		ProjectsDir:        opts.projectsDir,
		DiscoveryAddr:      opts.discoveryAddr,
		MaxPerTick:         opts.maxPerTick,
		BatchItems:         opts.batchItems,
		BatchEffortMinutes: opts.effortBudget,
		Model:              opts.model,
		DLQBackoff:         opts.dlqBackoff,
		UseImportance:      opts.priorityFrom == priorityFromImportance,
		MaxPendingPerRepo:  opts.maxPending,
	}

	// Effort-aware batching (2026-11-03): Jev sizes runs by predicted
	// work. Constructed here so a missing key fails the pool STARTUP
	// loudly (a runtime API failure degrades to flat sizing instead).
	if opts.jev {
		cachePath := ""
		if opts.db != "" {
			cachePath = opts.db + ".effort.json"
		}

		estimator, err := harvest.NewJevEstimator(harvest.JevConfig{
			APIKey:    opts.jevAPIKey,
			Model:     opts.jevModel,
			CachePath: cachePath,
			Log:       slog.Default(),
		})
		if err != nil {
			return harvest.Config{}, err
		}

		cfg.EffortEstimator = estimator
	}

	if opts.repoTimeout != "" {
		timeouts, err := parseRepoDurations("--repo-timeout", opts.repoTimeout)
		if err != nil {
			return harvest.Config{}, err
		}

		cfg.RepoTimeouts = timeouts
	}

	if opts.repoInterval != "" {
		intervals, err := parseRepoDurations("--repo-interval", opts.repoInterval)
		if err != nil {
			return harvest.Config{}, err
		}

		cfg.RepoIntervals = intervals
	}

	if opts.allowDirty {
		no := false
		cfg.RequireClean = &no
	}

	if opts.repos != "" {
		// Bare repo names resolve against the projects dir, never the
		// working directory: harvest Abs()es each entry, so un-expanded
		// names made every scan cwd-dependent (the systemd pool scans
		// from dirOf(dbPath) and skipped all repos as "scan failed").
		cfg.Repos = splitRepos(opts.repos)
		for i, repo := range cfg.Repos {
			if !filepath.IsAbs(repo) {
				cfg.Repos[i] = filepath.Join(opts.projectsDir, repo)
			}
		}

		cfg.ProjectsDir = ""
	}

	return cfg, nil
}

// parseRepoDurations parses a comma-separated name=duration list (the
// --repo-timeout and --repo-interval option shapes) into the per-repo map
// the harvest config wants. flagName only feeds the error messages so both
// callers fail with their own flag in the text.
func parseRepoDurations(flagName, raw string) (map[string]time.Duration, error) {
	out := make(map[string]time.Duration)

	for spec := range strings.SplitSeq(raw, ",") {
		spec = strings.TrimSpace(spec)
		if spec == "" {
			continue
		}

		name, dur, ok := strings.Cut(spec, "=")
		if !ok {
			return nil, fmt.Errorf("%s: want name=duration, got %q", flagName, spec)
		}

		d, err := time.ParseDuration(strings.TrimSpace(dur))
		if err != nil {
			return nil, fmt.Errorf("%s: %q: %w", flagName, spec, err)
		}

		out[strings.TrimSpace(name)] = d
	}

	return out, nil
}

// deadPoolDetector watches consecutive harvest results and fires its
// notify hook once per all-repos-blind streak: a tick whose scan-failed
// skips cover every watched repo means the pool cannot read a single
// TODO_LIST (the 2026-09-10 pool-deploy incident class), and ticks of it
// in a row is a dead pool, not a hiccup. The first tick with a readable
// repo resolves the standing alert and resets the streak.
type deadPoolDetector struct {
	ticks   int // streak length that fires (<= 0 disables)
	streak  int
	alerted bool
	// notify receives triggered=true once per streak and triggered=false on
	// recovery; it reports whether the alert was DELIVERED (nil notify =
	// track state only). The raise arms the streak only on delivery — a
	// transient notify failure must retry the raise next tick, not burn
	// the streak's only alert (06-06 report §b1).
	notify func(triggered bool, repos int, example string, streak int) bool
}

func (d *deadPoolDetector) observe(res harvest.Result) {
	if d.ticks <= 0 || res.Repos == 0 {
		return
	}

	scanFailed := 0

	example := ""

	//cqrs-lint:ignore(F025) counts scan-failures in the in-memory harvest result, not SQL rows
	for _, skip := range res.Skipped {
		if class, _, _ := strings.Cut(skip.Reason, ":"); class == harvest.ReasonScanFailed {
			scanFailed++

			if example == "" {
				example = skip.Reason
			}
		}
	}

	if scanFailed < res.Repos {
		if d.alerted && d.notify != nil {
			d.notify(false, res.Repos, example, d.streak)
		}

		d.streak, d.alerted = 0, false

		return
	}

	d.streak++
	if d.streak < d.ticks || d.alerted {
		return
	}

	delivered := true
	if d.notify != nil {
		delivered = d.notify(true, res.Repos, example, d.streak)
	}

	// Arm from the notify OUTCOME (06-06 §b1): a failed delivery keeps the
	// streak unarmed so the next blind tick retries the raise.
	d.alerted = delivered
}

// starvationDetector watches the oldest PENDING task's wait and fires its
// notify hook once per over-threshold episode (ADR-0015 aging companion):
// a task that has waited longer than the threshold DESPITE the aging
// bonus is starving — the pool drains slower than the backlog grows, or
// claims are stuck. Back under the threshold (or an empty queue) resolves
// the standing alert.
type starvationDetector struct {
	after time.Duration // threshold that fires (<= 0 disables)
	// pendingCount, when set, bounds the query (alert context only).
	alerted bool
	// notify receives triggered=true once per episode and triggered=false
	// on recovery; it reports whether the alert was DELIVERED (nil notify
	// = track state only) — the raise arms only on delivery, mirroring
	// deadPoolDetector (06-06 report §b1).
	notify func(triggered bool, oldestWait time.Duration, taskID string, pending int) bool
}

// observe applies one tick's observation: the oldest pending task (nil
// when the queue holds no pending work).
func (d *starvationDetector) observe(now time.Time, oldest *task.Task, pending int) {
	if d.after <= 0 {
		return
	}

	if oldest == nil {
		if d.alerted && d.notify != nil {
			d.notify(false, 0, "", 0)
		}

		d.alerted = false

		return
	}

	wait := now.Sub(oldest.CreatedAt)
	if wait > d.after {
		if d.alerted {
			return
		}

		delivered := true
		if d.notify != nil {
			delivered = d.notify(true, wait, oldest.ID.String(), pending)
		}

		d.alerted = delivered

		return
	}

	if d.alerted && d.notify != nil {
		d.notify(false, wait, oldest.ID.String(), pending)
	}

	d.alerted = false
}

// observeStarvation runs one starvation-detector tick: it queries the
// oldest PENDING task and the pending count, then feeds the detector.
func observeStarvation(ctx context.Context, store *sqlite.Store, detector *starvationDetector) {
	if detector.after <= 0 {
		return
	}

	pendingStatus := task.Pending

	oldest, err := store.List(ctx, queue.Filter{Status: &pendingStatus, Sort: "age-asc", Limit: 1})
	if err != nil {
		return
	}

	pending := 0
	if counts, err := store.StatusCounts(ctx); err == nil {
		pending = counts[task.Pending]
	}

	var oldestTask *task.Task
	if len(oldest) > 0 {
		oldestTask = &oldest[0]
	}

	detector.observe(time.Now(), oldestTask, pending)
}

// workerDeathDetector watches the projection worker-death marker (the
// B9.3 durable sidecar) once per pool tick: a standing marker means the
// fold worker exhausted its restart budget and nobody restarted the
// host — the lag-0 death the cursor checks cannot see. A cleared marker
// (a fresh host carries a fresh restart budget) resolves the episode.
// Delivery-armed like deadPoolDetector: a failed notify retries next
// tick.
type workerDeathDetector struct {
	dbPath  string
	alerted bool
	notify  func(triggered bool, projection string, failedAt time.Time) bool
}

func (d *workerDeathDetector) observe() {
	// A postgres deployment carries no sqlite readmodel sidecar: no
	// marker exists (and an empty path would probe the working dir).
	if d.dbPath == "" {
		return
	}

	marker, exists, err := readmodel.ReadWorkerFailedMarker(d.dbPath)
	if err != nil {
		return // unreadable marker: not a death signal
	}

	switch {
	case exists && !d.alerted:
		if d.notify != nil && !d.notify(true, marker.Projection, marker.FailedAt) {
			return
		}

		d.alerted = true
	case !exists && d.alerted:
		if d.notify != nil {
			d.notify(false, "", time.Time{})
		}

		d.alerted = false
	}
}

// frozenSweepersDetector flags journal consumers whose watermark stood
// still across consecutive pool ticks while the journal head advanced
// (B10.2): a sweeper armed in this pool whose cursor never moves is
// frozen — its sweep silently stopped while the pool keeps ticking. Only
// ARMED consumers are watched (a disabled sweeper never advances by
// design); a consumer at the head is idle, not frozen. Delivery-armed
// like deadPoolDetector.
type frozenSweepersDetector struct {
	ticks   int // unchanged-cursor streak that fires (<= 0 disables)
	watch   []string
	last    map[string]int64
	streak  map[string]int
	alerted bool
	notify  func(triggered bool, frozen []string, streak int) bool
}

// observe applies one tick's watermark snapshot.
func (d *frozenSweepersDetector) observe(ctx context.Context, store queue.Store) {
	if d.ticks <= 0 || len(d.watch) == 0 {
		return
	}

	head, err := store.HeadSeq(ctx)
	if err != nil {
		return
	}

	var frozen []string

	maxStreak := 0

	//cqrs-lint:ignore(F023) watermark probe over the watch list, not a table scan
	for _, consumer := range d.watch {
		seq, exists, err := store.Watermark(ctx, consumer)
		if err != nil || !exists {
			continue // never ran: idle, not sick
		}

		prev, seen := d.last[consumer]
		d.last[consumer] = seq

		switch {
		case !seen:
			// first observation only baselines the cursor
		case seq == prev && seq < head:
			d.streak[consumer]++
		default:
			d.streak[consumer] = 0
		}

		if d.streak[consumer] >= d.ticks {
			frozen = append(frozen, consumer)

			maxStreak = max(maxStreak, d.streak[consumer])
		}
	}

	switch {
	case len(frozen) > 0 && !d.alerted:
		if d.notify != nil && !d.notify(true, frozen, maxStreak) {
			return
		}

		d.alerted = true
	case len(frozen) == 0 && d.alerted:
		if d.notify != nil {
			d.notify(false, nil, 0)
		}

		d.alerted = false
	}
}

// registerAgentExecutors wires the agent-family executors around one
// AgentExecutor: reviews and status reports execute wherever agent tasks
// do, so even a pool without --review / --status-every drains the tasks
// another pool minted instead of failing them at executor lookup.
func registerAgentExecutors(reg *executor.Registry, agentExec *executor.AgentExecutor) {
	reg.Register(executor.TaskTypeAgent, agentExec)

	// The close-out turn belongs to WORK tasks only: reviews already are
	// the second opinion and status tasks already are the report — giving
	// them their own self-review doubles agent cost for no new signal.
	// DLQ autopsies run the same closeout-free clone (they are a diagnosis
	// instrument, not work).
	secondOpinion := agentExec.WithoutCloseout()

	for _, r := range []struct {
		taskType string
		exec     executor.Executor
	}{
		{executor.TaskTypeReview, &executor.ReviewExecutor{Agent: secondOpinion}},
		{executor.TaskTypeStatus, &executor.StatusExecutor{Agent: secondOpinion}},
		{executor.TaskTypeDLQFix, &executor.DLQFixExecutor{Agent: secondOpinion}},
		{executor.TaskTypePrioritize, &executor.PrioritizeExecutor{Agent: secondOpinion}},
	} {
		reg.Register(r.taskType, r.exec)
	}
}

// printAgentPoolBanner prints the startup summary: pool shape, the yolo
// trust warning, and the agent-binary probe (a broken binary is a startup
// warning, not a mid-task surprise).
func printAgentPoolBanner(poolOpts agentPoolOptions) {
	fmt.Fprintf(
		os.Stderr,
		"tq: agent-pool: %d agent(s) over %s (yolo=%v, dirty=%v, exclusive=%v, harvest every %s, verify enforced)\n",
		poolOpts.conc,
		repoRootDesc(poolOpts.projectsDir, poolOpts.repos),
		poolOpts.yolo,
		poolOpts.allowDirty,
		poolOpts.exclusive,
		poolOpts.interval,
	)

	if poolOpts.yolo {
		fmt.Fprintf(
			os.Stderr,
			"tq: WARNING: autonomy requested — agents may run shell commands unsandboxed in every repo whose .crushrc (or your user-global crush config) grants bash; the trust root is the filesystem. Cap the blast radius with --daily-budget / --budget-cmd and --max-per-tick (see SECURITY.md)\n",
		)
	}

	if poolOpts.batchItems > 1 {
		fmt.Fprintf(
			os.Stderr,
			"tq: agent-pool: batching up to %d items per task (section-scoped) — payload timeouts scale per item; effective --task-timeout %s; batch deaths dead-letter the whole run: tq dlq is the human surface\n",
			poolOpts.batchItems,
			poolOpts.timeout,
		)
	}

	if poolOpts.jev {
		cacheNote := "no db sidecar: estimates re-ask each pass"
		if poolOpts.db != "" {
			cacheNote = poolOpts.db + ".effort.json"
		}

		fmt.Fprintf(
			os.Stderr,
			"tq: agent-pool: effort-aware batching on (jev) — runs sized by estimated effort, budget %dm; estimates cached in %s; API failures fall back to flat sizing\n",
			effortBudgetOrDerived(poolOpts),
			cacheNote,
		)
	}

	if poolOpts.reresolveVerify {
		fmt.Fprintln(
			os.Stderr,
			"tq: agent-pool: claim-time verify re-resolution on — enqueue-time verify pins are ignored (.tq-verify, then auto-detect, own the gate)",
		)
	}

	if poolOpts.worktrees {
		fmt.Fprintln(
			os.Stderr,
			"tq: agent-pool: worktree-per-agent delivery on — each task runs in a linked checkout on branch tq/<task-id>; review-approve auto-merges the branch into its base (no dirty-tree parking, per-repo parallelism)",
		)

		if poolOpts.exclusive {
			fmt.Fprintln(
				os.Stderr,
				"tq: agent-pool: warning: --worktrees with --project-exclusive — claim exclusivity blocks a second same-repo task while one is in flight, so worktrees' parallelism gain is neutered (exclusivity stays the conservative default; drop the flag to unlock intra-repo parallelism)",
			)
		}
	}

	if poolOpts.cqaURL != "" {
		fmt.Fprintf(os.Stderr, "tq: agent-pool: ingesting CQA findings from %s each tick\n", poolOpts.cqaURL)
	}

	if version, err := executor.AgentVersion(context.Background(), ""); err != nil {
		fmt.Fprintf(
			os.Stderr,
			"tq: WARNING: agent binary probe failed: %v (agent tasks cannot run; TQ_AGENT_BIN overrides)\n",
			err,
		)
	} else {
		fmt.Fprintf(os.Stderr, "tq: agent-pool: agent binary: %s\n", version)
	}

	if poolOpts.doReview {
		desc := "verdicts recorded"
		if poolOpts.reviewAutofix {
			desc = "request_changes mints fix tasks"
		}

		fmt.Fprintf(os.Stderr, "tq: agent-pool: agent reviews enabled (%s)\n", desc)
	}

	if poolOpts.statusEvery > 0 {
		fmt.Fprintf(
			os.Stderr,
			"tq: agent-pool: automated status reports every %d agent completion(s) per project\n",
			poolOpts.statusEvery,
		)
	}

	if poolOpts.dlqFix {
		fmt.Fprintf(
			os.Stderr,
			"tq: agent-pool: DLQ autopsies enabled (dead agent tasks get one diagnosis run; fixed rescues, wontfix dismisses)\n",
		)
	}

	if poolOpts.deadPoolTicks > 0 {
		fmt.Fprintf(
			os.Stderr,
			"tq: agent-pool: dead-pool detection: alert after %d all-repo scan-failed tick(s)\n",
			poolOpts.deadPoolTicks,
		)
	}
}

// worktreeInFlight is the reaper's liveness probe: a worktree/branch is
// in-flight while its task is PENDING or RUNNING in the store, or while a
// close-out turn is still parked on the executor (that turn resumes in the
// exact checkout — reaping it would orphan the resume). A TERMINAL store
// status outranks a parked executor entry: a cancelled/dead task never
// re-claims, so its closeoutPending entry would otherwise pin the
// worktree until process restart (00-11 report e5).
func worktreeInFlight(ctx context.Context, store *sqlite.Store, agentExec *executor.AgentExecutor) func(string) bool {
	return func(id string) bool {
		t, err := store.Get(ctx, task.ID(id))
		if err == nil {
			return t.Status == task.Pending || t.Status == task.Running
		}

		return agentExec != nil && agentExec.WorktreeInUse(id)
	}
}

// crushKeeperInterval is how often the keeper probes the server's
// workspaces endpoint: a liveness probe plus the RSS sample below. On
// crush v0.102.0's idle model (upstream 2923a2f0) a plain GET holds
// NOTHING — idle is zero ATTACHED workspaces and the SSE stream is the
// refcount — so the probe cannot keep the server alive across dispatch
// gaps; idle-exit prevention lives in the server env
// (CRUSH_SERVER_IDLE_TIMEOUT) and the supervisor below bounds the worst
// case.
const crushKeeperInterval = 45 * time.Second

// crushServerRestartBackoff is the supervisor's restart ladder for an
// unexpected server exit (crash, idle suicide the keeper missed).
var crushServerRestartBackoff = []time.Duration{time.Second, 5 * time.Second, 15 * time.Second, time.Minute}

// keeperEnv builds the child server's env from base without mutating it.
// A pool running inside an agent shell inherits CRUSH_SPAWNED_SERVER=1,
// and crush reads that variable even in an explicitly started
// `crush server`, treating it as an on-demand one that exits after the
// 60 s idle linger, which would silently defeat the 12 h timeout below;
// any inherited CRUSH_SERVER_IDLE_TIMEOUT would fight the same append,
// so both are stripped before the trusted value is set exactly once.
func keeperEnv(base []string) []string {
	env := make([]string, 0, len(base)+1)
	for _, entry := range base {
		name, _, _ := strings.Cut(entry, "=")
		if name == "CRUSH_SPAWNED_SERVER" || name == "CRUSH_SERVER_IDLE_TIMEOUT" {
			continue
		}

		env = append(env, entry)
	}

	return append(env, "CRUSH_SERVER_IDLE_TIMEOUT=43200")
}

// runCrushServerActor is the L1 seam's server half (--crush-server): one
// shared `crush server` per pool, bound to the flag's unix socket and torn
// down with the run.Group. The socket's parent directory is created so a
// data-dir path need not pre-exist; server output lands in the pool log
// (it is the fleet-wide crash domain's console). Started before any run
// can claim, so a thin client never races a missing socket.
//
// Keeper + supervisor (TODO row 1449): the server self-terminates when
// idle (v0.102.0: zero ATTACHED workspaces after a 60 s linger), so the
// actor disarms idle shutdown via CRUSH_SERVER_IDLE_TIMEOUT in the
// server's env and SUPERVISES the process — an unexpected exit restarts
// on a backoff ladder instead of tearing the whole pool down; pool
// shutdown stays the clean exit.
func runCrushServerActor(ctx context.Context, bin, socket string) error {
	host := socket
	if !strings.Contains(host, "://") {
		host = "unix://" + host
	}

	if dir := filepath.Dir(socket); dir != "" && dir != "." && !strings.Contains(dir, "://") {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("crush-server: create socket dir %s: %w", dir, err)
		}
	}

	keeperStop := make(chan struct{})

	keeperDone := make(chan struct{})

	// The keeper reads the CURRENT server's /proc RSS each dial (A9/V2.11):
	// the actor stores every restart's pid here.
	serverPID := &atomic.Int64{}

	go crushKeeper(ctx, socket, serverPID, keeperStop, keeperDone)
	defer func() {
		close(keeperStop)
		<-keeperDone
	}()

	//cqrs-lint:ignore(B008) keeper supervisor ladder — restart-on-death with backoff for a child process, not a retry-wrapped call; AGENTS.md exempts supervisor loops from the go-retry mandate
	for attempt := 0; ; attempt++ {
		cmd := exec.CommandContext(ctx, bin, "server", "--host", host)
		// Idle-shutdown disarm (v0.102.0, upstream 2923a2f0): idle = zero
		// ATTACHED workspaces; a plain GET holds nothing, so without this
		// knob the server would exit 60 s into every dispatch gap and the
		// restart ladder below would churn. 43200 s (12 h) outlives any
		// gap; pool shutdown still tears the server down with the actor.
		cmd.Env = keeperEnv(os.Environ())
		// No process-group kill here (windows-cross-compile stays
		// portable): SIGTERM goes to the server itself, which owns its
		// workspaces' teardown; WaitDelay keeps a wedged shutdown from
		// hanging the actor.
		cmd.Stdout = io.Discard
		cmd.Stderr = os.Stderr
		cmd.WaitDelay = 10 * time.Second

		if attempt == 0 {
			fmt.Fprintf(os.Stderr, "tq: agent-pool: crush server (L1 seam) listening on %s\n", host)
		} else {
			fmt.Fprintf(os.Stderr, "tq: agent-pool: crush server (L1 seam) restart %d on %s\n", attempt, host)
		}

		if err := cmd.Start(); err != nil {
			fmt.Fprintf(os.Stderr, "tq: agent-pool: crush server failed to start: %v\n", err)
		} else if cmd.Process != nil {
			serverPID.Store(int64(cmd.Process.Pid))
		}

		err := cmd.Wait()

		if ctx.Err() != nil {
			return nil // pool shutdown: the server dying with us is the design
		}

		wait := crushServerRestartBackoff[min(attempt, len(crushServerRestartBackoff)-1)]
		fmt.Fprintf(os.Stderr, "tq: agent-pool: crush server exited unexpectedly (%v); restarting in %s\n", err, wait)

		//cqrs-lint:ignore(F009) process-local supervisor backoff wait; durable scheduling already lives in the queue (not_before) — the scheduling module adds nothing crash-safe here
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(wait):
		}
	}
}

// crushKeeper probes the pool's crush server every crushKeeperInterval:
// a GET on the workspaces endpoint plus the RSS sample below. Best-effort
// by design — a failed dial logs nothing (the server may be mid-restart);
// the supervisor owns correctness. The probe does NOT hold the server
// open (v0.102.0: only an attached SSE stream does); idle-exit prevention
// is the env knob above. Each successful dial also samples the
// server's RSS (A9/V2.11): /proc/<pid>/status is read, the sample is
// appended to the RSS log next to the journal (crushServerRSSLogPath)
// and logged to stderr — the shared-server memory evidence the L4
// GO/NO-GO sheet (row 1448) and `tq pool-health` read.
func crushKeeper(
	ctx context.Context,
	socket string,
	serverPID *atomic.Int64,
	stop <-chan struct{},
	done chan<- struct{},
) {
	defer close(done)

	path := strings.TrimPrefix(socket, "unix://")
	client := &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				d := net.Dialer{}

				return d.DialContext(ctx, "unix", path)
			},
		},
	}

	rssLog := crushServerRSSLogPath()

	ticker := time.NewTicker(crushKeeperInterval)
	defer ticker.Stop()

	for {
		select {
		case <-stop:
			return
		case <-ctx.Done():
			return
		case <-ticker.C:
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://crush/v1/workspaces", nil)
			if err != nil {
				continue
			}

			resp, err := client.Do(req)
			if err == nil {
				_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
				//cqrs-lint:ignore(C015,C023) health-probe body, drained above; the probe outcome is the status code and a close error has no consumer
				_ = resp.Body.Close()

				pid := serverPID.Load()

				if kb, ok := procRSSKB(pid); ok {
					fmt.Fprintf(os.Stderr, "tq: agent-pool: crush server rss=%d kB (pid %d)\n", kb, pid)

					if rssLog != "" {
						appendRSSSample(rssLog, time.Now().UnixMilli(), kb)
					}
				}
			}
		}
	}
}

// crushServerRSSLogPath resolves the keeper's RSS sample log: next to the
// pool journal (TQ_DB's directory) when the env names one — the same
// directory the deployed units already hold write access to. Empty (RSS
// file disabled, stderr stream still live) otherwise.
func crushServerRSSLogPath() string {
	db := os.Getenv("TQ_DB")
	if db == "" {
		return ""
	}

	dir := filepath.Dir(db)
	if dir == "" || dir == "." {
		return ""
	}

	return filepath.Join(dir, "crush-server-rss.log")
}

// appendRSSSample writes one "<unix-milli> <kb>" line; every failure is
// silent (evidence logging must never fail the pool).
func appendRSSSample(path string, tsMS, kb int64) {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}

	defer func() { _ = f.Close() }()

	_, _ = fmt.Fprintf(f, "%d %d\n", tsMS, kb)
}

// procRSSKB reads a process's VmRSS from /proc/<pid>/status (kB). Linux
// only by construction — a missing /proc (windows, macOS) reports !ok and
// the keeper skips the sample.
func procRSSKB(pid int64) (int64, bool) {
	if pid <= 0 {
		return 0, false
	}

	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		return 0, false
	}

	for line := range strings.SplitSeq(string(data), "\n") {
		if !strings.HasPrefix(line, "VmRSS:") {
			continue
		}

		fields := strings.Fields(line)
		if len(fields) < 2 {
			return 0, false
		}

		kb, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil || kb < 0 {
			return 0, false
		}

		return kb, true
	}

	return 0, false
}
