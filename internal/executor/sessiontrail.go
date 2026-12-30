package executor

import (
	"context"
	"encoding/json/v2"
	"slices"

	"github.com/larsartmann/go-taskqueue/internal/journal"
	"github.com/larsartmann/go-taskqueue/internal/queue"
	"github.com/larsartmann/go-taskqueue/internal/task"
)

// factTrailKey is the context key the task's fact-trail reader rides on:
// unexported, so only this package can set or read it.
type factTrailKey struct{}

// WithFactTrail returns a context carrying the reader for the task's own
// journal trail. The worker supplies the store; the session-retry ladder
// reads the previous attempt's session id from the journal (facts first),
// and nothing is read when no reader rides the context.
func WithFactTrail(ctx context.Context, store FactTrailReader) context.Context {
	return context.WithValue(ctx, factTrailKey{}, store)
}

// FactTrailFrom returns the context's trail reader, nil when none rides it.
func FactTrailFrom(ctx context.Context) FactTrailReader {
	store, _ := ctx.Value(factTrailKey{}).(FactTrailReader)

	return store
}

// LastSessionFromTrail returns the newest session id a task's fact trail
// records: the `session` of the newest task.requeued fact
// (queue.RequeueEvidence), else of the newest task.failed fact
// (FailureEvidence). Facts that carry none are skipped, so an older fact
// that knows the session still answers. "" when no fact carries one: a
// legacy fact, or an attempt that opened no session. The caller then
// falls back to its older source, the failure sidecar.
func LastSessionFromTrail(trail []journal.Fact) string {
	for _, fact := range slices.Backward(trail) {
		if fact.Type == journal.Requeued {
			var evidence queue.RequeueEvidence

			if json.Unmarshal(fact.Detail, &evidence) == nil && evidence.Session != "" {
				return evidence.Session
			}

			continue
		}

		if fact.Type == journal.Failed {
			var evidence FailureEvidence

			if json.Unmarshal(fact.Detail, &evidence) == nil && evidence.Session != "" {
				return evidence.Session
			}
		}
	}

	return ""
}

// closeoutTrailLimit bounds the journal read for the closeout rung: the
// closeout-arming requeue is the newest no-burn park in practice, and a
// bounded tail keeps the check O(1) on long-lived tasks.
const closeoutTrailLimit = 16

// loadPendingCloseout resolves a task's owed close-out turn. The
// in-process map is the hot cache — armed when a close-out parks — and
// the task's journal trail the durable source: the newest task.requeued
// fact decides, so a restart (cold map) still resumes the close-out
// instead of re-running the paid work turn. Requeues that never ran a
// turn (budget gate, sibling fast-refuse, dirty-tree preflight) are
// skipped — they park between claims and cannot supersede the owed
// close-out; any other newest requeue decides: resume_closeout evidence
// with a session resumes it, anything else leaves the work turn to run.
func loadPendingCloseout(ctx context.Context, e *AgentExecutor, id task.ID, repoDir string) (closeoutPending, bool) {
	if v, ok := e.closeoutPending.Load(id.String()); ok {
		e.closeoutPending.Delete(id.String())

		pending := v.(closeoutPending)
		if pending.repoDir != repoDir {
			return closeoutPending{}, false
		}

		return pending, true
	}

	reader := FactTrailFrom(ctx)
	if reader == nil {
		return closeoutPending{}, false
	}

	trail, err := reader.FactsForTask(ctx, id.String(), closeoutTrailLimit)
	if err != nil {
		return closeoutPending{}, false
	}

	for _, fact := range slices.Backward(trail) {
		if fact.Type != journal.Requeued {
			continue
		}

		var evidence queue.RequeueEvidence
		if json.Unmarshal(fact.Detail, &evidence) != nil {
			return closeoutPending{}, false
		}

		switch evidence.Class {
		case queue.RequeueClassBudget, queue.RequeueClassRateLimitGate, queue.RequeueClassPreflight:
			continue // no turn ran; the owed close-out stands
		}

		if evidence.ResumeCloseout && evidence.Session != "" {
			return closeoutPending{repoDir: repoDir, session: evidence.Session}, true
		}

		return closeoutPending{}, false
	}

	return closeoutPending{}, false
}
