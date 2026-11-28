package webui

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/larsartmann/go-taskqueue/internal/dlqbackoff"
	"github.com/larsartmann/go-taskqueue/internal/executor"
	"github.com/larsartmann/go-taskqueue/internal/harvest"
	"github.com/larsartmann/go-taskqueue/internal/journal"
	"github.com/larsartmann/go-taskqueue/internal/queue"
	"github.com/larsartmann/go-taskqueue/internal/session"
	"github.com/larsartmann/go-taskqueue/internal/task"
	"github.com/larsartmann/templ-components/display"
)

const (
	timeFormat         = "2006-01-02 15:04:05 MST"
	errorPreviewLen    = 60
	factFeedLen        = 50
	factViewerPageSize = 100 // /api/facts page cap for the journal browser
	taskTableLimit     = 200
	// deadTableLimit bounds the dashboard's dead-letter table: the DLQ is a
	// triage surface, not the full ledger. Past this count the section
	// renders a "showing N newest of M" line linking to the paginated
	// ?status=dead table — an uncapped DLQ turned one 537-dead journal into
	// a 25k-pixel page (2026-11-27 UX pass).
	deadTableLimit = 25
	// activeStripLimit bounds the always-visible "active now" card. The
	// paged table is severity-ordered (dead first), so the running/pending
	// rows an operator actually needs can land on page 5; this strip makes
	// them visible on every page.
	activeStripLimit    = 30
	detailFactsLimit    = 500
	tailBatchLimit      = 1000
	hoursPerDay         = 24 * time.Hour
	renderErrPreviewLen = 120
	boardColumnLimit    = 25 // board view: newest tasks shown per status column
)

// journalFactView aliases the fact type so templ templates can reference it
// without importing the journal package.
type journalFactView = journal.Fact

// taskDetailData carries everything the per-task page renders.
type taskDetailData struct {
	Task       task.Task
	Facts      []journalFactView
	ID         string
	Provenance priorityProvenanceView
}

// repriEventView is one distilled task.reprioritized fact for the detail
// page's priority provenance section.
type repriEventView struct {
	At     time.Time
	Old    int
	New    int
	Source string
	Reason string
}

// priorityProvenanceView is the web projection of a task's priority story
// (ADR-0015). The build path is shared: both this view and `tq show` read the
// story through harvest.BuildProvenance — current value and band, the
// harvested item identity plus its cached AI verdict, and the
// reprioritization history from the fact trail.
type priorityProvenanceView struct {
	Current     int
	Band        string
	ItemKey     string
	MarkerLevel int
	Score       *queue.PriorityScore
	History     []repriEventView
}

// hasItem reports whether the task is a harvest-minted task with an item
// identity (item key + marker level rows render).
func (v priorityProvenanceView) hasItem() bool { return v.ItemKey != "" }

// priorityProvenanceFor reads a task's priority story through the shared
// harvest builder and projects it into the detail page's view rows.
func (s *Server) priorityProvenanceFor(ctx context.Context, t task.Task, facts []journal.Fact) priorityProvenanceView {
	story := harvest.BuildProvenance(ctx, s.store, t, facts)

	view := priorityProvenanceView{
		Current:     story.Current,
		Band:        story.Band,
		ItemKey:     story.ItemKey,
		MarkerLevel: story.MarkerLevel,
		Score:       story.Score,
	}

	for _, event := range story.History {
		view.History = append(view.History, repriEventView{
			At:     event.At,
			Old:    event.Old,
			New:    event.New,
			Source: event.Source,
			Reason: event.Reason,
		})
	}

	return view
}

// ProjectSummary aggregates one project's live counts for the overview
// chips. Total is the project's task count across ALL statuses — the chip's
// headline number (R/P/D stay the operational breakdown).
type ProjectSummary struct {
	Name    string
	Total   int
	Pending int
	Running int
	Dead    int
}

// View names for the task projection region (#frag-table): the default
// ledger table, or the board — a Kanban-style column per lifecycle status.
// Read-only by construction either way (ADR-0003); moving cards between
// columns is queue mutation and stays behind the future --allow-writes gate.
const (
	viewTable = ""
	viewBoard = "board"
)

// FilterState is the URL-carried view filter (?project=&status=&q=).
// Page rides in the URL (?page=N) but is deliberately not part of
// QueryString: filter chips always reset to page 1.
type FilterState struct {
	Project string
	Status  task.Status
	Query   string
	Page    int
	// Sort selects the task-table ordering: "", "age-asc", "age-desc",
	// "priority-asc", "priority-desc", "attempts-asc", "attempts-desc".
	// Empty keeps the severity order (dead, running, pending, ...).
	Sort string
	// View picks the task projection: viewTable (default) or viewBoard.
	// Board drops Status (columns ARE the statuses) and ignores Sort/Page.
	View string
	// Band bounds the listing to one ADR-0015 band (backlog | hot |
	// machine); empty means all bands.
	Band string
	// Evidence filters the DLQ listing to dead tasks whose failure evidence
	// matches this comma-separated term spec with !-negation — the same
	// semantics as `tq dlq --evidence-stage`
	// (executor.MatchesEvidenceStageSet, including the
	// gate-env/gate-dead/gate-slow error-text aliases); empty means all
	// dead tasks.
	Evidence string
}

// Empty reports whether no filter is active.
func (f FilterState) Empty() bool {
	return f.Project == "" && f.Status == "" && f.Query == "" && f.Band == "" && f.Evidence == ""
}

// QueryString renders the filter as URL query parameters. Values are
// URL-escaped: a project or query containing &/=/space/% must round-trip
// through filterHref → parseFilter byte-identical (round-13 T5 armor).
func (f FilterState) QueryString() string {
	var b strings.Builder

	if f.Project != "" {
		fmt.Fprintf(&b, "project=%s&", url.QueryEscape(f.Project))
	}

	if f.Status != "" {
		fmt.Fprintf(&b, "status=%s&", url.QueryEscape(string(f.Status)))
	}

	if f.Query != "" {
		fmt.Fprintf(&b, "q=%s&", url.QueryEscape(f.Query))
	}

	if f.Sort != "" {
		fmt.Fprintf(&b, "sort=%s&", f.Sort)
	}

	if f.Band != "" {
		fmt.Fprintf(&b, "band=%s&", f.Band)
	}

	if f.Evidence != "" {
		fmt.Fprintf(&b, "evidence=%s&", url.QueryEscape(f.Evidence))
	}

	if f.View != "" && f.View != viewTable {
		fmt.Fprintf(&b, "view=%s&", f.View)
	}

	s := b.String()

	return strings.TrimSuffix(s, "&")
}

// BudgetView is the daily agent-spend projection: enqueued today vs the
// operator-set cap. Nil in the snapshot when no cap is configured.
// ByProject splits the spend per project (from each enqueued fact's thin
// {project,type} detail) for the meter's tooltip.
type BudgetView struct {
	Cap       int
	Spent     int
	ByProject map[string]int
}

// Tone picks the card's semantic color: green under 75%, amber under the
// cap, red at/over it.
func (b BudgetView) Tone() display.StatTone {
	switch {
	case b.Spent >= b.Cap:
		return display.StatToneRed
	case b.Spent*4 >= b.Cap*3:
		return display.StatToneYellow

	default:
		return display.StatToneGreen
	}
}

// BoardColumn is one lifecycle column of the board view: the true count
// of tasks in this status (under the filter's project/query scope) plus
// the newest boardColumnLimit cards. Truncated is how many older tasks
// the column omits (the "+N older" link opens them in the table view).
type BoardColumn struct {
	Status    task.Status
	Count     int
	Tasks     []task.Task
	Truncated int
}

// BoardBandGroup is one priority band's slice of a board column's cards
// (ADR-0015): the band as the board's secondary grouping under the status
// lane, newest-first within the band.
type BoardBandGroup struct {
	Band  queue.Band
	Tasks []task.Task
}

// bandLabelText renders a board band sub-group's label (design-pass §f42):
// the band name, plus " ×N" only when the band holds more than one card —
// the column header already counts the whole lane, and "hot ×1" is noise.
// Single-card labels stay byte-identical to the pre-§f42 output.
func bandLabelText(band queue.Band, n int) string {
	if n > 1 {
		return string(band) + " ×" + formatInt(n)
	}

	return string(band)
}

// bandGroups partitions a column's cards into the ADR-0015 bands in claim
// order (hot, machine, backlog), preserving each band's newest-first order.
// Bands with no cards are omitted.
func bandGroups(tasks []task.Task) []BoardBandGroup {
	order := []queue.Band{queue.BandHot, queue.BandMachine, queue.BandBacklog}
	groups := make([]BoardBandGroup, 0, len(order))

	for _, band := range order {
		g := BoardBandGroup{Band: band}
		for _, t := range tasks {
			if queue.BandOf(t.Priority) == band {
				g.Tasks = append(g.Tasks, t)
			}
		}

		if len(g.Tasks) > 0 {
			groups = append(groups, g)
		}
	}

	return groups
}

// DashboardData is the full projection snapshot one burst renders from.
type DashboardData struct {
	Counts     map[task.Status]int
	Total      int
	Tasks      []task.Task
	Dead       []task.Task
	Facts      []journal.Fact
	Filter     FilterState
	Now        time.Time
	Projects   []ProjectSummary
	Page       int
	TotalPages int
	MatchTotal int
	Budget     *BudgetView
	// DeadTotal is the UNFILTERED dead-task population: when an evidence
	// filter narrows Dead, the DLQ renders "N of DeadTotal match" instead
	// of an empty-state that reads as "no dead tasks at all" (TODO row
	// 1411).
	DeadTotal int
	// DeadMatched is how many dead tasks survived the evidence filter
	// (== DeadTotal without one). Dead itself is capped at
	// deadTableLimit, so "showing N newest of DeadMatched" stays honest
	// while the table stays a triage surface instead of the full ledger.
	DeadMatched int
	// Active is the bounded running+pending strip the "active now" card
	// renders. It is loaded INDEPENDENTLY of the paged table (whose
	// severity order puts dead first, pushing live work onto later
	// pages). Nil on the board view, whose columns already carry the
	// statuses.
	Active []task.Task
	// Board holds the per-status columns when the filter selects the board
	// view; nil on the table view (which uses Tasks/Page/TotalPages).
	Board []BoardColumn
	// JournalSeq is the journal watermark (highest fact seq) — the resume
	// point every SSE/bridge consumer carries.
	JournalSeq int64
	// FactBuckets counts facts per equal slice of the last hour (the
	// activity sparkline's series).
	FactBuckets []float64
	// CompleteMinutes is the time-to-complete (queue wait + run) of recent
	// completed tasks in minutes, newest first (the completion histogram's
	// raw data).
	CompleteMinutes []float64
	// Reviews holds the parsed verdict of every COMPLETED review task on
	// the visible page (keyed by task id) — the agent-review loop made
	// visible: an approve/request-changes badge in the table and findings
	// on the detail page. Absent when the page shows no finished reviews.
	Reviews map[string]executor.ReviewResult
	// Parked is the rate-limit-parked count (pending with not_before in
	// the future) — the "11 tasks parked until 19:40" one-glance segment
	// in the nowband meta (16-00 report f44; the stats payload already
	// carries the same number).
	Parked int
	// BudgetParked counts tasks parked by the claim-time budget gate:
	// pending-with-not_before tasks whose latest task.requeued fact in
	// the last 24h carries the budget class — the "the pool is idle ON
	// PURPOSE (money)" lamp next to the parked segment. The 24h window
	// is the badge's honest scope, not a live park state.
	BudgetParked int
	// Stranded counts tasks that can never run: pending with a dependency
	// that is terminally not-completed (dead or cancelled). The claim
	// gate skips them silently forever — the one stuck-middle state the
	// operator can otherwise only find by reading dep graphs. Derived
	// from existing reads (no stranded fact type; that contract addition
	// awaits a demonstrated need), M14.
	Stranded int
	// LoopSuspects counts tasks whose claim count exceeds
	// queue.ClaimAnomalyThreshold — the churn lamp in the nowband meta
	// (the P1 class: one task out-claming its budget for days). tq stats
	// lists the suspects; the webui only counts them.
	LoopSuspects int
	// SessionsOpened / SessionsClosed count the interactive-session
	// lifecycle facts (session.opened / session.closed) — the session
	// volume one-glance segment in the nowband meta (03-28 §f20).
	SessionsOpened int
	SessionsClosed int
	// SessionsOpen is the begun-but-never-closed count — the lamp next to
	// the volume segment (03-28 §f9/f20). Read-only observation: closing
	// stays an explicit operator ruling.
	SessionsOpen int
	// AllowWrites mirrors Config.AllowWrites: the templates render the
	// admin affordances (cancel/stop/rescue forms) only when writes are
	// enabled server-side.
	AllowWrites bool
	// Statuses holds the parsed outcome of every COMPLETED status task on
	// the visible page (keyed by task id) — the done-prompt loop made
	// visible: a report badge in the table and the report path + next-item
	// count on the detail page. Absent when the page shows no finished
	// status reports.
	Statuses map[string]executor.StatusResult
	// Prioritizes holds the parsed outcome of every COMPLETED prioritize
	// task on the visible page (keyed by task id) — the AI batch scorer
	// made visible: a verdict-count badge in the table and the verdict
	// count + derived session usage on the detail page. Nil when the page
	// shows no finished scorer run.
	Prioritizes map[string]executor.PrioritizeResult
	// AgentResults holds the parsed outcome of every COMPLETED agent task
	// on the visible page (keyed by task id) — the run's derived outcome
	// (footer commits) + derived session usage made visible: a commit-count
	// badge in the table and the result card on the detail page. Nil when
	// the page shows no finished agent run.
	AgentResults map[string]executor.AgentResult
	// DLQBackoff holds each repo currently in poisoned-repo DLQ backoff
	// (repo → backoff deadline): the dashboard's rendering of the same
	// fold behind `tq pool-health`'s dlqBackoffUntil JSON field and `tq
	// dlq`'s poisoned rows. Nil when the surface is off
	// (Config.DLQBackoff == 0) or no repo is standing in backoff.
	DLQBackoff map[string]time.Time
	// Questions holds the OPEN owner questions — unanswered
	// task.question-asked facts on parked tasks (the `tq ask` park, L3):
	// the browser-answerable pane. Newest first, bounded by
	// questionPaneLimit; nil when nothing is waiting on a human.
	Questions []QuestionView
}

// QuestionView is one open owner question in the dashboard pane: the
// asked fact distilled for the browser, paired with the parked task it
// blocks. The answer POST routes through queue.Store.RecordAnswer — the
// same home-side seam the PapDashboard AnswerPoller rides (payload
// answered-injection + not_before clear + task.question-answered fact,
// one transaction).
type QuestionView struct {
	// TaskID is the parked task asking (the pane links to its detail
	// page; the answer POST targets /task/{TaskID}/answer).
	TaskID task.ID
	// Ref is the question ref — the stable correlation key between the
	// asked fact, the answer POST and the answered fact.
	Ref string
	// Type is the question type (info/approval/confirmation/input).
	Type string
	// Question is the asked text, already secrets-redacted at ask time.
	Question string
	// Options are the offered choices, when the ask carried any.
	Options []string
	// AskedAt is when the asked fact landed.
	AskedAt time.Time
	// ExpiresAt is the ask's TTL deadline (zero when the ask carried
	// none): past it the park lapses and the task re-enters unanswered.
	ExpiresAt time.Time
}

// answerCommand renders the copyable CLI ruling for one open question —
// the read-only dashboard's path of least resistance (UX review
// 2026-11-28 §f26): paste, edit the quoted placeholder, run. Task IDs and
// refs are hex, so no shell quoting applies beyond the placeholder.
func answerCommand(q QuestionView) string {
	return fmt.Sprintf("tq answer --task %s --ref %s 'your ruling'", q.TaskID.String(), q.Ref)
}

// parkedCount counts rate-limit-parked tasks (pending, not_before in the
// future) for the nowband meta. Best effort: a failed read parks nothing.
func parkedCount(ctx context.Context, store queue.Store) int {
	n, err := store.CountTasks(ctx, queue.Filter{Parked: &parkedTrue})
	if err != nil {
		return 0
	}

	return n
}

var parkedTrue = true

// questionPaneLimit bounds the questions pane: the parked set is small
// by construction (each park is a live human round-trip), the cap only
// keeps a runaway ask loop from turning the dashboard into a wall.
const questionPaneLimit = 20

// openQuestions derives the pane's rows: parked tasks whose trail
// carries a task.question-asked fact without a matching
// task.question-answered fact — newest ask first. Two bounded reads
// (one parked list capped at the pane limit, one facts read per parked
// task). Best effort: a failed read dims the pane, never the dashboard.
func openQuestions(ctx context.Context, store queue.Store) []QuestionView {
	pending, err := store.List(ctx, queue.Filter{Parked: &parkedTrue, Limit: questionPaneLimit})
	if err != nil {
		return nil
	}

	var open []QuestionView

	for _, t := range pending {
		facts, err := store.FactsForTask(ctx, t.ID.String(), 0)
		if err != nil {
			continue
		}

		open = append(open, unansweredQuestions(t.ID, facts)...)
		if len(open) >= questionPaneLimit {
			break
		}
	}

	slices.SortStableFunc(open, func(a, b QuestionView) int { return b.AskedAt.Compare(a.AskedAt) })

	if len(open) > questionPaneLimit {
		open = open[:questionPaneLimit]
	}

	return open
}

// unansweredQuestions pairs one task's question facts the way
// cmd/tq's buildQuestionView does (asked fact mints the ref, answered
// fact retires it) and returns the still-open asks, oldest fact order
// preserved for same-task multi-asks.
func unansweredQuestions(id task.ID, facts []journal.Fact) []QuestionView {
	answered := make(map[string]struct{})

	var asks []QuestionView

	for _, fact := range facts {
		switch fact.Type {
		case journal.QuestionAsked:
			var d queue.QuestionAskedDetail
			if err := json.Unmarshal(fact.Detail, &d); err != nil || d.Ref == "" {
				continue
			}

			v := QuestionView{
				TaskID:   id,
				Ref:      d.Ref,
				Type:     d.Type,
				Question: d.Question,
				Options:  d.Options,
				AskedAt:  fact.Time,
			}
			if d.ExpiresAt > 0 {
				v.ExpiresAt = time.UnixMilli(d.ExpiresAt)
			}

			asks = append(asks, v)
		case journal.QuestionAnswered:
			var d queue.QuestionAnsweredDetail
			if err := json.Unmarshal(fact.Detail, &d); err != nil || d.Ref == "" {
				continue
			}

			answered[d.Ref] = struct{}{}
		}
	}

	var open []QuestionView

	for _, v := range asks {
		if _, done := answered[v.Ref]; done {
			continue
		}

		open = append(open, v)
	}

	return open
}

// dlqBackoffDeadlines folds the journal into the repos currently in
// poisoned-repo DLQ backoff (the dlqbackoff derivation shared with `tq
// pool-health` and `tq dlq`). Opt-in via Config.DLQBackoff — 0 means
// the surface is off and the journal is not read. Best effort: a failed
// read dims the panel, never the dashboard.
func (s *Server) dlqBackoffDeadlines(ctx context.Context, now time.Time) map[string]time.Time {
	if s.cfg.DLQBackoff <= 0 {
		return nil
	}

	// Typed variable: a nil *DeadlinesError converted to error would be a
	// non-nil interface.
	deadlines, deadlinesErr := dlqbackoff.DeadlinesForStore(ctx, s.store, now, s.cfg.DLQBackoff)
	if deadlinesErr != nil {
		return nil
	}

	return deadlines
}

// budgetParkedWindow bounds the budget-parked derivation: requeue facts
// older than a day no longer speak for the current park state (the
// midnight/15m windows reset well inside it).
const budgetParkedWindow = 24 * time.Hour

// budgetParkedCount counts tasks parked by the claim-time budget gate:
// pending parked tasks whose latest task.requeued fact inside the window
// carries the budget class. Two bounded reads (one facts scan, one
// parked-tasks list); latest fact per task wins. Best effort: a failed
// read lights nothing.
func budgetParkedCount(ctx context.Context, store queue.Store, now time.Time) int {
	pending, err := store.List(ctx, queue.Filter{Parked: &parkedTrue})
	if err != nil {
		return 0
	}

	if len(pending) == 0 {
		return 0
	}

	parkedIDs := make(map[string]struct{}, len(pending))
	for _, t := range pending {
		parkedIDs[t.ID.String()] = struct{}{}
	}

	facts, err := store.FactsSince(ctx, journal.Requeued, now.Add(-budgetParkedWindow), 0)
	if err != nil {
		return 0
	}

	latest := make(map[string]string, len(parkedIDs))
	for _, f := range facts {
		if _, ok := parkedIDs[f.TaskID]; !ok {
			continue
		}

		var evidence queue.RequeueEvidence
		if err := json.Unmarshal(f.Detail, &evidence); err != nil || evidence.Class == "" {
			continue
		}

		latest[f.TaskID] = evidence.Class
	}

	n := 0

	for _, class := range latest {
		if class == queue.RequeueClassBudget {
			n++
		}
	}

	return n
}

// strandedCount counts tasks that can never run: pending with a
// dependency that is terminally not-completed (dead or cancelled). The
// claim gate skips them silently forever — the one stuck-middle state the
// operator can otherwise only find by reading dep graphs. Derived from
// existing reads (no stranded fact type: that contract addition awaits a
// demonstrated need). Best effort: a failed read lights nothing.
// Dep-carrying tasks are rare, so the per-dep Gets stay cheap; verdicts
// cache per pass.
func strandedCount(ctx context.Context, store queue.Store) int {
	pending, err := store.List(ctx, queue.Filter{})
	if err != nil {
		return 0
	}

	neverCompletes := make(map[string]bool)
	stranded := 0

	for _, t := range pending {
		if len(t.Deps) == 0 {
			continue
		}

		for _, dep := range t.Deps {
			key := dep.String()

			verdict, seen := neverCompletes[key]
			if !seen {
				depTask, err := store.Get(ctx, dep)
				if err != nil {
					neverCompletes[key] = false

					continue
				}

				verdict = depTask.Status == task.Dead || depTask.Status == task.Cancelled
				neverCompletes[key] = verdict
			}

			if verdict {
				stranded++

				break
			}
		}
	}

	return stranded
}

// sessionStats reads the session volume for the nowband meta: lifecycle
// fact totals plus the open (begun, never closed) lamp count. Best effort:
// a failed read renders nothing.
func sessionStats(ctx context.Context, store queue.Store) (int, int, int) {
	openedFacts, err := store.CountFacts(ctx, journal.SessionOpened, time.Time{})
	if err != nil {
		return 0, 0, 0
	}

	closedFacts, err := store.CountFacts(ctx, journal.SessionClosed, time.Time{})
	if err != nil {
		return 0, 0, 0
	}

	sessions, err := session.List(ctx, store)
	if err != nil {
		return int(openedFacts), int(closedFacts), 0
	}

	return int(openedFacts), int(closedFacts), len(sessions)
}

// loopSuspects counts tasks whose claim count exceeds
// queue.ClaimAnomalyThreshold (the P1 churn class): the nowband's loop
// lamp. Best effort: a failed read renders nothing.
func loopSuspects(ctx context.Context, store queue.Store) int {
	tasks, err := store.List(ctx, queue.Filter{})
	if err != nil {
		return 0
	}

	n := 0

	for _, t := range tasks {
		claims, err := queue.ClaimCount(ctx, store, t.ID.String())
		if err == nil && claims > queue.ClaimAnomalyThreshold {
			n++
		}
	}

	return n
}

// completionDetail reads a task's outcome from its own completion-fact
// detail (T's JSON shape). ok=false when the task never completed or its
// detail is absent or foreign — never an error: a foreign shape renders as
// "no result", not a broken page. valid is the type's required-field gate.
func completionDetail[T any](ctx context.Context, src queue.Store, id string, valid func(T) bool) (T, bool) {
	facts, err := src.FactsForTask(ctx, id, 0)
	if err != nil {
		var zero T

		return zero, false
	}

	for _, fact := range slices.Backward(facts) {
		if fact.Type != journal.Completed {
			continue
		}

		var res T
		if json.Unmarshal(fact.Detail, &res) != nil || !valid(res) {
			var zero T

			return zero, false
		}

		return res, true
	}

	var zero T

	return zero, false
}

// statusResultFor reads a completed status task's outcome from its own
// completion-fact detail (executor.StatusResult JSON).
func (s *Server) statusResultFor(ctx context.Context, id string) (executor.StatusResult, bool) {
	return completionDetail(ctx, s.store, id, func(res executor.StatusResult) bool {
		return res.Report != ""
	})
}

// reviewResultFor reads a completed review task's verdict from its own
// completion-fact detail (executor.ReviewResult JSON).
func (s *Server) reviewResultFor(ctx context.Context, id string) (executor.ReviewResult, bool) {
	return completionDetail(ctx, s.store, id, func(res executor.ReviewResult) bool {
		return res.Verdict != ""
	})
}

// prioritizeResultFor reads a completed prioritize task's outcome from its
// own completion-fact detail (executor.PrioritizeResult JSON).
func (s *Server) prioritizeResultFor(ctx context.Context, id string) (executor.PrioritizeResult, bool) {
	return completionDetail(ctx, s.store, id, func(res executor.PrioritizeResult) bool {
		return len(res.Verdicts) > 0
	})
}

// agentResultFor reads a completed agent task's outcome from its own
// completion-fact detail (executor.AgentResult JSON). Every successful run
// records a result, but an all-zero one (no-op re-dispatch, stub run) has
// nothing to show — the card stays absent rather than an empty shell.
func (s *Server) agentResultFor(ctx context.Context, id string) (executor.AgentResult, bool) {
	return completionDetail(ctx, s.store, id, func(res executor.AgentResult) bool {
		return res.SessionID != "" || res.VerifyTail != "" || res.CommitSHA != "" ||
			res.LogPath != "" || res.WorktreeDir != "" || res.Branch != "" ||
			len(res.Commits) > 0 || len(res.FilesChanged) > 0 ||
			!sessionUsageEmpty(
				res.SessionCostUSD,
				res.SessionPromptTokens,
				res.SessionCompletionTokens,
				res.SessionMessageCount,
			)
	})
}

// pageResults parses the outcome of every COMPLETED task of the given type
// on a visible page, keyed by task id (best effort: a failed read renders
// no badge, never a broken snapshot). Nil when none — templates render no
// badge rather than an empty card.
func pageResults[T any](
	ctx context.Context,
	tasks []task.Task,
	taskType string,
	lookup func(ctx context.Context, id string) (T, bool),
) map[string]T {
	out := map[string]T{}

	for _, t := range tasks {
		if t.Type != taskType || t.Status != task.Completed {
			continue
		}

		if res, ok := lookup(ctx, t.ID.String()); ok {
			out[t.ID.String()] = res
		}
	}

	if len(out) == 0 {
		return nil
	}

	return out
}

// clearProject / clearStatus / clearQuery / clearBand / clearSort are used
// by the filter chips.
func clearProject(f FilterState) string {
	f.Project = ""

	return filterHref(f)
}

func clearStatus(f FilterState) string {
	f.Status = ""

	return filterHref(f)
}

func clearQuery(f FilterState) string {
	f.Query = ""

	return filterHref(f)
}

func clearBand(f FilterState) string {
	f.Band = ""

	return filterHref(f)
}

func clearSort(f FilterState) string {
	f.Sort = ""

	return filterHref(f)
}

func clearEvidence(f FilterState) string {
	f.Evidence = ""

	return filterHref(f)
}

// evidenceStageChoices is the DLQ evidence filter's suggestion vocabulary:
// the closed stamped death-class vocabulary owned by the executor
// (KnownEvidenceTerms — stages, verify-gate stages and gate aliases), the
// same semantics as `tq dlq --evidence-stage`. The FilterBar's datalist
// rides it; the set-spec GRAMMAR (comma terms, `!`-negation) is free-text
// beyond these suggestions (TODO row 1415).
func evidenceStageChoices() []string {
	return executor.KnownEvidenceTerms()
}

func filterURL(f FilterState, reset func(FilterState) string) string {
	return reset(f)
}

func filterHref(f FilterState) string {
	q := f.QueryString()
	if q == "" {
		return "/"
	}

	return "/?" + q
}

// viewToggleHref switches the task projection (table <-> board) keeping the
// project/query scope. Switching resets page and sort; the board also drops
// the status filter — columns ARE the statuses.
func viewToggleHref(filter FilterState, view string) string {
	filter.View = view
	filter.Page = 1
	filter.Sort = ""

	if view == viewBoard {
		filter.Status = ""
	}

	return filterHref(filter)
}

// pagerBaseURL builds the task-table pagination BaseURL: the dashboard
// path carrying the current filter as its query. The navigation.Pagination
// component appends the page param itself (url.Parse + Set), so page 1
// renders as an explicit page=1 instead of the bare path the old
// hand-rolled pager emitted.
func pagerBaseURL(f FilterState) string {
	return filterHref(f)
}

// loadSnapshot queries the store for the complete current projection
// (status counts, visible tasks, DLQ, recent facts) under the filter.
func (s *Server) loadSnapshot(ctx context.Context, filter FilterState) (DashboardData, error) {
	now := time.Now()

	data := DashboardData{
		Counts:      make(map[task.Status]int),
		Tasks:       []task.Task{},
		Dead:        []task.Task{},
		Facts:       []journal.Fact{},
		Filter:      filter,
		Now:         now,
		AllowWrites: s.cfg.AllowWrites,
	}

	counts, err := s.statusCounts(ctx)
	if err != nil {
		return data, err
	}

	for st, n := range counts {
		data.Counts[st] += n
		data.Total += n
	}

	data.Parked = parkedCount(ctx, s.store)
	data.BudgetParked = budgetParkedCount(ctx, s.store, now)
	data.LoopSuspects = loopSuspects(ctx, s.store)
	data.Stranded = strandedCount(ctx, s.store)
	data.SessionsOpened, data.SessionsClosed, data.SessionsOpen = sessionStats(ctx, s.store)
	data.DLQBackoff = s.dlqBackoffDeadlines(ctx, now)
	data.Questions = openQuestions(ctx, s.store)

	projectCounts, err := s.store.ProjectCounts(ctx)
	if err != nil {
		return data, err
	}

	data.Projects = projectSummaries(projectCounts)

	page := max(filter.Page, 1)

	if filter.View == viewBoard {
		// The board replaces the table page: columns carry their own
		// bounded newest-first lists, so the paginated Tasks load (and its
		// verdict lookups) would be wasted work.
		board, err := s.loadBoard(ctx, filter)
		if err != nil {
			return data, err
		}

		data.Board = board

		for _, col := range board {
			data.MatchTotal += col.Count
		}
	} else {
		data.Page = page

		qf := filter.toQueueFilter(0)
		qf.SeverityOrder = true
		qf.Limit = taskTableLimit
		qf.Offset = (page - 1) * taskTableLimit

		tasks, err := s.store.List(ctx, qf)
		if err != nil {
			return data, err
		}

		data.Tasks = tasks

		// Verdicts/outcomes for the page's finished review, status, agent,
		// and prioritize tasks (best effort: a failed read renders no badge,
		// never a broken snapshot).
		data.Reviews = pageResults(ctx, tasks, executor.TaskTypeReview, s.reviewResultFor)
		data.Statuses = pageResults(ctx, tasks, executor.TaskTypeStatus, s.statusResultFor)
		data.AgentResults = pageResults(ctx, tasks, executor.TaskTypeAgent, s.agentResultFor)
		data.Prioritizes = pageResults(ctx, tasks, executor.TaskTypePrioritize, s.prioritizeResultFor)

		matches, err := s.store.CountTasks(ctx, filter.toQueueFilter(0))
		if err != nil {
			return data, err
		}

		data.MatchTotal = matches
		data.TotalPages = max(1, (matches+taskTableLimit-1)/taskTableLimit)

		if active, err := s.loadActive(ctx, filter); err != nil {
			return data, err
		} else {
			data.Active = active
		}
	}

	if s.cfg.DailyBudget > 0 {
		enqueued, err := s.store.FactsSince(ctx, journal.Enqueued, startOfDay(now), 0)
		if err != nil {
			return data, err
		}

		data.Budget = &BudgetView{
			Cap:       s.cfg.DailyBudget,
			Spent:     len(enqueued),
			ByProject: spendByProject(enqueued),
		}
	}

	dead := task.Dead

	// Newest-created first: the DLQ's job is triage, and the visible
	// window is the newest deadTableLimit rows.
	deadTasks, err := s.store.List(ctx, queue.Filter{Status: &dead, Sort: "age-desc"})
	if err != nil {
		return data, err
	}

	data.DeadTotal = len(deadTasks)
	data.DeadMatched = len(deadTasks)
	data.Dead = deadTasks

	if filter.Evidence != "" {
		filtered := make([]task.Task, 0, len(deadTasks))

		for _, dead := range deadTasks {
			if executor.MatchesEvidenceStageSet(
				executor.LastFailureEvidence(ctx, s.store, dead.ID),
				dead.LastError,
				filter.Evidence,
			) {
				filtered = append(filtered, dead)
			}
		}

		data.Dead = filtered
	}

	data.DeadMatched = len(data.Dead)

	// The DLQ is a triage surface: cap the rendered window, keep the
	// counts honest, and let the paginated ?status=dead table carry the
	// full ledger (an uncapped 537-row DLQ made the page 25k px tall).
	if len(data.Dead) > deadTableLimit {
		data.Dead = data.Dead[:deadTableLimit]
	}

	facts, err := s.store.LastFacts(ctx, factFeedLen)
	if err != nil {
		return data, err
	}

	data.Facts = facts

	// Journal watermark (best effort: a failed read renders 0, the page
	// still works).
	if seq, err := s.store.HeadSeq(ctx); err == nil {
		data.JournalSeq = seq
	}

	data.FactBuckets = factBuckets(data.Now, facts, 12, time.Hour)

	if completed := recentCompletedDurations(ctx, s.store, 200); len(completed) > 0 {
		data.CompleteMinutes = completed
	}

	return data, nil
}

// loadActive builds the bounded "active now" strip: the running then
// pending tasks under the filter's project/query/band scope, independent
// of the paged table. The table's SeverityOrder ranks dead tasks first, so
// live work can sit on a later page; this strip keeps it on screen on
// every page (2026-11-27 UX pass). A settled-only status filter yields no
// strip.
func (s *Server) loadActive(ctx context.Context, filter FilterState) ([]task.Task, error) {
	var statuses []task.Status

	switch filter.Status {
	case "":
		statuses = []task.Status{task.Running, task.Pending}
	case task.Running, task.Pending:
		statuses = []task.Status{filter.Status}
	default:
		return nil, nil
	}

	queueFilter := filter.toQueueFilter(0)
	queueFilter.SeverityOrder = true

	active := make([]task.Task, 0, activeStripLimit)

	for _, status := range statuses {
		status := status

		queueFilter.Status = &status
		queueFilter.Limit = activeStripLimit - len(active)

		if queueFilter.Limit <= 0 {
			break
		}

		rows, err := s.store.List(ctx, queueFilter)
		if err != nil {
			return nil, err
		}

		active = append(active, rows...)
	}

	return active, nil
}

// loadBoard builds the board view's lifecycle columns under the filter's
// project/query scope (a status filter is meaningless when columns ARE the
// statuses — parseFilter drops it): the true count per status plus the
// newest boardColumnLimit cards, oldest truncated with an escape hatch
// into the status-filtered table view.
func (s *Server) loadBoard(ctx context.Context, filter FilterState) ([]BoardColumn, error) {
	columns := make([]BoardColumn, 0, len(task.AllStatuses()))

	for _, status := range task.AllStatuses() {
		queueFilter := filter.toQueueFilter(0)
		queueFilter.Status = &status

		count, err := s.store.CountTasks(ctx, queueFilter)
		if err != nil {
			return nil, err
		}

		queueFilter.Limit = boardColumnLimit
		queueFilter.Sort = "age-desc" // newest first, like a kanban column

		tasks, err := s.store.List(ctx, queueFilter)
		if err != nil {
			return nil, err
		}

		columns = append(columns, BoardColumn{
			Status:    status,
			Count:     count,
			Tasks:     tasks,
			Truncated: max(count-len(tasks), 0),
		})
	}

	return columns, nil
}

// factBuckets counts facts per equal slice of window ending at now (the
// activity sparkline). Facts older than the window are ignored.
func factBuckets(now time.Time, facts []journal.Fact, buckets int, window time.Duration) []float64 {
	out := make([]float64, buckets)
	if buckets <= 0 {
		return out
	}

	start := now.Add(-window)
	slice := window / time.Duration(buckets)

	for _, f := range facts {
		if f.Time.Before(start) {
			continue
		}

		idx := int(now.Sub(f.Time) / slice)
		if idx >= buckets {
			idx = buckets - 1
		}

		out[buckets-1-idx]++ // oldest bucket first, like the chart's X axis
	}

	return out
}

// recentCompletedDurations returns time-to-complete (CompletedAt minus
// CreatedAt: queue wait + execution, honestly labeled) in minutes for the
// newest buckets completed tasks.
func recentCompletedDurations(ctx context.Context, store queue.Store, n int) []float64 {
	completed := task.Completed

	tasks, err := store.List(ctx, queue.Filter{Status: &completed, Limit: n, Sort: "age-desc"})
	if err != nil {
		return nil
	}

	var out []float64

	for _, t := range tasks {
		if t.CompletedAt == nil {
			continue
		}

		mins := t.CompletedAt.Sub(t.CreatedAt).Minutes()
		if mins < 0 {
			continue
		}

		out = append(out, mins)
	}

	return out
}

// toQueueFilter maps the URL-carried filter onto the store's SQL filter,
// bounded to limit rows (0 = unbounded).
func (f FilterState) toQueueFilter(limit int) queue.Filter {
	queueFilter := queue.Filter{Query: f.Query, Limit: limit, Sort: f.Sort}

	if f.Project != "" {
		queueFilter.Project = &f.Project
	}

	if f.Status != "" {
		queueFilter.Status = &f.Status
	}

	if lo, hi, ok := bandBounds(f.Band); ok {
		queueFilter.PriorityMin = &lo
		queueFilter.PriorityMax = &hi
	}

	return queueFilter
}

// bandBounds maps a band name onto its stored-priority range (ADR-0015):
// (low, high, true). false for the empty/unknown name: no bound.
func bandBounds(band string) (int, int, bool) {
	switch band {
	case string(queue.BandBacklog):
		return 0, queue.BacklogMax, true
	case string(queue.BandHot):
		return queue.HotMin, queue.HotMax, true
	case string(queue.BandMachine):
		return queue.MachineMin, 1 << 30, true
	default:
		return 0, 0, false
	}
}

func projectSummaries(counts map[string]map[task.Status]int) []ProjectSummary {
	out := make([]ProjectSummary, 0, len(counts))

	for name, byStatus := range counts {
		display := name
		if display == "" {
			display = "(default)"
		}

		total := 0
		for _, n := range byStatus {
			total += n
		}

		out = append(out, ProjectSummary{
			Name:    display,
			Total:   total,
			Pending: byStatus[task.Pending],
			Running: byStatus[task.Running],
			Dead:    byStatus[task.Dead],
		})
	}

	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })

	return out
}

// chipMaxVisible bounds the overview chips row: beyond this the row wraps
// into noise, so the tail collapses into a "+N more" marker.
const chipMaxVisible = 12

// visibleProjects returns the chips to render and how many were cut.
func visibleProjects(all []ProjectSummary) ([]ProjectSummary, int) {
	if len(all) <= chipMaxVisible {
		return all, 0
	}

	return all[:chipMaxVisible], len(all) - chipMaxVisible
}

func pageTitle(data DashboardData) string {
	base := "tq"
	if r := data.Counts[task.Running]; r > 0 {
		return fmt.Sprintf("%s — %d running", base, r)
	}

	if d := data.Counts[task.Dead]; d > 0 {
		return fmt.Sprintf("%s — %d dead", base, d)
	}

	return base
}

// detailPageTitle is the detail page's static document title.
func detailPageTitle(id string) string {
	return id + " · tq"
}

func formatInt(n int) string {
	return strconv.Itoa(n)
}

// faultCopy renders the tq-fault strip's dead-letter copy with natural
// singular/plural (design-pass §f16).
func faultCopy(dead int) string {
	if dead == 1 {
		return "1 task dead — inspect the dead-letter queue"
	}

	return formatInt(dead) + " tasks dead — inspect the dead-letter queue"
}

func truncate(text string, limit int) string {
	text = strings.Join(strings.Fields(text), " ")
	if len(text) <= limit {
		return text
	}

	return text[:limit-1] + "…"
}

// durationUntil renders a coarse humanized forward duration (waits).
func durationUntil(duration time.Duration) string {
	switch {
	case duration < time.Minute:
		return fmt.Sprintf("%ds", int(duration.Seconds()))
	case duration < time.Hour:
		return fmt.Sprintf("%dm", int(duration.Minutes()))
	case duration < hoursPerDay:
		return fmt.Sprintf("%dh", int(duration.Hours()))
	default:
		return fmt.Sprintf("%dd", int(duration.Hours()/hoursPerDay.Hours()))
	}
}

// timeAgo renders a coarse humanized duration between now and t.
func timeAgo(now, t time.Time) string {
	return durationUntil(max(now.Sub(t), 0))
}

// startOfDay truncates to local midnight (same semantics as the budget
// guard's calendar day).
func startOfDay(t time.Time) time.Time {
	y, m, d := t.Date()

	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// readiness describes when a pending task becomes claimable.
func readiness(now time.Time, t task.Task) string {
	if t.Status != task.Pending || t.NotBefore.IsZero() {
		return ""
	}

	d := t.NotBefore.Sub(now)
	if d <= 0 {
		return "ready"
	}

	return "in " + durationUntil(d)
}

// renderComponent renders a templ component to an HTML string.
func renderComponent(ctx context.Context, c templ.Component) string {
	var buf bytes.Buffer

	if err := c.Render(ctx, &buf); err != nil {
		return "<p class=\"err\">render error: " + truncate(err.Error(), renderErrPreviewLen) + "</p>"
	}

	return buf.String()
}

// fragment is one named HTML patch the SSE client swaps by container id.
type fragment struct {
	ID   string `json:"id"`
	HTML string `json:"html"`
}

// Fragment container ids shared by the page layout, the SSE payloads and
// the client JS.
const (
	fragStats   = "frag-stats"
	fragFilters = "frag-filters"
	fragTable   = "frag-table"
	fragDLQ     = "frag-dlq"
	fragFeed    = "frag-feed"
	// fragQuestions is the L3 questions pane container: present on every
	// page render (hidden-by-emptiness in CSS terms — the pane renders
	// nothing when no question is open) so the SSE swap always has a
	// target.
	fragQuestions = "frag-questions"

	fragDetail   = "frag-detail"
	fragTimeline = "frag-timeline"
)

// renderFragments renders every dashboard fragment from the snapshot.
// The #frag-table container carries whichever task projection the filter
// selects: the ledger table or the board — the SSE swap is view-blind.
func renderFragments(ctx context.Context, data DashboardData) []fragment {
	tasks := TaskTable(data)
	if data.Filter.View == viewBoard {
		tasks = Board(data)
	}

	return []fragment{
		{ID: fragStats, HTML: renderComponent(ctx, StatusCards(data))},
		{ID: fragFilters, HTML: renderComponent(ctx, FilterBar(data))},
		{ID: fragTable, HTML: renderComponent(ctx, tasks)},
		{ID: fragDLQ, HTML: renderComponent(ctx, DeadLetterTable(data))},
		{ID: fragQuestions, HTML: renderComponent(ctx, QuestionsPane(data))},
		{ID: fragFeed, HTML: renderComponent(ctx, FactFeed(data))},
	}
}

// renderTaskFragments renders the task detail page's live fragments: the
// record card and the fact timeline.
func renderTaskFragments(ctx context.Context, data DashboardData, t task.Task, facts []journal.Fact) []fragment {
	return []fragment{
		{ID: fragDetail, HTML: renderComponent(ctx, taskDetailCard(data, t))},
		{ID: fragTimeline, HTML: renderComponent(ctx, taskDetailTimeline(data, t, facts))},
	}
}
