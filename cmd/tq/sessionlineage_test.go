package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/larsartmann/go-taskqueue/internal/executor"
	"github.com/larsartmann/go-taskqueue/internal/journal"
	"github.com/larsartmann/go-taskqueue/internal/queue"
)

// lineageDetail marshals one fact detail for the sessionLineage tests,
// failing the test instead of returning bytes every call site would have
// to check.
func lineageDetail(t *testing.T, detail any) []byte {
	t.Helper()

	raw, err := json.Marshal(detail)
	if err != nil {
		t.Fatalf("marshal detail: %v", err)
	}

	return raw
}

// TestSessionLineage pins the stop semantics: first-seen order, verbatim
// session ids, EndsAs from the last naming fact, and the skip rules for
// facts that name no session or carry an unparsable detail.
func TestSessionLineage(t *testing.T) {
	// Times are built in the local zone so stored First/Last compare
	// equal on any machine.
	base := time.Date(2026, 12, 14, 9, 15, 0, 0, time.Local)

	tests := []struct {
		name  string
		facts []journal.Fact
		want  []sessionStop
	}{
		{
			name:  "no facts",
			facts: nil,
			want:  nil,
		},
		{
			name: "facts without session keys",
			facts: []journal.Fact{
				{Type: journal.Requeued, TaskID: "t1", Time: base, Detail: lineageDetail(t, queue.RequeueEvidence{})},
				{Type: journal.Requeued, TaskID: "t1", Time: base.Add(1 * time.Minute)},
				{
					Type:   journal.Failed,
					TaskID: "t1",
					Time:   base.Add(2 * time.Minute),
					Detail: lineageDetail(t, executor.FailureEvidence{Stage: "command"}),
				},
				{
					Type:   journal.Completed,
					TaskID: "t1",
					Time:   base.Add(3 * time.Minute),
					Detail: lineageDetail(t, map[string]int{"exit_code": 0}),
				},
				{
					Type:   journal.Parked,
					TaskID: "t1",
					Time:   base.Add(4 * time.Minute),
					Detail: lineageDetail(t, map[string]string{"by": "operator"}),
				},
			},
			want: nil,
		},
		{
			name: "one requeued fact with session A",
			facts: []journal.Fact{
				{
					Type:   journal.Requeued,
					TaskID: "t1",
					Time:   base,
					Detail: lineageDetail(t, queue.RequeueEvidence{Session: "sess-aaaa"}),
				},
			},
			want: []sessionStop{
				{Session: "sess-aaaa", First: base, Last: base, Facts: 1, EndsAs: "task.requeued"},
			},
		},
		{
			name: "A requeued, A failed, B completed",
			facts: []journal.Fact{
				{
					Type:   journal.Requeued,
					TaskID: "t1",
					Time:   base,
					Detail: lineageDetail(t, queue.RequeueEvidence{Session: "sess-aaaa"}),
				},
				{
					Type:   journal.Failed,
					TaskID: "t1",
					Time:   base.Add(10 * time.Minute),
					Detail: lineageDetail(t, executor.FailureEvidence{Stage: "agent", Session: "sess-aaaa"}),
				},
				{
					Type:   journal.Completed,
					TaskID: "t1",
					Time:   base.Add(20 * time.Minute),
					Detail: lineageDetail(t, map[string]string{"session_id": "sess-bbbb"}),
				},
			},
			want: []sessionStop{
				{Session: "sess-aaaa", First: base, Last: base.Add(10 * time.Minute), Facts: 2, EndsAs: "task.failed"},
				{
					Session: "sess-bbbb",
					First:   base.Add(20 * time.Minute),
					Last:    base.Add(20 * time.Minute),
					Facts:   1,
					EndsAs:  "task.completed",
				},
			},
		},
		{
			name: "unparsable details are skipped",
			facts: []journal.Fact{
				{
					Type:   journal.Requeued,
					TaskID: "t1",
					Time:   base,
					Detail: lineageDetail(t, queue.RequeueEvidence{Session: "sess-aaaa"}),
				},
				{Type: journal.Failed, TaskID: "t1", Time: base.Add(10 * time.Minute), Detail: []byte("{not-json")},
				{Type: journal.Completed, TaskID: "t1", Time: base.Add(20 * time.Minute), Detail: []byte("[]")},
			},
			want: []sessionStop{
				// The failed and completed facts never happened for the
				// lineage: stop A keeps its requeued ending instead of a
				// guessed one.
				{Session: "sess-aaaa", First: base, Last: base, Facts: 1, EndsAs: "task.requeued"},
			},
		},
		{
			name: "same session with different casing are two sessions",
			facts: []journal.Fact{
				{
					Type:   journal.Requeued,
					TaskID: "t1",
					Time:   base,
					Detail: lineageDetail(t, queue.RequeueEvidence{Session: "Sess-Aa"}),
				},
				{
					Type:   journal.Failed,
					TaskID: "t1",
					Time:   base.Add(10 * time.Minute),
					Detail: lineageDetail(t, executor.FailureEvidence{Session: "sess-aa"}),
				},
			},
			want: []sessionStop{
				{Session: "Sess-Aa", First: base, Last: base, Facts: 1, EndsAs: "task.requeued"},
				{
					Session: "sess-aa",
					First:   base.Add(10 * time.Minute),
					Last:    base.Add(10 * time.Minute),
					Facts:   1,
					EndsAs:  "task.failed",
				},
			},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := sessionLineage(testCase.facts)

			if testCase.want == nil {
				if got != nil {
					t.Fatalf("sessionLineage = %+v, want nil", got)
				}

				return
			}

			if len(got) != len(testCase.want) {
				t.Fatalf("sessionLineage = %+v, want %d stops", got, len(testCase.want))
			}

			for position := range testCase.want {
				gotStop, wantStop := got[position], testCase.want[position]

				if gotStop.Session != wantStop.Session || gotStop.Facts != wantStop.Facts ||
					gotStop.EndsAs != wantStop.EndsAs ||
					!gotStop.First.Equal(wantStop.First) ||
					!gotStop.Last.Equal(wantStop.Last) {
					t.Fatalf("stop %d = %+v, want %+v", position, gotStop, wantStop)
				}
			}
		})
	}
}

// TestSessionLineageLines pins the rendering: the header shortens ids to
// 8 characters, a stop line carries the full id and its ending, and the
// time columns align across stops via the padded session column.
func TestSessionLineageLines(t *testing.T) {
	// Times are built in the local zone so the rendered strings match on
	// any machine (sessionLineageLines renders in local time).
	base := time.Date(2026, 12, 14, 9, 15, 0, 0, time.Local)

	if lines := sessionLineageLines(nil); lines != nil {
		t.Fatalf("sessionLineageLines(nil) = %q, want nil", lines)
	}

	if lines := sessionLineageLines([]sessionStop{}); lines != nil {
		t.Fatalf("sessionLineageLines(empty) = %q, want nil", lines)
	}

	one := []sessionStop{
		{Session: "abcdefgh1234", First: base, Last: base.Add(25 * time.Minute), Facts: 1, EndsAs: "task.completed"},
	}

	lines := sessionLineageLines(one)
	if len(lines) != 2 {
		t.Fatalf("one stop rendered %d lines, want header plus one stop: %q", len(lines), lines)
	}

	if lines[0] != "sessions: 1 (abcdefgh)" {
		t.Fatalf("header = %q, want %q", lines[0], "sessions: 1 (abcdefgh)")
	}

	wantStopLine := "abcdefgh1234  2026-12-14 09:15 -> 09:40  1 facts, last task.completed"
	if lines[1] != wantStopLine {
		t.Fatalf("stop line = %q, want %q", lines[1], wantStopLine)
	}

	two := []sessionStop{
		{Session: "abcdefgh1234", First: base, Last: base.Add(25 * time.Minute), Facts: 2, EndsAs: "task.failed"},
		{
			Session: "ijklmnop9876",
			First:   base.Add(30 * time.Minute),
			Last:    base.Add(55 * time.Minute),
			Facts:   1,
			EndsAs:  "task.completed",
		},
	}

	lines = sessionLineageLines(two)
	if len(lines) != 3 {
		t.Fatalf("two stops rendered %d lines, want header plus two stops: %q", len(lines), lines)
	}

	if lines[0] != "sessions: 2 (abcdefgh -> ijklmnop)" {
		t.Fatalf("header = %q, want %q", lines[0], "sessions: 2 (abcdefgh -> ijklmnop)")
	}

	if !strings.Contains(lines[1], "abcdefgh1234") || !strings.Contains(lines[1], "facts, last task.failed") {
		t.Fatalf("first stop line = %q, want the full id and the failed ending", lines[1])
	}

	if !strings.Contains(lines[2], "ijklmnop9876") || !strings.Contains(lines[2], "facts, last task.completed") {
		t.Fatalf("second stop line = %q, want the full id and the completed ending", lines[2])
	}

	if firstArrow, secondArrow := strings.Index(
		lines[1],
		" -> ",
	), strings.Index(
		lines[2],
		" -> ",
	); firstArrow != secondArrow {
		t.Fatalf("time columns misaligned: %q vs %q", lines[1], lines[2])
	}
}
