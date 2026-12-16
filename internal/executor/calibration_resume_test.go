package executor

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/larsartmann/go-taskqueue/internal/task"
)

// TestCalibrationRowCarriesResumeShape pins the resume shape on the
// calibration dataset: when the attempt resumed a session that already
// produced model output, both the completion row and the failure row
// carry the resumed_session and prior_first_token texts, and both decode
// back into a CalibrationRow with those values, so the retry-ladder rule
// (resume only a session with prior output) can be tuned from data.
func TestCalibrationRowCarriesResumeShape(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TQ_LOG_DIR", dir)

	ctx, sink := NewSink(context.Background())
	SetSessionResume(ctx, true, "yes")

	id := task.NewID()

	recordCalibration(sink, "agent", id, nil, nil)
	RecordCalibrationFailure("agent", id, nil, sink)

	rows := readCalibrationRows(t, dir)
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(rows))
	}

	for _, row := range rows {
		if !row.ResumedSession || row.PriorFirstToken != "yes" {
			t.Fatalf("row %s resume shape = %v/%q, want true/yes", row.Kind, row.ResumedSession, row.PriorFirstToken)
		}
	}

	raw, err := os.ReadFile(filepath.Join(dir, CalibrationDataset))
	if err != nil {
		t.Fatalf("read dataset: %v", err)
	}

	for line := range strings.SplitSeq(strings.TrimSpace(string(raw)), "\n") {
		if !strings.Contains(line, `"resumed_session":true`) || !strings.Contains(line, `"prior_first_token":"yes"`) {
			t.Fatalf("row %s misses the resume shape texts", line)
		}
	}
}

// TestCalibrationRowFreshRunOmitsResumeShape pins the omission contract:
// an attempt that resumed nothing writes rows without either resume
// field (absent means a fresh run), and a nil sink behaves the same
// without panicking.
func TestCalibrationRowFreshRunOmitsResumeShape(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TQ_LOG_DIR", dir)

	_, sink := NewSink(context.Background())

	id := task.NewID()

	recordCalibration(sink, "agent", id, nil, nil)
	RecordCalibrationFailure("agent", id, nil, sink)
	recordCalibration(nil, "agent", id, nil, nil)
	RecordCalibrationFailure("agent", id, nil, nil)

	rows := readCalibrationRows(t, dir)
	if len(rows) != 4 {
		t.Fatalf("rows = %d, want 4", len(rows))
	}

	for _, row := range rows {
		if row.ResumedSession || row.PriorFirstToken != "" {
			t.Fatalf(
				"fresh row %s carries resume shape = %v/%q, want absent",
				row.Kind,
				row.ResumedSession,
				row.PriorFirstToken,
			)
		}
	}

	raw, err := os.ReadFile(filepath.Join(dir, CalibrationDataset))
	if err != nil {
		t.Fatalf("read dataset: %v", err)
	}

	for line := range strings.SplitSeq(strings.TrimSpace(string(raw)), "\n") {
		if strings.Contains(line, `"resumed_session"`) || strings.Contains(line, `"prior_first_token"`) {
			t.Fatalf("fresh row %s carries a resume shape key", line)
		}
	}
}

// TestCalibrationRowFreshAfterNoProgress pins the verdict that sent an
// attempt fresh: the ladder picked a session that never produced model
// output, so the row says resumed_session absent (false) with
// prior_first_token "no", which is what tells this fresh cause apart from
// "no previous session".
func TestCalibrationRowFreshAfterNoProgress(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TQ_LOG_DIR", dir)

	ctx, sink := NewSink(context.Background())
	SetSessionResume(ctx, false, "no")

	id := task.NewID()

	recordCalibration(sink, "agent", id, nil, nil)
	RecordCalibrationFailure("agent", id, nil, sink)

	rows := readCalibrationRows(t, dir)
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(rows))
	}

	for _, row := range rows {
		if row.ResumedSession || row.PriorFirstToken != "no" {
			t.Fatalf("row %s resume shape = %v/%q, want absent/no", row.Kind, row.ResumedSession, row.PriorFirstToken)
		}
	}

	raw, err := os.ReadFile(filepath.Join(dir, CalibrationDataset))
	if err != nil {
		t.Fatalf("read dataset: %v", err)
	}

	for line := range strings.SplitSeq(strings.TrimSpace(string(raw)), "\n") {
		if strings.Contains(line, `"resumed_session"`) || !strings.Contains(line, `"prior_first_token":"no"`) {
			t.Fatalf("row %s misses the fresh-after-no-progress shape", line)
		}
	}
}

// TestCalibrationRowResumeUnknownProgress pins the unreadable-session
// verdict: a resumed attempt whose prior progress could not be read still
// says resumed_session true, with prior_first_token "unknown", so the
// tuning rules can separate unresumable evidence from fresh runs.
func TestCalibrationRowResumeUnknownProgress(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TQ_LOG_DIR", dir)

	ctx, sink := NewSink(context.Background())
	SetSessionResume(ctx, true, "unknown")

	recordCalibration(sink, "agent", task.NewID(), nil, nil)

	raw, err := os.ReadFile(filepath.Join(dir, CalibrationDataset))
	if err != nil {
		t.Fatalf("read dataset: %v", err)
	}

	line := strings.TrimSpace(string(raw))
	if !strings.Contains(line, `"resumed_session":true`) || !strings.Contains(line, `"prior_first_token":"unknown"`) {
		t.Fatalf("row %s misses the unknown-progress shape texts", line)
	}
}
