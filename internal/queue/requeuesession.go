package queue

import "context"

// requeueSessionKey is the unexported context key for the requeue session
// id: unexported so only this package can set or read the value, the same
// seam shape the executor's sinkKey uses to ride per-task detail through a
// context.
type requeueSessionKey struct{}

// WithRequeueSession returns a context that carries the crush session id of
// the attempt being requeued. companion.Requeue reads it and records the id
// on the task.requeued fact (RequeueEvidence.Session), which makes the
// session of a failed attempt a journal fact instead of a file-only
// sidecar. An empty session returns ctx unchanged. It rides the context in
// place of a ninth positional Store.Requeue parameter.
func WithRequeueSession(ctx context.Context, session string) context.Context {
	if session == "" {
		return ctx
	}

	return context.WithValue(ctx, requeueSessionKey{}, session)
}

// RequeueSessionFrom returns the carried session id, "" when none was set.
func RequeueSessionFrom(ctx context.Context) string {
	session, _ := ctx.Value(requeueSessionKey{}).(string)

	return session
}
