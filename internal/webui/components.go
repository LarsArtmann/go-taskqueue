package webui

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/larsartmann/go-taskqueue/internal/dlqbackoff"
	"github.com/larsartmann/go-taskqueue/internal/executor"
	"github.com/larsartmann/go-taskqueue/internal/journal"
	"github.com/larsartmann/go-taskqueue/internal/queue"
	"github.com/larsartmann/go-taskqueue/internal/task"
	"github.com/larsartmann/templ-components/display"
	"github.com/larsartmann/templ-components/layout"
)

// This file maps domain vocabulary (task.Status, journal.FactType) onto the
// templ-components visual language. It is the single place where the queue's
// status colors are decided — badges, stat cards, and the journal pane all
// read from these maps so the color language stays coherent.

// statusStyle is ONE status's visual vocabulary: the badge language AND
// the board accent read from this single table, so the two renderers can
// never drift apart (00:21 report e5: two hand-synced maps).
type statusStyle struct {
	badge  display.BadgeType
	accent string
}

// statusColorTable is the single source of truth for status colors.
// Hue vocabulary: amber=pending, cyan-family blue=running, green=completed,
// red=dead, gray=cancelled (theme.css remaps the blue ramp onto signal
// cyan).
var statusColorTable = map[task.Status]statusStyle{
	task.Pending:   {badge: display.BadgeWarning, accent: "border-amber-400 dark:border-amber-500"},
	task.Running:   {badge: display.BadgeInfo, accent: "border-blue-400 dark:border-blue-500"},
	task.Completed: {badge: display.BadgeSuccess, accent: "border-green-500 dark:border-green-400"},
	task.Dead:      {badge: display.BadgeError, accent: "border-red-500 dark:border-red-400"},
	task.Cancelled: {badge: display.BadgeNeutral, accent: "border-gray-300 dark:border-gray-700"},
}

// statusStyleFallback is the look for unknown statuses (defensive: the
// enum is closed, but a zero value must still render sanely).
var statusStyleFallback = statusStyle{
	badge:  display.BadgeNeutral,
	accent: "border-gray-300 dark:border-gray-700",
}

func statusStyleFor(st task.Status) statusStyle {
	if s, ok := statusColorTable[st]; ok {
		return s
	}

	return statusStyleFallback
}

// statusBadgeType maps a task status onto the library badge language.
func statusBadgeType(st task.Status) display.BadgeType {
	return statusStyleFor(st).badge
}

// statusAccentClass is the board column's status-colored top rule — the
// same hue vocabulary as the badges and the stat cards.
func statusAccentClass(st task.Status) string {
	return statusStyleFor(st).accent
}

// verdictBadgeType maps an agent-review verdict onto the badge language:
// approve is green, request_changes is red — the review loop's pass/fail.
func verdictBadgeType(v executor.ReviewVerdict) display.BadgeType {
	if v == executor.VerdictApprove {
		return display.BadgeSuccess
	}

	return display.BadgeError
}

// verdictLabel is the human text of a verdict badge.
func verdictLabel(v executor.ReviewVerdict) string {
	if v == executor.VerdictApprove {
		return "review: approve"
	}

	return "review: request changes"
}

// statusBadgeText is the human text of a status-report badge; the next-item
// count is the loop's heartbeat (the fresh work the report minted).
func statusBadgeText(res executor.StatusResult) string {
	if res.NextItems > 0 {
		return fmt.Sprintf("status: report +%d next", res.NextItems)
	}

	return "status: report"
}

// agentBadgeText is the human text of an agent-run badge: the derived
// footer-commit count, the same label the detail card's badge carries so
// table and card can never drift apart.
func agentBadgeText(res executor.AgentResult) string {
	return fmt.Sprintf("%d commits", len(res.Commits))
}

// prioritizeBadgeText is the human text of a prioritize-run badge: the
// scorer's verdict count, the same label the detail card's badge carries so
// table and card can never drift apart.
func prioritizeBadgeText(res executor.PrioritizeResult) string {
	return fmt.Sprintf("%d verdicts", len(res.Verdicts))
}

// badgeInfo is one entry of a task's badge stack: label text and tone.
type badgeInfo struct {
	text      string
	badgeType display.BadgeType
}

// metaChip is one nowband meta chip: class marker, hover explainer,
// label, count.
type metaChip struct {
	class string
	title string
	label string
	count int
}

// nowbandMetaChips assembles the overview meta band: total always, the
// conditional diagnostics only when non-zero. The sessions and budget
// chips render inline (two-count and metered forms).
func nowbandMetaChips(data DashboardData) []metaChip {
	chips := []metaChip{
		{class: "card-total", title: "all tasks ever", label: "total", count: data.Total},
	}

	if data.Parked > 0 {
		chips = append(
			chips,
			metaChip{
				class: "card-parked",
				title: "rate-limit requeues waiting out their window",
				label: "parked",
				count: data.Parked,
			},
		)
	}

	if data.BudgetParked > 0 {
		chips = append(
			chips,
			metaChip{
				class: "card-budget-parked",
				title: "paid turns parked by the budget gate (latest requeue in the last 24h) — the pool is idle on purpose, no attempt burn",
				label: "budget",
				count: data.BudgetParked,
			},
		)
	}

	if data.Stranded > 0 {
		chips = append(
			chips,
			metaChip{
				class: "card-stranded",
				title: "pending tasks waiting on a dependency that is dead or cancelled — they can never run; rescue the dependency or cancel the task",
				label: "stranded",
				count: data.Stranded,
			},
		)
	}

	if data.LoopSuspects > 0 {
		chips = append(
			chips,
			metaChip{
				class: "card-loopsuspect",
				title: fmt.Sprintf(
					"tasks with more than %d claims (churn class); tq stats lists them",
					queue.ClaimAnomalyThreshold,
				),
				label: "loop suspects",
				count: data.LoopSuspects,
			},
		)
	}

	if len(data.DLQBackoff) > 0 {
		chips = append(
			chips,
			metaChip{
				class: "card-dlqbackoff",
				title: "repos in poisoned-repo DLQ backoff — work on them waits out the deadline; " +
					dlqbackoff.PoisonedAdvice + " (the dead-letter queue panel lists the deadlines)",
				label: "backoff",
				count: len(data.DLQBackoff),
			},
		)
	}

	chips = append(
		chips,
		metaChip{
			class: "card-journal",
			title: "journal watermark — highest fact seq",
			label: "journal",
			count: int(data.JournalSeq),
		},
	)

	return chips
}

// dlqBackoffRow is one poisoned-repo line of the dashboard's backoff
// panel: the repo and the instant its backoff lifts.
type dlqBackoffRow struct {
	repo  string
	until time.Time
}

// dlqBackoffRows renders data.DLQBackoff as repo-sorted rows — a fixed
// order, since map iteration would reshuffle the panel on every SSE
// refresh.
func dlqBackoffRows(data DashboardData) []dlqBackoffRow {
	repos := make([]string, 0, len(data.DLQBackoff))
	for repo := range data.DLQBackoff {
		repos = append(repos, repo)
	}

	sort.Strings(repos)

	rows := make([]dlqBackoffRow, 0, len(repos))
	for _, repo := range repos {
		rows = append(rows, dlqBackoffRow{repo: repo, until: data.DLQBackoff[repo]})
	}

	return rows
}

// taskBadgeExtras assembles a task's conditional badges — review verdict,
// status report, agent run, prioritize verdict — so taskBadges renders one
// loop over the stack (the status badge leads, always present).
func taskBadgeExtras(data DashboardData, t task.Task) []badgeInfo {
	extras := []badgeInfo{}

	if verdict, ok := data.Reviews[t.ID.String()]; ok {
		extras = append(
			extras,
			badgeInfo{
				text:      verdictLabel(verdict.Verdict),
				badgeType: verdictBadgeType(verdict.Verdict),
			},
		)
	}

	if st, ok := data.Statuses[t.ID.String()]; ok {
		extras = append(extras, badgeInfo{text: statusBadgeText(st), badgeType: display.BadgeInfo})
	}

	if res, ok := data.AgentResults[t.ID.String()]; ok {
		extras = append(extras, badgeInfo{text: agentBadgeText(res), badgeType: display.BadgeInfo})
	}

	if res, ok := data.Prioritizes[t.ID.String()]; ok {
		extras = append(
			extras,
			badgeInfo{text: prioritizeBadgeText(res), badgeType: display.BadgeInfo},
		)
	}

	return extras
}

// sessionUsageEmpty reports whether a result carries no derived session
// usage (stub or non-crush run): the render-nothing gate for the usage line.
// A message-count-only run is NOT empty: the message count proves the
// session ran even when token/cost extraction was unavailable.
func sessionUsageEmpty(costUSD float64, promptTokens, completionTokens int64, messages int) bool {
	return costUSD == 0 && promptTokens == 0 && completionTokens == 0 && messages == 0
}

// usageSegment is one piece of the derived-session-usage line: the
// two-voice split (design-pass §f28) renders Mono segments in the mono
// vocabulary and prose segments in the sans body voice.
type usageSegment struct {
	Text string
	Mono bool
}

// sessionUsageSegments renders the derived session usage the result types
// share (same json keys by the budget projection's drift pin): tokens
// first, then cost, then the message count as a suffix — the message
// count alone when it is the only extracted signal. Numbers are machine
// values and go mono; the connective prose stays sans.
func sessionUsageSegments(costUSD float64, promptTokens, completionTokens int64, messages int) []usageSegment {
	if promptTokens == 0 && completionTokens == 0 && costUSD == 0 {
		return []usageSegment{
			{Text: formatInt(messages), Mono: true},
			{Text: " messages"},
		}
	}

	segs := []usageSegment{
		{Text: formatInt(int(promptTokens)), Mono: true},
		{Text: " prompt + "},
		{Text: formatInt(int(completionTokens)), Mono: true},
		{Text: " completion tokens · "},
		{Text: fmt.Sprintf("$%.4f", costUSD), Mono: true},
		{Text: " derived session cost"},
	}
	if messages > 0 {
		segs = append(segs,
			usageSegment{Text: " · "},
			usageSegment{Text: formatInt(messages), Mono: true},
			usageSegment{Text: " messages"},
		)
	}

	return segs
}

// findingSeverityType maps a review finding's severity hint onto the badge
// language (normalized to low/medium/high by the executor's parser).
func findingSeverityType(severity string) display.BadgeType {
	switch severity {
	case "high":
		return display.BadgeError
	case "low":
		return display.BadgeNeutral
	default:
		return display.BadgeWarning
	}
}

// factTypes lists the distinct fact types present in a feed window, in
// first-seen order — the filter chips' row (design-pass §f24).
func factTypes(facts []journal.Fact) []string {
	seen := make(map[journal.FactType]bool)

	var out []string

	for _, f := range facts {
		if !seen[f.Type] {
			seen[f.Type] = true
			out = append(out, string(f.Type))
		}
	}

	return out
}

// factTone maps a fact type onto the journal pane's tone colors.
func factTone(t journal.FactType) display.ScrollbackTone {
	switch t {
	case journal.Claimed:
		return display.ScrollbackToneInfo
	case journal.Completed:
		return display.ScrollbackToneSuccess
	case journal.Failed:
		return display.ScrollbackToneWarning
	case journal.DeadLettered:
		return display.ScrollbackToneDanger
	case journal.Released, journal.Requeued:
		return display.ScrollbackToneWarning
	case journal.CancelRequested:
		return display.ScrollbackToneWarning
	case journal.Enqueued, journal.Heartbeat, journal.Cancelled:
		return display.ScrollbackToneNeutral
	}

	return display.ScrollbackToneNeutral
}

// factTimestamp renders a wall-clock time; facts older than a day gain a
// date prefix so the tail stays unambiguous.
func factTimestamp(now, t time.Time) string {
	if now.Sub(t) > hoursPerDay {
		return t.Format("01-02 15:04:05")
	}

	return t.Format("15:04:05")
}

// Shared column/label vocabulary (table headers, stat labels, detail terms).
const (
	labelProject   = "project"
	labelType      = "type"
	labelStatus    = "status"
	labelPrio      = "prio"
	labelAttempts  = "attempts"
	labelReady     = "ready"
	labelAge       = "age"
	labelError     = "last error"
	labelID        = "id"
	labelBudget    = "budget today"
	labelCompleted = "completed"
	labelTotal     = "total"
)

// Payload intentionally stays OUT of the record's definition list: it is
// the task's content, not its metadata, and it renders as its own type-aware
// section (payloadSection in fragments.templ) below this card.
func detailItems(t task.Task, now time.Time, nonce string) []display.DefinitionItem {
	items := []display.DefinitionItem{
		{Term: labelProject, Detail: t.Project},
		{Term: labelType, Detail: t.Type},
		{
			Term:            labelStatus,
			DetailComponent: statusBadge(string(t.Status), statusBadgeType(t.Status)),
		},
		{Term: labelAttempts, Detail: formatInt(t.Attempts) + "/" + formatInt(t.MaxAttempts)},
		{Term: "priority", Detail: formatInt(t.Priority)},
		{Term: "created", DetailComponent: relativeTimeComponent(t.CreatedAt, nonce)},
		{Term: "updated", DetailComponent: relativeTimeComponent(t.UpdatedAt, nonce)},
	}

	if t.LeaseOwner != "" {
		items = append(items, display.DefinitionItem{Term: "lease owner", Detail: t.LeaseOwner})
	}

	if t.CompletedAt != nil {
		items = append(items, display.DefinitionItem{
			Term:            labelCompleted,
			DetailComponent: relativeTimeComponent(*t.CompletedAt, nonce),
		})
	}

	return items
}

// provenanceItems builds the priority provenance section's definition rows:
// current + band, harvest item identity, cached AI verdict, and one row per
// reprioritization fact. History renders AS-IS — the slice order the shared
// harvest.BuildProvenance builder produced (fact-trail order, oldest→
// newest; pinned by TestProvenanceItemsOrderingAndAge).
func provenanceItems(v priorityProvenanceView, now time.Time) []display.DefinitionItem {
	items := []display.DefinitionItem{
		{Term: "current", Detail: formatInt(v.Current) + " (" + v.Band + ")"},
	}

	if v.hasItem() {
		items = append(items,
			display.DefinitionItem{Term: "item key", Detail: v.ItemKey},
			display.DefinitionItem{Term: "marker", Detail: markerText(v.MarkerLevel)},
		)
	}

	if v.Score != nil {
		items = append(items, display.DefinitionItem{
			Term: "ai verdict",
			Detail: fmt.Sprintf(
				"score %d · %s · %s",
				v.Score.Score,
				v.Score.Source,
				v.Score.Reasoning,
			),
		})
	}

	if len(v.History) == 0 {
		items = append(
			items,
			display.DefinitionItem{Term: "repri history", Detail: "none recorded"},
		)

		return items
	}

	for _, ev := range v.History {
		detail := fmt.Sprintf("%d → %d · %s", ev.Old, ev.New, ev.Source)

		if ev.Reason != "" {
			detail += ": " + ev.Reason
		}

		items = append(items, display.DefinitionItem{
			Term:   "repri " + ev.At.Format("01-02 15:04"),
			Detail: detail + " · " + repriAge(ev.At, now),
		})
	}

	return items
}

// repriAge is the coarse relative age the provenance card shows beside the
// absolute repri term (design-pass §f31): minute/hour/day/week buckets so
// "when did this reprioritize" reads without doing calendar math, with the
// absolute term next to it always keeping the exact answer.
func repriAge(at, now time.Time) string {
	d := now.Sub(at)

	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 7*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	default:
		return fmt.Sprintf("%dw ago", int(d.Hours()/(7*24)))
	}
}

// markerText is the human text of a harvest-time marker level (0 = none).
func markerText(level int) string {
	if level == 0 {
		return "none"
	}

	return "P" + formatInt(level)
}

// relativeTimeComponent renders a timestamp as the library's <time> element:
// server-rendered relative text, machine-readable datetime attribute, and
// (nonce permitting) live self-refresh every 30s. Returning the library's
// component interface is the pattern's contract, not an abstraction leak.
//
//nolint:ireturn // templ.Component is the library component contract
func relativeTimeComponent(ts time.Time, nonce string) templ.Component {
	return display.RelativeTime(display.RelativeTimeProps{
		Time:  ts,
		Nonce: nonce,
	})
}

// detailFacts renders the detail page's fact timeline as journal lines.
// Cancel facts carry their reason in the detail JSON — surfaced inline so a
// withdrawn task's trail answers "why" without reading the raw journal.
func detailFacts(now time.Time, facts []journalFactView) []display.ScrollbackLine {
	lines := make([]display.ScrollbackLine, 0, len(facts))

	for _, fact := range facts {
		text := "#" + formatInt(int(fact.Seq))
		if fact.Owner != "" {
			text += " " + fact.Owner
		}

		// Error and Detail.reason often carry the SAME text (a requeue
		// refusal is stored in both fields); repeating it reads like the
		// journal stuttered. factLineText merges them into one line.
		if line := factLineText(fact); line != "" {
			text += " " + truncate(line, errorPreviewLen)
		}

		if fact.Attempt > 0 {
			text += fmt.Sprintf(" (attempt %d)", fact.Attempt)
		}

		if stage := failureEvidenceStage(fact); stage != "" {
			text += " evidence=" + stage
		}

		lines = append(lines, display.ScrollbackLine{
			Timestamp: factTimestamp(now, fact.Time),
			Tag:       string(fact.Type),
			Text:      text,
			Tone:      factTone(fact.Type),
		})
	}

	return lines
}

// failureEvidenceStage renders a task.failed fact's FailureEvidence as the
// queryable stage line ("verify/e2e-timeout class=environment exit=2") so a
// death's class is visible on the detail page without log forensics (TODO
// row 499, gap 05-23:54). Legacy facts with empty or unparsable details
// render nothing. The suffix shape IS executor.FailureEvidence.Summary —
// the same line tq dlq rows now carry.
func failureEvidenceStage(fact journalFactView) string {
	if fact.Type != journal.Failed {
		return ""
	}

	var evidence executor.FailureEvidence

	if json.Unmarshal(fact.Detail, &evidence) != nil {
		return ""
	}

	return evidence.SummaryWithError(fact.Error)
}

// factLineText merges a fact's Error and its Detail reason into ONE honest
// line: identical texts collapse to the fuller one, genuinely different
// texts keep the classic "error — reason" pair.
func factLineText(fact journalFactView) string {
	reason := factReason(fact)

	// task.released carries the prior attempt's effect disposition: surface
	// it in the trail line so a crash-reclaim ("unknown") is distinguishable
	// from a clean re-run at a glance.
	if effect := factEffect(fact); effect != "" {
		if reason == "" {
			reason = "effect " + effect
		} else {
			reason = "effect " + effect + " (" + reason + ")"
		}
	}

	switch {
	case reason == "":
		return fact.Error
	case fact.Error == "":
		return reason
	case strings.Contains(reason, fact.Error):
		return reason
	case strings.Contains(fact.Error, reason):
		return fact.Error
	default:
		return fact.Error + " — " + reason
	}
}

// factReason extracts the human cancellation reason from a fact's detail
// JSON (the "reason" key tq cancel --reason and the reclaim finalize write).
// Empty when the fact carries none.
func factReason(fact journalFactView) string {
	if len(fact.Detail) == 0 {
		return ""
	}

	var detail struct {
		Reason string `json:"reason"`
	}
	if err := json.Unmarshal(fact.Detail, &detail); err != nil {
		return ""
	}

	return detail.Reason
}

// factEffect extracts the effect disposition from a task.released fact's
// detail (journal.ReleasedDetail.Effect). Empty when the fact carries none.
func factEffect(fact journalFactView) string {
	if len(fact.Detail) == 0 {
		return ""
	}

	var detail struct {
		Effect string `json:"effect"`
	}
	if err := json.Unmarshal(fact.Detail, &detail); err != nil {
		return ""
	}

	return detail.Effect
}

// parkedOnBudget reports whether the task's most recent requeue parked it
// on the claim-time budget gate (the "parked: budget" badge). Only a
// PENDING task can be parked: the same fact on a task that already moved
// on is history, not state. The badge exists because the gate makes the
// pool LOOK idle on purpose — without it an operator reads the parked
// pending row as a dead pool (the 03-11 paperclip report's exact concern).
func parkedOnBudget(t task.Task, facts []journalFactView) bool {
	return parkedRequeueEvidence(t, facts).Class == queue.RequeueClassBudget
}

// parkedRequeueEvidence decodes the task's most recent requeue evidence —
// the SAME full RequeueEvidence every other reader (tq tasks --parked, the
// doctor's provider list) reads — so the webui parked strip names the
// exhausted provider on surface parity with the CLI (07-28 closeout §f7).
// Only a PENDING task can be parked; legacy or unparsable details
// normalize to the zero evidence.
func parkedRequeueEvidence(t task.Task, facts []journalFactView) queue.RequeueEvidence {
	if t.Status != task.Pending {
		return queue.RequeueEvidence{}
	}

	for _, fact := range slices.Backward(facts) {
		if fact.Type != journal.Requeued {
			continue
		}

		var evidence queue.RequeueEvidence
		if err := json.Unmarshal(fact.Detail, &evidence); err != nil {
			return queue.RequeueEvidence{}
		}

		if evidence.Class == "" {
			evidence.Class = queue.RequeueClassUnknown
		}

		return evidence
	}

	return queue.RequeueEvidence{}
}

// dlqCtxKey carries the request's DLQ-dead state so the page shell can
// pick the favicon variant without threading the dead count through every
// component.
type dlqCtxKey struct{}

// ctxWithDLQDead stamps whether the dead-letter queue is non-empty.
func ctxWithDLQDead(ctx context.Context, dead bool) context.Context {
	return context.WithValue(ctx, dlqCtxKey{}, dead)
}

func ctxDLQDead(ctx context.Context) bool {
	dead, _ := ctx.Value(dlqCtxKey{}).(bool)

	return dead
}

// faviconHref picks the tab icon: the red lamp-dot variant announces a
// non-empty dead-letter queue at a glance (design-pass §f49); the default
// stays quiet.
func faviconHref(ctx context.Context) string {
	if ctxDLQDead(ctx) {
		return "/static/favicon-dead.svg"
	}

	return "/static/favicon.svg"
}

// dashboardProps builds the shared page shell for both pages. HTMX is
// suppressed entirely: the dashboard streams over vanilla EventSource.
// The nonce comes from the security-headers middleware (ctxNonce) and is
// stamped onto the theme bootstrap + toggle inline scripts so the strict
// script-src CSP admits them.
func dashboardProps(ctx context.Context, title, nonce string) layout.PageProps {
	props := layout.DefaultPageProps()
	props.Title = title
	props.Description = "Live, read-only projection of the tq task-queue journal."
	props.CSSPath = "/static/app.css"
	props.Favicon = faviconHref(ctx)
	props.HTMXVersion = ""
	props.HTMXSrc = ""
	props.HTMXResponseTargets = false
	props.ThemeColor = "#f6f8fb"
	props.DarkThemeColor = "#0a0f1a"
	// Operator surface: keep it out of search indexes if it is ever bound
	// beyond loopback (--auth-token allows that) or exposed via a tunnel —
	// task pages carry prompts, repo names, and failure evidence. The other
	// SEOMeta fields (canonical/hreflang/JSON-LD) stay zero: meaningless
	// without a public crawler surface.
	props.SEO.NoIndex = true
	// Paper ground for light mode (navy-tinted gray-50): the instrument
	// panels read as ledger sheets on it; the library default is stark
	// white. Dark keeps the abyss. Same shape as the library default minus
	// bg-white (layout.Base literal, v1.17.0).
	props.BodyClass = "bg-gray-50 text-gray-900 antialiased min-h-dvh flex flex-col scroll-smooth motion-reduce:scroll-auto selection:bg-blue-100 dark:selection:bg-blue-900 selection:text-blue-900 dark:selection:text-blue-100 dark:bg-gray-950 dark:text-gray-100"
	// The page supplies its own <main id="main-content">, so the topbar
	// stays OUTSIDE the main landmark (a <header> nested in <main> is not
	// exposed as the banner landmark, and the library's skip link would
	// land on the topbar instead of the content). The page is live over
	// SSE, so the old hourly meta-refresh — which threw away scroll
	// position, open folds and half-typed input — is gone.
	props.NoMainWrapper = true
	props.Footer = pageFooter()
	props.Nonce = nonce

	return props
}

// shortID renders a display form of a task id: the id's random body after
// the time prefix and before the zero padding. Ids are time-prefixed and
// right-padded with zeros (000001a21cbc…ed4cff2100000000), so slicing the
// raw tail yields "…00000000" for every task — the padding is dropped
// first (2026-11-27 UX pass). Full id stays on the title tooltip and the
// detail page.
func shortID(id task.ID) string {
	return shortIDTail(id.String())
}

func shortIDTail(s string) string {
	if body := strings.TrimRight(s, "0"); body != "" && len(body) < len(s) {
		s = body
	}

	if len(s) <= shortIDLen {
		return s
	}

	return "…" + s[len(s)-shortIDLen:]
}

const shortIDLen = 8

// factToneClass mirrors the library Scrollback's tag colors (its
// scrollbackToneClass is unexported) for the linked fact feed variant,
// with the light tones retuned where the library default misses WCAG AA
// on the feed's white pane (facttone_test.go pins the arithmetic):
// green-600 and amber-600 measured 3.30:1 / 3.19:1 on white, so light
// success/warning sit one step darker on the ramp — the seeded a11y
// journal never exercises those fact types, which is why axe alone
// cannot see them.
func factToneClass(tone display.ScrollbackTone) string {
	switch tone {
	case display.ScrollbackToneInfo:
		return "text-blue-700 dark:text-blue-400"
	case display.ScrollbackToneSuccess:
		return "text-green-700 dark:text-green-400"
	case display.ScrollbackToneWarning:
		return "text-amber-700 dark:text-amber-400"
	case display.ScrollbackToneDanger:
		return "text-red-600 dark:text-red-400"
	default:
		return "text-gray-500 dark:text-gray-400"
	}
}

// statusHref links a stat card / nowband segment to its filtered view.
// Ruled (design-pass §f41, 2026-11-24): the reset of sort and page is
// INTENDED, not an omission. These links are hull-chrome navigation to a
// status's canonical slice: the filtered slice's row count differs from
// the unfiltered page the operator came from, so a carried page would
// strand past the end, and a carried sort is how ANOTHER slice was being
// read, not a ruling about this one. Same reset shape as viewToggleHref.
func statusHref(st task.Status) string {
	return filterHref(FilterState{Status: st})
}

// sortableColumns is the task-table's sort vocabulary: column key -> the
// URL sort values it cycles through.
var sortableColumns = map[string][]string{
	"age":      {"", "age-desc", "age-asc"},
	"priority": {"", "priority-desc", "priority-asc"},
	"attempts": {"", "attempts-desc", "attempts-asc"},
}

// sortHeaderDirection reports the current SortDirection shown on a column
// (asc/desc when the active sort belongs to it, none otherwise).
func sortHeaderDirection(f FilterState, column string) display.SortDirection {
	for _, v := range sortableColumns[column] {
		if v == f.Sort {
			if strings.HasSuffix(v, "-asc") {
				return display.SortAsc
			}

			return display.SortDesc
		}
	}

	return display.SortNone
}

// sortHeaderHref cycles a column's sort: none -> descending -> ascending ->
// none (back to the severity order). Clicking a column while ANOTHER
// column's sort is active starts this column's own cycle (descending
// first). The href keeps the current filter.
func sortHeaderHref(filter FilterState, column string) string {
	cycle := sortableColumns[column]

	// Default: activate the column's first meaningful sort (descending).
	next := cycle[1]

	for i, v := range cycle {
		if v == filter.Sort {
			if i+1 < len(cycle) {
				next = cycle[i+1]
			} else {
				next = cycle[0]
			}

			break
		}
	}

	toggled := filter
	toggled.Sort = next
	toggled.Page = 1

	return filterHref(toggled)
}

// taskRowClass carries the row's status marker plus hover affordance; dead
// rows get the severity left rule (theme.css) — the row background stays
// neutral so a full DLQ reads as a calm incident list, not a red wall.
func taskRowClass(t task.Task) string {
	class := "row-" + string(t.Status) + " hover:bg-gray-100 dark:hover:bg-gray-800"
	if t.Status == task.Dead {
		class += " tq-row-dead"
	}

	return class
}

// inputClass is the shared text-control style for the filter bar.
const inputClass = "rounded-lg border border-gray-300 bg-white px-3 py-1.5 text-sm text-gray-900 " +
	"placeholder:text-gray-500 focus:border-blue-500 focus:outline-none focus:ring-2 focus:ring-blue-500/30 " +
	"dark:border-gray-700 dark:bg-gray-800 dark:text-gray-100 dark:placeholder:text-gray-400"

// tqErrorCellClass is the shared expandable error-cell style: the message
// text stays neutral gray (severity is carried by the row rule / fact tag,
// never by a wall of red), with the click/keyboard expand affordance that
// app.js toggles via data-error/data-short.
const tqErrorCellClass = "cursor-pointer rounded text-gray-600 dark:text-gray-400 " +
	"focus-visible:outline focus-visible:outline-2 focus-visible:outline-blue-500"

// tdCellClass is the table body cell style; nowrap keeps the ledger dense.
func tdCellClass(wrap bool) string {
	const base = "px-4 py-2 text-gray-700 dark:text-gray-300"
	if wrap {
		return base
	}

	return base + " whitespace-nowrap"
}

// completeHistogram buckets recent time-to-complete values (minutes) into
// power-of-two-ish buckets: 0-1m, 1-5m, 5-15m, 15-60m, 60m+. The counts
// form the completion histogram's series.
func completeHistogram(data DashboardData) []float64 {
	buckets := make([]float64, 5)

	for _, m := range data.CompleteMinutes {
		switch {
		case m < 1:
			buckets[0]++
		case m < 5:
			buckets[1]++
		case m < 15:
			buckets[2]++
		case m < 60:
			buckets[3]++
		default:
			buckets[4]++
		}
	}

	return buckets
}

func completeHistogramLabels(data DashboardData) []string {
	if len(data.CompleteMinutes) == 0 {
		return nil
	}

	return []string{"<1m", "1-5m", "5-15m", "15-60m", "60m+"}
}

// questionPreview is the collapsed one-line form of an owner question: the
// first line, cut on a word boundary at ~140 chars. The pane keeps the full
// text one click away — four 100-word questions rendered open pushed the
// task table below the fold on every viewport (2026-11-27 UX pass).
func questionPreview(text string) string {
	line := strings.TrimSpace(strings.SplitN(text, "\n", 2)[0])
	if len(line) <= questionPreviewLen {
		return line
	}

	cut := line[:questionPreviewLen]
	if i := strings.LastIndexByte(cut, ' '); i > questionPreviewLen/2 {
		cut = cut[:i]
	}

	return cut + "…"
}

const questionPreviewLen = 140

// completeHistogramSentence is the chart's accessible summary: the bucket
// counts as text, so the histogram is not information available only to
// sighted users (the library SVG is aria-hidden).
func completeHistogramSentence(data DashboardData) string {
	counts := completeHistogram(data)
	labels := completeHistogramLabels(data)

	parts := make([]string, 0, len(counts))

	for i, n := range counts {
		if n == 0 {
			continue
		}

		parts = append(parts, fmt.Sprintf("%d in %s", int(n), labels[i]))
	}

	if len(parts) == 0 {
		return "no completed tasks yet"
	}

	return "recent completed tasks by time to complete: " + strings.Join(parts, ", ")
}

// sumFloats totals a chart series — the "has any activity at all" test
// behind the fact-rate card's empty state.
func sumFloats(values []float64) float64 {
	total := 0.0

	for _, v := range values {
		total += v
	}

	return total
}

// splitTasks partitions the visible page into active (queued or running)
// and settled (terminal) rows for the two-tier table. The page's own sort
// order is preserved inside each tier.
func splitTasks(rows []task.Task) (active, settled []task.Task) {
	for _, t := range rows {
		if t.Status == task.Completed || t.Status == task.Cancelled || t.Status == task.Dead {
			settled = append(settled, t)
		} else {
			active = append(active, t)
		}
	}

	return active, settled
}

func activeTasks(rows []task.Task) []task.Task {
	active, _ := splitTasks(rows)

	return active
}

// unionActive merges the always-visible active strip with the active rows
// of the current page. The strip is bounded (activeStripLimit) and the page
// carries its own slice, so a sort other than severity can surface an
// active task the strip missed — union keeps both visible, first occurrence
// wins (strip order first), ids unique.
func unionActive(strip, page []task.Task) []task.Task {
	if len(page) == 0 {
		return strip
	}

	seen := make(map[task.ID]struct{}, len(strip))
	merged := make([]task.Task, 0, len(strip)+len(page))

	appendUnique := func(rows []task.Task) {
		for _, t := range rows {
			if _, ok := seen[t.ID]; ok {
				continue
			}

			seen[t.ID] = struct{}{}
			merged = append(merged, t)
		}
	}

	appendUnique(strip)
	appendUnique(page)

	return merged
}

// activeOverflow is how many active tasks exist beyond the rendered strip —
// the "+N more running/pending" hint that keeps a truncated strip honest.
func activeOverflow(data DashboardData, shown int) int {
	total := data.Counts[task.Running] + data.Counts[task.Pending]
	if data.Filter.Status != "" {
		total = data.Counts[data.Filter.Status]
	}

	return max(total-shown, 0)
}

func settledTasks(rows []task.Task) []task.Task {
	_, settled := splitTasks(rows)

	return settled
}

func countStatus(rows []task.Task, st task.Status) int {
	count := 0

	for _, t := range rows {
		if t.Status == st {
			count++
		}
	}

	return count
}

// settledDeadSuffix renders the summary's dead clause only when dead tasks
// are on the page (" · 2 dead") — the DLQ section stays the dead hub.
func settledDeadSuffix(rows []task.Task) string {
	if n := countStatus(rows, task.Dead); n > 0 {
		return fmt.Sprintf(" · %d dead", n)
	}

	return ""
}

// taskHeaders builds the task table's header row; the actions column exists
// only when writes are enabled, and the project column exists only when the
// view is NOT pinned to one project (a single-project table would repeat
// the same value in every row) — header and body cells always agree.
func taskHeaders(data DashboardData) []display.TableHeader {
	headers := []display.TableHeader{
		{Label: labelID},
	}
	if data.Filter.Project == "" {
		headers = append(headers, display.TableHeader{Label: labelProject})
	}

	headers = append(
		headers,
		display.TableHeader{Label: labelType},
		display.TableHeader{Label: labelStatus},
		display.TableHeader{
			Label:         labelPrio,
			Sortable:      true,
			SortDirection: sortHeaderDirection(data.Filter, "priority"),
			Href:          sortHeaderHref(data.Filter, "priority"),
		},
	)
	if data.AllowWrites {
		// Actions sit right after status so they stay inside the visible
		// card width; the table tail (age, error) is the clip-prone end.
		headers = append(headers, display.TableHeader{Label: "actions"})
	}

	headers = append(
		headers,
		display.TableHeader{
			Label:         labelAttempts,
			Sortable:      true,
			SortDirection: sortHeaderDirection(data.Filter, "attempts"),
			Href:          sortHeaderHref(data.Filter, "attempts"),
		},
		display.TableHeader{Label: labelReady},
		display.TableHeader{
			Label:         labelAge,
			Sortable:      true,
			SortDirection: sortHeaderDirection(data.Filter, "age"),
			Href:          sortHeaderHref(data.Filter, "age"),
		},
		display.TableHeader{Label: labelError},
	)

	return headers
}

// bandBadgeType picks the badge tone for a priority band (ADR-0015): hot
// is urgent-warm, machine is operational-violet; backlog renders bare.
func bandBadgeType(band queue.Band) display.BadgeType {
	switch band {
	case queue.BandHot:
		return display.BadgeWarning
	case queue.BandMachine:
		return display.BadgeInfo
	default:
		return display.BadgeNeutral
	}
}

// spendByProject splits today's enqueued facts per project for the meter's
// tooltip: each enqueued fact's thin detail carries {project,type}. An
// ungrouped task (empty project) lands under "-".
func spendByProject(facts []journal.Fact) map[string]int {
	byProject := make(map[string]int, len(facts))
	for _, f := range facts {
		var detail struct {
			Project string `json:"project"`
		}
		if err := json.Unmarshal(f.Detail, &detail); err != nil || detail.Project == "" {
			byProject["-"]++
		} else {
			byProject[detail.Project]++
		}
	}

	return byProject
}

// budgetMeterTitle is the meter tooltip: the base meaning plus the
// per-project spend split, sorted by project name (deterministic; empty
// split degrades to the base line, design-pass §f46).
func budgetMeterTitle(b BudgetView) string {
	title := "agent tasks enqueued today vs the daily cap"
	if len(b.ByProject) == 0 {
		return title
	}

	names := make([]string, 0, len(b.ByProject))
	for name := range b.ByProject {
		names = append(names, name)
	}

	sort.Strings(names)

	var titleSb1068 strings.Builder
	for _, name := range names {
		titleSb1068.WriteString(fmt.Sprintf(" · %s %d", name, b.ByProject[name]))
	}
	title += titleSb1068.String()

	return title
}

// budgetMeterClass is the spend meter's track element: tone rides the same
// operator thresholds as BudgetView.Tone (green under 75%, amber under the
// cap, red at/over it).
func budgetMeterClass(b BudgetView) string {
	switch b.Tone() {
	case display.StatToneYellow:
		return "tq-meter tq-meter-warn"
	case display.StatToneRed:
		return "tq-meter tq-meter-over"
	default:
		return "tq-meter"
	}
}

// The meter's fill width is one of twenty 5%-step classes (theme.css
// .tq-meter-fill-N) because the CSP forbids inline widths.
const (
	budgetMeterStepPct   = 5   // class granularity: .tq-meter-fill-5 … -100
	budgetMeterRoundPct  = 2   // (pct+2)/5*5 rounds to the nearest step
	budgetMeterMaxPct    = 100 // clamp at the full track
	budgetMeterMinSliver = 5   // a nonzero spend always shows this much
)

// budgetMeterPct is the meter fill's spent percentage, clamped to the full
// track. Deliberately NOT shared with aria-valuenow: the fill clamps at the
// cap (a width above 100% is unrenderable), while aria-valuenow stays raw
// (HTML meter semantics allow now > max) — pinned by the over-cap case in
// TestBudgetCardRendersFromSnapshot.
func budgetMeterPct(b BudgetView) int {
	if b.Spent <= 0 || b.Cap <= 0 {
		return 0
	}

	return min(b.Spent*budgetMeterMaxPct/b.Cap, budgetMeterMaxPct)
}

// budgetMeterFillClass is the meter's fill: a nonzero spend always shows a
// sliver — rounding 2% down to an empty track would lie.
func budgetMeterFillClass(b BudgetView) string {
	if b.Spent <= 0 || b.Cap <= 0 {
		return "tq-meter-fill"
	}

	quantized := (budgetMeterPct(b) + budgetMeterRoundPct) / budgetMeterStepPct * budgetMeterStepPct
	quantized = max(quantized, budgetMeterMinSliver)

	return "tq-meter-fill tq-meter-fill-" + strconv.Itoa(quantized)
}

// reasonPlaceholder keeps the cancel form honest: a running agent deserves
// a stop request, a queued one a withdrawal — both want a why.
func reasonPlaceholder(running bool) string {
	if running {
		return "why stop it? (stored in the fact)"
	}

	return "why cancel it? (stored in the fact)"
}
