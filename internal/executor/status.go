package executor

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/larsartmann/go-taskqueue/internal/task"
)

// TaskTypeStatus runs the "done prompt": after a window of agent completions,
// a headless agent writes a full status report (docs/status/<timestamp>.md)
// and closes the loop by appending the next work items to TODO_LIST.md, where
// the next harvest tick picks them up. Register it under this type to make a
// pool status-capable; internal/status mints the tasks.
const TaskTypeStatus = "status"

// StatusCompletion is one completed agent task in the window a status report
// covers. The item is an excerpt of the agent's instruction (first line,
// bounded) — the full prompt stays in `tq show`.
type StatusCompletion struct {
	TaskID      string   `json:"task_id"`
	Item        string   `json:"item"`
	Commit      string   `json:"commit,omitempty"`
	Files       []string `json:"files,omitempty"`
	CompletedAt string   `json:"completed_at,omitempty"`
	// Report is the repo-relative path of the task's closeout report
	// (docs/status/tasks/<ts>_task-<id>.md; legacy root paths resolvable
	// too), resolved by the sweeper when it could find one — the done
	// prompt reads it directly instead of re-deriving it from the task
	// id. Empty when none was found.
	Report string `json:"report,omitempty"`
}

// StatusPayload is the payload contract for "status" tasks. Self-contained,
// like ReviewPayload: everything the reporting agent needs travels in the
// payload, so the executor stays a pure process runner.
type StatusPayload struct {
	// Repo is the repository being reported on (same resolution rules as
	// AgentPayload.Repo). Required.
	Repo string `json:"repo"`
	// Project is the queue project (repo name) the window belongs to.
	// Required; also the sweeper's loop guard identity.
	Project string `json:"project"`
	// Completed lists the agent tasks in this report's window, oldest
	// first. Bounded by the sweeper; never empty for a minted task.
	Completed []StatusCompletion `json:"completed"`
	// Model optionally overrides the crush model for the reporting agent.
	Model string `json:"model,omitempty"`
	// Yolo marks the reporting agent as autonomous (same contract as
	// AgentPayload.Yolo). Pools typically mirror the window's autonomy.
	Yolo bool `json:"yolo,omitempty"`
	// RequireClean refuses to start unless the repo tree is clean — the
	// reporter must not trample work-in-progress, and commits its own
	// report afterwards. Default true. Same escape hatch as AgentPayload.
	RequireClean *bool `json:"require_clean,omitempty"`
	// TimeoutMinutes caps the report run. Default 15.
	TimeoutMinutes int `json:"timeout_minutes,omitempty"`
	// Verify is the repo quality gate that must exit 0 after the report
	// run (the reporter commits, so a broken tree is a real possibility).
	// Empty means the usual resolution: the repo's .tq-verify file, then
	// auto-detection — identical to AgentPayload.Verify.
	Verify string `json:"verify,omitempty"`
}

// StatusResult is the structured outcome of one status run, stored in the
// completion fact detail (the sink convention) for `tq show` and the web UI.
type StatusResult struct {
	sessionUsage

	// Report is the repo-relative path of the written status report.
	Report string `json:"report"`
	// NextItems counts the next-work items the agent appended to
	// TODO_LIST.md (its own self-report, not re-verified).
	NextItems int `json:"next_items"`
	// Verify is the receipt of the gate that proved the tree the report was
	// committed on still builds (the same VerifyReceipt the agent path
	// records).
	Verify *VerifyReceipt `json:"verify,omitempty"`
	// Attestation is the write-time verdict on Verify (same contract as the
	// agent path).
	Attestation *VerifyVerdict `json:"attestation,omitempty"`
	// Resumed marks a zero-cost completion (the reported-but-never-completed
	// cure): the dispatch-time preflight found a committed window report at
	// HEAD already naming this dispatch's task IDs, so no agent ran — the
	// completion derives from that report plus the verify gate alone (no
	// verdict channel, no session usage, no calibration row — nothing was
	// paid). Absent (= false) on a normal agent run.
	Resumed bool `json:"resumed,omitempty"`
}

// defaultStatusTaskTimeout bounds one status run unless the payload overrides.
const defaultStatusTaskTimeout = 15 * time.Minute

// StatusExecutor runs the done-prompt agent. It reuses the agent run
// mechanics through its Agent executor (same pattern as ReviewExecutor); the
// differences are the prompt and the output contract: the verdict must
// name an existing, repo-relative report file.
type StatusExecutor struct {
	// Agent supplies the run mechanics and its configuration. nil selects a
	// default AgentExecutor.
	Agent *AgentExecutor
}

// Execute runs the reporting agent and enforces two gates: the verdict file
// must hold {"report":"docs/status/...","next_items":N} naming an
// existing, repo-relative file, and the repo verify command must exit 0 (the
// reporter commits, so it can break the tree it reports on). Malformed
// output, a missing file or a failed verify is a retryable failure; payload
// misses are permanent; dirty trees are preflight requeues.
func (e *StatusExecutor) Execute(ctx context.Context, t task.Task) error {
	payload, err := decodePayload[StatusPayload](t, "status", "{repo, project, completed}")
	if err != nil {
		return err
	}

	if payload.Repo == "" || payload.Project == "" || len(payload.Completed) == 0 {
		// art-dupl:accept executor entry seam: payload validation + agentRepo over the shared decode/requireClean seams; payload types differ by design.; ruling: docs/status/2026-10-05_16-02_art-dupl-t3-tail-zero-dedup-sweep.md a)3
		return Permanent(errors.New("status: payload needs non-empty repo, project and completed"))
	}

	agent, repoDir, err := agentRepo(
		ctx,
		e.Agent,
		payload.Repo,
		requireClean(AgentPayload{RequireClean: payload.RequireClean}),
	)
	if err != nil {
		return err
	}

	timeout := payloadTimeout(defaultStatusTaskTimeout, payload.TimeoutMinutes)

	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	baseRev := gitHeadRev(repoDir)

	if report := headWindowReport(repoDir, payload.Completed); report != "" {
		return e.resumeComplete(runCtx, t, payload, agent, repoDir, baseRev, report)
	}

	output, verdict, err := agent.runAgent(runCtx, repoDir, &AgentPayload{
		Repo:   payload.Repo,
		Prompt: statusPrompt(payload),
		Model:  payload.Model,
		Yolo:   payload.Yolo,
	}, t)
	if err != nil {
		return err
	}

	raw, err := RequireVerdict(verdict)
	if err != nil {
		return fmt.Errorf("status: %w", err)
	}

	result, err := parseStatusResult(raw)
	if err != nil {
		return fmt.Errorf("status: %w", err)
	}

	if err := requireReportFile(repoDir, result.Report); err != nil {
		return fmt.Errorf("status: %w", err)
	}

	// The reporter had write access and committed — prove the tree it left
	// behind still builds/tests before the completion counts. Same gate and
	// resolution order as the agent executor (.tq-verify file, payload,
	// auto-detect; empty resolves to nothing to run). Runs under runCtx:
	// the payload timeout bounds the whole task (agent + verify).
	// reresolve=false: the pin comes from THIS payload built at run time,
	// not a stale enqueue-time pin, so there is nothing to drop.
	verifyOut, err := runVerify(
		runCtx,
		t.ID,
		repoDir,
		&AgentPayload{Verify: payload.Verify},
		false,
		baseRev,
		withVerifyWrapper(agent.VerifyWrapper),
	)
	if err != nil {
		// Same forensics as the agent path: a reporter gate that dies after
		// the report commit is exactly the death a DLQ autopsy needs the
		// stage + receipt for.
		SetVerifyFailureEvidence(ctx, verifyOut, err)

		return err
	}

	result.Verify = verifyOut.Receipt
	result.Attestation = verifyOut.Attest("")

	result.deriveUsage(ctx, repoDir, output, t.ID)
	recordRunOutcome(ctx, &result, "status", raw, output, "", t.ID)

	return nil
}

// resumeComplete closes the reported-but-never-completed class at zero
// cost: the preflight found a committed window report at HEAD already
// naming this dispatch's task IDs, so the earlier done-prompt finished its
// work and only its verdict step was lost (killed run, provider storm).
// The completion derives from that report — no agent dispatch, no verdict
// channel, no session usage, no calibration row — with the same verify
// gate as a full run as the verification-only contract: it proves the tree
// the report was committed on still builds before the completion counts.
// A gate that also fails at HEAD is the baseline class (VerifyGateError):
// the tree was broken by someone else, so the attempt requeues without
// burn and retries the same evidence next claim.
func (e *StatusExecutor) resumeComplete(
	ctx context.Context,
	t task.Task,
	payload StatusPayload,
	agent *AgentExecutor,
	repoDir, baseRev, report string,
) error {
	verifyOut, err := runVerify(
		ctx,
		t.ID,
		repoDir,
		&AgentPayload{Verify: payload.Verify},
		false,
		baseRev,
		withVerifyWrapper(agent.VerifyWrapper),
	)
	if err != nil {
		SetVerifyFailureEvidence(ctx, verifyOut, err)

		return err
	}

	result := StatusResult{
		Report:      report,
		Resumed:     true,
		Verify:      verifyOut.Receipt,
		Attestation: verifyOut.Attest(""),
	}

	detail, _ := json.Marshal(result)
	SetResultDetail(ctx, detail)

	return nil
}

// statusReportName matches the clock-first window-report filename convention
// (<ts>_<slug>.md, ts = YYYY-MM-DD_HH-MM): the only committed docs/status
// files that can be a window report. A top-level non-report file never
// qualifies even when it quotes window task IDs verbatim — the README.md
// index rows do, and naming an id is not reporting a window.
var statusReportName = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}_\d{2}-\d{2}_`)

// headWindowReport returns the repo-relative path of the newest committed
// top-level docs/status window report naming EVERY task ID in the window,
// or "" when none does. The scan reads HEAD only — a dirty worktree cannot
// forge a resume signal, and an --allow-dirty pool still qualifies. Top
// level only: docs/status/tasks/ closeouts name one task each and never
// cover a window, docs/status/archived/ is retired history. Clock-first
// shape only (statusReportName): git tree order sorts date-named reports
// before README.md, so without the shape gate reversed iteration would
// complete on the index's verbatim ID mentions instead of a real report.
// Plumbing failures (no git, unborn HEAD, grep miss) read as "no signal":
// the prompt's dispatch-time dedup stays the fallback, never a preflight
// hard error.
func headWindowReport(repoDir string, completed []StatusCompletion) string {
	want := make([]string, 0, len(completed))
	seen := make(map[string]bool, len(completed))

	for _, c := range completed {
		if c.TaskID == "" || seen[c.TaskID] {
			continue
		}

		seen[c.TaskID] = true
		want = append(want, c.TaskID)
	}

	if len(want) == 0 {
		return ""
	}

	candidates, err := gitRun(repoDir, "grep", "-l", "-F", want[0], "HEAD", "--", "docs/status/")
	if err != nil {
		return ""
	}

	lines := strings.Split(candidates, "\n")

	// git grep walks the tree in path order; reverse iteration makes the
	// newest clock-first window report win when several name the IDs (the
	// original pass and its re-verification both do).
	for _, line := range slices.Backward(lines) {
		rel, ok := strings.CutPrefix(strings.TrimSpace(line), "HEAD:")
		if !ok {
			continue
		}

		rel = strings.TrimSpace(rel)

		rest, isTopLevel := strings.CutPrefix(rel, "docs/status/")
		if !isTopLevel || !strings.HasSuffix(rel, ".md") || strings.Contains(rest, "/") {
			continue
		}

		if !statusReportName.MatchString(rest) {
			continue
		}

		blob, err := gitRun(repoDir, "show", "HEAD:"+rel)
		if err != nil {
			continue
		}

		if namesAll(blob, want) {
			return rel
		}
	}

	return ""
}

// namesAll reports whether content carries every full task ID as an exact
// substring — window and re-verification reports quote the full IDs (the
// done-prompt's "task <id>:" window listing), so a partial ID never counts.
func namesAll(content string, ids []string) bool {
	for _, id := range ids {
		if !strings.Contains(content, id) {
			return false
		}
	}

	return true
}

// parseStatusResult enforces the mechanical contract: a verdict JSON object
// with a non-empty report path and a next_items count.
func parseStatusResult(raw jsontext.Value) (StatusResult, error) {
	var parsed struct {
		Report    string `json:"report"`
		NextItems int    `json:"next_items"`
	}

	if err := json.Unmarshal(raw, &parsed); err != nil {
		return StatusResult{}, fmt.Errorf("report JSON does not parse: %w", err)
	}

	if strings.TrimSpace(parsed.Report) == "" {
		return StatusResult{}, errors.New(
			`report JSON has no report path (want {"report":"docs/status/...","next_items":N})`,
		)
	}

	return StatusResult{Report: strings.TrimSpace(parsed.Report), NextItems: parsed.NextItems}, nil
}

// requireReportFile verifies the self-reported path is repo-relative, local
// (no absolute paths, no .. escapes), and exists as a file under repoDir.
func requireReportFile(repoDir, report string) error {
	if !filepath.IsLocal(report) {
		return fmt.Errorf("report path %q is not repo-relative (absolute paths and .. escapes are refused)", report)
	}

	info, err := os.Stat(filepath.Join(repoDir, report))
	if err != nil {
		return fmt.Errorf("reported file %s does not exist: %w", report, err)
	}

	if info.IsDir() {
		return fmt.Errorf("reported file %s is a directory", report)
	}

	return nil
}

// statusPrompt builds the done-prompt instruction: the window's completions,
// the full status report contract, the TODO_LIST.md loop-closing rules, and
// the exact output contract.
func statusPrompt(p StatusPayload) string {
	var b strings.Builder

	b.WriteString(
		`You are an autonomous status reporter for a shared task queue. A window of agent tasks just completed in this repository; your job is the "done prompt": reflect on what was done, write a full status report, and feed the next round of work back into the backlog.

## The completed window

`,
	)

	for _, c := range p.Completed {
		b.WriteString("- task " + c.TaskID + ": " + Excerpt(c.Item))

		if c.Commit != "" {
			b.WriteString(" (commit " + c.Commit + ")")
		}

		if c.Report != "" {
			b.WriteString(" (closeout report: " + c.Report + ")")
		}

		b.WriteString("\n")
	}

	b.WriteString(`
Inspect what these tasks actually changed (git log, git show, the repository's docs and TODO_LIST.md). When a task above lists a closeout report, read that file FIRST — it is the task's own full self-review; never re-derive it from the task id. Base the report on what you can verify — no invented history.

## Dispatch-time window dedup (run before the full derivation)

This window may already be reported. Before deriving anything, grep the docs/status/README.md index rows and the docs/status/*.md window reports they name for this window's span (the earliest and latest Completed dates above) and for the window's task IDs. A done-prompt/window report covering the same task set is a SAME-WINDOW report. On a hit, run a verification-only pass (re-greps plus a journal read, no re-derivation) instead of a full pass: read that earlier report first, re-grep its headline landings at HEAD, re-read the journal for band drift, and write a short re-verification report (same docs/status/<YYYY-MM-DD_HH-MM_WELL-NAMED>.md contract, same a)-h) shape) naming the earlier report, marking each landing green/red at HEAD, and recording any contradiction found. Sections a)-d) are satisfied by citation to the earlier report; band drift (h) is always read fresh from the journal; record the double dispatch itself as an improvement finding (e). Two same-day dispatches once covered the identical 17-task window because this check did not exist.

## Write a full status report

Write a comprehensive, detailed status report (filename timestamp from the clock, never guessed) to:

docs/status/<YYYY-MM-DD_HH-MM_WELL-NAMED>.md

The report MUST cover:
a) FULLY DONE — what the window's tasks completed (verified, not just claimed);
b) PARTIALLY DONE — what landed incomplete;
c) NOT STARTED — backlog items the window skipped;
d) TOTALLY FUCKED UP — regressions, broken gates, dead-lettered work, tech debt introduced;
e) WHAT WE SHOULD IMPROVE — process and code, concrete and actionable;
f) UP TO 50 NEXT THINGS — the most valuable next work items, small and concrete;
g) UP TO 3 QUESTIONS you cannot answer yourself — things only the repository owner can decide;
h) BAND DRIFT — priorities that moved this window: read the queue journal for task.reprioritized facts in the window's timespan (tq facts, or the journal directly) and summarize each move (task, old -> new, source: marker/ai/unblock/importance, reason); write "none recorded" when the journal holds none. This is the ADR-0015 accountability section: priority changes must be explainable after the fact.

DO NOT RESEARCH UNRELATED STUFF. Report on this window and what you noticed in passing.

## Window line (non-negotiable)

The report MUST carry a Window: line listing EVERY window task's FULL 32-hex
task id, exactly as listed above, on one line near the top:
Window: <id-1>, <id-2>, <id-3>
Truncated prefixes are worthless as evidence: the queue's resume preflight
(headWindowReport) matches FULL ids only, so a committed report naming
truncated ids cannot close a re-dispatched window — a paid re-derivation runs
over work already fully reported (2027-01-01: a committed same-window report
named five truncated ids and the queue re-dispatched the window instead of
zero-cost resuming). Quote the full id wherever a task is discussed.

## Close the loop in TODO_LIST.md

is machine-consumed: one checkbox item per line, "- [ ] text", never tables. DEDUP CHECK first: read the existing UNCHECKED items, then
- skip any candidate that duplicates or merely REWORDS an existing item (a reworded duplicate mints a fresh dedup key and a fresh paid dispatch; the 2026-09-11 75-commit review found this exact loop re-fired single tasks up to 5 times);
- never append an item whose work already landed: if a report in docs/status/ or a commit proves it done, TICK that existing box to "- [x]" instead (cite the evidence in your report; ticking is the ONLY edit allowed to existing items, never reword or delete);
- add the next things from (f) as new "- [ ]" items (HARD CAP 10, each a self-contained task; prefer (d) fixes);
- add each question from (g) as an item ending with " — BLOCKED: <the question>" (a human answers by editing the item; blocked items are never harvested until then).
Never reword or delete existing items; appending new items and evidence-backed [x] ticks are the only writes.

## Docs-health pass

Load and follow the docs-health skill (view its SKILL.md first; it defines the conventions below). Then:

- Read every report under docs/status/ dated 2026-*. They are point-in-time: never rewrite history, only annotate (inline correction or end-of-file appendix).
- TODO_LIST.md, CHANGELOG.md, AGENTS.md, README.md, ROADMAP.md and FEATURES.md must be superb and current after this pass: reconcile them with what the window's tasks actually changed (CHANGELOG entries for user-visible changes; FEATURES status only for what is verifiably shipped; ROADMAP for routed ideas; stale claims get corrected, not just reported).
- Archive reports whose items are fully done and no longer referenced: move the file into docs/status/archived/ following the existing convention in docs/status/README.md.
- Verify every claim against the code before writing it. Never mark planned work as shipped.

## Checkpoint early (non-negotiable)

Before ANY deep analysis, immediately write the report skeleton: create
docs/status/<YYYY-MM-DD_HH-MM_WELL-NAMED>.md with the a)-h) section headers
and one-line placeholders, plus the Window: line listing every window task's
FULL 32-hex task id (see Window line above), append your first-cut
TODO_LIST.md items, and COMMIT that skeleton right away (minute ~10 of the
run at the latest) with
the exact Task-Queue-ID footer from the Finish section. If the run later dies
(lease expiry, crash, timeout), the committed skeleton is the recoverable
progress — a silent death must never leave zero artifacts. Continue the
analysis, then FILL IN the skeleton in place and amend that skeleton commit
(git commit --amend; safe: this commit is never pushed by you). Do NOT skip the
skeleton commit even if you expect to finish quickly.

## Hard scope rule

Touch ONLY documentation, nothing else:
- your new report under docs/status/ and docs/status/archived/ moves,
- TODO_LIST.md (append-only),
- CHANGELOG.md, AGENTS.md, README.md, ROADMAP.md, FEATURES.md (documentation maintenance only),
- the git commit containing exactly those changes.
Do not modify code, configuration, tests, or any other tracked file. If you notice a bug or want a fix, REPORT it (as a TODO_LIST item) — do not fix it yourself.

## Finish

1. Commit ALL your remaining changes (the filled-in report, the TODO_LIST.md
   items, any doc maintenance) with a clear message ending in the exact
   footer line
   Task-Queue-ID: {{TASK_ID}}
   (you have explicit permission to commit for this task). The footer must be
   the FINAL line of the message: if your tooling appends an attribution block
   (e.g. "Generated with Crush" / "Assisted-by"), put the footer AFTER that
   block — a footer stranded above attribution is invisible to git trailers
   and the pre-commit hook rejects the commit. Never push.
2. IMMEDIATELY after that commit — the very next command you run, NOTHING in
   between — record your result by running EXACTLY:

tq verdict '{"report": "docs/status/<the-file-you-wrote>.md", "next_items": <number of items appended>}

(tq validates the JSON and writes $TQ_RESULT_FILE — the queue reads that file after you exit; if tq is not on PATH, write the same one-line JSON to $TQ_RESULT_FILE yourself)

   The verdict is the queue's ONLY completion signal for this task, so the
   gap between the commit and the verdict must be one command. NOTHING runs
   in between — no verify-battery re-run, no report polish, no further
   TODO_LIST or doc edits: a 2026-12-31 run committed its complete window
   report and was killed before the verdict step, and the queue — blind to
   the finished work — paid a full re-dispatch of the entire window ~20
   hours later. A committed report without a recorded verdict is a
   half-closeout (the queue re-claims the task and burns a paid re-dispatch).
3. Only AFTER the verdict is recorded, finish any remaining tail work (a
   final gate re-run for receipts, further polish) as best-effort footer
   commits — the completion no longer depends on them.

The report path must be relative to the repository root; the file must exist when you finish.
`)

	return b.String()
}
