package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/larsartmann/go-taskqueue/internal/executor"
	"github.com/larsartmann/go-taskqueue/internal/journal"
	"github.com/larsartmann/go-taskqueue/internal/queue"
)

// sessionStop is one crush session a task's fact trail names.
type sessionStop struct {
	Session string    // the full session id
	First   time.Time // the first fact that names it
	Last    time.Time // the last fact that names it
	Facts   int       // how many facts name it
	EndsAs  string    // the type of the last fact that names it (task.requeued, task.failed, task.completed)
}

// completedDetail is the one key of the executor's result document (the
// task.completed detail) that names the session which finished the task.
// A tiny local shape instead of executor.Result: the lineage reader needs
// a single key, so it stays immune to the result document's schema
// growth. An absent or empty session_id (a done-gate completion that
// never ran an agent) names no session.
type completedDetail struct {
	SessionID string `json:"session_id"`
}

// factSession extracts the crush session id one fact names: requeue and
// failure evidence carry it as the optional `session` key, the completion
// document as `session_id`. ok=false when the fact is of a type that
// carries no session, names none (legacy facts, parks that ran no agent,
// done-gate completions), or whose detail does not decode: a lineage may
// show fewer sessions than the trail had attempts, never a guessed one.
func factSession(fact journal.Fact) (string, bool) {
	switch fact.Type {
	case journal.Requeued:
		var evidence queue.RequeueEvidence
		if err := json.Unmarshal(fact.Detail, &evidence); err != nil {
			return "", false
		}

		return evidence.Session, evidence.Session != ""
	case journal.Failed:
		var evidence executor.FailureEvidence
		if err := json.Unmarshal(fact.Detail, &evidence); err != nil {
			return "", false
		}

		return evidence.Session, evidence.Session != ""
	case journal.Completed:
		var result completedDetail
		if err := json.Unmarshal(fact.Detail, &result); err != nil {
			return "", false
		}

		return result.SessionID, result.SessionID != ""
	default:
		return "", false
	}
}

// sessionLineage lists the crush sessions a task's fact trail names, in
// first-seen order: every fact of type task.requeued, task.failed or
// task.completed that carries a session id extends or opens one stop.
// Facts without a session id (legacy facts, parks that ran no agent,
// done-gate completions) and facts whose detail does not decode are
// skipped, never guessed. Nil when no fact names a session.
func sessionLineage(facts []journal.Fact) []sessionStop {
	var stops []sessionStop

	// Session ids compare verbatim: casing differences mean different
	// sessions until a normalizer exists, so the map keys on the raw id.
	positions := make(map[string]int)

	for _, fact := range facts {
		session, named := factSession(fact)
		if !named {
			continue
		}

		if position, seen := positions[session]; seen {
			stop := &stops[position]
			stop.Last = fact.Time
			stop.Facts++
			stop.EndsAs = string(fact.Type)

			continue
		}

		positions[session] = len(stops)
		stops = append(stops, sessionStop{
			Session: session,
			First:   fact.Time,
			Last:    fact.Time,
			Facts:   1,
			EndsAs:  string(fact.Type),
		})
	}

	return stops
}

// sessionLineageLines renders the lineage for `tq show`'s text output:
// one header line, then one line per stop. An empty lineage returns nil
// (the caller prints nothing). Times render in the local time zone, and
// the session column pads to the longest id so the time columns line up
// across stops.
func sessionLineageLines(stops []sessionStop) []string {
	if len(stops) == 0 {
		return nil
	}

	short := make([]string, len(stops))
	width := 0

	for index, stop := range stops {
		short[index] = shortenSessionID(stop.Session)

		if len(stop.Session) > width {
			width = len(stop.Session)
		}
	}

	lines := []string{
		fmt.Sprintf("sessions: %d (%s)", len(stops), strings.Join(short, " -> ")),
	}

	for _, stop := range stops {
		lines = append(lines, fmt.Sprintf(
			"%-*s  %s -> %s  %d facts, last %s",
			width, stop.Session,
			stop.First.Local().Format("2006-01-02 15:04"),
			stop.Last.Local().Format("15:04"),
			stop.Facts,
			stop.EndsAs,
		))
	}

	return lines
}

// shortenSessionID keeps the first 8 characters of a session id: enough
// to tell sessions apart in a header line without flooding it.
func shortenSessionID(id string) string {
	runes := []rune(id)
	if len(runes) > 8 {
		return string(runes[:8])
	}

	return id
}
