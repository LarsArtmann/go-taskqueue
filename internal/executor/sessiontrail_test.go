package executor

import (
	"context"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/larsartmann/go-taskqueue/internal/journal"
	"github.com/larsartmann/go-taskqueue/internal/queue"
	"github.com/larsartmann/go-taskqueue/internal/task"
)

// fakeTrail is the in-memory FactTrailReader the retry-ladder tests use:
// it hands back the facts it was built with and ignores the limit.
type fakeTrail struct {
	facts []journal.Fact
	err   error
}

func (f *fakeTrail) FactsForTask(_ context.Context, _ string, _ int) ([]journal.Fact, error) {
	return f.facts, f.err
}

// requeuedFact builds a task.requeued fact whose detail carries the given
// evidence; an empty Session marshals as an absent "session" key.
func requeuedFact(t *testing.T, evidence queue.RequeueEvidence) journal.Fact {
	t.Helper()

	raw, err := json.Marshal(evidence)
	if err != nil {
		t.Fatalf("marshal requeue evidence: %v", err)
	}

	return journal.Fact{Type: journal.Requeued, Detail: raw}
}

// failedFact builds a task.failed fact whose detail carries the given
// evidence; an empty Session marshals as an absent "session" key.
func failedFact(t *testing.T, evidence FailureEvidence) journal.Fact {
	t.Helper()

	raw, err := json.Marshal(evidence)
	if err != nil {
		t.Fatalf("marshal failure evidence: %v", err)
	}

	return journal.Fact{Type: journal.Failed, Detail: raw}
}

func TestLastSessionFromTrail(t *testing.T) {
	t.Parallel()

	// The trails are in seq order (oldest first); the scan walks backward,
	// so the NEWEST fact that carries a session answers.
	tests := []struct {
		name  string
		trail []journal.Fact
		want  string
	}{
		{
			name: "newest requeued fact carries the session",
			trail: []journal.Fact{
				failedFact(t, FailureEvidence{Stage: "agent", Session: "older-failed-id"}),
				requeuedFact(t, queue.RequeueEvidence{Reason: "retry", Session: "journal-id"}),
			},
			want: "journal-id",
		},
		{
			name: "newest requeued without session, older failed fact wins",
			trail: []journal.Fact{
				failedFact(t, FailureEvidence{Stage: "agent", Session: "older-id"}),
				requeuedFact(t, queue.RequeueEvidence{Reason: "retry"}),
			},
			want: "older-id",
		},
		{
			name:  "only a failed fact with a session",
			trail: []journal.Fact{failedFact(t, FailureEvidence{Stage: "verify", Session: "only-failed-id"})},
			want:  "only-failed-id",
		},
		{
			name: "invalid JSON detail is skipped, older fact wins",
			trail: []journal.Fact{
				requeuedFact(t, queue.RequeueEvidence{Reason: "retry", Session: "older-good-id"}),
				{Type: journal.Requeued, Detail: []byte("{not json")},
			},
			want: "older-good-id",
		},
		{
			name: "no fact carries a session",
			trail: []journal.Fact{
				failedFact(t, FailureEvidence{Stage: "agent"}),
				requeuedFact(t, queue.RequeueEvidence{Reason: "retry"}),
			},
			want: "",
		},
		{
			name:  "empty trail",
			trail: nil,
			want:  "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := LastSessionFromTrail(tt.trail); got != tt.want {
				t.Fatalf("LastSessionFromTrail = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestWithFactTrail(t *testing.T) {
	t.Parallel()

	if got := FactTrailFrom(context.Background()); got != nil {
		t.Fatalf("FactTrailFrom without a reader = %v, want nil", got)
	}

	reader := &fakeTrail{}
	if got := FactTrailFrom(WithFactTrail(context.Background(), reader)); got != reader {
		t.Fatalf("FactTrailFrom = %v, want the exact reader WithFactTrail stored", got)
	}
}

func TestRetrySessionPrefersJournalOverSidecar(t *testing.T) {
	logDir := t.TempDir()
	t.Setenv("TQ_LOG_DIR", logDir)

	tk := task.Task{ID: task.ID("t-journal"), Attempts: 1}
	if err := os.WriteFile(
		filepath.Join(logDir, tk.ID.String()+".log"),
		[]byte("work output\nsession: sidecar-id\n"),
		0o644,
	); err != nil {
		t.Fatalf("write sidecar: %v", err)
	}

	journalKnows := &fakeTrail{facts: []journal.Fact{
		requeuedFact(t, queue.RequeueEvidence{Reason: "retry", Session: "journal-id"}),
	}}

	if got := retrySession(WithFactTrail(context.Background(), journalKnows), tk); got != "journal-id" {
		t.Fatalf("retrySession = %q, want journal-id (the journal fact outranks the sidecar)", got)
	}

	// Trail facts that carry no session: the sidecar fallback stays intact.
	journalSilent := &fakeTrail{facts: []journal.Fact{
		requeuedFact(t, queue.RequeueEvidence{Reason: "retry"}),
	}}
	if got := retrySession(WithFactTrail(context.Background(), journalSilent), tk); got != "sidecar-id" {
		t.Fatalf("retrySession = %q, want sidecar-id (no fact carries a session, fallback intact)", got)
	}

	// A trail read error falls through to the sidecar too.
	journalBroken := &fakeTrail{err: errors.New("journal down")}
	if got := retrySession(WithFactTrail(context.Background(), journalBroken), tk); got != "sidecar-id" {
		t.Fatalf("retrySession = %q, want sidecar-id (read error falls through to the sidecar)", got)
	}

	// No reader on the context: the sidecar-only behavior is unchanged.
	if got := retrySession(context.Background(), tk); got != "sidecar-id" {
		t.Fatalf("retrySession = %q, want sidecar-id (no trail reader rides the context)", got)
	}

	// Second burned retry goes fresh even when the journal knows a session.
	tk.Attempts = 2
	if got := retrySession(WithFactTrail(context.Background(), journalKnows), tk); got != "" {
		t.Fatalf("retrySession = %q, want empty (fresh rung outranks the journal)", got)
	}
}
