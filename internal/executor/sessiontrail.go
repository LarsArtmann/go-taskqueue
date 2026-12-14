package executor

import (
	"context"
	"encoding/json/v2"
	"slices"

	"github.com/larsartmann/go-taskqueue/internal/journal"
	"github.com/larsartmann/go-taskqueue/internal/queue"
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
