package main

import (
	"context"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/larsartmann/go-taskqueue/internal/journal"
	"github.com/larsartmann/go-taskqueue/internal/queue"
	"github.com/larsartmann/go-taskqueue/internal/task"
)

// cmdAnswer is the owner side of the owner-question channel: the ruling
// for an open `tq ask` question, recorded from the terminal when the
// dashboard runs read-only (no --allow-writes):
//
//	tq answer --task <id> [--ref <qref>] "the ruling"
//
// With exactly one open question on the task the ref is derived from the
// fact trail; several open questions demand --ref (tq show renders each
// question's ref). Records through store.RecordAnswer — the same
// home-side seam the webui answer POST and the PapDashboard AnswerPoller
// ride: the ruling joins the payload's answered array, the park clears
// (not_before = now) and the task.question-answered fact lands in ONE
// transaction. An unknown or already-answered ref is refused — the same
// staleness guard that makes a stale pane 409 (webui questionIsOpen), so
// a ruling can never land on a lapsed question.
func cmdAnswer(args []string) error {
	fs := flag.NewFlagSet("answer", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	taskID := fs.String("task", "", "the parked task this ruling belongs to (required)")
	refFlag := fs.String("ref", "", "question ref (16-hex; required only when several questions are open on the task)")
	dbPath := dbFlag(fs)

	if err := fs.Parse(args); err != nil {
		return fmt.Errorf(
			"tq answer: %w (usage: tq answer --task <id> [--ref <qref>] 'the ruling')",
			err,
		)
	}

	if *taskID == "" {
		return errors.New("tq answer: --task is required — which parked task is waiting on this ruling?")
	}

	if fs.NArg() != 1 {
		return errors.New("usage: tq answer --task <id> 'the ruling' — exactly one answer text argument")
	}

	answer := strings.TrimSpace(fs.Arg(0))
	if answer == "" {
		return errors.New("tq answer: empty ruling — say what the task should do")
	}

	store := mustOpenDB(*dbPath)
	defer func() { _ = store.Close() }()

	id := task.ID(*taskID)

	if _, err := store.Get(context.Background(), id); err != nil {
		return fmt.Errorf(
			"tq answer: task %s: %w (answer against the task's own journal — check --db/$TQ_DB)",
			*taskID,
			err,
		)
	}

	trail, err := store.FactsForTask(context.Background(), id.String(), 0)
	if err != nil {
		return fmt.Errorf("tq answer: read fact trail: %w", err)
	}

	open := openQuestionRefs(trail)
	if len(open) == 0 {
		return fmt.Errorf(
			"tq answer: task %s has no open question — nothing to rule on (tq show %s renders the question trail)",
			*taskID,
			*taskID,
		)
	}

	ref := *refFlag
	if ref == "" {
		if len(open) > 1 {
			return fmt.Errorf(
				"tq answer: task %s has %d open questions — name one with --ref (open refs: %s)",
				*taskID,
				len(open),
				strings.Join(sortedQuestionRefs(open), " "),
			)
		}

		for only := range open {
			ref = only
		}
	} else if !open[ref] {
		return fmt.Errorf(
			"tq answer: ref %s is not an open question on task %s (already answered or unknown — open refs: %s)",
			ref,
			*taskID,
			strings.Join(sortedQuestionRefs(open), " "),
		)
	}

	if err := store.RecordAnswer(context.Background(), id, queue.AnswerRecord{
		Ref:        ref,
		Answer:     answer,
		AnsweredAt: time.Now(),
	}); err != nil {
		return fmt.Errorf("tq answer: record ruling: %w", err)
	}

	fmt.Fprintf(
		os.Stderr,
		"tq answer: ruling %s recorded for task %s — the parked run resumes with it\n",
		ref,
		*taskID,
	)

	return nil
}

// openQuestionRefs folds a task's fact trail into the set of asked-but-
// unanswered question refs (the webui answer POST's questionIsOpen guard,
// set-shaped so the CLI can also DERIVE a lone ref instead of demanding
// it). A malformed detail is skipped — the trail is append-only history
// and the answer must target a question whose shape parses.
func openQuestionRefs(trail []journal.Fact) map[string]bool {
	asked := map[string]bool{}
	answered := map[string]bool{}

	for _, fact := range trail {
		switch fact.Type {
		case journal.QuestionAsked:
			var d queue.QuestionAskedDetail
			if err := json.Unmarshal(fact.Detail, &d); err == nil && d.Ref != "" {
				asked[d.Ref] = true
			}
		case journal.QuestionAnswered:
			var d queue.QuestionAnsweredDetail
			if err := json.Unmarshal(fact.Detail, &d); err == nil && d.Ref != "" {
				answered[d.Ref] = true
			}
		}
	}

	open := map[string]bool{}

	for ref := range asked {
		if !answered[ref] {
			open[ref] = true
		}
	}

	return open
}

// sortedQuestionRefs renders a ref set deterministically for error text.
func sortedQuestionRefs(open map[string]bool) []string {
	refs := make([]string, 0, len(open))

	for ref := range open {
		refs = append(refs, ref)
	}

	sort.Strings(refs)

	return refs
}
