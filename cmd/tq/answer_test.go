package main

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"path/filepath"
	"strings"
	"testing"

	"github.com/larsartmann/go-taskqueue/internal/journal"
	"github.com/larsartmann/go-taskqueue/internal/queue"
	"github.com/larsartmann/go-taskqueue/internal/queue/companion"
	"github.com/larsartmann/go-taskqueue/internal/queue/sqlite"
	"github.com/larsartmann/go-taskqueue/internal/task"
)

// answerFixture enqueues one pending task and appends one open question
// fact, then returns the task with a fresh store handle: the owner side
// of the channel needs only the asked fact, not a live run.
func answerFixture(t *testing.T, dbPath, ref string) (task.Task, *sqlite.Store) {
	t.Helper()

	ctx := context.Background()

	store, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	t.Cleanup(func() { _ = store.Close() })

	tk, err := store.Enqueue(
		ctx,
		task.New{Type: "agent", Project: "demo", Payload: jsontext.Value(`{"repo":"demo","prompt":"p"}`)},
	)
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	detail := queue.QuestionAskedDetail{
		Ref:      ref,
		Type:     queue.QuestionTypeInfo,
		Question: "Ship as v3 now?",
		Repo:     "demo",
	}

	if err := store.AppendFact(ctx, journal.Fact{
		TaskID: tk.ID.String(),
		Type:   journal.QuestionAsked,
		Detail: companion.MustJSON(detail),
	}); err != nil {
		t.Fatalf("append asked fact: %v", err)
	}

	return tk, store
}

func answeredRef(t *testing.T, store *sqlite.Store, id task.ID) queue.QuestionAnsweredDetail {
	t.Helper()

	trail, err := store.FactsForTask(context.Background(), id.String(), 0)
	if err != nil {
		t.Fatalf("read trail: %v", err)
	}

	for _, fact := range trail {
		if fact.Type != journal.QuestionAnswered {
			continue
		}

		var d queue.QuestionAnsweredDetail
		if err := json.Unmarshal(fact.Detail, &d); err != nil {
			t.Fatalf("decode answered detail: %v", err)
		}

		return d
	}

	t.Fatal("no task.question-answered fact on the trail")

	return queue.QuestionAnsweredDetail{}
}

func TestCmdAnswerDerivesLoneOpenRef(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "q.db")

	tk, store := answerFixture(t, dbPath, "ref-1")

	if err := cmdAnswer([]string{"--task", tk.ID.String(), "--db", dbPath, "ship as v3"}); err != nil {
		t.Fatalf("cmdAnswer: %v", err)
	}

	got := answeredRef(t, store, tk.ID)
	if got.Ref != "ref-1" || got.Answer != "ship as v3" {
		t.Fatalf("answered = %+v", got)
	}
}

func TestCmdAnswerExplicitRef(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "q.db")

	tk, store := answerFixture(t, dbPath, "ref-1")

	if err := cmdAnswer([]string{"--task", tk.ID.String(), "--ref", "ref-1", "--db", dbPath, "hold"}); err != nil {
		t.Fatalf("cmdAnswer: %v", err)
	}

	if got := answeredRef(t, store, tk.ID); got.Ref != "ref-1" || got.Answer != "hold" {
		t.Fatalf("answered = %+v", got)
	}
}

func TestCmdAnswerRefusesUnknownOrAnsweredRef(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "q.db")

	tk, _ := answerFixture(t, dbPath, "ref-1")

	err := cmdAnswer([]string{"--task", tk.ID.String(), "--ref", "nope", "--db", dbPath, "x"})
	if err == nil || !strings.Contains(err.Error(), "not an open question") {
		t.Fatalf("unknown ref err = %v, want not-an-open-question refusal", err)
	}

	if err := cmdAnswer([]string{"--task", tk.ID.String(), "--db", dbPath, "ship it"}); err != nil {
		t.Fatalf("first cmdAnswer: %v", err)
	}

	err = cmdAnswer([]string{"--task", tk.ID.String(), "--db", dbPath, "again"})
	if err == nil || !strings.Contains(err.Error(), "no open question") {
		t.Fatalf("second cmdAnswer err = %v, want no-open-question refusal", err)
	}
}

func TestCmdAnswerRefusesMissingTask(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "q.db")
	_, _ = answerFixture(t, dbPath, "ref-1")

	err := cmdAnswer([]string{"--task", task.ID("00000000000000000000000000000000").String(), "--db", dbPath, "x"})
	if err == nil || !strings.Contains(err.Error(), "tq answer: task") {
		t.Fatalf("missing task err = %v", err)
	}
}

func TestCmdAnswerUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		{"--db", t.TempDir() + "/q.db", "ruling"},
		{"--task", "00000000000000000000000000000000", "--db", t.TempDir() + "/q.db"},
		{"--task", "00000000000000000000000000000000", "--db", t.TempDir() + "/q.db", "  "},
	} {
		if err := cmdAnswer(args); err == nil {
			t.Fatalf("cmdAnswer(%v) succeeded, want usage refusal", args)
		}
	}
}
