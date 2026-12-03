package webui

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/larsartmann/go-sse/ssetest"
	"github.com/larsartmann/go-taskqueue/internal/journal"
	"github.com/larsartmann/go-taskqueue/internal/queue"
	"github.com/larsartmann/go-taskqueue/internal/task"
)

// TestParseFilterView pins the ?view= allowlist and the board's status
// drop: only the two known projections pass through, and a status filter
// never reaches the board (columns ARE the statuses).
func TestParseFilterView(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		url       string
		wantView  string
		wantEmpty bool // board drops the status filter
	}{
		{name: "no view is the table", url: "/", wantView: viewTable},
		{name: "board passes through", url: "/?view=board", wantView: viewBoard},
		{name: "unknown view falls back to table", url: "/?view=kanban", wantView: viewTable},
		{name: "board drops the status filter", url: "/?view=board&status=dead", wantView: viewBoard, wantEmpty: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := parseFilter(httptest.NewRequest(http.MethodGet, tt.url, nil))

			if f.View != tt.wantView {
				t.Errorf("View = %q, want %q", f.View, tt.wantView)
			}

			if tt.wantEmpty && f.Status != "" {
				t.Errorf("board filter kept status %q, want dropped", f.Status)
			}
		})
	}
}

// TestViewToggleHref pins the toggle's href contract: switching keeps the
// project/query scope, resets sort/page, and the board also drops status.
func TestViewToggleHref(t *testing.T) {
	t.Parallel()

	f := FilterState{Project: "demo", Query: "sh", Sort: "age-desc", Page: 3}

	if got, want := viewToggleHref(f, viewBoard), "/?project=demo&q=sh&view=board"; got != want {
		t.Errorf("toggle to board = %q, want %q", got, want)
	}

	if got, want := viewToggleHref(f, viewTable), "/?project=demo&q=sh"; got != want {
		t.Errorf("toggle to table = %q, want %q", got, want)
	}

	board := FilterState{Project: "demo", View: viewBoard}
	if got, want := viewToggleHref(board, viewTable), "/?project=demo"; got != want {
		t.Errorf("toggle back to table = %q, want %q", got, want)
	}
}

// moveNextTask claims the oldest due task and drives it into the given
// state (complete / dead-letter / leave running under its lease),
// returning the task that moved — ClaimDue picks the victim, the test
// asserts by the returned id, never by enqueue order.
func moveNextTask(t *testing.T, s store, dest task.Status) task.Task {
	t.Helper()

	ctx := context.Background()

	tk, claim, err := s.ClaimDue(ctx, "board-test", time.Minute)
	if err != nil {
		t.Fatalf("ClaimDue: %v", err)
	}

	switch dest {
	case task.Completed:
		if err := s.Complete(ctx, tk.ID, claim, jsontext.Value(`{}`)); err != nil {
			t.Fatalf("Complete: %v", err)
		}
	case task.Dead:
		if err := s.FailPermanent(ctx, tk.ID, claim, "boom: board test", nil); err != nil {
			t.Fatalf("FailPermanent: %v", err)
		}
	case task.Running:
		// claimed is enough; the lease holds it running
	default:
		t.Fatalf("moveNextTask cannot reach %s", dest)
	}

	return tk
}

// store is the slice of queue.Store the board test helpers need.
type store interface {
	Enqueue(ctx context.Context, n task.New) (task.Task, error)
	ClaimDue(ctx context.Context, owner string, lease time.Duration) (task.Task, queue.Claim, error)
	Complete(ctx context.Context, id task.ID, claim queue.Claim, result jsontext.Value) error
	FailPermanent(ctx context.Context, id task.ID, claim queue.Claim, errText string, evidence jsontext.Value) error
}

func TestBoardViewRendersColumns(t *testing.T) {
	srv, s := newTestServer(t)

	// Four tasks: one stays pending, one each moves to running, completed,
	// dead; cancelled stays empty for its placeholder assertion.
	for range 4 {
		enqueue(t, s, "sh", "alpha")
	}

	running := moveNextTask(t, s, task.Running)
	completed := moveNextTask(t, s, task.Completed)
	dead := moveNextTask(t, s, task.Dead)

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/?view=board", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body: %s", rec.Code, rec.Body)
	}

	body := tableFragment(rec.Body.String())

	for _, want := range []string{
		`data-status="pending"`, `data-status="running"`, `data-status="completed"`,
		`data-status="dead"`, `data-status="cancelled"`,
		running.ID.String(), completed.ID.String(), dead.ID.String(),
		"alpha", "sh",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("board missing %q", want)
		}
	}

	// The dead card carries the error tail; the empty cancelled column says so.
	if !strings.Contains(body, "boom: board test") {
		t.Error("dead card missing its error preview")
	}

	if !strings.Contains(body, "empty") {
		t.Error("empty cancelled column missing its placeholder")
	}

	// The view toggle marks the board as current.
	if !strings.Contains(rec.Body.String(), `aria-current="true"`) {
		t.Error("view toggle missing aria-current on the active projection")
	}
}

// TestBoardLaneWidths (UX review 2026-11-28 §f27): desktop lanes are
// flex-1 with a min/max band so five lanes fit the max-w-7xl content
// column without the horizontal snap strip hiding the right-hand
// statuses; the fixed w-64 width must not come back, and mobile keeps
// its fixed-lane pan from the 2026-11-22 mobile pass.
func TestBoardLaneWidths(t *testing.T) {
	srv, s := newTestServer(t)
	enqueue(t, s, "sh", "alpha")

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/?view=board", nil))

	body := tableFragment(rec.Body.String())

	for _, want := range []string{"md:flex-1", "md:min-w-56", "md:max-w-96", "max-md:w-56", "max-md:min-w-44"} {
		if !strings.Contains(body, want) {
			t.Errorf("board lanes missing %q", want)
		}
	}

	if strings.Contains(body, `"w-64`) {
		t.Error("board lanes still carry the fixed w-64 width")
	}
}

func TestBoardEmptyQueueShowsEmptyState(t *testing.T) {
	srv, _ := newTestServer(t)

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/?view=board", nil))

	body := tableFragment(rec.Body.String())
	if !strings.Contains(body, "queue is empty") {
		t.Errorf("empty board should show the empty state, got: %s", body)
	}
}

func TestBoardHonorsProjectFilter(t *testing.T) {
	srv, s := newTestServer(t)
	enqueue(t, s, "sh", "alpha")
	enqueue(t, s, "sh", "beta")

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/?view=board&project=alpha", nil))

	board := tableFragment(rec.Body.String())
	// Narrowing means alpha's tasks render and beta's never do. The project
	// LABEL itself is hidden once pinned to one project (round-13 T14: the
	// column/cell would repeat the same value), so presence is asserted via
	// the task cards, not the name.
	if strings.Contains(board, "beta") || !strings.Contains(board, `href="/task/`) {
		t.Error("board ignored the project filter")
	}
}

func TestBoardColumnTruncation(t *testing.T) {
	srv, s := newTestServer(t)

	for range boardColumnLimit + 3 {
		enqueue(t, s, "sh", "demo")
	}

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/?view=board", nil))

	body := tableFragment(rec.Body.String())

	// The true count is shown even when the cards are truncated.
	if !strings.Contains(body, ">28<") {
		t.Error("pending column does not show the true count 28")
	}

	if !strings.Contains(body, "+3 older") {
		t.Error("truncated column missing the +3 older link")
	}

	if !strings.Contains(body, `href="/?status=pending"`) {
		t.Error("truncation link does not open the status-filtered table view")
	}
}

// TestStreamSnapshotHonorsView pins the /api/events contract app.js relies
// on when it forwards ?view=board: every snapshot renders the board into
// #frag-table, never the table.
func TestStreamSnapshotHonorsView(t *testing.T) {
	srv, s := newTestServer(t)
	enqueue(t, s, "sh", "demo")

	events := ssetest.CollectN(t, srv.Handler(), 6, ssetest.WithPath("/api/events?view=board"))

	var boardFrag string

	for _, evt := range events {
		if evt.Type != testFragEvent {
			continue
		}

		var frag fragment
		if err := json.Unmarshal([]byte(evt.Data()), &frag); err != nil {
			t.Fatalf("decode frag: %v", err)
		}

		if frag.ID == fragTable {
			boardFrag = frag.HTML
		}
	}

	if !strings.Contains(boardFrag, `data-status="pending"`) {
		t.Error("stream snapshot did not render the board for ?view=board")
	}

	if strings.Contains(boardFrag, "<table") {
		t.Error("stream snapshot rendered the table for ?view=board")
	}
}

// TestParseFilterQuery pins the search param name: emitters send ?q= (the
// search box is name="q", filterHref writes q=), so parse must read "q".
// The filterHref round-trip guards the emitter/parse pair against drift.
func TestParseFilterQuery(t *testing.T) {
	t.Parallel()

	f := parseFilter(httptest.NewRequest(http.MethodGet, "/?q=sh", nil))
	if f.Query != "sh" {
		t.Errorf("parseFilter(/?q=sh).Query = %q, want %q", f.Query, "sh")
	}

	href := filterHref(FilterState{Query: "sh"})
	if got := parseFilter(httptest.NewRequest(http.MethodGet, href, nil)).Query; got != "sh" {
		t.Errorf("filterHref round-trip lost query: href %q parsed Query %q", href, got)
	}
}

// TestBoardBandGrouping pins the band as the board's secondary grouping
// (ADR-0015, TODO row "band-grouped columns / band as secondary grouping"):
// bandGroups partitions a column's cards hot → machine → backlog preserving
// newest-first order, and the rendered lane shows band labels only when the
// cards span more than one band.
func TestBoardBandGrouping(t *testing.T) {
	hot := task.Task{Priority: 120}
	machine := task.Task{Priority: 150}
	backlog := task.Task{Priority: 10}

	groups := bandGroups([]task.Task{backlog, hot, machine})
	if len(groups) != 3 {
		t.Fatalf("groups = %d, want 3", len(groups))
	}

	for i, want := range []task.Task{hot, machine, backlog} {
		if len(groups[i].Tasks) != 1 || groups[i].Tasks[0].Priority != want.Priority {
			t.Errorf("group %d = %+v, want band of priority %d", i, groups[i], want.Priority)
		}
	}

	// Single-band columns collapse to one unlabeled list.
	if groups := bandGroups([]task.Task{backlog}); len(groups) != 1 {
		t.Errorf("single-band groups = %d, want 1", len(groups))
	}
}

func TestBoardRendersBandLabelsWhenMixed(t *testing.T) {
	srv, s := newTestServer(t)

	ctx := context.Background()
	for _, pri := range []int{10, 120} {
		if _, err := s.Enqueue(
			ctx,
			task.New{Type: "sh", Project: "alpha", Payload: jsontext.Value(`"echo hi"`), Priority: pri},
		); err != nil {
			t.Fatalf("Enqueue: %v", err)
		}
	}

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/?view=board", nil))

	body := tableFragment(rec.Body.String())

	// Two bands in the pending lane → both labels appear.
	if !strings.Contains(body, ">hot</div>") || !strings.Contains(body, ">backlog</div>") {
		t.Errorf("mixed-band board missing band labels, body: %s", body)
	}

	// §f42: single-card band labels carry NO count suffix ("hot ×1" is
	// noise — the column header already counts the lane); bandLabelText
	// appends " ×N" only when the band holds more than one card.
	if got := bandLabelText(queue.BandHot, 1); got != "hot" {
		t.Errorf("bandLabelText(hot,1) = %q, want no suffix", got)
	}

	if got := bandLabelText(queue.BandHot, 3); got != "hot ×3" {
		t.Errorf("bandLabelText(hot,3) = %q, want count suffix", got)
	}
}

// §f45: the settled fold's body carries tc-content-auto so a large journal's
// hundreds of settled rows skip their render until the fold scrolls into
// view (the class ships in the templ-components sheet; this call site is
// its first user).
func TestSettledFoldCarriesContentAuto(t *testing.T) {
	srv, s := newTestServer(t)

	enqueue(t, s, "sh", "alpha")
	moveNextTask(t, s, task.Completed)

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	body := tableFragment(rec.Body.String())
	if !strings.Contains(body, `class="mt-2 tc-content-auto"`) {
		t.Errorf("settled fold missing tc-content-auto, body: %s", body)
	}
}

// §f49: a non-empty dead-letter queue flips the tab icon to the red
// lamp-dot variant; an empty DLQ keeps the default.
func TestFaviconVariesWithDLQ(t *testing.T) {
	srv, s := newTestServer(t)

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if strings.Contains(rec.Body.String(), "favicon-dead.svg") {
		t.Error("empty DLQ must keep the default favicon, page carries the dead variant")
	}

	enqueue(t, s, "sh", "alpha")
	moveNextTask(t, s, task.Dead)

	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if !strings.Contains(rec.Body.String(), `href="/static/favicon-dead.svg"`) {
		t.Error("non-empty DLQ must carry the dead favicon, page keeps the default")
	}
}

// §f46: the budget meter tooltip splits the day's spend per project from
// the enqueued facts' thin {project,type} detail; empty split degrades to
// the base line.
func TestBudgetMeterTitleProjectSplit(t *testing.T) {
	facts := []journal.Fact{
		{TaskID: "1", Detail: []byte(`{"project":"alpha","type":"sh"}`)},
		{TaskID: "2", Detail: []byte(`{"project":"beta","type":"sh"}`)},
		{TaskID: "3", Detail: []byte(`{"project":"alpha","type":"agent"}`)},
		{TaskID: "4", Detail: []byte(`{}`)},
		{TaskID: "5"},
	}

	byProject := spendByProject(facts)

	want := map[string]int{"alpha": 2, "beta": 1, "-": 2}
	if !maps.Equal(byProject, want) {
		t.Fatalf("spendByProject = %v, want %v", byProject, want)
	}

	title := budgetMeterTitle(BudgetView{Cap: 10, Spent: 5, ByProject: byProject})
	if want := "agent tasks enqueued today vs the daily cap · - 2 · alpha 2 · beta 1"; title != want {
		t.Errorf("budgetMeterTitle = %q, want %q", title, want)
	}

	if title := budgetMeterTitle(
		BudgetView{Cap: 10, Spent: 0},
	); title != "agent tasks enqueued today vs the daily cap" {
		t.Errorf("empty split title = %q, want base line", title)
	}
}
