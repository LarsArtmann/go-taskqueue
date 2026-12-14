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
// whose context carries the failed attempt's session id
// (queue.WithRequeueSession) stamps it into the task.requeued fact detail
// (RequeueEvidence.Session), so the journal alone answers which session was
// refused; a requeue on a plain context omits the key entirely (omitempty),
// so a session-less refusal reads back as "" through the evidence decode.
func TestRequeueFactCarriesSession(t *testing.T) {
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
			// The session rides the requeue call's context, not the store,
			// so each case requeues with its own context flavor.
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

			// The quoted key check keeps a value that merely mentions
			// session in prose from passing the omission pin.
			if tc.session == "" && strings.Contains(detail, `"session"`) {
				t.Errorf("omitted session leaked into detail: %s", detail)
			}
		})
	}
}
