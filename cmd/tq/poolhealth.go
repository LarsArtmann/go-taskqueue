// Command pool-health answers "is the pool ALIVE", not "is the process
// up": it folds the fact journal per repo into outcome counts, skip
// streaks, poisoned-repo DLQ backoff, and harvest recency. The
// 2026-10-11 outage class was a projection dead for three days while
// process checks stayed green — liveness is derived from WORK MOVING,
// not from serving.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/dustin/go-humanize"
	"github.com/larsartmann/go-taskqueue/internal/dlqbackoff"
	"github.com/larsartmann/go-taskqueue/internal/harvest"
	"github.com/larsartmann/go-taskqueue/internal/journal"
	"github.com/larsartmann/go-taskqueue/internal/queue"
	"github.com/larsartmann/go-taskqueue/internal/task"
)

// Verdicts per repo: OK means work moved; WARN means the repo's work is
// stuck in a skip loop or starved of any outcome.
const (
	poolVerdictOK   = "OK"
	poolVerdictWarn = "WARN"
)

// poolWarnStreak is the skip-streak threshold: three consecutive
// environment-class requeues without an outcome mirrors the env-streak
// breaker's escalation point (AGENTS.md: "3 consecutive burn an attempt
// + escalate") — by then the loop is no longer transient.
const poolWarnStreak = 3

// poolDirtyWarnStreak is the dirty-tree lane's own WARN threshold: a
// foreign-dirt park waits on the ESCALATING ladder (15 min cap) without
// burning attempts, so a long-lived dirty tree is EXPECTED during another
// session's work — only a tree that stays dirty across a full day of parks
// (~96 ladder steps) is worth operator attention, and as a
// clean-the-tree nudge, not an env-breaker alarm.
const poolDirtyWarnStreak = 96

// poolSkipClasses are the requeue classes that mean "the environment
// refused, the task never ran": the claim→requeue-without-burn loop
// pool-health exists to surface. Question parks (the owner was asked)
// and legacy unknown facts do not count.
var poolSkipClasses = map[string]bool{
	queue.RequeueClassRateLimit:     true,
	queue.RequeueClassRateLimitGate: true, // sibling fast-refuse (02-28 §e2)
	queue.RequeueClassGate:          true,
	queue.RequeueClassBudget:        true,
	queue.RequeueClassPreflight:     true,
	queue.RequeueClassNetwork:       true, // connectivity loss (DNS down, no route) — parked, retry resumes the session
}

// poolTaskMeta is the per-task identity the fold needs; sourced from the
// tasks table (authoritative: the engine's enqueue facts carry only thin
// {project,type} details — S1 divergence D2 — so dedup keys and types
// cannot be read from fresh facts alone).
type poolTaskMeta struct {
	project string
	dedup   string
}

// RepoHealth is one project's folded liveness over the journal.
type RepoHealth struct {
	Repo            string         `json:"repo"`
	Enqueued        int            `json:"enqueued"`
	Completed       int            `json:"completed"`
	Failed          int            `json:"failed"`
	Dead            int            `json:"dead"`
	RequeuesByClass map[string]int `json:"requeuesByClass,omitempty"`
	SkipStreak      int            `json:"skipStreak"`
	// DirtyTreeStreak counts consecutive dirty-tree preflight parks in
	// their OWN lane (split from SkipStreak 2026-10-31): foreign dirt
	// waiting for the tree to clean is not environment sickness, so it
	// must not hold the env-skip streak at WARN forever.
	DirtyTreeStreak int `json:"dirtyTreeStreak,omitempty"`
	// RateLimitParks counts the window's rate-limit parks for the repo
	// (requeue classes rate-limit + rate-limit-gate): provider exhaustion
	// requeues WITHOUT attempt burn, parked until the provider window
	// resets. RequeuesByClass already carries the split; this lane exists
	// so scripts and operators read one number for "how much of this
	// repo's skip streak is provider windows" — the parks still count
	// into SkipStreak (a stalled provider IS a stalled loop, the streak's
	// own WARN applies), this adds the per-repo per-window magnitude.
	RateLimitParks  int        `json:"rateLimitParks,omitempty"`
	DLQBackoffUntil *time.Time `json:"dlqBackoffUntil,omitempty"`
	LastHarvest     *time.Time `json:"lastHarvest,omitempty"`
	LastActivity    *time.Time `json:"lastActivity,omitempty"`
	Verdict         string     `json:"verdict"`
	Warnings        []string   `json:"warnings,omitempty"`
}

// PoolHealthReport is the whole pool-health result.
type PoolHealthReport struct {
	Since       string `json:"since"`
	FactsFolded int    `json:"factsFolded"`
	// BackingOff is the top-level poisoned-repo count (repos whose
	// DLQBackoffUntil is set) so scripts get the aggregate without
	// folding repos[] (TODO row 1087).
	BackingOff int          `json:"backingOff"`
	Repos      []RepoHealth `json:"repos"`
	// CrushServerRSS summarizes the pool's shared crush server memory
	// (A9/V2.11-V2.12): present only when the keeper's sample log exists
	// next to the journal (pool runs with --crush-server + TQ_DB set).
	// Last/Max feed the L4 GO/NO-GO sheet (row 1448 evidence).
	CrushServerRSS *CrushServerRSSSummary `json:"crushServerRss,omitempty"`
	// CgroupMemoryEvents surfaces the pool's own cgroup memory.events.local
	// counters (2026-11-17 IO review §f7): the `max` count is the number
	// of times the deployed MemoryMax ceiling throttled an allocation —
	// cgroup thrash visible from inside tq, not only by host forensics.
	// Nil when the cgroup file is absent or unreadable (no systemd cgroup
	// v2, foreign tree, permissions).
	CgroupMemoryEvents *CgroupMemoryEventsSummary `json:"cgroupMemoryEvents,omitempty"`
}

// CrushServerRSSSummary is the folded view over the keeper's RSS log.
type CrushServerRSSSummary struct {
	Samples int   `json:"samples"`
	LastKB  int64 `json:"lastKb"`
	MaxKB   int64 `json:"maxKb"`
	Warn    bool  `json:"warn,omitempty"`
}

// crushServerRSSWarnKB is the pool-health WARN band for the shared
// crush server: 2 GiB leaves half the deployed 8G MemoryMax ceiling as
// runway while being far above a healthy idle server's footprint.
const crushServerRSSWarnKB = 2 << 20

// readCrushServerRSS folds the keeper's RSS sample log ("<unix-milli>
// <kb>" lines) into the summary; nil when the log is absent (unrouted
// pool) or unreadable. Malformed lines are skipped, never fatal.
func readCrushServerRSS(path string) *CrushServerRSSSummary {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}

	sum := &CrushServerRSSSummary{}

	for line := range strings.SplitSeq(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}

		kb, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil || kb < 0 {
			continue
		}

		sum.Samples++

		sum.LastKB = kb
		if kb > sum.MaxKB {
			sum.MaxKB = kb
		}
	}

	if sum.Samples == 0 {
		return nil
	}

	sum.Warn = sum.LastKB > crushServerRSSWarnKB

	return sum
}

// CgroupMemoryEventsSummary is the parsed view over the pool cgroup's
// memory.events.local (cgroup v2): allocation throttles and OOM kills
// charged to THIS cgroup, excluding children — the host-forensics
// counters (memory.events aggregates descendants) deliberately stay off
// this surface because agent children dominate them.
type CgroupMemoryEventsSummary struct {
	// Max counts memory.max/high throttle hits: each one is an allocation
	// the kernel stalled or reclaimed for — sustained growth is cgroup
	// thrash (the deployed MemoryMax=8G eviction pressure the 2026-11-17
	// IO review measured at 229k hits).
	Max     int64 `json:"max"`
	OomKill int64 `json:"oomKill,omitempty"`
}

// parseCgroupMemoryEvents parses a memory.events.local body ("<event>
// <count>" lines); unknown events are ignored, malformed counts skip the
// line — the file is kernel-written and additive-growth.
func parseCgroupMemoryEvents(data string) *CgroupMemoryEventsSummary {
	sum := &CgroupMemoryEventsSummary{}

	for line := range strings.SplitSeq(data, "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}

		count, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil || count < 0 {
			continue
		}

		switch fields[0] {
		case "max":
			sum.Max = count
		case "oom_kill":
			sum.OomKill = count
		}
	}

	return sum
}

// ownCgroupV2RelPath returns the process's cgroup v2 relative path from
// /proc/self/cgroup (the single "0::<path>" line), empty when the host
// is not cgroup-v2-unified.
func ownCgroupV2RelPath() string {
	data, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		return ""
	}

	for line := range strings.SplitSeq(string(data), "\n") {
		if rel, ok := strings.CutPrefix(line, "0::"); ok {
			return strings.TrimSpace(rel)
		}
	}

	return ""
}

// readCgroupMemoryEventsLocal reads THIS process's memory.events.local;
// nil when the cgroup file is absent or unreadable (fail-soft like
// readCrushServerRSS — an advisory surface must never fail the command).
func readCgroupMemoryEventsLocal() *CgroupMemoryEventsSummary {
	rel := ownCgroupV2RelPath()
	if rel == "" {
		return nil
	}

	data, err := os.ReadFile("/sys/fs/cgroup" + rel + "/memory.events.local")
	if err != nil {
		return nil
	}

	return parseCgroupMemoryEvents(string(data))
}

// harvestItemKeyPrefix mirrors harvest.ItemKey's "todo:" prefix (the
// harvester's per-item key); batched harvest tasks carry
// harvest.BatchKeyPrefix. Together they identify harvest-minted work.
const harvestItemKeyPrefix = "todo:"

// isHarvestEnqueue reports whether a task is harvest-minted backlog work
// (single item or batch), as opposed to a direct or bridge enqueue.
func isHarvestEnqueue(meta poolTaskMeta) bool {
	if meta.dedup == "" {
		return false
	}

	return strings.HasPrefix(meta.dedup, harvestItemKeyPrefix) ||
		strings.HasPrefix(meta.dedup, harvest.BatchKeyPrefix)
}

// poolHealthFrom folds the journal into per-repo health. Pure: no I/O,
// no clock — the since cutoff gates the window COUNTS while the skip
// streak and the DLQ backoff run over the whole range (a streak or
// backoff that predates the window is exactly the silent kind this
// command exists to catch). Terminal facts (completed, failed,
// dead-lettered, cancelled) reset a repo's streak — a turn that RAN
// proves the loop ended; Claimed deliberately does not, because the
// pathological loop IS claim→requeue.
//
// With dlqBackoff > 0, a repo whose latest dead-letter fact is fresher
// than the backoff window and that has no completion on record reports
// poisoned-repo backoff until lastDead+dlqBackoff — the harvest pool's
// Pacing verdict (surveyRepo) made queryable without journal digging.
// Mirrors: any Completed fact heals (the harvester checks the repo's
// completed tasks, ever), and dismissing the dead-lettered task heals
// (DismissDead emits the Cancelled fact for that task). The derivation
// itself lives in the dlqbackoff package, shared with `tq dlq` rows and
// the webui dashboard so all three surfaces read the same journal truth.
func poolHealthFrom(
	facts []journal.Fact,
	meta map[task.ID]poolTaskMeta,
	since, now time.Time,
	dlqBackoff time.Duration,
) PoolHealthReport {
	repos := make(map[string]*RepoHealth)

	repoFor := func(id task.ID) *RepoHealth {
		m, ok := meta[id]
		if !ok || m.project == "" {
			return nil
		}

		r := repos[m.project]
		if r == nil {
			r = &RepoHealth{Repo: m.project}
			repos[m.project] = r
		}

		return r
	}

	for _, fact := range facts {
		id := task.ID(fact.TaskID)

		r := repoFor(id)
		if r == nil {
			continue
		}

		if r.LastActivity == nil || fact.Time.After(*r.LastActivity) {
			t := fact.Time
			r.LastActivity = &t
		}

		inWindow := !fact.Time.Before(since)

		switch fact.Type {
		case journal.Enqueued:
			if inWindow {
				r.Enqueued++
			}

			if isHarvestEnqueue(meta[task.ID(fact.TaskID)]) &&
				(r.LastHarvest == nil || fact.Time.After(*r.LastHarvest)) {
				t := fact.Time
				r.LastHarvest = &t
			}
		case journal.Completed:
			r.SkipStreak = 0
			r.DirtyTreeStreak = 0

			if inWindow {
				r.Completed++
			}
		case journal.Failed, journal.DeadLettered, journal.Cancelled:
			r.SkipStreak = 0
			r.DirtyTreeStreak = 0

			if inWindow {
				switch fact.Type {
				case journal.Failed:
					r.Failed++
				case journal.DeadLettered:
					r.Dead++
				}
			}
		case journal.Requeued:
			class := queue.RequeueClassUnknown

			var evidence queue.RequeueEvidence
			if json.Unmarshal(fact.Detail, &evidence) == nil && evidence.Class != "" {
				class = evidence.Class
			}

			if inWindow {
				if r.RequeuesByClass == nil {
					r.RequeuesByClass = make(map[string]int)
				}

				r.RequeuesByClass[class]++

				if class == queue.RequeueClassRateLimit || class == queue.RequeueClassRateLimitGate {
					r.RateLimitParks++
				}
			}

			if poolSkipClasses[class] {
				// Dirty-tree preflight parks are their OWN lane (2026-10-31): a
				// foreign-dirt park waits on the escalating ladder without
				// burning attempts, so it must not hold the env-skip streak at
				// WARN forever — it counts toward DirtyTreeStreak instead.
				if class == queue.RequeueClassPreflight && strings.Contains(evidence.Reason, "dirty tree") {
					r.DirtyTreeStreak++
				} else {
					r.SkipStreak++
				}
			}
		case journal.Claimed, journal.Released, journal.Reprioritized,
			journal.Heartbeat, journal.CancelRequested, journal.Orphaned,
			journal.SessionOpened, journal.SessionClosed,
			journal.QuestionAsked, journal.QuestionAnswered:
			// Observations: activity, but neither outcome nor skip.
		}
	}

	// Latest still-standing dead letter per repo, extended by the
	// backoff window and filtered to what is still active — the shared
	// derivation `tq dlq` rows and the webui panel reuse.
	projects := make(map[task.ID]string, len(meta))
	for id, m := range meta {
		if m.project != "" {
			projects[id] = m.project
		}
	}

	deadlines := dlqbackoff.Deadlines(facts, projects, now, dlqBackoff)

	report := PoolHealthReport{
		Since:       since.Format(time.RFC3339),
		FactsFolded: len(facts),
		Repos:       make([]RepoHealth, 0, len(repos)),
	}

	for _, r := range repos {
		if r.SkipStreak >= poolWarnStreak {
			r.Verdict = poolVerdictWarn
			r.Warnings = append(r.Warnings, fmt.Sprintf(
				"skip streak %d: consecutive environment requeues with no outcome; the env-streak breaker escalates at %d",
				r.SkipStreak,
				poolWarnStreak,
			))
		}

		if r.DirtyTreeStreak >= poolDirtyWarnStreak {
			r.Verdict = poolVerdictWarn
			r.Warnings = append(r.Warnings, fmt.Sprintf(
				"dirty tree streak %d: the repo tree has stayed dirty across a full day of parks — clean or stash the foreign changes (no attempt burn, but the work is stuck behind them)",
				r.DirtyTreeStreak,
			))
		}

		if r.Enqueued > 0 && r.Completed+r.Failed+r.Dead == 0 {
			r.Verdict = poolVerdictWarn
			r.Warnings = append(r.Warnings, fmt.Sprintf(
				"starved: %d enqueued in window with no completed/failed/dead outcome", r.Enqueued))
		}

		if until, ok := deadlines[r.Repo]; ok {
			r.DLQBackoffUntil = &until
			r.Verdict = poolVerdictWarn
			r.Warnings = append(r.Warnings, fmt.Sprintf(
				"poisoned: recent dead-letter, DLQ backoff until %s (%s)",
				until.Format(time.RFC3339), dlqbackoff.PoisonedAdvice))
		}

		if r.Verdict == "" {
			r.Verdict = poolVerdictOK
		}

		report.Repos = append(report.Repos, *r)
	}

	sort.Slice(report.Repos, func(i, j int) bool {
		return report.Repos[i].Repo < report.Repos[j].Repo
	})

	for _, r := range report.Repos {
		if r.DLQBackoffUntil != nil {
			report.BackingOff++
		}
	}

	return report
}

// poolHealth drains the journal, joins the task identities, and folds.
// window and now give the fold its clock (poolHealthFrom stays pure);
// dlqBackoff > 0 turns on the poisoned-repo backoff surface.
func poolHealth(
	ctx context.Context,
	store queue.Store,
	window time.Duration,
	now time.Time,
	dlqBackoff time.Duration,
) (PoolHealthReport, error) {
	facts, err := drainAllFacts(ctx, store)
	if err != nil {
		return PoolHealthReport{}, err
	}

	tasks, err := store.List(ctx, queue.Filter{})
	if err != nil {
		return PoolHealthReport{}, fmt.Errorf("list tasks: %w", err)
	}

	meta := make(map[task.ID]poolTaskMeta, len(tasks))
	for _, t := range tasks {
		meta[t.ID] = poolTaskMeta{project: t.Project, dedup: t.DedupKey}
	}

	return poolHealthFrom(facts, meta, now.Add(-window), now, dlqBackoff), nil
}

// defaultPoolConfigPath is the pool config location `tq bootstrap
// --install` renders the systemd unit with; empty when the home directory
// is unresolvable.
func defaultPoolConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}

	return filepath.Join(home, ".config", "tq", "pool.conf")
}

// dlqBackoffFromPoolConfig reads the pool config file's dlq-backoff value
// (the same file, spelling, and duration syntax the harvest pool runs
// with — bootstrap writes "dlq-backoff = <dur>"). found reports whether
// the key is present; a present-but-malformed value is an error, the same
// death agent-pool dies applying the same file. Other keys are ignored:
// pool-health reads one value, it does not re-validate the pool's file.
func dlqBackoffFromPoolConfig(path string) (backoff time.Duration, found bool, err error) {
	file, err := loadPoolConfigFile(path)
	if err != nil {
		return 0, false, err
	}

	raw, ok := file["dlq-backoff"]
	if !ok {
		return 0, false, nil
	}

	backoff, err = time.ParseDuration(raw)
	if err != nil {
		return 0, false, fmt.Errorf("pool config %s: key %q: %w", path, "dlq-backoff", err)
	}

	return backoff, true, nil
}

// applyPoolHealthConfigDefault seeds the --dlq-backoff default from the
// pool config file, so the backoff surface reads the pool's actual value
// instead of requiring it re-passed by hand. Precedence is
// --dlq-backoff flag > config file > 0. configPath is the --config value
// ($TQ_POOL_CONFIG-seeded); empty means fall back to the bootstrap
// default location, used only when that file exists (no config is not an
// error — the backoff surface just stays off). A path that WAS given but
// cannot be read, or a malformed dlq-backoff value, is an error: a
// silently-zero default would under-report the exact state the surface
// exists to surface.
func applyPoolHealthConfigDefault(configPath string, fs *flag.FlagSet, dlqBackoff *time.Duration) error {
	path := configPath
	if path == "" {
		candidate := defaultPoolConfigPath()
		if candidate == "" {
			return nil
		}

		if _, err := os.Stat(candidate); err != nil {
			return nil
		}

		path = candidate
	}

	fromConfig, found, err := dlqBackoffFromPoolConfig(path)
	if err != nil || !found {
		return err
	}

	explicit := false

	fs.Visit(func(f *flag.Flag) {
		if f.Name == "dlq-backoff" {
			explicit = true
		}
	})

	if !explicit {
		*dlqBackoff = fromConfig
	}

	return nil
}

// cmdPoolHealth implements `tq pool-health`: advisory, exit 0 even on
// WARN (like audit — the operator reads the verdict, scripts poll JSON).
func cmdPoolHealth(args []string) error {
	fs := flag.NewFlagSet("pool-health", flag.ExitOnError)
	since := fs.Duration("since", 168*time.Hour,
		"lookback window for outcome counts (skip streaks and DLQ backoff always scan the whole journal)")
	dlqBackoff := fs.Duration(
		"dlq-backoff",
		0,
		"surface each repo's poisoned-repo DLQ backoff, mirroring the harvest pool's --dlq-backoff; defaults to the pool config file's dlq-backoff (see --config), else 0 = off",
	)
	asJSON := fs.Bool("json", false, "JSON output of the pool-health report")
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

	s := mustOpenStore(mustDeploymentFromDB(*db))
	defer s.Close()

	report, err := poolHealth(context.Background(), s, *since, time.Now(), *dlqBackoff)
	if err != nil {
		return err
	}

	report.CrushServerRSS = readCrushServerRSS(crushServerRSSLogPath())
	report.CgroupMemoryEvents = readCgroupMemoryEventsLocal()

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")

		if err := enc.Encode(report); err != nil {
			return fmt.Errorf("encode pool-health report: %w", err)
		}

		return nil
	}

	printPoolHealthTo(os.Stdout, report)

	return nil
}

// printPoolHealth renders the per-repo table to os.Stdout.
func printPoolHealth(report PoolHealthReport) {
	printPoolHealthTo(os.Stdout, report)
}

// printPoolHealthTo is printPoolHealth with the writer parameterized:
// summary-count tests run t.Parallel and render into a bytes.Buffer instead
// of a captureStdout window over the process-global os.Stdout (the
// showTaskJSON pattern).
func printPoolHealthTo(w io.Writer, report PoolHealthReport) {
	if rss := report.CrushServerRSS; rss != nil {
		note := ""
		if rss.Warn {
			note = fmt.Sprintf("  WARN: last sample above the %d kB band", crushServerRSSWarnKB)
		}

		fmt.Fprintf(w,
			"crush-server rss: %d sample(s), last %d kB, max %d kB%s\n",
			rss.Samples,
			rss.LastKB,
			rss.MaxKB,
			note,
		)
	}

	if mem := report.CgroupMemoryEvents; mem != nil {
		note := ""
		if mem.Max > 0 {
			note = fmt.Sprintf("  WARN: %d allocation throttle hit(s) against the deployed memory ceiling", mem.Max)
		}

		fmt.Fprintf(w,
			"cgroup memory.events.local: max %d%s\n",
			mem.Max,
			note,
		)

		if mem.OomKill > 0 {
			fmt.Fprintf(w, "cgroup memory.events.local: oom_kill %d\n", mem.OomKill)
		}
	}

	if len(report.Repos) == 0 {
		fmt.Fprintln(w, "(no task-bearing repos in journal)")
	}

	warned := 0
	backingOff := 0

	for _, r := range report.Repos {
		requeues := 0
		for _, n := range r.RequeuesByClass {
			requeues += n
		}

		fmt.Fprintf(w,
			"%-4s %-24s enq=%-4d done=%-4d fail=%-3d dead=%-3d requeues=%-3d streak=%-3d harvest=%s activity=%s\n",
			r.Verdict,
			r.Repo,
			r.Enqueued,
			r.Completed,
			r.Failed,
			r.Dead,
			requeues,
			r.SkipStreak,
			ageOrNever(r.LastHarvest),
			ageOrNever(r.LastActivity),
		)

		if r.DirtyTreeStreak > 0 {
			fmt.Fprintf(w, "       ↳ dirtyTreeStreak=%d (own lane; no attempt burn)\n", r.DirtyTreeStreak)
		}

		if r.RateLimitParks > 0 {
			fmt.Fprintf(w, "       ↳ rateLimitParks=%d in window (provider exhaustion parks; no attempt burn)\n", r.RateLimitParks)
		}

		for _, warn := range r.Warnings {
			fmt.Fprintf(w, "       ↳ %s\n", warn)
		}

		if r.Verdict == poolVerdictWarn {
			warned++
		}

		if r.DLQBackoffUntil != nil {
			backingOff++
		}
	}

	fmt.Fprintf(w, "pool-health: %d repos, %d in DLQ backoff, %d warn, %d facts folded, window since %s\n",
		len(report.Repos), backingOff, warned, report.FactsFolded, report.Since)
}

// ageOrNever renders a timestamp's age, or "never" when absent.
func ageOrNever(t *time.Time) string {
	if t == nil {
		return "never"
	}

	return humanize.Time(*t)
}
