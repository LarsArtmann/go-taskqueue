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

// TestRetrySessionBurnedCountCutoff pins the fresh-session cutoff as a
// BURNED count, never a claim or park count: the ladder resumes the
// recorded session while Attempts ≤ 1 no matter how many NO-BURN parks
// (rate limit, network, owner question, crush-server death) came before,
// and goes fresh from the second burned retry on. A park requeue that
// advanced the cutoff would mint a fresh session per outage window —
// the exact DNS-outage session spam of 2026-11-17 (2026-12-12 audit §f17-19).
func TestRetrySessionBurnedCountCutoff(t *testing.T) {
	t.Parallel()

	park := func(class string) journal.Fact {
		return requeuedFact(t, queue.RequeueEvidence{
			Reason:  "parked",
			RetryIn: 60000,
			Class:   class,
			Session: "sess-parked",
		})
	}

	tests := []struct {
		name     string
		attempts int
		facts    []journal.Fact
		want     string
	}{
		{
			name:     "first claim after a rate-limit park resumes",
			attempts: 1,
			facts:    []journal.Fact{park(queue.RequeueClassRateLimit)},
			want:     "sess-parked",
		},
		{
			name:     "zero attempts (pre-burn claim shape) resumes",
			attempts: 0,
			facts:    []journal.Fact{park(queue.RequeueClassRateLimit)},
			want:     "sess-parked",
		},
		{
			name:     "network park after a burn still resumes",
			attempts: 1,
			facts: []journal.Fact{
				requeuedFact(t, queue.RequeueEvidence{Reason: "retry", Session: "sess-burned"}),
				park(queue.RequeueClassNetwork),
			},
			want: "sess-parked",
		},
		{
			name:     "question park after a burn still resumes",
			attempts: 1,
			facts:    []journal.Fact{park(queue.RequeueClassQuestion)},
			want:     "sess-parked",
		},
		{
			name:     "two burns go fresh",
			attempts: 2,
			facts:    []journal.Fact{park(queue.RequeueClassRateLimit)},
			want:     "",
		},
		{
			name:     "three burns stay fresh",
			attempts: 3,
			facts:    []journal.Fact{park(queue.RequeueClassRateLimit)},
			want:     "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tk := task.Task{ID: task.ID("t-cutoff"), Attempts: tc.attempts}
			ctx := WithFactTrail(context.Background(), &fakeTrail{facts: tc.facts})

			if got := retrySession(ctx, tk); got != tc.want {
				t.Fatalf("retrySession(attempts=%d) = %q, want %q", tc.attempts, got, tc.want)
			}
		})
	}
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
