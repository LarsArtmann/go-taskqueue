package conform

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/larsartmann/go-taskqueue/internal/queue"
	"github.com/larsartmann/go-taskqueue/internal/task"
)

// TestRequeueFactCarriesSession pins the session-fact contract: a requeue
// whose context carries the failed attempt's crush session id
// (queue.WithRequeueSession) stamps it into the task.requeued fact detail
// (RequeueEvidence.Session), making the session a journal fact instead of
// a file-only sidecar; a requeue on a plain context omits the key entirely
// (omitempty), so a session-less refusal and a pre-field fact read as
// "unknown" through the legacy fallback source.
func TestRequeueFactCarriesSession(t *testing.T) {
	if active.FreshDSN == nil {
		t.Skip(
			"conform: no backend Suite registered in this binary — the suite runs through a backend's StoreSuite (sqlitev4, postgresv4)",
		)
	}

	ctx, s := freshStore(t)

	claimAndRequeue := func(requeueCtx context.Context) task.Task {
		t.Helper()

		tk := mustEnqueue(t, ctx, s, task.New{Type: "agent", MaxAttempts: 2})

		_, claim_w1 := claimDue(t, ctx, s, "w1")

		if err := s.Requeue(
			requeueCtx,
			tk.ID,
			claim_w1,
			"rate limited",
			time.Minute,
			false,
			queue.RequeueClassRateLimit,
			"",
		); err != nil {
			t.Fatalf("Requeue: %v", err)
		}

		return tk
	}

	for _, tc := range []struct {
		name    string
		session string
	}{
		{name: "carried session stamps the fact", session: "sess-abc"},
		{name: "plain requeue omits the session", session: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requeueCtx := ctx
			if tc.session != "" {
				requeueCtx = queue.WithRequeueSession(ctx, tc.session)
			}

			tk := claimAndRequeue(requeueCtx)

			ev, detail := requeueEvidenceOf(t, ctx, s, tk.ID)

			if ev.Session != tc.session {
				t.Errorf("session = %q, want %q (%s)", ev.Session, tc.session, detail)
			}

			if tc.session != "" && !strings.Contains(detail, `"session":"`+tc.session+`"`) {
				t.Errorf("detail JSON lacks the session key: %s", detail)
			}

			if tc.session == "" && strings.Contains(detail, `"session"`) {
				t.Errorf("omitted session leaked into detail: %s", detail)
			}
		})
	}
}
