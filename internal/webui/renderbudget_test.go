package webui

// Render-budget guard (WebUI/UX review follow-ups 2026-11-28, item 1):
// the 537-row / 26,927-pixel DLQ shipped and stayed because nothing in CI
// could notice an unbounded render. This file pins the server-side truth —
// a seeded journal renders bounded rows everywhere — while
// browser_test.go pins what a real browser actually lays out (document
// height, horizontal overflow). The journal is seeded at incident scale:
// 537 dead tasks with long error messages, 220 pending tasks, and a fact
// journal well past one feed window. One completed and one requeued seed
// ride on top (2026-11-29): the retuned success/warning fact tones only
// render for those fact types, and this is the journal the axe a11y gate
// scans — without them axe's color-contrast rule never sees those tones
// (the tone arithmetic itself is pinned in facttone_test.go).

import (
	"context"
	"encoding/json/jsontext"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/larsartmann/go-taskqueue/internal/queue/sqlite"
	"github.com/larsartmann/go-taskqueue/internal/task"
)

// seedScale mirrors the incident the guard exists for: enough dead rows
// that any unbounded DLQ render blows the budget, and enough pending work
// that the paged table and the active strip both fill.
const (
	seedDeadTasks    = 537
	seedPendingTasks = 220
)

// seedLongError is longer than the 38ch error-cell clamp so an unbounded
// render of the FULL message is visible in any width/height budget.
const seedLongError = "boom: permanent failure while reconciling the ledger after a very long data-less window — this message is deliberately far longer than the clamp"

// seedBudgetJournal fills the store with 537 dead and 220 pending tasks,
// each enqueue/fail appending facts so the feed window overflows too. It
// returns the completed tone seed's id so a caller can open its detail
// page (the one surface that paints the library Scrollback success tone).
func seedBudgetJournal(t *testing.T, s *sqlite.Store) string {
	t.Helper()

	ctx := context.Background()

	for i := range seedDeadTasks {
		tk, err := s.Enqueue(ctx, task.New{
			Type:        "agent",
			Project:     "demo",
			Payload:     []byte(`"echo hi"`),
			MaxAttempts: 1,
		})
		if err != nil {
			t.Fatalf("Enqueue dead %d: %v", i, err)
		}

		_, claim, err := s.ClaimDue(ctx, "budget-seed", time.Minute)
		if err != nil {
			t.Fatalf("ClaimDue dead %d: %v", i, err)
		}

		if err := s.Fail(ctx, tk.ID, claim, seedLongError, 0, nil); err != nil {
			t.Fatalf("Fail dead %d: %v", i, err)
		}
	}

	for i := range seedPendingTasks {
		if _, err := s.Enqueue(ctx, task.New{
			Type:    "sh",
			Project: "demo",
			Payload: []byte(`"true"`),
		}); err != nil {
			t.Fatalf("Enqueue pending %d: %v", i, err)
		}
	}

	// The tone seeds go LAST so their facts are the newest and land in
	// the feed window the axe gate scans: task.completed renders the
	// success tone, task.requeued the warning one — the two retuned
	// classes no other seeded fact type exercises. Each claim filters on
	// a unique type: ClaimDue would otherwise take the oldest pending
	// seed, and the lease would not match the task being finalized.
	tk, err := s.Enqueue(ctx, task.New{
		Type:    "seed-complete",
		Project: "demo",
		Payload: []byte(`"true"`),
	})
	if err != nil {
		t.Fatalf("Enqueue completed seed: %v", err)
	}

	completedID := string(tk.ID)

	_, claim, err := s.ClaimDueTypes(ctx, "budget-seed", time.Minute, []string{"seed-complete"})
	if err != nil {
		t.Fatalf("ClaimDue completed seed: %v", err)
	}

	if err := s.Complete(ctx, tk.ID, claim, jsontext.Value(`"seed ok"`)); err != nil {
		t.Fatalf("Complete completed seed: %v", err)
	}

	tk, err = s.Enqueue(ctx, task.New{
		Type:    "seed-requeue",
		Project: "demo",
		Payload: []byte(`"true"`),
	})
	if err != nil {
		t.Fatalf("Enqueue requeue seed: %v", err)
	}

	_, claim, err = s.ClaimDueTypes(ctx, "budget-seed", time.Minute, []string{"seed-requeue"})
	if err != nil {
		t.Fatalf("ClaimDue requeue seed: %v", err)
	}

	if err := s.Requeue(
		ctx,
		tk.ID,
		claim,
		"seed: transient requeue for tone coverage",
		time.Minute,
		false,
		"",
		"",
	); err != nil {
		t.Fatalf("Requeue requeue seed: %v", err)
	}

	return completedID
}

// seededFixtureServer starts a full webui server over a seeded journal
// and returns it plus one dead task id (the danger/warning detail pane)
// and one completed task id (the library-success-tone detail pane).
func seededFixtureServer(t *testing.T) (*httptest.Server, string, string) {
	t.Helper()

	srv, s := newTestServer(t)
	completedID := seedBudgetJournal(t, s)

	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	id := firstTaskHref(t, rec.Body.String(), `id="frag-dlq"`, `id="sec-metrics"`)

	return ts, id, completedID
}

var taskHrefRe = regexp.MustCompile(`/task/([0-9a-f]+)`)

// bodySlice returns body between two markers: the slice starts at
// startMarker and ends at the first endMarker after it (the whole tail
// when endMarker is empty). Either marker absent from its expected side
// Fatals: a drifted marker must never silently widen the slice to an
// unbounded tail. Fragment-scoped assertions slice against this so a
// marker OUTSIDE the fragment can never pass for content.
func bodySlice(t *testing.T, body, startMarker, endMarker string) string {
	t.Helper()

	start := strings.Index(body, startMarker)
	if start < 0 {
		t.Fatalf("start marker %q not found in page", startMarker)
	}

	rest := body[start:]
	if endMarker != "" {
		end := strings.Index(rest, endMarker)
		if end < 0 {
			t.Fatalf("end marker %q not found after %q — slice silently widens", endMarker, startMarker)
		}

		rest = rest[:end]
	}

	return rest
}

// firstTaskHref returns the first /task/ href inside a body slice.
func firstTaskHref(t *testing.T, body, startMarker, endMarker string) string {
	t.Helper()

	m := taskHrefRe.FindStringSubmatch(bodySlice(t, body, startMarker, endMarker))
	if m == nil {
		t.Fatalf("no /task/ href inside %q slice", startMarker)
	}

	return m[1]
}

// taskHrefs returns the DISTINCT task ids linked inside a body slice. One
// row renders exactly one /task/ link, so distinct hrefs == rendered rows.
func taskHrefs(t *testing.T, body, startMarker, endMarker string) []string {
	t.Helper()

	rest := bodySlice(t, body, startMarker, endMarker)
	if rest == "" {
		return nil
	}

	seen := make(map[string]struct{})
	ids := make([]string, 0, 64)

	for _, m := range taskHrefRe.FindAllStringSubmatch(rest, -1) {
		if _, ok := seen[m[1]]; ok {
			continue
		}

		seen[m[1]] = struct{}{}
		ids = append(ids, m[1])
	}

	return ids
}

// countFeedLines counts rendered fact-feed lines in the frag-feed slice.
func countFeedLines(body string) int {
	start := strings.Index(body, `id="frag-feed"`)
	if start < 0 {
		return -1
	}

	return strings.Count(body[start:], `data-fact-type`)
}

// TestRenderBudgetSeededCounts pins the server-side half of the render
// budget on the incident-scale seeded journal: the DLQ window stays at
// deadTableLimit rows, the paged task table at taskTableLimit rows (the
// active strip adds at most activeStripLimit more), and the fact feed at
// exactly factFeedLen lines. Rows are counted as distinct /task/ hrefs —
// one row renders one link, headers render none.
func TestRenderBudgetSeededCounts(t *testing.T) {
	srv, s := newTestServer(t)
	_ = seedBudgetJournal(t, s)

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /: rc=%d", rec.Code)
	}

	body := rec.Body.String()

	table := taskHrefs(t, body, `id="frag-table"`, `id="sec-dlq"`)
	if len(table) == 0 {
		t.Fatal("table slice empty — the seeded paged task table rendered no rows")
	}

	boundTable := taskTableLimit + activeStripLimit
	if len(table) > boundTable {
		t.Errorf("task table rendered %d rows, bound is %d (paged page %d + active strip %d)",
			len(table), boundTable, taskTableLimit, activeStripLimit)
	}

	dlq := taskHrefs(t, body, `id="frag-dlq"`, `id="sec-metrics"`)
	if len(dlq) == 0 {
		t.Fatal("dlq slice empty — the seeded dead-letter window rendered no rows")
	}

	if len(dlq) > deadTableLimit {
		t.Errorf("DLQ rendered %d rows, bound is deadTableLimit=%d", len(dlq), deadTableLimit)
	}

	if feed := countFeedLines(body); feed != factFeedLen {
		t.Errorf("fact feed rendered %d lines, want exactly factFeedLen=%d", feed, factFeedLen)
	}

	// The seeded journal is incident-scale: the bounds must BIND (a seed
	// too small would pass an unbounded renderer too).
	if len(dlq) != deadTableLimit {
		t.Errorf(
			"seed must saturate the DLQ window to make the bound meaningful: got %d rows, want %d",
			len(dlq),
			deadTableLimit,
		)
	}

	// The tone seeds must actually reach the rendered feed window — that
	// is the fixture the axe a11y gate measures the retuned success/
	// warning fact tones on, and this is the server-side proof (browser
	// gates skip where no chromium runs). The greps are SLICE-SCOPED to
	// the frag-feed fragment: the attribute renders only in FactFeed
	// today, and slicing keeps a future second data-fact-type consumer
	// from silently loosening the pin. agent-pane is the first layout
	// element after sec-feed in BOTH layout variants; a missing marker
	// Fatals inside bodySlice, so the scoping cannot loosen silently
	// in either direction.
	feed := bodySlice(t, body, `id="frag-feed"`, `id="agent-pane"`)
	if len(feed) == 0 {
		t.Fatal("frag-feed slice empty — layout lost the feed")
	}

	for _, factType := range []string{"task.completed", "task.requeued"} {
		if !strings.Contains(feed, `data-fact-type="`+factType+`"`) {
			t.Errorf("rendered feed missing the %s tone seed — axe never sees that fact type", factType)
		}
	}

	// Board and detail pages must render too (they ride the same journal).
	for _, path := range []string{"/?view=board", "/task/" + dlq[0]} {
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))

		if rec.Code != http.StatusOK {
			t.Errorf("GET %s: rc=%d", path, rec.Code)
		}
	}

	if !slices.Contains(table, dlq[0]) {
		t.Errorf("dead task %s missing from the paged table (severity order should rank dead first)", dlq[0])
	}
}
