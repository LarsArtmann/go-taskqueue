package worker

import (
	"context"
	"encoding/json/v2"
	"errors"
	"testing"
	"time"

	"github.com/larsartmann/go-taskqueue/internal/executor"
	"github.com/larsartmann/go-taskqueue/internal/journal"
	"github.com/larsartmann/go-taskqueue/internal/queue"
	"github.com/larsartmann/go-taskqueue/internal/task"
)

// errFakeRun is the fake executor's failure: a plain error, so the worker
// records the attempt as failed, until the park test wraps it in a
// rate-limit error (static: err113 wants no dynamic error constructors).
var errFakeRun = errors.New("fake agent run failed")

// fakeExecutor is the executor the session-fact tests register: each test
// supplies the run, which decides what the attempt records in its context
// and which error it returns.
type fakeExecutor struct {
	run func(ctx context.Context) error
}

// Execute runs the fake for one task; the task itself plays no part here.
func (fake *fakeExecutor) Execute(ctx context.Context, _ task.Task) error {
	return fake.run(ctx)
}

// startPool starts the pool and returns the function that stops it: the
// stop cancels the pool's context and waits for its loops to exit, so the
// assertions and the store's cleanup never race a running loop.
func startPool(t *testing.T, pool *Pool) func() {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())

	stopped := make(chan struct{})

	go func() {
		defer close(stopped)

		_ = pool.Start(ctx)
	}()

	return func() {
		cancel()
		<-stopped
	}
}

// waitForFact polls the task's fact trail until a fact of the wanted type
// is committed, so a test reads the outcome of the single claim instead of
// racing it.
func waitForFact(
	t *testing.T,
	ctx context.Context,
	store queue.Store,
	id task.ID,
	want journal.FactType,
) journal.Fact {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		facts, err := store.FactsForTask(ctx, id.String(), 0)
		if err != nil {
			t.Fatalf("facts: %v", err)
		}

		for _, fact := range facts {
			if fact.Type == want {
				return fact
			}
		}

		time.Sleep(5 * time.Millisecond)
	}

	t.Fatalf("no %s fact recorded for task %s", want, id)

	return journal.Fact{}
}

// TestFailedFactCarriesAttemptSession pins the session-fact contract on the
// failure path: an executor that recorded its session without writing any
// failure evidence still gets that session on the task.failed fact.
func TestFailedFactCarriesAttemptSession(t *testing.T) {
	t.Parallel()

	store := testStore(t)

	registry := executor.NewRegistry()
	registry.Register("agent", &fakeExecutor{run: func(ctx context.Context) error {
		executor.SetSession(ctx, "sess-abc")

		return errFakeRun
	}})

	enq, err := store.Enqueue(t.Context(), task.New{Type: "agent", MaxAttempts: 1})
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	pool := New(store, Config{
		Concurrency: 1, PollInterval: 5 * time.Millisecond, TaskTimeout: 2 * time.Second,
		Executors: registry,
	}, quietLog())

	stop := startPool(t, pool)
	defer stop()

	failed := waitForFact(t, t.Context(), store, enq.ID, journal.Failed)

	var evidence executor.FailureEvidence
	if err := json.Unmarshal(failed.Detail, &evidence); err != nil {
		t.Fatalf("failed-fact detail is not FailureEvidence JSON: %v (detail=%s)", err, failed.Detail)
	}

	if evidence.Session != "sess-abc" {
		t.Fatalf("failed fact session = %q, want sess-abc (detail=%s)", evidence.Session, failed.Detail)
	}
}

// TestRequeueFactCarriesAttemptSession pins the session-fact contract on the
// park path: a rate-limited attempt's session rides the task.requeued fact,
// so the journal alone knows which session the next claim resumes.
func TestRequeueFactCarriesAttemptSession(t *testing.T) {
	t.Parallel()

	store := testStore(t)

	registry := executor.NewRegistry()
	registry.Register("agent", &fakeExecutor{run: func(ctx context.Context) error {
		executor.SetSession(ctx, "sess-rq")

		return &executor.RateLimitError{Cause: errFakeRun, RetryAfter: 5 * time.Second}
	}})

	enq, err := store.Enqueue(t.Context(), task.New{Type: "agent", MaxAttempts: 1})
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	pool := New(store, Config{
		Concurrency: 1, PollInterval: 5 * time.Millisecond, TaskTimeout: 2 * time.Second,
		Executors: registry,
	}, quietLog())

	stop := startPool(t, pool)
	defer stop()

	requeued := waitForFact(t, t.Context(), store, enq.ID, journal.Requeued)

	var evidence queue.RequeueEvidence
	if err := json.Unmarshal(requeued.Detail, &evidence); err != nil {
		t.Fatalf("requeued-fact detail is not RequeueEvidence JSON: %v (detail=%s)", err, requeued.Detail)
	}

	if evidence.Session != "sess-rq" {
		t.Fatalf("requeued fact session = %q, want sess-rq (detail=%s)", evidence.Session, requeued.Detail)
	}
}

// TestExecutorReceivesFactTrail pins the worker half of the journal rung:
// the executor's context carries the task's fact-trail reader, so the
// session-retry ladder reads the previous attempt's session from the journal
// instead of falling straight back to the failure sidecar file.
func TestExecutorReceivesFactTrail(t *testing.T) {
	t.Parallel()

	store := testStore(t)

	trailReaders := make(chan executor.FactTrailReader, 1)

	registry := executor.NewRegistry()
	registry.Register("agent", &fakeExecutor{run: func(ctx context.Context) error {
		trailReaders <- executor.FactTrailFrom(ctx)

		return nil
	}})

	enq, err := store.Enqueue(t.Context(), task.New{Type: "agent"})
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	pool := New(store, Config{
		Concurrency: 1, PollInterval: 5 * time.Millisecond, TaskTimeout: 2 * time.Second,
		Executors: registry,
	}, quietLog())

	stop := startPool(t, pool)
	defer stop()

	waitFor(t, t.Context(), store, enq.ID, task.Completed)

	select {
	case reader := <-trailReaders:
		if reader == nil {
			t.Fatal("the executor's context carries no fact-trail reader")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the executor never reported its fact-trail reader")
	}
}
