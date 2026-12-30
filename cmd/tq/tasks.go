package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/larsartmann/go-taskqueue/internal/journal"
	"github.com/larsartmann/go-taskqueue/internal/queue"
	"github.com/larsartmann/go-taskqueue/internal/task"
)

// cmdTasks is the list view `tq stats` deliberately is not: one row per
// task, filterable by project/status/type and a creation-time window, so
// reconstructing "what completed in the last 6h for project P" stops
// requiring raw sqlite reads against tasks.db (21:40 report §e7).
func cmdTasks(args []string) error {
	fs := flag.NewFlagSet("tasks", flag.ExitOnError)
	project := fs.String("project", "", "filter by project")
	status := fs.String("status", "", "filter by status (pending|running|completed|dead|cancelled)")
	band := fs.String("band", "", "filter by priority band (hot|machine|backlog)")
	taskType := fs.String("type", "", "filter by task type (e.g. agent, sh)")
	verifyContains := fs.String(
		"verify-contains",
		"",
		"filter by payload substring (e.g. a verify command; stale-verify audits without a tq show per task)",
	)
	dedup := fs.String(
		"dedup",
		"",
		"exact-match dedup key (store pushdown): the task(s) a harvest/batch derivation enqueued under this key",
	)
	since := fs.Duration("since", 0, "only tasks created within this window (e.g. 6h, 30m; 0 = all time)")
	parked := fs.Bool("parked", false, "only rate-limit-parked tasks (pending with a future not_before)")
	parkedClass := fs.String(
		"parked-class",
		"",
		"only tasks parked by this requeue class (budget|rate-limit|question|preflight|gate|unknown); the class joins CLI-side from the requeue evidence",
	)
	count := fs.Bool(
		"count",
		false,
		"print only the total number of matching tasks (ignores --limit; --json emits {\"count\": N})",
	)
	limit := fs.Int("limit", 50, "max tasks to list (0 = all)")
	asJSON := fs.Bool("json", false, "JSON output of the matching task list")
	jsonEnvelope := fs.Bool(
		"json-envelope",
		false,
		"wrap --json output as {tasks, total, truncated} so paging consumers can see the uncapped total",
	)

	db := dbFlag(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}

	store := mustOpenDB(resolveDB(*db))
	defer store.Close()

	ctx := context.Background()

	filter := queue.Filter{Sort: "age-desc"}
	if *project != "" {
		filter.Project = project
	}

	if *status != "" {
		st := task.Status(*status)
		filter.Status = &st
	}

	if *band != "" {
		b := queue.Band(*band)
		switch b {
		case queue.BandHot:
			hotMin, hotMax := queue.HotMin, queue.HotMax
			filter.PriorityMin, filter.PriorityMax = &hotMin, &hotMax
		case queue.BandMachine:
			machineMin := queue.MachineMin
			filter.PriorityMin = &machineMin
		case queue.BandBacklog:
			backlogMax := queue.BacklogMax
			filter.PriorityMax = &backlogMax
		default:
			return fmt.Errorf("unknown band %q (want hot|machine|backlog)", *band)
		}
	}

	if *taskType != "" {
		filter.Type = taskType
	}

	if *verifyContains != "" {
		filter.PayloadContains = *verifyContains
	}

	if *dedup != "" {
		filter.DedupKey = *dedup
	}

	// Creation window rides in the store (SQL pushdown, inclusive bound).
	if *since > 0 {
		cutoff := time.Now().Add(-*since)
		filter.Since = &cutoff
	}

	if *parked {
		filter.Parked = parked
	}

	if *limit > 0 {
		filter.Limit = *limit
	}

	// Class parks join CLI-side (the class is requeue-evidence, not a
	// pushdown column) and the provider join rides the same facts: ONE
	// LastFacts fetch serves both joins (2026-10-15 01-15 §b4).
	classTotal := -1
	tasks := []task.Task{}

	needFacts := *parkedClass != "" || *parked

	var facts []journal.Fact

	if needFacts {
		var err error
		if facts, err = store.LastFacts(ctx, factTailLimit); err != nil {
			return err
		}
	}

	if *parkedClass != "" {
		uncapped := filter
		uncapped.Limit = 0

		candidates, err := store.List(ctx, uncapped)
		if err != nil {
			return err
		}

		tasks = parkedByClass(candidates, latestRequeueEvidence(facts), *parkedClass, time.Now())
		classTotal = len(tasks)

		if *limit > 0 && len(tasks) > *limit {
			//cqrs-lint:ignore(F024) caps an in-memory slice from the tq Store read (bounded Reads), not a metaengine scan; keyset pagination lives in readmodel.TasksPage
			tasks = tasks[:*limit]
		}
	}

	// uncappedTotal resolves the match count behind --limit: the class
	// join's size when --parked-class is active, the store count otherwise.
	uncappedTotal := func() (int, error) {
		if classTotal >= 0 {
			return classTotal, nil
		}

		f := filter
		f.Limit = 0

		return store.CountTasks(ctx, f)
	}

	if *count {
		n, err := uncappedTotal()
		if err != nil {
			return err
		}

		if *asJSON {
			enc := json.NewEncoder(os.Stdout)

			return enc.Encode(struct {
				Count int `json:"count"`
			}{n})
		}

		fmt.Printf("%d matching task(s)\n", n)

		return nil
	}

	// Empty match sets still marshal as [] — the store returns a nil slice
	// when nothing matches, and null would make every JSON consumer
	// special-case the empty case (2026-11-07_10-33 §e3).
	if *parkedClass == "" {
		var err error

		tasks, err = store.List(ctx, filter)
		if err != nil {
			return err
		}

		if tasks == nil {
			tasks = []task.Task{}
		}
	}

	var (
		requeueEvidence map[string]queue.RequeueEvidence
		evidenceRows    map[string]string
	)

	if *parked {
		requeueEvidence = latestRequeueEvidence(facts)
		evidenceRows = latestFailureEvidenceSummary(facts)
	}

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")

		// Parked rows carry the requeue-evidence provider and class (omitempty
		// when the facts carry none) so JSON consumers get the one-glance
		// "which provider" answer and can distinguish dirty-tree parks
		// (requeue_class=preflight) from gate parks without journal reads;
		// non-parked JSON stays the plain task array (2026-10-15 01-15 §b2).
		if requeueEvidence != nil {
			rows := make([]parkedTaskRow, len(tasks))
			for i, t := range tasks {
				rows[i] = parkedTaskRow{
					Task:         t,
					Provider:     requeueEvidence[t.ID.String()].Provider,
					RequeueClass: requeueEvidence[t.ID.String()].Class,
					Session:      requeueEvidence[t.ID.String()].Session,
				}
			}

			if *jsonEnvelope {
				total, err := uncappedTotal()
				if err != nil {
					return err
				}

				return enc.Encode(struct {
					Tasks     []parkedTaskRow `json:"tasks"`
					Total     int             `json:"total"`
					Truncated bool            `json:"truncated"`
				}{rows, total, total > len(rows)})
			}

			return enc.Encode(rows)
		}

		if *jsonEnvelope {
			total, err := uncappedTotal()
			if err != nil {
				return err
			}

			return enc.Encode(struct {
				Tasks     []task.Task `json:"tasks"`
				Total     int         `json:"total"`
				Truncated bool        `json:"truncated"`
			}{tasks, total, total > len(tasks)})
		}

		return enc.Encode(tasks)
	}

	printTaskListTo(os.Stdout, tasks, *limit, uncappedTotal, requeueEvidence, evidenceRows)

	return nil
}

// parkedTaskRow joins a task with its requeue-evidence provider and class
// for the parked JSON surface; the embedded task keeps the wire shape
// additive. Session is the crush session the parked attempt ran in — the
// lineage the re-claim will resume (absent for parks that ran no agent).
type parkedTaskRow struct {
	task.Task

	Provider     string `json:"provider,omitempty"`
	RequeueClass string `json:"requeue_class,omitempty"`
	Session      string `json:"session,omitempty"`
}

// printTaskList renders the list view: full IDs (they are the handle into
// `tq show`/`tq cancel`), status, project, age, and a last-error excerpt.
// total resolves the uncapped match count ONLY when the list hit the limit,
// so a truncated footer never reads as the whole set (dead-letter census
// missed a 09-20 death behind a silent 50-row cap).
func printTaskList(tasks []task.Task, limit int, total func() (int, error)) {
	printTaskListTo(os.Stdout, tasks, limit, total, nil, nil)
}

// providers (nil outside --parked) joins each task's latest requeue
// evidence provider onto the row: "[zai] reason…" names the exhausted
// provider in one glance (04-03 §f8).
func printTaskListTo(
	w io.Writer,
	tasks []task.Task,
	limit int,
	total func() (int, error),
	requeueEvidence map[string]queue.RequeueEvidence,
	evidence map[string]string,
) {
	if len(tasks) == 0 {
		fmt.Fprintln(w, "no matching tasks")

		return
	}

	fmt.Fprintf(
		w,
		"%-36s %-14s %-16s %-7s %5s %-9s  %s\n",
		"ID",
		"STATUS",
		"PROJECT",
		"TYPE",
		"ATT",
		"NOTBEFORE",
		"LAST ERROR",
	)

	now := time.Now()
	for _, t := range tasks {
		row := fmt.Sprintf("%-36s %-14s %-16s %-7s %5d %-9s  %s",
			t.ID.String(), statusCell(t, now), t.Project, t.Type, t.Attempts,
			notBeforeCell(t, now),
			truncate(parkedCell(t, requeueEvidence), 60),
		)
		// The evidence= suffix keeps tq dlq's self-describing row shape on
		// parked rows too (verify-stage/class of the death that parked it,
		// alias-only deaths included) — TODO row 1414.
		if summary := evidence[t.ID.String()]; summary != "" {
			row += "  evidence=" + summary
		}

		fmt.Fprintln(w, row)

		// Dirty-tree parks are foreign dirt waiting, not task sickness —
		// the hint keeps the no-attempt-burn contract visible on the text
		// surface (JSON consumers read requeue_class=preflight + the
		// refusal's [dirty tree] marker).
		if requeueEvidence != nil && requeueEvidence[t.ID.String()].Class == queue.RequeueClassPreflight &&
			strings.Contains(oneLine(t.LastError), "dirty tree") {
			fmt.Fprintln(w, "       ↳ parked by a dirty tree — waits for the tree to clean; no attempt burn")
		}

		// The resume session renders on the text surface too: a parked row
		// names the crush session its re-claim resumes, so the lineage the
		// journal carries is visible without a `tq show --sessions` hop.
		if session := requeueEvidence[t.ID.String()].Session; requeueEvidence != nil && session != "" {
			fmt.Fprintf(w, "       ↳ resumes session %s\n", shortenSessionID(session))
		}
	}

	if limit > 0 && len(tasks) == limit {
		if n, err := total(); err == nil {
			fmt.Fprintf(
				w,
				"showing %d of %d matching task(s) (capped by --limit %d; --limit 0 lists all, --count prints just the total)\n",
				len(tasks),
				n,
				limit,
			)

			return
		}
	}

	fmt.Fprintf(w, "%d task(s)\n", len(tasks))
}

// parkedCell prefixes the last-error excerpt with the parked task's
// exhausted provider tag when the requeue evidence carries one.
func parkedCell(t task.Task, requeueEvidence map[string]queue.RequeueEvidence) string {
	lastErr := oneLine(t.LastError)
	if requeueEvidence != nil {
		if p := requeueEvidence[t.ID.String()].Provider; p != "" {
			lastErr = "[" + p + "] " + lastErr
		}
	}

	return lastErr
}

// statusCell marks a RUNNING task with an EXPIRED lease as STALE (a
// crash-reclaim candidate) so a stalled list row explains itself, mirroring
// the `tq show` leaseStale view (05-30 c3); a HEALTHY lease renders a live
// countdown of the remaining lease time so live RUNNING rows explain their
// reclaim window too; everything else renders plain.
func statusCell(t task.Task, now time.Time) string {
	if t.Status != task.Running || t.LeaseExpires == nil {
		return string(t.Status)
	}

	if now.After(*t.LeaseExpires) {
		return "STALE"
	}

	return string(t.Status) + " " + truncate(t.LeaseExpires.Sub(now).Round(time.Second).String(), 6)
}

// notBeforeCell renders the park/backoff countdown for a future not_before
// (rate-limit requeues, deps) so a stalled-looking list explains itself;
// past or zero not_before renders "-".
func notBeforeCell(t task.Task, now time.Time) string {
	if t.NotBefore.IsZero() || !t.NotBefore.After(now) {
		return "-"
	}

	return truncate(t.NotBefore.Sub(now).Round(time.Second).String(), 9)
}

// oneLine flattens a multi-line error to its first line.
func oneLine(s string) string {
	if before, _, ok := strings.Cut(s, "\n"); ok {
		return before
	}

	return s
}
