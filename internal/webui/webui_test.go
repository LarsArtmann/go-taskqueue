package webui

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/larsartmann/go-sse"
	"github.com/larsartmann/go-sse/ssetest"
	"github.com/larsartmann/go-taskqueue/internal/composition"
	"github.com/larsartmann/go-taskqueue/internal/config"
	"github.com/larsartmann/go-taskqueue/internal/executor"
	"github.com/larsartmann/go-taskqueue/internal/journal"
	"github.com/larsartmann/go-taskqueue/internal/lockout"
	"github.com/larsartmann/go-taskqueue/internal/queue"
	"github.com/larsartmann/go-taskqueue/internal/queue/sqlite"
	"github.com/larsartmann/go-taskqueue/internal/readmodel"
	"github.com/larsartmann/go-taskqueue/internal/session"
	"github.com/larsartmann/go-taskqueue/internal/task"
)

// newTestStore opens a throwaway SQLite store.
func newTestStore(t *testing.T) *sqlite.Store {
	t.Helper()

	s, err := sqlite.Open(filepath.Join(t.TempDir(), "q.db"))
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}

	t.Cleanup(func() { _ = s.Close() })

	return s
}

func newTestServer(t *testing.T) (*Server, *sqlite.Store) {
	t.Helper()

	s := newTestStore(t)
	srv := New(
		s,
		Config{Addr: "127.0.0.1:0", Poll: 20 * time.Millisecond, Heartbeat: 100 * time.Millisecond},
	)

	return srv, s
}

func enqueue(t *testing.T, s *sqlite.Store, typ, project string) task.Task {
	t.Helper()

	tk, err := s.Enqueue(
		context.Background(),
		task.New{Type: typ, Project: project, Payload: json.RawMessage(`"echo hi"`)},
	)
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}

	return tk
}

func TestIndexRendersFragments(t *testing.T) {
	srv, s := newTestServer(t)
	tk := enqueue(t, s, "sh", "demo")

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body: %s", rec.Code, rec.Body)
	}

	body := rec.Body.String()

	for _, want := range []string{
		"id=\"frag-stats\"", "id=\"frag-table\"", "id=\"frag-dlq\"", "id=\"frag-feed\"",
		tk.ID.String(), "demo", "sh", "pending",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("index page missing %q", want)
		}
	}
}

func TestStatsJSONShape(t *testing.T) {
	srv, s := newTestServer(t)
	enqueue(t, s, "sh", "demo")
	enqueue(t, s, "sh", "demo")

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/stats", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}

	var stats map[string]int
	if err := json.Unmarshal(rec.Body.Bytes(), &stats); err != nil {
		t.Fatalf("decode stats: %v", err)
	}

	if stats["pending"] != 2 || stats["total"] != 2 {
		t.Errorf("stats = %v, want pending=2 total=2", stats)
	}
}

func TestHubFanOut(t *testing.T) {
	hub := NewHub()

	var (
		wg    sync.WaitGroup
		gotMu sync.Mutex
	)

	got := [][]sseEvent{nil, nil, nil}
	for i := range got {
		wg.Go(func() {
			ch := hub.Subscribe()
			defer hub.Unsubscribe(ch)

			evt := <-ch

			gotMu.Lock()
			defer gotMu.Unlock()

			got[i] = []sseEvent{{typ: evt.Event, id: evt.ID.Get()}}
		})
	}

	time.Sleep(20 * time.Millisecond) // let all subscribers register
	hub.Notify(42)
	wg.Wait()

	for i, events := range got {
		if len(events) != 1 || events[0].typ != testTickEvent || events[0].id != "42" {
			t.Errorf("subscriber %d = %v, want one tick with id 42", i, events)
		}
	}
}

type sseEvent struct {
	typ, id string
}

const (
	testTickEvent = "tick"
	testFragEvent = "frag"
)

func TestTailNotifiesOnNewFacts(t *testing.T) {
	srv, s := newTestServer(t)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	tailDone := make(chan struct{})

	go func() {
		_ = srv.tail(ctx)

		close(tailDone)
	}()

	ch := srv.hub.Subscribe()
	defer srv.hub.Unsubscribe(ch)

	time.Sleep(30 * time.Millisecond) // tailer passes the head once
	enqueue(t, s, "sh", "demo")

	select {
	case evt := <-ch:
		if evt.Event != testTickEvent {
			t.Fatalf("event = %q, want tick", evt.Event)
		}

		if evt.ID.String() == "" {
			t.Fatal("tick event has empty id")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no tick within 2s of enqueue")
	}

	cancel()
	<-tailDone
}

// TestSSEFullSnapshotOnConnect verifies the connect-time snapshot: a client
// with zero prior knowledge sees every fragment pre-rendered.
// fragmentEvents decodes the stream's fragment events through the
// ssetest seam: FilterByType narrows to the fragment stream, each payload
// decodes once, and a malformed payload fails the test at the decode site
// (the four hand-rolled switch+Unmarshal loops this replaced — pareto
// T12, 2026-11-12).
func fragmentEvents(tb testing.TB, events []ssetest.Event) []fragment {
	tb.Helper()

	typed := ssetest.FilterByType(events, testFragEvent)

	frags := make([]fragment, 0, len(typed))

	for _, evt := range typed {
		var frag fragment

		if err := json.Unmarshal([]byte(evt.Data()), &frag); err != nil {
			tb.Fatalf("decode %s frag %q: %v", evt.Type, evt.ID, err)
		}

		frags = append(frags, frag)
	}

	return frags
}

func TestSSEFullSnapshotOnConnect(t *testing.T) {
	srv, s := newTestServer(t)
	tk := enqueue(t, s, "sh", "demo")

	events := ssetest.CollectN(t, srv.Handler(), 7, ssetest.WithPath("/api/events"))

	frags := fragmentEvents(t, events)

	want := []string{fragStats, fragFilters, fragTable, fragDLQ, fragQuestions, fragFeed}

	if len(frags) != len(want) {
		t.Fatalf("frag count = %d, want %d (events: %s)", len(frags), len(want), ssetest.EventsString(events))
	}

	for i, id := range want {
		if frags[i].ID != id {
			t.Errorf("frag[%d] = %q, want %q", i, frags[i].ID, id)
		}
	}

	if len(ssetest.FilterByType(events, "title")) == 0 {
		t.Error("no title event in snapshot")
	}

	for _, f := range frags {
		if strings.Contains(f.HTML, tk.ID.String()) {
			return // table fragment carries the enqueued task
		}
	}

	t.Error("no fragment contains the enqueued task id")
}

// TestSSELiveUpdateAfterEnqueue drives the full loop: connect a client,
// run the tailer, enqueue a task, and assert a fresh snapshot containing
// the new task reaches the client.
func TestSSELiveUpdateAfterEnqueue(t *testing.T) {
	srv, s := newTestServer(t)

	handler := srv.Handler()

	tailCtx, stopTail := context.WithCancel(t.Context())
	defer stopTail()

	go func() { _ = srv.tail(tailCtx) }()

	done := make(chan []ssetest.Event, 1)
	go func() {
		done <- ssetest.CollectWithTimeout(t, handler, 3*time.Second, ssetest.WithPath("/api/events"))
	}()

	time.Sleep(100 * time.Millisecond) // let the SSE connect

	enqueue(t, s, "sh", "live-project")

	events := <-done

	sawProject := false

	for _, f := range fragmentEvents(t, events) {
		if strings.Contains(f.HTML, "live-project") {
			sawProject = true
		}
	}

	if !sawProject {
		t.Fatalf("no fragment containing the live-enqueued project; got %d events", len(events))
	}
}

func TestFiltersNarrowTable(t *testing.T) {
	srv, s := newTestServer(t)
	enqueue(t, s, "sh", "alpha")
	enqueue(t, s, "sh", "beta")

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/?project=alpha", nil))

	table := tableFragment(rec.Body.String())
	if !strings.Contains(table, "alpha") || strings.Contains(table, "beta") {
		t.Error("project filter did not narrow the table")
	}

	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/?status=completed", nil))

	table = tableFragment(rec.Body.String())
	if strings.Contains(table, ">pending<") || strings.Contains(table, ">sh<") {
		t.Error("status filter did not narrow the table")
	}
}

// TestStreamSnapshotHonorsFilter pins the /api/events contract app.js relies
// on when it forwards the page's filter query to the EventSource URL: every
// snapshot (initial, live tick, reconnect) renders under the request's
// filter, so a filtered view is never clobbered by the unfiltered table.
func TestStreamSnapshotHonorsFilter(t *testing.T) {
	srv, s := newTestServer(t)
	enqueue(t, s, "sh", "alpha")
	enqueue(t, s, "sh", "beta")

	events := ssetest.CollectN(t, srv.Handler(), 7, ssetest.WithPath("/api/events?project=alpha"))

	var tableFrag string

	for _, f := range fragmentEvents(t, events) {
		if f.ID == fragTable {
			tableFrag = f.HTML
		}
	}

	if !strings.Contains(tableFrag, "alpha") || strings.Contains(tableFrag, "beta") {
		t.Error("stream snapshot ignored the project filter")
	}
}

// tableFragment extracts the rendered #frag-table content from a full page.
func tableFragment(body string) string {
	start := strings.Index(body, `id="frag-table"`)
	if start < 0 {
		return ""
	}

	end := strings.Index(body[start:], `id="frag-dlq"`)
	if end < 0 {
		return body[start:]
	}

	return body[start : start+end]
}

// TestReconnectLagLogged pins the reconnect observability: a stream request
// carrying a stale Last-Event-ID logs how far the browser's last view
// trailed the journal head (head − id), while still serving a full
// snapshot (the projection resume, ADR-0003).
func TestReconnectLagLogged(t *testing.T) {
	srv, s := newTestServer(t)
	enqueue(t, s, "sh", "lag-1")
	enqueue(t, s, "sh", "lag-2") // head = 2

	var buf syncBuffer

	old := slog.Default()

	slog.SetDefault(
		slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo})),
	)
	t.Cleanup(func() { slog.SetDefault(old) })

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()

	req := httptest.NewRequest(http.MethodGet, "/api/events", nil).WithContext(ctx)
	req.Header.Set("Last-Event-ID", "1")
	req.Header.Set("Accept", "text/event-stream")

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if !strings.Contains(rec.Body.String(), "frag-table") {
		t.Error("reconnect did not receive a full snapshot")
	}

	// The reconnect body must parse as a real SSE stream and carry the
	// table fragment inside a properly-framed event — ssetest's own
	// reader asserting the wire shape, not just a body substring (fleet
	// review f19).
	events := ssetest.MustReadEvents(t, rec.Body)

	found := false

	for _, frag := range ssetest.FilterByType(events, testFragEvent) {
		if strings.Contains(frag.Data(), "frag-table") {
			found = true

			break
		}
	}

	if !found {
		t.Fatalf("reconnect snapshot missing the table fragment: %s", ssetest.EventsString(events))
	}

	if log := buf.String(); !strings.Contains(log, "reconnect lag") ||
		!strings.Contains(log, "head=2") {
		t.Errorf("reconnect log missing lag signal: %q", log)
	}
}

// syncBuffer is a mutex-guarded buffer for slog capture in tests.
type syncBuffer struct {
	mu  sync.Mutex
	buf strings.Builder
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.String()
}

func TestTaskDetailAnd404(t *testing.T) {
	srv, s := newTestServer(t)
	tk := enqueue(t, s, "sh", "demo")

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/task/"+tk.ID.String(), nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}

	if !strings.Contains(rec.Body.String(), "fact timeline") {
		t.Error("detail page missing fact timeline")
	}

	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/task/nonexistent", nil))

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

// TestResumeAfterFactsBacklog: a client that reconnects (with or without a
// valid Last-Event-ID) receives a full snapshot covering current state —
// never a partial patch.
func TestResumeAfterFactsBacklog(t *testing.T) {
	srv, s := newTestServer(t)

	for i := range 100 {
		enqueue(t, s, fmt.Sprintf("bulk-%d", i%3), "bulk")
	}

	for _, lastID := range []string{"", "1", "999999"} {
		opts := []ssetest.RequestOption{ssetest.WithPath("/api/events")}
		if lastID != "" {
			opts = append(opts, ssetest.WithLastEventID(sse.NewEventID(lastID)))
		}

		events := ssetest.CollectN(t, srv.Handler(), 7, opts...)

		var tableFrag string

		for _, f := range fragmentEvents(t, events) {
			if f.ID == fragTable {
				tableFrag = f.HTML
			}
		}

		if !strings.Contains(tableFrag, "bulk") {
			t.Errorf("last-id %q: table snapshot missing backlog tasks", lastID)
		}
	}
}

func TestStaticAssetsServed(t *testing.T) {
	srv, _ := newTestServer(t)

	for _, path := range []string{"/static/app.css", "/static/app.js", "/static/favicon.svg"} {
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))

		if rec.Code != http.StatusOK {
			t.Errorf("%s: status = %d", path, rec.Code)
		}
	}
}

// TestConcurrentClientsRace hammers the hub and handlers concurrently under
// -race.
func TestConcurrentClientsRace(t *testing.T) {
	srv, s := newTestServer(t)

	handler := srv.Handler()

	var wg sync.WaitGroup

	for range 3 {
		wg.Go(func() {
			// The window must cover dial + the hub's initial snapshot
			// burst under -race on loaded runners: /api/events is a
			// live stream that never closes by design (heartbeat +
			// subscribe loop), so CollectWithTimeout ALWAYS exits via
			// its context deadline and passes only if the burst fully
			// lands in the window. 500ms flaked
			// (GET context-deadline-exceeded at clean 1bc6f499,
			// 2026-10-28); the burst itself is milliseconds, so 5s is
			// pure headroom — the test's point is the race, not the
			// speed.
			_ = ssetest.CollectWithTimeout(
				t,
				handler,
				5*time.Second,
				ssetest.WithPath("/api/events"),
			)
		})
	}

	wg.Go(func() {
		for j := range 10 {
			enqueue(t, s, "sh", fmt.Sprintf("race-%d", j))
		}
	})

	wg.Wait()
}

// TestReviewVerdictBadgeAndFindings pins the agent-review loop's
// visibility: a completed review task renders its verdict badge in the
// table row and the verdict + findings card on its detail page.
func TestReviewVerdictBadgeAndFindings(t *testing.T) {
	srv, s := newTestServer(t)

	review := enqueue(t, s, "review", "demo")

	_, review_owner_claim, err := s.ClaimDue(context.Background(), "review-owner", time.Minute)
	if err != nil {
		t.Fatalf("ClaimDue: %v", err)
	}

	detail, err := json.Marshal(executor.ReviewResult{
		Verdict: executor.VerdictRequestChanges,
		Summary: "two findings need fixing",
		Findings: []executor.ReviewFinding{
			{Title: "nil map write on retry", Severity: "high"},
			{Title: "missing error wrap", Severity: "low"},
		},
	})
	if err != nil {
		t.Fatalf("marshal review result: %v", err)
	}

	if err := s.Complete(context.Background(), review.ID, review_owner_claim, detail); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if body := rec.Body.String(); !strings.Contains(body, "review: request changes") {
		t.Errorf("dashboard table missing the verdict badge")
	}

	rec = httptest.NewRecorder()
	srv.Handler().
		ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/task/"+review.ID.String(), nil))

	body := rec.Body.String()
	for _, want := range []string{
		"review: request changes", "agent review", "two findings need fixing",
		"nil map write on retry", "high", "missing error wrap",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("detail page missing %q", want)
		}
	}
}

// TestReviewVerdictAbsentWithoutCompletion pins the quiet path: a pending
// review task (or a completed task with a foreign result shape) renders no
// verdict badge.
func TestReviewVerdictAbsentWithoutCompletion(t *testing.T) {
	srv, s := newTestServer(t)

	enqueue(t, s, "review", "demo") // pending, never completed

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if body := rec.Body.String(); strings.Contains(body, "review: ") {
		t.Errorf("pending review task rendered a verdict badge")
	}
}

// TestStatusResultBadgeAndCard pins the done-prompt loop's visibility: a
// completed status task renders its report badge in the table row and the
// report path + next-item count on its detail page — and a pending one
// renders neither.
func TestStatusResultBadgeAndCard(t *testing.T) {
	srv, s := newTestServer(t)

	st := enqueue(t, s, "status", "demo")

	_, status_owner_claim, err := s.ClaimDue(context.Background(), "status-owner", time.Minute)
	if err != nil {
		t.Fatalf("ClaimDue: %v", err)
	}

	detail, err := json.Marshal(executor.StatusResult{
		Report:    "docs/status/2026-09-08_21-30_demo.md",
		NextItems: 7,
	})
	if err != nil {
		t.Fatalf("marshal status result: %v", err)
	}

	if err := s.Complete(context.Background(), st.ID, status_owner_claim, detail); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if body := rec.Body.String(); !strings.Contains(body, "status: report +7 next") {
		t.Errorf("dashboard table missing the status badge")
	}

	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/task/"+st.ID.String(), nil))

	body := rec.Body.String()
	for _, want := range []string{
		"status: report +7 next", "status report", "7 next items",
		"docs/status/2026-09-08_21-30_demo.md",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("detail page missing %q", want)
		}
	}

	pending := enqueue(t, s, "status", "demo")
	rec = httptest.NewRecorder()
	srv.Handler().
		ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/task/"+pending.ID.String(), nil))

	if body := rec.Body.String(); strings.Contains(body, "status report") {
		t.Errorf("pending status task rendered the report card")
	}
}

// TestAgentResultBadgeAndCard pins the agent-run outcome's table/detail
// parity: a completed agent task renders its commit-count badge in the
// table row AND its result card on the detail page — both fed by the same
// derived outcome loadSnapshot now populates — while a pending one renders
// neither.
func TestAgentResultBadgeAndCard(t *testing.T) {
	t.Parallel()

	srv, s := newTestServer(t)

	ag := enqueue(t, s, "agent", "demo")

	rec := httptest.NewRecorder()
	srv.Handler().
		ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil))

	if body := rec.Body.String(); strings.Contains(body, " commits") {
		t.Errorf("pending agent task rendered a commit-count badge")
	}

	_, agent_owner_claim, err := s.ClaimDue(context.Background(), "agent-owner", time.Minute)
	if err != nil {
		t.Fatalf("ClaimDue: %v", err)
	}

	detail, err := json.Marshal(executor.AgentResult{
		Commits: []executor.Commit{
			{SHA: "abc1234", Subject: "work"},
			{SHA: "def5678", Subject: "close-out"},
		},
		SessionCostUSD:          0.42,
		SessionPromptTokens:     12000,
		SessionCompletionTokens: 3400,
		SessionMessageCount:     6,
	})
	if err != nil {
		t.Fatalf("marshal agent result: %v", err)
	}

	if err := s.Complete(context.Background(), ag.ID, agent_owner_claim, detail); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	rec = httptest.NewRecorder()
	srv.Handler().
		ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil))

	if body := rec.Body.String(); !strings.Contains(body, "2 commits") {
		t.Errorf("dashboard table missing the agent-run badge")
	}

	rec = httptest.NewRecorder()
	srv.Handler().
		ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/task/"+ag.ID.String(), nil))

	body := rec.Body.String()
	for _, want := range []string{"agent run", "2 commits", "derived session cost", `class="mt-2 text-xs`, `<span class="font-mono">`} {
		if !strings.Contains(body, want) {
			t.Errorf("detail page missing %q", want)
		}
	}
}

// TestPrioritizeResultBadgeAndCard pins the prioritize outcome's
// table/detail parity: a completed prioritize task renders its verdict-count
// badge in the table row AND its result card on the detail page — both fed
// by the same outcome loadSnapshot populates — while a pending one renders
// neither.
func TestPrioritizeResultBadgeAndCard(t *testing.T) {
	t.Parallel()

	srv, s := newTestServer(t)

	pz := enqueue(t, s, "prioritize", "demo")

	rec := httptest.NewRecorder()
	srv.Handler().
		ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil))

	if body := rec.Body.String(); strings.Contains(body, " verdicts") {
		t.Errorf("pending prioritize task rendered a verdict-count badge")
	}

	_, score_owner_claim, err := s.ClaimDue(context.Background(), "score-owner", time.Minute)
	if err != nil {
		t.Fatalf("ClaimDue: %v", err)
	}

	detail, err := json.Marshal(executor.PrioritizeResult{
		Verdicts: []executor.PrioritizeVerdict{
			{ItemKey: "todo:a", Score: 80},
			{ItemKey: "todo:b", Score: 20},
		},
	})
	if err != nil {
		t.Fatalf("marshal prioritize result: %v", err)
	}

	if err := s.Complete(context.Background(), pz.ID, score_owner_claim, detail); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	rec = httptest.NewRecorder()
	srv.Handler().
		ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil))

	if body := rec.Body.String(); !strings.Contains(body, "2 verdicts") {
		t.Errorf("dashboard table missing the prioritize badge")
	}

	rec = httptest.NewRecorder()
	srv.Handler().
		ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/task/"+pz.ID.String(), nil))

	body := rec.Body.String()
	for _, want := range []string{"ai scoring", "2 verdicts"} {
		if !strings.Contains(body, want) {
			t.Errorf("detail page missing %q", want)
		}
	}
}

// TestResultUsageRendersOnDetailPage pins the derived session usage on the
// detail page: a prioritize scorer run renders its card (verdict count +
// tokens/cost line, message count as suffix), a status run with usage
// extends its report card, an agent run renders its result card (commit
// count + usage), and a review run's findings card carries the same usage
// line — while a result with no usage at all (stub or non-crush run) stays
// quiet, and a message-count-only run still renders (the message count
// proves the session ran when token/cost extraction was unavailable).
func TestResultUsageRendersOnDetailPage(t *testing.T) {
	t.Parallel()

	srv, s := newTestServer(t)

	pz := enqueue(t, s, "prioritize", "demo")

	_, score_owner_claim, err := s.ClaimDue(context.Background(), "score-owner", time.Minute)
	if err != nil {
		t.Fatalf("ClaimDue: %v", err)
	}

	pzDetail, err := json.Marshal(executor.PrioritizeResult{
		Verdicts: []executor.PrioritizeVerdict{
			{ItemKey: "todo:a", Score: 80},
			{ItemKey: "todo:b", Score: 20},
		},
		SessionPromptTokens:     1200,
		SessionCompletionTokens: 340,
		SessionCostUSD:          0.0042,
		SessionMessageCount:     7,
	})
	if err != nil {
		t.Fatalf("marshal prioritize result: %v", err)
	}

	if err := s.Complete(context.Background(), pz.ID, score_owner_claim, pzDetail); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	rec := httptest.NewRecorder()
	srv.Handler().
		ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/task/"+pz.ID.String(), nil))

	body := rec.Body.String()
	for _, want := range []string{
		"ai scoring", "2 verdicts",
		`<span class="font-mono">1200</span>`,
		`<span class="font-mono">340</span>`,
		`<span class="font-mono">$0.0042</span>`,
		`<span class="font-mono">7</span>`,
		"derived session cost",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("prioritize detail page missing %q", want)
		}
	}

	st := enqueue(t, s, "status", "demo")

	_, st2_claim, err := s.ClaimDue(context.Background(), "status-owner", time.Minute)
	if err != nil {
		t.Fatalf("ClaimDue: %v", err)
	}

	stDetail, err := json.Marshal(executor.StatusResult{
		Report:              "docs/status/2026-09-21_usage_demo.md",
		SessionCostUSD:      0.01,
		SessionPromptTokens: 10,
		SessionMessageCount: 3,
	})
	if err != nil {
		t.Fatalf("marshal status result: %v", err)
	}

	if err := s.Complete(context.Background(), st.ID, st2_claim, stDetail); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	rec = httptest.NewRecorder()
	srv.Handler().
		ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/task/"+st.ID.String(), nil))

	if body := rec.Body.String(); !strings.Contains(body, `<span class="font-mono">10</span>`) ||
		!strings.Contains(body, `<span class="font-mono">$0.0100</span>`) ||
		!strings.Contains(body, `<span class="font-mono">3</span>`) {
		t.Errorf("status detail page missing the usage line")
	}

	msgsOnly := enqueue(t, s, "status", "demo")

	_, msgs_claim, err := s.ClaimDue(context.Background(), "status-owner", time.Minute)
	if err != nil {
		t.Fatalf("ClaimDue: %v", err)
	}

	msgsDetail, err := json.Marshal(executor.StatusResult{
		Report:              "docs/status/2026-09-21_msgs_demo.md",
		SessionMessageCount: 5,
	})
	if err != nil {
		t.Fatalf("marshal msgs-only result: %v", err)
	}

	if err := s.Complete(context.Background(), msgsOnly.ID, msgs_claim, msgsDetail); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	rec = httptest.NewRecorder()
	srv.Handler().
		ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/task/"+msgsOnly.ID.String(), nil))

	if body := rec.Body.String(); !strings.Contains(body, `<span class="font-mono">5</span>`) ||
		!strings.Contains(body, " messages") {
		t.Errorf("message-count-only status task rendered no usage line")
	}

	quiet := enqueue(t, s, "status", "demo")

	_, quiet_claim, err := s.ClaimDue(context.Background(), "status-owner", time.Minute)
	if err != nil {
		t.Fatalf("ClaimDue: %v", err)
	}

	quietDetail, err := json.Marshal(
		executor.StatusResult{Report: "docs/status/2026-09-21_quiet_demo.md"},
	)
	if err != nil {
		t.Fatalf("marshal quiet result: %v", err)
	}

	if err := s.Complete(context.Background(), quiet.ID, quiet_claim, quietDetail); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	rec = httptest.NewRecorder()
	srv.Handler().
		ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/task/"+quiet.ID.String(), nil))

	if body := rec.Body.String(); strings.Contains(body, "derived session cost") {
		t.Errorf("usage-less status task rendered a usage line")
	}

	ag := enqueue(t, s, "agent", "demo")

	_, agent_owner_claim, err := s.ClaimDue(context.Background(), "agent-owner", time.Minute)
	if err != nil {
		t.Fatalf("ClaimDue: %v", err)
	}

	agDetail, err := json.Marshal(executor.AgentResult{
		SessionID:               "sess-agent-1",
		Commits:                 []executor.Commit{{SHA: "abc1234", Subject: "work"}},
		SessionPromptTokens:     54000,
		SessionCompletionTokens: 2100,
		SessionCostUSD:          0.12,
		SessionMessageCount:     42,
	})
	if err != nil {
		t.Fatalf("marshal agent result: %v", err)
	}

	if err := s.Complete(context.Background(), ag.ID, agent_owner_claim, agDetail); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	rec = httptest.NewRecorder()
	srv.Handler().
		ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/task/"+ag.ID.String(), nil))

	body = rec.Body.String()
	for _, want := range []string{
		"agent run", "1 commits",
		`<span class="font-mono">54000</span>`,
		`<span class="font-mono">2100</span>`,
		`<span class="font-mono">$0.1200</span>`,
		`<span class="font-mono">42</span>`,
		"derived session cost",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("agent detail page missing %q", want)
		}
	}

	rv := enqueue(t, s, "review", "demo")

	_, review_owner_claim, err := s.ClaimDue(context.Background(), "review-owner", time.Minute)
	if err != nil {
		t.Fatalf("ClaimDue: %v", err)
	}

	rvDetail, err := json.Marshal(executor.ReviewResult{
		Verdict:             executor.VerdictApprove,
		Summary:             "sound change",
		SessionCostUSD:      0.02,
		SessionPromptTokens: 900,
		SessionMessageCount: 4,
	})
	if err != nil {
		t.Fatalf("marshal review result: %v", err)
	}

	if err := s.Complete(context.Background(), rv.ID, review_owner_claim, rvDetail); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	rec = httptest.NewRecorder()
	srv.Handler().
		ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/task/"+rv.ID.String(), nil))

	body = rec.Body.String()
	for _, want := range []string{
		"agent review", "review: approve", "sound change",
		`<span class="font-mono">900</span>`,
		`<span class="font-mono">$0.0200</span>`,
		`<span class="font-mono">4</span>`,
		"derived session cost",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("review detail page missing %q", want)
		}
	}

	stub := enqueue(t, s, "agent", "demo")

	_, stub_claim, err := s.ClaimDue(context.Background(), "agent-owner", time.Minute)
	if err != nil {
		t.Fatalf("ClaimDue: %v", err)
	}

	stubDetail, err := json.Marshal(executor.AgentResult{})
	if err != nil {
		t.Fatalf("marshal stub result: %v", err)
	}

	if err := s.Complete(context.Background(), stub.ID, stub_claim, stubDetail); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	rec = httptest.NewRecorder()
	srv.Handler().
		ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/task/"+stub.ID.String(), nil))

	if body := rec.Body.String(); strings.Contains(body, "agent run") {
		t.Errorf("all-zero agent result rendered a result card")
	}
}

func TestDLQMirrorsDeadTasks(t *testing.T) {
	srv, s := newTestServer(t)
	tk := enqueue(t, s, "sh", "demo")

	_, test_owner_claim, err := s.ClaimDue(context.Background(), "test-owner", time.Minute)
	if err != nil {
		t.Fatalf("ClaimDue: %v", err)
	}

	if err := s.FailPermanent(
		context.Background(),
		tk.ID,
		test_owner_claim,
		"boom: permanent failure",
		nil,
	); err != nil {
		t.Fatalf("FailPermanent: %v", err)
	}

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	body := rec.Body.String()

	dlqStart := strings.Index(body, `id="frag-dlq"`)
	dlqEnd := dlqStart + strings.Index(body[dlqStart:], `id="frag-feed"`)

	dlq := body[dlqStart:dlqEnd]
	if !strings.Contains(dlq, "boom") || !strings.Contains(dlq, tk.ID.String()) {
		t.Errorf("DLQ fragment missing dead task; got: %s", dlq)
	}
}

// TestProjectChipDeadJump (UX review 2026-11-28 §f17): a project with a
// dead slice renders a "N dead →" jump beside its chip that opens the DLQ
// filtered to that project; projects without dead tasks render none.
func TestProjectChipDeadJump(t *testing.T) {
	srv, s := newTestServer(t)
	ctx := context.Background()

	dk := enqueue(t, s, "sh", "graveyard")

	_, claim, err := s.ClaimDue(ctx, "test-owner", time.Minute)
	if err != nil {
		t.Fatalf("ClaimDue: %v", err)
	}

	if err := s.FailPermanent(ctx, dk.ID, claim, "boom: permanent failure", nil); err != nil {
		t.Fatalf("FailPermanent: %v", err)
	}

	enqueue(t, s, "sh", "clean")

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	body := rec.Body.String()

	if got := strings.Count(body, "tq-dead-jump"); got != 1 {
		t.Fatalf("dead-jump link count = %d, want exactly 1 (graveyard only)", got)
	}

	jumpStart := strings.Index(body, `class="tq-dead-jump"`)

	jumpTag := body[jumpStart:]
	if !strings.Contains(jumpTag, "project=graveyard") || !strings.Contains(jumpTag, "status=dead") {
		t.Errorf("dead-jump link does not target the project-filtered DLQ: %.200s", jumpTag)
	}

	if !strings.Contains(jumpTag, `aria-label="1 dead → open the dead-letter queue filtered to project graveyard"`) {
		t.Errorf(
			"dead-jump link missing the count-leading aria-label (axe label-content-name-mismatch: the visible text must lead the accessible name)",
		)
	}

	if !strings.Contains(body, "1 dead") {
		t.Errorf("dead-jump link missing the dead count")
	}
}

// TestEvidenceFilterNarrowsDLQ pins the DLQ evidence-stage filter control:
// ?evidence=<stage> narrows the DLQ fragment to dead tasks whose failure
// evidence names the stage (the tq dlq --evidence-stage semantics,
// including gate aliases via executor.MatchesEvidenceStage) and leaves the
// unfiltered view untouched (2026-10-26 01-40 §b1).
func TestEvidenceFilterNarrowsDLQ(t *testing.T) {
	srv, s := newTestServer(t)
	ctx := context.Background()

	seedDead := func(t *testing.T, owner, failReason string, evidence any) task.Task {
		t.Helper()

		var detail []byte

		if evidence != nil {
			raw, err := json.Marshal(evidence)
			if err != nil {
				t.Fatalf("marshal evidence: %v", err)
			}

			detail = raw
		}

		tk, err := s.Enqueue(ctx, task.New{
			Type:        "agent",
			Project:     "demo",
			Payload:     json.RawMessage(`"echo hi"`),
			MaxAttempts: 1,
		})
		if err != nil {
			t.Fatalf("Enqueue: %v", err)
		}

		_, claim, err := s.ClaimDue(ctx, owner, time.Minute)
		if err != nil {
			t.Fatalf("ClaimDue: %v", err)
		}

		if err := s.Fail(ctx, tk.ID, claim, failReason, 0, detail); err != nil {
			t.Fatalf("Fail: %v", err)
		}

		return tk
	}

	timeout := seedDead(t, "evidence-filter-a", "verify failed", executor.FailureEvidence{
		Stage:       "verify",
		VerifyStage: executor.VerifyStageE2ETimeout,
		ExitCode:    2,
	})
	plain := seedDead(t, "evidence-filter-b", "boom", nil)

	dlqOf := func(body string) string {
		start := strings.Index(body, `id="frag-dlq"`)
		end := start + strings.Index(body[start:], `id="frag-feed"`)

		return body[start:end]
	}

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/?evidence=e2e-timeout", nil))

	dlq := dlqOf(rec.Body.String())
	if !strings.Contains(dlq, timeout.ID.String()) || strings.Contains(dlq, plain.ID.String()) {
		t.Errorf("evidence filter did not narrow the DLQ; got: %s", dlq)
	}

	if !strings.Contains(rec.Body.String(), `name="evidence"`) ||
		!strings.Contains(rec.Body.String(), `value="e2e-timeout"`) {
		t.Errorf("evidence input did not render the active stage; got: %.400s", rec.Body.String())
	}

	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/?evidence=gate-dead", nil))

	dlq = dlqOf(rec.Body.String())
	if strings.Contains(dlq, timeout.ID.String()) || strings.Contains(dlq, plain.ID.String()) {
		t.Errorf("gate alias filter matched evidence-less rows; got: %s", dlq)
	}

	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	dlq = dlqOf(rec.Body.String())
	if !strings.Contains(dlq, timeout.ID.String()) || !strings.Contains(dlq, plain.ID.String()) {
		t.Errorf("unfiltered view lost a dead row; got: %s", dlq)
	}
}

// TestGoldenFragments pins the skeleton of each fragment for a fixed seed.
func TestGoldenFragments(t *testing.T) {
	srv, s := newTestServer(t)
	enqueue(t, s, "sh", "golden")

	data, err := srv.loadSnapshot(context.Background(), FilterState{})
	if err != nil {
		t.Fatalf("loadSnapshot: %v", err)
	}

	for _, frag := range renderFragments(context.Background(), data) {
		// The questions pane is presence-driven: empty (no HTML) when no
		// `tq ask` park is open — the only fragment allowed to render
		// nothing, so the section disappears entirely instead of leaving
		// an empty shell.
		if frag.ID == fragQuestions && len(data.Questions) == 0 {
			continue
		}

		if frag.HTML == "" {
			t.Errorf("fragment %s rendered empty", frag.ID)
		}

		if !strings.HasPrefix(strings.TrimSpace(frag.HTML), "<") {
			t.Errorf("fragment %s is not HTML: %q", frag.ID, frag.HTML)
		}
	}

	stats := renderComponent(context.Background(), StatusCards(data))
	for _, want := range []string{
		"card-pending", "card-running", "card-completed", "card-dead", "card-cancelled", "card-total",
	} {
		if !strings.Contains(stats, want) {
			t.Errorf("stats fragment missing card %s", want)
		}
	}
}

// TestBudgetCardRendersFromSnapshot proves the wiring end to end: a server
// with DailyBudget set projects today's enqueues into the stats fragment.
func TestBudgetCardRendersFromSnapshot(t *testing.T) {
	s := newTestStore(t)
	srv := New(
		s,
		Config{
			Addr:        "127.0.0.1:0",
			Poll:        20 * time.Millisecond,
			Heartbeat:   100 * time.Millisecond,
			DailyBudget: 5,
		},
	)
	enqueue(t, s, "sh", "demo")
	enqueue(t, s, "sh", "demo")

	data, err := srv.loadSnapshot(context.Background(), FilterState{})
	if err != nil {
		t.Fatalf("loadSnapshot: %v", err)
	}

	if data.Budget == nil || data.Budget.Cap != 5 || data.Budget.Spent != 2 {
		t.Fatalf("budget = %+v, want cap=5 spent=2", data.Budget)
	}

	stats := renderComponent(context.Background(), StatusCards(data))
	for _, want := range []string{"card-budget", "budget today", "2/5"} {
		if !strings.Contains(stats, want) {
			t.Errorf("stats fragment missing %q", want)
		}
	}
	// The spend meter renders inside the budget readout: 2/5 quantizes to
	// the 40% fill class, tone stays green under 75% (no warn/over class).
	// The meter element is a landmark for assistive tech: role=meter with
	// min/max/now mirroring the readout.
	for _, want := range []string{
		"tq-meter", "tq-meter-fill-40",
		`role="meter"`, `aria-label="daily budget spent"`,
		`aria-valuemin="0"`, `aria-valuemax="5"`, `aria-valuenow="2"`,
		`aria-valuetext="2 of 5"`,
	} {
		if !strings.Contains(stats, want) {
			t.Errorf("budget meter missing %q", want)
		}
	}

	if strings.Contains(stats, "tq-meter-warn") || strings.Contains(stats, "tq-meter-over") {
		t.Error("budget meter at 40%% must not carry warn/over tone")
	}

	// Over-cap semantics: aria-valuenow stays RAW (HTML meter allows
	// now > max) while the fill clamps to the full track — the intentional
	// divergence between fill and now must not silently flip.
	over := data
	over.Budget = &BudgetView{Spent: 9, Cap: 5}

	overStats := renderComponent(context.Background(), StatusCards(over))
	for _, want := range []string{
		`aria-valuemax="5"`, `aria-valuenow="9"`,
		`aria-valuetext="9 of 5"`,
		"tq-meter-fill-100", "tq-meter-over",
	} {
		if !strings.Contains(overStats, want) {
			t.Errorf("over-cap meter missing %q", want)
		}
	}
}

// The meter's tone/quantization table now lives in
// components_test.go (TestBudgetMeterUnifiesPctFillTone) — one table per
// (spent, cap) row pinning pct, fill class and tone together.
// TestParkedSegmentRendersFromSnapshot pins the 16-00 f44 wiring: the
// nowband meta surfaces the rate-limit-parked count when tasks are parked
// and stays silent when none are — the "is it dead or just limited?"
// answer at a glance.
func TestParkedSegmentRendersFromSnapshot(t *testing.T) {
	srv, s := newTestServer(t)

	ctx := context.Background()

	// No parked tasks: no segment.
	fresh := enqueue(t, s, "sh", "demo")

	data, err := srv.loadSnapshot(ctx, FilterState{})
	if err != nil {
		t.Fatalf("loadSnapshot: %v", err)
	}

	if data.Parked != 0 {
		t.Fatalf("parked = %d, want 0 with only a fresh task", data.Parked)
	}

	if stats := renderComponent(ctx, StatusCards(data)); strings.Contains(stats, "card-parked") {
		t.Error("stats fragment shows a parked segment with nothing parked")
	}

	// Get the fresh task out of the way so the claim below hits the agent
	// task (claims are priority/age ordered, no filter).
	if err := s.Cancel(ctx, fresh.ID, "test: out of the way"); err != nil {
		t.Fatalf("cancel fresh: %v", err)
	}

	// Park one: claim + rate-limit requeue, then the segment renders.
	tk := enqueue(t, s, "agent", "demo")

	_, w1_claim, err := s.ClaimDue(ctx, "w1", time.Minute)
	if err != nil {
		t.Fatalf("claim: %v", err)
	}

	if err := s.Requeue(
		ctx,
		tk.ID,
		w1_claim,
		"rate limited",
		time.Hour,
		false,
		"rate-limit",
		""); err != nil {
		t.Fatalf("requeue: %v", err)
	}

	data, err = srv.loadSnapshot(ctx, FilterState{})
	if err != nil {
		t.Fatalf("loadSnapshot: %v", err)
	}

	if data.Parked != 1 {
		t.Fatalf("parked = %d, want 1 after the rate-limit requeue", data.Parked)
	}

	stats := renderComponent(ctx, StatusCards(data))
	for _, want := range []string{"card-parked", "parked", "parked 1"} {
		if !strings.Contains(stats, want) {
			t.Errorf("stats fragment missing %q", want)
		}
	}
}

// TestBudgetParkedSegmentRendersFromSnapshot pins the paperclip-visibility
// wiring: a budget-gate requeue lights the nowband "budget N" segment for
// parked tasks (a rate-limit park never feeds it), and the lamp goes dark
// the moment a task leaves the parked state — the "is the pool idle on
// purpose (money)?" answer at a glance.
func TestBudgetParkedSegmentRendersFromSnapshot(t *testing.T) {
	srv, s := newTestServer(t)

	ctx := context.Background()

	// Nothing parked: no segment.
	data, err := srv.loadSnapshot(ctx, FilterState{})
	if err != nil {
		t.Fatalf("loadSnapshot: %v", err)
	}

	if data.BudgetParked != 0 {
		t.Fatalf("budgetParked = %d, want 0 on a bare store", data.BudgetParked)
	}

	if stats := renderComponent(
		ctx,
		StatusCards(data),
	); strings.Contains(
		stats,
		"card-budget-parked",
	) {
		t.Error("stats fragment shows a budget-parked segment with nothing parked")
	}

	// Park one by budget: claim + budget requeue, then the segment renders.
	tk := enqueue(t, s, "agent", "demo")

	_, claim, err := s.ClaimDue(ctx, "w1", time.Minute)
	if err != nil {
		t.Fatalf("claim: %v", err)
	}

	if err := s.Requeue(
		ctx,
		tk.ID,
		claim,
		"budget gate: daily cap spent",
		time.Hour,
		false,
		queue.RequeueClassBudget,
		""); err != nil {
		t.Fatalf("requeue: %v", err)
	}

	data, err = srv.loadSnapshot(ctx, FilterState{})
	if err != nil {
		t.Fatalf("loadSnapshot #2: %v", err)
	}

	if data.BudgetParked != 1 {
		t.Fatalf("budgetParked = %d, want 1 after the budget requeue", data.BudgetParked)
	}

	stats := renderComponent(ctx, StatusCards(data))
	for _, want := range []string{"card-budget-parked", "budget 1"} {
		if !strings.Contains(stats, want) {
			t.Errorf("stats fragment missing %q:\n%s", want, stats)
		}
	}

	// Park a second task by rate limit: it must NOT feed the budget lamp
	// (class decides, not the parked state alone).
	tk2 := enqueue(t, s, "agent", "demo")

	if _, claim2, err := s.ClaimDue(ctx, "w1", time.Minute); err != nil {
		t.Fatalf("claim #2: %v", err)
	} else if err := s.Requeue(ctx, tk2.ID, claim2, "rate limited", time.Hour, false, "rate-limit", ""); err != nil {
		t.Fatalf("requeue #2: %v", err)
	}

	data, err = srv.loadSnapshot(ctx, FilterState{})
	if err != nil {
		t.Fatalf("loadSnapshot #3: %v", err)
	}

	if data.BudgetParked != 1 || data.Parked != 2 {
		t.Fatalf("budgetParked = %d parked = %d, want 1/2", data.BudgetParked, data.Parked)
	}

	// Leave the parked state: the lamp scopes to still-parked tasks.
	if err := s.Cancel(ctx, tk.ID, "test: out of the park"); err != nil {
		t.Fatalf("cancel: %v", err)
	}

	data, err = srv.loadSnapshot(ctx, FilterState{})
	if err != nil {
		t.Fatalf("loadSnapshot #4: %v", err)
	}

	if data.BudgetParked != 0 {
		t.Fatalf("budgetParked = %d, want 0 after the cancel", data.BudgetParked)
	}

	if stats := renderComponent(
		ctx,
		StatusCards(data),
	); strings.Contains(
		stats,
		"card-budget-parked",
	) {
		t.Error("budget-parked segment still lit after the task left the park")
	}
}

// TestSessionSegmentsRenderFromSnapshot pins the 03-28 §f20 wiring: the
// nowband meta surfaces the session volume (opened/closed fact counts)
// once any session fact exists, plus the open-sessions lamp while a
// session is begun-but-never-closed — and stays silent on a bare store.
func TestSessionSegmentsRenderFromSnapshot(t *testing.T) {
	srv, s := newTestServer(t)

	ctx := context.Background()

	data, err := srv.loadSnapshot(ctx, FilterState{})
	if err != nil {
		t.Fatalf("loadSnapshot: %v", err)
	}

	if stats := renderComponent(ctx, StatusCards(data)); strings.Contains(stats, "card-sessions") {
		t.Error("stats fragment shows a sessions segment on a bare store")
	}

	if err := session.Begin(ctx, s, "sess-ui", "/tmp/repo", "demo"); err != nil {
		t.Fatalf("session begin: %v", err)
	}

	data, err = srv.loadSnapshot(ctx, FilterState{})
	if err != nil {
		t.Fatalf("loadSnapshot: %v", err)
	}

	if data.SessionsOpened != 1 || data.SessionsClosed != 0 || data.SessionsOpen != 1 {
		t.Fatalf(
			"sessions = %d/%d open=%d, want 1/0 open=1",
			data.SessionsOpened,
			data.SessionsClosed,
			data.SessionsOpen,
		)
	}

	stats := renderComponent(ctx, StatusCards(data))
	for _, want := range []string{"card-sessions", "sessions 1/0", "card-sessions-lamp", "1 open"} {
		if !strings.Contains(stats, want) {
			t.Errorf("stats fragment missing %q", want)
		}
	}

	if err := s.AppendFact(ctx, journal.Fact{
		TaskID: string(session.SyntheticTaskID("sess-ui")),
		Type:   journal.SessionClosed,
		Time:   time.Now(),
	}); err != nil {
		t.Fatalf("append session.closed: %v", err)
	}

	data, err = srv.loadSnapshot(ctx, FilterState{})
	if err != nil {
		t.Fatalf("loadSnapshot: %v", err)
	}

	if data.SessionsOpen != 0 {
		t.Fatalf("open = %d, want 0 after close", data.SessionsOpen)
	}

	if stats := renderComponent(
		ctx,
		StatusCards(data),
	); strings.Contains(
		stats,
		"card-sessions-lamp",
	) {
		t.Error("stats fragment shows the open lamp after the session closed")
	}
}

// TestBudgetCardAbsentWithoutCap pins the default: no DailyBudget, no card.
func TestBudgetCardAbsentWithoutCap(t *testing.T) {
	srv, s := newTestServer(t)
	enqueue(t, s, "sh", "demo")

	data, err := srv.loadSnapshot(context.Background(), FilterState{})
	if err != nil {
		t.Fatalf("loadSnapshot: %v", err)
	}

	if data.Budget != nil {
		t.Fatalf("budget = %+v, want nil without a configured cap", data.Budget)
	}

	if stats := renderComponent(
		context.Background(),
		StatusCards(data),
	); strings.Contains(
		stats,
		"card-budget",
	) {
		t.Error("stats fragment shows budget card without a configured cap")
	}
}

// BudgetView.Tone rows live in components_test.go
// (TestBudgetMeterUnifiesPctFillTone) alongside the pct/fill table.
func TestReadiness(t *testing.T) {
	now := time.Now()

	cases := []struct {
		name string
		task task.Task
		want string
	}{
		{"no notBefore", task.Task{ID: task.NewID(), Status: task.Pending}, ""},
		{
			"not pending",
			task.Task{ID: task.NewID(), Status: task.Running, NotBefore: now.Add(time.Hour)},
			"",
		},
		{
			"future wait",
			task.Task{ID: task.NewID(), Status: task.Pending, NotBefore: now.Add(12 * time.Minute)},
			"in 12m",
		},
		{
			"claimable",
			task.Task{ID: task.NewID(), Status: task.Pending, NotBefore: now.Add(-time.Minute)},
			"ready",
		},
	}
	for _, tc := range cases {
		if got := readiness(now, tc.task); got != tc.want {
			t.Errorf("%s: readiness = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// TestReadinessColumnRenders pins the ready column: header present, waiting
// tasks show "in …", claimable ones show "ready", others stay empty.
func TestReadinessColumnRenders(t *testing.T) {
	now := time.Now()
	data := DashboardData{
		Counts: map[task.Status]int{task.Pending: 3},
		Now:    now,
		Tasks: []task.Task{
			{
				ID:        task.NewID(),
				Status:    task.Pending,
				NotBefore: now.Add(2 * time.Hour),
				CreatedAt: now,
				UpdatedAt: now,
			},
			{
				ID:        task.NewID(),
				Status:    task.Pending,
				NotBefore: now.Add(-time.Minute),
				CreatedAt: now,
				UpdatedAt: now,
			},
			{ID: task.NewID(), Status: task.Pending, CreatedAt: now, UpdatedAt: now},
		},
	}

	table := renderComponent(context.Background(), TaskTable(data))
	for _, want := range []string{"ready", "in 2h"} {
		if !strings.Contains(table, want) {
			t.Errorf("task table missing %q", want)
		}
	}
}

// TestTaskDetailSSESnapshot pins the per-task stream's connect snapshot:
// the detail card and fact timeline fragments plus the title watermark
// event, mirroring the /api/events protocol.
func TestTaskDetailSSESnapshot(t *testing.T) {
	srv, s := newTestServer(t)
	tk := enqueue(t, s, "sh", "demo")

	claimed, claim, err := s.ClaimDue(context.Background(), "detail-owner", time.Minute)
	if err != nil {
		t.Fatalf("ClaimDue: %v", err)
	}

	if err := s.Complete(
		context.Background(),
		claimed.ID,
		claim,
		jsontext.Value(`"done"`),
	); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	events := ssetest.CollectN(
		t,
		srv.Handler(),
		3,
		ssetest.WithPath("/task/"+tk.ID.String()+"/events"),
	)

	frags := fragmentEvents(t, events)

	want := []string{fragDetail, fragTimeline}

	if len(frags) != len(want) {
		t.Fatalf("frag count = %d, want %d (events: %s)", len(frags), len(want), ssetest.EventsString(events))
	}

	sawCompleted := false

	for _, f := range frags {
		if strings.Contains(f.HTML, "completed") {
			sawCompleted = true
		}
	}

	for i, id := range want {
		if frags[i].ID != id {
			t.Errorf("frag[%d] = %q, want %q", i, frags[i].ID, id)
		}
	}

	if !sawCompleted {
		t.Error("no detail fragment reflects the completed status")
	}
}

// TestTaskDetailSSELiveUpdate drives the task-scoped loop: a connected
// client sees the card flip to completed without reloading.
func TestTaskDetailSSELiveUpdate(t *testing.T) {
	srv, s := newTestServer(t)
	tk := enqueue(t, s, "sh", "demo")

	claimed, claim, err := s.ClaimDue(context.Background(), "detail-owner", time.Minute)
	if err != nil {
		t.Fatalf("ClaimDue: %v", err)
	}

	tailCtx, stopTail := context.WithCancel(t.Context())
	defer stopTail()

	go func() { _ = srv.tail(tailCtx) }()

	handler := srv.Handler()

	done := make(chan []ssetest.Event, 1)
	go func() {
		done <- ssetest.CollectWithTimeout(t, handler, 3*time.Second, ssetest.WithPath("/task/"+tk.ID.String()+"/events"))
	}()

	time.Sleep(100 * time.Millisecond) // let the SSE connect

	if err := s.Complete(
		context.Background(),
		claimed.ID,
		claim,
		jsontext.Value(`"done"`),
	); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	sawCompleted := false

	for _, f := range fragmentEvents(t, <-done) {
		if strings.Contains(f.HTML, "completed") {
			sawCompleted = true
		}
	}

	if !sawCompleted {
		t.Fatal("task detail stream never reported the completed transition")
	}
}

func TestTaskDetailSSE404(t *testing.T) {
	srv, _ := newTestServer(t)

	rec := httptest.NewRecorder()
	srv.Handler().
		ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/task/does-not-exist/events", nil))

	if rec.Code != http.StatusNotFound {
		t.Errorf("unknown task stream status = %d, want 404", rec.Code)
	}
}

func TestStoreClosedErrorPaths(t *testing.T) {
	s := newTestStore(t)
	srv := New(s, Config{Poll: time.Millisecond, Heartbeat: time.Millisecond})

	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/stats", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("closed store: /api/stats status = %d, want 500", rec.Code)
	}

	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("closed store: / status = %d, want 500", rec.Code)
	}

	events := ssetest.CollectWithTimeout(
		t, srv.Handler(), 300*time.Millisecond, ssetest.WithPath("/api/events"))
	if len(events) != 0 {
		t.Errorf("closed store: got %d SSE events, want 0", len(events))
	}
}

// captureDefaultLogger swaps the default slog logger for a text handler
// writing to the returned buffer, restored on cleanup.
func captureDefaultLogger(t *testing.T) *bytes.Buffer {
	t.Helper()

	var buf bytes.Buffer

	previous := slog.Default()

	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	return &buf
}

func TestRequestLoggingEnabled(t *testing.T) {
	logs := captureDefaultLogger(t)

	srv := New(newTestStore(t), Config{
		Poll: time.Millisecond, Heartbeat: time.Millisecond, RequestLog: true,
	})
	handler := srv.Handler()

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/stats", nil))

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/task/does-not-exist", nil))

	out := logs.String()
	for _, want := range []string{
		`msg="webui: request"`, `method=GET`, `path=/api/stats`, `status=200`,
		`path=/task/does-not-exist`, `status=404`, `duration=`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("request log missing %q; log:\n%s", want, out)
		}
	}
}

func TestRequestLoggingOffByDefault(t *testing.T) {
	logs := captureDefaultLogger(t)

	srv, _ := newTestServer(t)
	srv.Handler().
		ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/stats", nil))

	if out := logs.String(); out != "" {
		t.Errorf("requests logged with RequestLog disabled:\n%s", out)
	}
}

// TestRequestLoggingKeepsSSEStreaming proves the logging wrapper forwards
// Flush: an SSE client through the wrapped handler still receives the full
// connect snapshot (handleEvents rejects writers without Flush).
func TestRequestLoggingKeepsSSEStreaming(t *testing.T) {
	s := newTestStore(t)
	srv := New(s, Config{Poll: time.Millisecond, Heartbeat: time.Millisecond, RequestLog: true})
	tk := enqueue(t, s, "sh", "demo")

	events := ssetest.CollectN(t, srv.Handler(), 7, ssetest.WithPath("/api/events"))

	sawTask := false

	for _, f := range fragmentEvents(t, events) {
		if strings.Contains(f.HTML, tk.ID.String()) {
			sawTask = true
		}
	}

	if !sawTask {
		t.Fatalf("SSE snapshot through the request-logging wrapper is missing task %s", tk.ID)
	}
}

// TestProjectPage (M18/F93): /project/{name} renders the dashboard pinned
// to one project — shareable URL, same pipeline as ?project=.
func TestProjectPage(t *testing.T) {
	srv, s := newTestServer(t)
	enqueue(t, s, "sh", "alpha")
	enqueue(t, s, "sh", "beta")

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/project/alpha", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}

	table := tableFragment(rec.Body.String())
	if !strings.Contains(table, "alpha") || strings.Contains(table, "beta") {
		t.Error("project page did not narrow the table to its project")
	}
}

// TestFactFeedLinksToTasks (M18/F92): every feed line's task id is a link
// to the detail page.
func TestFactFeedLinksToTasks(t *testing.T) {
	srv, s := newTestServer(t)
	enq := enqueue(t, s, "sh", "demo")

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	feed := rec.Body.String()
	if !strings.Contains(feed, `href="/task/`+enq.ID.String()+`"`) {
		t.Errorf("fact feed does not link the task id %s", enq.ID)
	}
}

// TestSortableHeadersRender (M18/F94): the age/attempts headers carry sort
// links, and ?sort= cycles via sortHeaderHref (none -> desc -> asc -> none).
func TestSortableHeadersRender(t *testing.T) {
	srv, s := newTestServer(t)
	enqueue(t, s, "sh", "demo")

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	body := rec.Body.String()
	for _, want := range []string{"sort=age-desc", "sort=attempts-desc", "aria-sort"} {
		if !strings.Contains(body, want) {
			t.Errorf("table missing %q (sortable headers not wired)", want)
		}
	}

	f := FilterState{}
	if got := sortHeaderHref(f, "age"); got != "/?sort=age-desc" {
		t.Errorf("first click = %q, want /?sort=age-desc", got)
	}

	f.Sort = "age-desc"
	if got := sortHeaderHref(f, "age"); got != "/?sort=age-asc" {
		t.Errorf("second click = %q, want /?sort=age-asc", got)
	}

	f.Sort = "age-asc"
	if got := sortHeaderHref(f, "age"); got != "/" {
		t.Errorf("third click = %q, want / (cycle back to severity order)", got)
	}

	f.Sort = "age-desc"
	if got := sortHeaderHref(f, "attempts"); got != "/?sort=attempts-desc" {
		t.Errorf("other column independent = %q, want /?sort=attempts-desc", got)
	}
}

// TestFactsCursorEndpoint (M19/F100): /api/facts pages forward through the
// journal in seq order and reports the next cursor.
func TestFactsCursorEndpoint(t *testing.T) {
	srv, s := newTestServer(t)
	first := enqueue(t, s, "sh", "demo")
	second := enqueue(t, s, "sh", "demo")

	rec := httptest.NewRecorder()
	srv.Handler().
		ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/facts?after=0&limit=1", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}

	var page struct {
		Facts []journal.Fact `json:"facts"`
		Next  int64          `json:"next"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if len(page.Facts) != 1 || page.Facts[0].TaskID != first.ID.String() {
		t.Fatalf("first page = %+v, want the oldest fact", page.Facts)
	}

	rec = httptest.NewRecorder()
	srv.Handler().
		ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/facts?after="+strconv.FormatInt(page.Next, 10)+"&limit=10", nil))

	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}

	if len(page.Facts) != 1 || page.Facts[0].TaskID != second.ID.String() {
		t.Fatalf("second page = %+v, want the newer fact", page.Facts)
	}
}

// TestMetricsRowRenders (M19/F98/F99): the overview carries the journal
// watermark card and both SVG charts.
func TestMetricsRowRenders(t *testing.T) {
	srv, s := newTestServer(t)
	enqueue(t, s, "sh", "demo")

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	body := rec.Body.String()
	for _, want := range []string{"card-journal", "frag-metrics", "<svg", "fact rate (last hour", "time to complete"} {
		if !strings.Contains(body, want) {
			t.Errorf("overview missing %q", want)
		}
	}
}

// TestA11yChrome (M20/F103/F104): skip link + live-region lamp are present
// on every page; reduced-motion is handled by the committed CSS.
func TestA11yChrome(t *testing.T) {
	srv, s := newTestServer(t)
	enqueue(t, s, "sh", "demo")

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	body := rec.Body.String()
	// The page owns its <main> (NoMainWrapper): the library skip link must
	// target it, and the topbar must sit outside it to be the banner
	// landmark. The wordmark is the page's h1.
	for _, want := range []string{"Skip to main content", `href="#main-content"`, `id="main-content"`, `aria-live="polite"`, `role="status"`, "<h1"} {
		if !strings.Contains(body, want) {
			t.Errorf("page missing a11y affordance %q", want)
		}
	}

	css, err := os.ReadFile("static/app.css")
	if err != nil {
		t.Fatal(err)
	}

	// The rebuilt css formats the query with a space after the colon
	// (`prefers-reduced-motion: reduce`), so match the feature, not one
	// byte-exact spelling of it.
	if !regexp.MustCompile(`prefers-reduced-motion:\s*reduce`).Match(css) {
		t.Error("committed CSS lacks prefers-reduced-motion handling")
	}
}

// TestAgentPaneA11y (UX review 2026-11-28 §f31/§f39): the raw agent line
// list is aria-hidden noise — never a live region, so the first reveal
// cannot read the whole backlog — and the summary status region is the
// AT interface app.js announces line counts into.
func TestAgentPaneA11y(t *testing.T) {
	srv, _ := newTestServer(t)

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	body := rec.Body.String()

	feedStart := strings.Index(body, `<ul id="agent-feed"`)
	if feedStart < 0 {
		t.Fatal("page missing the agent feed list")
	}

	feedTag := body[feedStart : strings.IndexByte(body[feedStart:], '>')+feedStart+1]
	if !strings.Contains(feedTag, `aria-hidden="true"`) {
		t.Errorf("agent feed list not aria-hidden: %s", feedTag)
	}

	if strings.Contains(feedTag, "aria-live") {
		t.Errorf("agent feed list is still a live region: %s", feedTag)
	}

	if !strings.Contains(
		body,
		`<p id="agent-pane-status" class="mt-3 font-mono text-xs text-gray-500 dark:text-gray-400" role="status" aria-live="polite">`,
	) {
		t.Error("page missing the agent pane summary status region")
	}
}

// TestPageLoadsAppJS pins the ghost-script fix: the a9768c2 templ-components
// upgrade sweep dropped the <script src="/static/app.js"> tag from the page,
// so the SSE client never loaded — the dashboard rendered once and never
// updated, while every gate fetched app.js directly and stayed green.
func TestPageLoadsAppJS(t *testing.T) {
	s := New(newTestStore(t), Config{})
	server := httptest.NewServer(s.Handler())
	t.Cleanup(server.Close)

	resp, err := http.Get(server.URL + "/")
	if err != nil {
		t.Fatalf("GET /: %v", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}

	if !strings.Contains(string(body), `<script src="/static/app.js" defer></script>`) {
		t.Error("page does not load /static/app.js — live SSE updates are dead")
	}
}

// TestFactsTailWindow (round5 d5): after=-N selects the newest N facts so
// the journal browser opens at the live end — the "load older" button pages
// backward from there, never forward from seq 0 again.
func TestFactsTailWindow(t *testing.T) {
	srv, s := newTestServer(t)
	enqueue(t, s, "sh", "demo")
	newer := enqueue(t, s, "sh", "demo")

	rec := httptest.NewRecorder()
	srv.Handler().
		ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/facts?after=-1&limit=1", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}

	var page struct {
		Facts []journal.Fact `json:"facts"`
		Next  int64          `json:"next"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if len(page.Facts) != 1 || page.Facts[0].TaskID != newer.ID.String() {
		t.Fatalf("tail window = %+v, want only the newest fact (%s)", page.Facts, newer.ID)
	}

	// A tail window wider than the journal returns everything from seq 0.
	rec = httptest.NewRecorder()
	srv.Handler().
		ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/facts?after=-50&limit=50", nil))

	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}

	if len(page.Facts) < 2 {
		t.Fatalf("wide tail window = %d facts, want the whole journal", len(page.Facts))
	}
}

// TestFilterBarPreservesSort (round5 d3): an active sort survives the
// filter form's GET submit as a hidden input.
func TestFilterBarPreservesSort(t *testing.T) {
	srv, _ := newTestServer(t)

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/?sort=age-asc", nil))

	body := rec.Body.String()
	if !strings.Contains(body, `name="sort"`) || !strings.Contains(body, `value="age-asc"`) {
		t.Error("filter form drops the active sort (no hidden sort input)")
	}
}

// TestFmtAgeParityWithServer (round5 d6): the client-side fmtAge in app.js
// and the server's durationUntil must bucket ages identically — a drifted
// threshold would flip the label 30s after every SSE burst re-rendered it.
// The JS ladder is regex-extracted (shape guard) and then compared against
// durationUntil on sample ages (value guard).
func TestFmtAgeParityWithServer(t *testing.T) {
	js, err := os.ReadFile("static/app.js")
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}

	text := string(js)

	// Seconds branch: `if (s < 60) return s + "s";`
	secTh := regexp.MustCompile(`s < (\d+)\) return s \+ "s"`)

	m := secTh.FindStringSubmatch(text)
	if m == nil {
		t.Fatal("app.js fmtAge: seconds branch not found — did the JS change shape?")
	}

	secondsThreshold, _ := strconv.Atoi(m[1])
	if secondsThreshold != 60 {
		t.Errorf("app.js seconds bucket threshold = %d, want 60 (server: <1m)", secondsThreshold)
	}

	// Higher branches: `Math.floor(s / N) + "x"` — (divisor, suffix) pairs.
	wantPairs := []struct {
		divisor int
		suffix  string
	}{{60, "m"}, {3600, "h"}, {86400, "d"}}

	got := regexp.MustCompile(`Math\.floor\(s / (\d+)\) \+ "([smhd])"`).
		FindAllStringSubmatch(text, -1)
	if len(got) != len(wantPairs) {
		t.Fatalf("app.js fmtAge branches = %d, want %d (shape drift)", len(got), len(wantPairs))
	}

	for i, w := range wantPairs {
		div, _ := strconv.Atoi(got[i][1])
		if div != w.divisor || got[i][2] != w.suffix {
			t.Errorf(
				"app.js fmtAge branch %d = (/%d %q), want (/%d %q)",
				i,
				div,
				got[i][2],
				w.divisor,
				w.suffix,
			)
		}
	}

	// Value guard: the JS ladder rendered in Go must equal durationUntil.
	// Buckets: <60s→s, <3600→m, <86400→h, else d (exactly the JS thresholds).
	now := time.Now()

	for _, age := range []time.Duration{
		0, 500 * time.Millisecond, 59 * time.Second, time.Minute,
		90 * time.Second, 59 * time.Minute, time.Hour, 90 * time.Minute,
		23 * time.Hour, 24 * time.Hour, 36 * time.Hour, 72 * time.Hour,
	} {
		secs := int(age.Seconds())

		var js string

		switch {
		case secs < 60:
			js = strconv.Itoa(secs) + "s"
		case secs < 3600:
			js = strconv.Itoa(secs/60) + "m"
		case secs < 86400:
			js = strconv.Itoa(secs/3600) + "h"
		default:
			js = strconv.Itoa(secs/86400) + "d"
		}

		if server := durationUntil(age); js != server {
			t.Errorf("age %v: app.js ladder = %q, server durationUntil = %q", age, js, server)
		}

		if rendered := timeAgo(now, now.Add(-age)); rendered != js {
			t.Errorf("age %v: timeAgo = %q, want %q", age, rendered, js)
		}
	}
}

// TestWriteRateLimitLockout (round10 T10): three failed CSRF tokens lock
// the client out of the write routes (429, even for a VALID token) while
// read routes stay untouched; the lockout expires and a good write clears
// the strike count.
func TestWriteRateLimitLockout(t *testing.T) {
	clock := time.Now()
	l := &writeRateLimiter{limiter: lockout.New(lockout.Config{
		MaxHits:  3,
		Lockout:  40 * time.Millisecond,
		IdleKeep: 10 * time.Minute,
		MaxKeys:  1024,
		Now:      func() time.Time { return clock },
	})}

	post := func(csrf string) int {
		inner := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		})

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(
			http.MethodPost,
			"/task/x/cancel",
			strings.NewReader("csrf="+csrf),
		)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: tqCSRFCookie, Value: "real-token"})
		req.RemoteAddr = "127.0.0.1:55555"

		l.wrap(withCSRF(inner)).ServeHTTP(rec, req)

		return rec.Code
	}

	for range 3 {
		if code := post("wrong"); code != http.StatusForbidden {
			t.Fatalf("bad CSRF = %d, want 403", code)
		}
	}

	// Locked: even the valid token is refused before CSRF runs.
	if code := post("real-token"); code != http.StatusTooManyRequests {
		t.Fatalf("post-lockout valid CSRF = %d, want 429", code)
	}

	// Reads are not wrapped by the limiter at all (route wiring), so this
	// is asserted structurally: the limiter only ever sees the write wrap.

	// Lockout expires; strikes reset, valid write succeeds.
	clock = clock.Add(50 * time.Millisecond)

	if code := post("real-token"); code != http.StatusOK {
		t.Fatalf("after lockout, valid CSRF = %d, want 200", code)
	}

	// Fresh slate: two more failures do not lock.
	for range 2 {
		if code := post("wrong"); code != http.StatusForbidden {
			t.Fatalf("post-reset bad CSRF = %d, want 403", code)
		}
	}

	if code := post("real-token"); code != http.StatusOK {
		t.Fatalf("two strikes then valid = %d, want 200 (lock needs 3)", code)
	}
}

// TestWriteRateLimitPerClient: one client's lockout does not muzzle another.
func TestWriteRateLimitPerClient(t *testing.T) {
	l := newWriteRateLimiter()

	inner := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	hit := func(remote string) int {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/task/x/cancel", strings.NewReader("csrf=bad"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: tqCSRFCookie, Value: "real"})
		req.RemoteAddr = remote

		l.wrap(withCSRF(inner)).ServeHTTP(rec, req)

		return rec.Code
	}

	for range 3 {
		hit("10.0.0.1:1000")
	}

	if code := hit("10.0.0.1:1000"); code != http.StatusTooManyRequests {
		t.Fatalf("locked client = %d, want 429", code)
	}

	if code := hit("10.0.0.2:2000"); code != http.StatusForbidden {
		t.Fatalf("other client = %d, want 403 (CSRF verdict, not the lockout)", code)
	}
}

// TestWriteRateLimitBoundedAgainstRotatingIPs (06-01 report c7): per-contact
// pruning only fires for a key's OWN next request, so a source rotating IPs
// would grow the strikes map without limit. Past maxKeys the global sweep
// takes idle unlocked entries, least-recently-active eviction takes the
// oldest, and a live lockout survives both.
func TestWriteRateLimitBoundedAgainstRotatingIPs(t *testing.T) {
	clock := time.Now()
	l := &writeRateLimiter{limiter: lockout.New(lockout.Config{
		MaxHits:  3,
		Lockout:  time.Hour,
		IdleKeep: 10 * time.Minute,
		MaxKeys:  4,
		Now:      func() time.Time { return clock },
	})}

	hit := func(remote string) int {
		inner := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		})

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/task/x/cancel", strings.NewReader("csrf=bad"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: tqCSRFCookie, Value: "real"})
		req.RemoteAddr = remote

		l.wrap(withCSRF(inner)).ServeHTTP(rec, req)

		return rec.Code
	}

	if code := hit("10.0.0.1:1000"); code != http.StatusForbidden {
		t.Fatalf("ip1 bad CSRF = %d, want 403", code)
	}

	clock = clock.Add(time.Second)

	for range 3 {
		if code := hit("10.0.0.2:1000"); code != http.StatusForbidden {
			t.Fatalf("ip2 bad CSRF = %d, want 403", code)
		}
	}

	clock = clock.Add(time.Second)

	for _, remote := range []string{"10.0.0.3:1000", "10.0.0.4:1000"} {
		if code := hit(remote); code != http.StatusForbidden {
			t.Fatalf("%s bad CSRF = %d, want 403", remote, code)
		}
	}

	clock = clock.Add(time.Second)

	// Fifth key over the cap: the oldest (ip1) is evicted, the live ip2
	// lockout survives.
	if code := hit("10.0.0.5:1000"); code != http.StatusForbidden {
		t.Fatalf("ip5 bad CSRF = %d, want 403", code)
	}

	if l.limiter.Len() != 4 {
		t.Fatalf("strikes map holds %d entries, want capped at 4", l.limiter.Len())
	}

	if l.limiter.Has("10.0.0.1") {
		t.Fatal("least-recently-active entry survived the cap")
	}

	for _, ip := range []string{"10.0.0.2", "10.0.0.3", "10.0.0.4", "10.0.0.5"} {
		if !l.limiter.Has(ip) {
			t.Fatalf("%s was evicted; want it retained", ip)
		}
	}

	if code := hit("10.0.0.2:1000"); code != http.StatusTooManyRequests {
		t.Fatalf("locked ip2 after bound = %d, want 429 (lockout must survive eviction)", code)
	}

	// Idle sweep: without ever re-contacting ip3/ip4/ip5, they vanish once
	// idle past idleKeep while the still-locked ip2 stays (lockout is 1h,
	// the idle horizon 10min).
	clock = clock.Add(11 * time.Minute)

	if code := hit("10.0.0.6:1000"); code != http.StatusForbidden {
		t.Fatalf("ip6 bad CSRF = %d, want 403", code)
	}

	if l.limiter.Len() != 2 {
		t.Fatalf(
			"after idle sweep the map holds %d entries, want 2 (locked + new)",
			l.limiter.Len(),
		)
	}

	if !l.limiter.Has("10.0.0.2") {
		t.Fatal("locked entry was swept while its lockout was live")
	}

	if code := hit("10.0.0.2:1000"); code != http.StatusTooManyRequests {
		t.Fatalf("locked ip2 after sweep = %d, want 429", code)
	}
}

// TestSSEHeartbeatStopsBeforeHandlerExit pins the crash fix: an SSE client
// disconnecting while heartbeats are in flight must never panic the test
// process. Before the fix, the heartbeat goroutine outlived the handler
// and Flushed a response net/http had already torn down — a nil-pointer
// SIGSEGV in a goroutine net/http cannot recover (kills a real serve
// process; caught by CI on 2026-09-09).
func TestSSEHeartbeatStopsBeforeHandlerExit(t *testing.T) {
	srv, s := newTestServer(t)
	// Fast heartbeat: maximize the chance a tick lands inside the
	// handler-exit window the old code left open.
	srv.cfg.Heartbeat = 5 * time.Millisecond

	// The per-collect deadline is a hang guard, not the pin: it must cover
	// connect + first snapshot render, whose loaded tail (full -race suite
	// contending for 4 cores) spiked past 30ms and flaked "context deadline
	// exceeded" three windows running. 250ms keeps ~10x headroom over that
	// tail while the 5ms heartbeat still stacks ~50 ticks per stream; ten
	// disconnect cycles are ample for a goroutine-lifecycle race.
	const collectBudget = 250 * time.Millisecond

	handler := srv.Handler()

	for range 10 {
		ssetest.CollectWithTimeout(t, handler, collectBudget, ssetest.WithPath("/api/events"))
	}

	// Disconnected mid-heartbeat repeatedly; the process surviving to this
	// line (no SIGSEGV) IS the assertion. Keep one enqueue so snapshots
	// render real state.
	enqueue(t, s, "sh", "hb")
	ssetest.CollectWithTimeout(t, handler, collectBudget, ssetest.WithPath("/api/events"))
}

// pollStats fetches /api/stats until want holds or the budget is spent.
func pollStats(
	t *testing.T,
	srv *Server,
	want func(map[string]int) bool,
	what string,
) map[string]int {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)

	for {
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/stats", nil))

		if rec.Code == http.StatusOK {
			var stats map[string]int
			if err := json.Unmarshal(rec.Body.Bytes(), &stats); err == nil && want(stats) {
				return stats
			}
		}

		if time.Now().After(deadline) {
			t.Fatalf("stats never %s (last body: %s)", what, rec.Body)
		}

		time.Sleep(20 * time.Millisecond)
	}
}

// TestStatsReadFromReadModel pins the ADR-0019 S3 live path end to end:
// runReadModel folds the journal into the projection and replaces the hand
// tailer, the stats reads come off the projection, facts appended after
// startup still converge through the watcher-driven hub wake, and the
// model's lifetime ends with the run.
// testPump adapts the composition root's ProjectionRuntime to the
// webui.ProjectionPump seam exactly like cmd/tq's serve wiring does
// (test-only twin of the production adapter).
type testPump struct {
	rt *composition.ProjectionRuntime
}

func (p *testPump) Model() *readmodel.Model { return p.rt.Model }

func (p *testPump) Run(ctx context.Context, notify func(cursor int64)) error {
	defer func() { _ = p.rt.Close() }()

	if err := p.rt.Host.Start(ctx); err != nil {
		return err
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

func TestStatsReadFromReadModel(t *testing.T) {
	s := newTestStore(t)

	deployment := config.SQLite(filepath.Join(t.TempDir(), "q.db"))
	modelPath := readmodel.PathFor(deployment.DBPath)

	rt, err := composition.NewProjectionRuntime(context.Background(), s, deployment)
	if err != nil {
		t.Fatalf("NewProjectionRuntime: %v", err)
	}

	srv := New(s, Config{
		Addr:          "127.0.0.1:0",
		Poll:          20 * time.Millisecond,
		Heartbeat:     100 * time.Millisecond,
		ReadModelPath: modelPath,
		Pump:          &testPump{rt: rt},
	})

	enqueue(t, s, "sh", "demo")
	enqueue(t, s, "sh", "demo")

	ctx, stop := context.WithCancel(t.Context())

	tailDone := make(chan struct{})

	go func() {
		defer close(tailDone)

		_ = srv.runReadModel(ctx)
	}()

	stats := pollStats(t, srv, func(m map[string]int) bool {
		return m["pending"] == 2 && m["total"] == 2
	}, "converged on the two enqueued tasks")

	if stats["completed"] != 0 || stats["dead"] != 0 {
		t.Errorf("stats = %v, want zero-filled missing statuses", stats)
	}

	enqueue(t, s, "sh", "demo")

	pollStats(t, srv, func(m map[string]int) bool {
		return m["pending"] == 3 && m["total"] == 3
	}, "picked up the post-startup enqueue")

	stop()
	<-tailDone

	if srv.model.Load() != nil {
		t.Error("read model still installed after runReadModel returned")
	}
}

// TestLoopSuspectSegmentRendersFromSnapshot pins the M10 churn lamp: the
// nowband meta counts loop suspects (claim count beyond
// queue.ClaimAnomalyThreshold) only while such a task exists, and the
// marker class stays a stable hook for tests and CSS.
func TestLoopSuspectSegmentRendersFromSnapshot(t *testing.T) {
	srv, s := newTestServer(t)

	ctx := context.Background()

	// No churn: no segment.
	fresh := enqueue(t, s, "sh", "demo")

	data, err := srv.loadSnapshot(ctx, FilterState{})
	if err != nil {
		t.Fatalf("loadSnapshot: %v", err)
	}

	if data.LoopSuspects != 0 {
		t.Fatalf("loopSuspects = %d, want 0 with only a fresh task", data.LoopSuspects)
	}

	if stats := renderComponent(
		ctx,
		StatusCards(data),
	); strings.Contains(
		stats,
		"card-loopsuspect",
	) {
		t.Error("stats fragment shows a loop-suspect segment with no churn")
	}

	// Get the fresh task out of the way so the claims below hit the agent
	// task (claims are priority/age ordered, no filter).
	if err := s.Cancel(ctx, fresh.ID, "test: out of the way"); err != nil {
		t.Fatalf("cancel fresh: %v", err)
	}

	// Churn: one task through threshold+1 claim/requeue cycles.
	tk := enqueue(t, s, "agent", "demo")

	for i := range queue.ClaimAnomalyThreshold + 1 {
		_, claim, err := s.ClaimDue(ctx, "w1", time.Minute)
		if err != nil {
			t.Fatalf("claim %d: %v", i+1, err)
		}

		if err := s.Requeue(ctx, tk.ID, claim, "env refused", 0, false, "preflight", ""); err != nil {
			t.Fatalf("requeue %d: %v", i+1, err)
		}
	}

	data, err = srv.loadSnapshot(ctx, FilterState{})
	if err != nil {
		t.Fatalf("loadSnapshot: %v", err)
	}

	if data.LoopSuspects != 1 {
		t.Fatalf(
			"loopSuspects = %d, want 1 after %d claims",
			data.LoopSuspects,
			queue.ClaimAnomalyThreshold+1,
		)
	}

	stats := renderComponent(ctx, StatusCards(data))
	for _, want := range []string{"card-loopsuspect", "loop suspects 1"} {
		if !strings.Contains(stats, want) {
			t.Errorf("stats fragment missing %q", want)
		}
	}
}

// TestStrandedLampRendersFromDepState pins the stranded lamp (M14): a
// pending task whose dependency is dead lights it; a completed dependency
// does not (that task is merely waiting for a normal claim).
func TestStrandedLampRendersFromDepState(t *testing.T) {
	t.Parallel()

	srv, s := newTestServer(t)
	ctx := context.Background()

	deadChild := enqueue(t, s, "sh", "demo")
	if err := s.Cancel(ctx, deadChild.ID, "no longer needed"); err != nil {
		t.Fatalf("cancel dep: %v", err)
	}

	stranded := task.New{Type: "sh", Payload: jsontext.Value(`"x"`), Deps: []task.ID{deadChild.ID}}
	if _, err := s.Enqueue(ctx, stranded); err != nil {
		t.Fatalf("enqueue stranded: %v", err)
	}

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil))

	if body := rec.Body.String(); !strings.Contains(body, "stranded 1") {
		t.Errorf("dashboard missing the stranded lamp (want `stranded 1`)")
	}

	// A completed dependency is a normal wait, not a stranding.
	healthy := enqueue(t, s, "sh", "demo")

	waiter := task.New{Type: "sh", Payload: jsontext.Value(`"x"`), Deps: []task.ID{healthy.ID}}
	if _, err := s.Enqueue(ctx, waiter); err != nil {
		t.Fatalf("enqueue waiter: %v", err)
	}

	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil))

	if body := rec.Body.String(); strings.Contains(body, "stranded 2") {
		t.Errorf("completed dependency counted as stranding")
	}
}
