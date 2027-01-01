//go:build unix

package executor

import (
	"context"
	"encoding/json/v2"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/larsartmann/go-taskqueue/internal/task"
)

func statusTaskT(t *testing.T, p StatusPayload) task.Task {
	t.Helper()

	payload, err := json.Marshal(p)
	if err != nil {
		t.Fatalf("render status payload: %v", err)
	}

	return task.Task{Type: TaskTypeStatus, Payload: payload}
}

func statusPayloadT() StatusPayload {
	return StatusPayload{
		Repo:    "demo",
		Project: "demo",
		Completed: []StatusCompletion{
			{TaskID: "t-1", Item: "add the frobnicator", Commit: "abc1234", Files: []string{"frob.go"}},
			{TaskID: "t-2", Item: "fix the flimflam"},
		},
	}
}

func TestParseStatusResultTable(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		output       string
		wantErr      bool
		wantReport   string
		wantNextItem int
	}{
		{
			name:         "report with next items",
			output:       "reporting...\nTQ_RESULT: {\"report\":\"docs/status/2026-09-08_20-40_demo.md\",\"next_items\":12}\n",
			wantReport:   "docs/status/2026-09-08_20-40_demo.md",
			wantNextItem: 12,
		},
		{
			name:       "zero next items is fine",
			output:     "TQ_RESULT: {\"report\":\"docs/status/x.md\",\"next_items\":0}",
			wantReport: "docs/status/x.md",
		},
		{
			name:    "no marker is invalid",
			output:  "I reported, trust me",
			wantErr: true,
		},
		{
			name:    "broken json is invalid",
			output:  "TQ_RESULT: {\"report\": docs/status/x.md}",
			wantErr: true,
		},
		{
			name:    "missing report path is invalid",
			output:  "TQ_RESULT: {\"next_items\":3}",
			wantErr: true,
		},
		{
			name:    "blank report path is invalid",
			output:  "TQ_RESULT: {\"report\":\"   \",\"next_items\":3}",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := parseStatusResult(testVerdictLine(t, tt.output))
			if tt.wantErr {
				if err == nil {
					t.Fatalf("parseStatusResult(%q) = %+v, want error", tt.output, got)
				}

				return
			}

			if err != nil {
				t.Fatalf("parseStatusResult(%q): %v", tt.output, err)
			}

			if got.Report != tt.wantReport {
				t.Fatalf("report = %q, want %q", got.Report, tt.wantReport)
			}

			if got.NextItems != tt.wantNextItem {
				t.Fatalf("next_items = %d, want %d", got.NextItems, tt.wantNextItem)
			}
		})
	}
}

// TestStatusExecutorHappyPath pins the done-prompt flow: the stub agent
// writes the report inside the repo (the executor runs it with cwd=repo),
// emits the contract line, and the structured detail lands on the sink.
func TestStatusExecutorHappyPath(t *testing.T) {
	t.Parallel()

	repo := t.TempDir()

	body := "mkdir -p docs/status\n"
	body += "echo '# report' > docs/status/2026-09-08_20-40_demo.md\n"
	body += `printf '%s' '{"report":"docs/status/2026-09-08_20-40_demo.md","next_items":5}' > "$TQ_RESULT_FILE"`

	e := &StatusExecutor{Agent: &AgentExecutor{Bin: makeStubAgent(t, body)}}

	ctx, sink := NewSink(context.Background())
	if err := e.Execute(ctx, statusTaskT(t, StatusPayload{
		Repo:      repo,
		Project:   "demo",
		Completed: []StatusCompletion{{TaskID: "t-1", Item: "do the thing"}},
	})); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	var got StatusResult
	if err := json.Unmarshal(sink.Detail(), &got); err != nil {
		t.Fatalf("sink detail %s: %v", sink.Detail(), err)
	}

	if got.Report != "docs/status/2026-09-08_20-40_demo.md" || got.NextItems != 5 {
		t.Fatalf("detail = %+v, want report path and next_items=5", got)
	}
}

func TestStatusExecutorMissingReportFileFailsRetryable(t *testing.T) {
	t.Parallel()

	bin := makeStubAgent(
		t,
		`printf '%s' '{"report":"docs/status/never-written.md","next_items":1}' > "$TQ_RESULT_FILE"`,
	)
	e := &StatusExecutor{Agent: &AgentExecutor{Bin: bin}}

	err := e.Execute(context.Background(), statusTaskT(t, StatusPayload{
		Repo: t.TempDir(), Project: "demo",
		Completed: []StatusCompletion{{TaskID: "t-1", Item: "item"}},
	}))
	if err == nil {
		t.Fatal("Execute with missing report file must fail")
	}

	if _, ok := errors.AsType[*PermanentError](err); ok {
		t.Fatalf("missing report file must be retryable, got permanent: %v", err)
	}
}

// TestStatusExecutorPathConfinement: a model-echoed path escaping the repo is
// refused even when the file exists outside it.
func TestStatusExecutorPathConfinement(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	repo := filepath.Join(dir, "repo")
	if err := os.MkdirAll(repo, 0o750); err != nil {
		t.Fatal(err)
	}

	outside := filepath.Join(dir, "outside.md")
	if err := os.WriteFile(outside, []byte("stolen"), 0o644); err != nil {
		t.Fatal(err)
	}

	rel, err := filepath.Rel(repo, outside)
	if err != nil {
		t.Fatal(err)
	}

	bin := makeStubAgent(t, stubVerdict("{\"report\":\""+rel+"\",\"next_items\":0}"))
	e := &StatusExecutor{Agent: &AgentExecutor{Bin: bin}}

	err = e.Execute(context.Background(), statusTaskT(t, StatusPayload{
		Repo: repo, Project: "demo",
		Completed: []StatusCompletion{{TaskID: "t-1", Item: "item"}},
	}))
	if err == nil {
		t.Fatal("Execute with escaping report path must fail")
	}

	if !strings.Contains(err.Error(), "not repo-relative") {
		t.Fatalf("want confinement error, got: %v", err)
	}
}

func TestStatusExecutorInvalidOutputFailsAttemptRetryable(t *testing.T) {
	t.Parallel()

	bin := makeStubAgent(t, "echo 'status: good, probably'")
	e := &StatusExecutor{Agent: &AgentExecutor{Bin: bin}}

	err := e.Execute(context.Background(), statusTaskT(t, StatusPayload{
		Repo: t.TempDir(), Project: "demo",
		Completed: []StatusCompletion{{TaskID: "t-1", Item: "item"}},
	}))
	if err == nil {
		t.Fatal("Execute with no verdict must fail")
	}

	if _, ok := errors.AsType[*PermanentError](err); ok {
		t.Fatalf("invalid output must be retryable, got permanent: %v", err)
	}
}

func TestStatusExecutorPayloadContractMissesArePermanent(t *testing.T) {
	t.Parallel()

	bin := makeStubAgent(t, ":")
	e := &StatusExecutor{Agent: &AgentExecutor{Bin: bin}}

	tests := []struct {
		name string
		raw  string
	}{
		{name: "empty payload", raw: ""},
		{name: "broken json", raw: "{"},
		{name: "no repo", raw: `{"project":"demo","completed":[{"task_id":"t-1","item":"x"}]}`},
		{name: "no project", raw: `{"repo":"/tmp/demo","completed":[{"task_id":"t-1","item":"x"}]}`},
		{name: "empty window", raw: `{"repo":"/tmp/demo","project":"demo","completed":[]}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := e.Execute(context.Background(), task.Task{Type: TaskTypeStatus, Payload: []byte(tt.raw)})

			_, ok := errors.AsType[*PermanentError](err)
			if err == nil || !ok {
				t.Fatalf("payload miss %q must be permanent, got: %v", tt.name, err)
			}
		})
	}
}

// TestStatusExecutorPromptCarriesWindowContext asserts the done prompt names
// the window's tasks, the TODO_LIST.md loop-closing rules, the report
// destination, and the output contract.
func TestStatusExecutorPromptCarriesWindowContext(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	promptLog := filepath.Join(dir, "prompt.log")
	bin := filepath.Join(dir, "prompt-agent")

	script := "#!/bin/sh\nfor a in \"$@\"; do echo \"$a\"; done > \"" + promptLog + "\"\n"
	script += "mkdir -p docs/status\n"
	script += "echo '# report' > docs/status/r.md\n"
	script += stubVerdict("{\"report\":\"docs/status/r.md\",\"next_items\":1}") + "\n"

	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatalf("write stub: %v", err)
	}

	repo := filepath.Join(dir, "repo")
	if err := os.MkdirAll(repo, 0o750); err != nil {
		t.Fatal(err)
	}

	setupGitRepo(t, repo)

	e := &StatusExecutor{Agent: &AgentExecutor{Bin: bin}}

	payload := statusPayloadT()
	payload.Repo = repo
	payload.Completed[0].Report = "docs/status/2026-09-14_10-00_task-t-1.md"

	if err := e.Execute(context.Background(), statusTaskT(t, payload)); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	raw, err := os.ReadFile(promptLog)
	if err != nil {
		t.Fatal(err)
	}

	prompt := string(raw)

	for _, want := range []string{
		"t-1",
		"add the frobnicator",
		"abc1234",
		"closeout report: docs/status/2026-09-14_10-00_task-t-1.md",
		"t-2",
		"docs/status/<YYYY-MM-DD_HH-MM_WELL-NAMED>.md",
		"TODO_LIST.md",
		"— BLOCKED:",
		"DEDUP CHECK",
		"HARD CAP 10",
		"evidence-backed [x] ticks",
		"Never push",
		"tq verdict '{",
		"TQ_RESULT_FILE",
		"status reporter",
		"Hard scope rule",
		"append-only",
		"do not fix it yourself",
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt missing %q", want)
		}
	}
}

// TestStatusExecutorVerifyGateGatesCompletion pins the repo quality gate: the
// reporter commits, so it can break the tree it just reported on — a failing
// verify command must fail the attempt (retryable), a passing or absent one
// must complete.
func TestStatusExecutorVerifyGateGatesCompletion(t *testing.T) {
	t.Parallel()

	report := "mkdir -p docs/status\n"
	report += "echo '# report' > docs/status/r.md\n"
	report += `printf '%s' '{"report":"docs/status/r.md","next_items":0}' > "$TQ_RESULT_FILE"`

	tests := []struct {
		name    string
		verify  string
		wantErr bool
	}{
		{name: "passing verify completes", verify: "test -f docs/status/r.md"},
		{name: "empty verify resolves to nothing", verify: ""},
		{name: "failing verify fails the attempt", verify: "exit 7", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			e := &StatusExecutor{Agent: &AgentExecutor{Bin: makeStubAgent(t, report)}}

			err := e.Execute(context.Background(), statusTaskT(t, StatusPayload{
				Repo: t.TempDir(), Project: "demo",
				Completed: []StatusCompletion{{TaskID: "t-1", Item: "item"}},
				Verify:    tt.verify,
			}))
			if !tt.wantErr {
				if err != nil {
					t.Fatalf("Execute: %v", err)
				}

				return
			}

			if err == nil {
				t.Fatal("failing verify must fail the attempt")
			}

			if !strings.Contains(err.Error(), "verify failed") {
				t.Fatalf("want verify-gate error, got: %v", err)
			}

			if _, ok := errors.AsType[*PermanentError](err); ok {
				t.Fatalf("verify failure must be retryable, got permanent: %v", err)
			}
		})
	}
}

// commitAllT stages and commits everything in the fixture repo (setupGitRepo
// pinned the repo-local identity, so no env juggling).
func commitAllT(t *testing.T, repo, msg string) {
	t.Helper()

	add := exec.Command("git", "-C", repo, "add", "-A")
	if out, err := add.CombinedOutput(); err != nil {
		t.Fatalf("git add: %v: %s", err, out)
	}

	commit := exec.Command("git", "-C", repo, "commit", "-q", "--allow-empty", "-m", msg)
	if out, err := commit.CombinedOutput(); err != nil {
		t.Fatalf("git commit: %v: %s", err, out)
	}
}

// TestStatusPromptRecordsVerdictImmediately pins the verdict-position cure
// for the reported-but-never-completed class (done-prompt task
// 000001a2c942682c: the run committed its full window report and died
// before the verdict step, so the queue re-dispatched the entire window
// ~20 h later for fully reported work): the Finish contract must order the
// verdict as the very next command after the commit and demote every
// remaining step to post-verdict best effort. Also pinned beside it: the
// full-id evidence contract (2027-01-01 21-45 §e1) — the committed report
// must carry a Window: line quoting every window task's FULL 32-hex id, or
// the resume preflight (full-id matcher) can never fire on the report and a
// paid re-dispatch follows over fully reported work. Phrase matching is
// whitespace-collapsed so line wrapping inside the template cannot
// false-fail the pin.
func TestStatusPromptRecordsVerdictImmediately(t *testing.T) {
	t.Parallel()

	collapsed := strings.Join(strings.Fields(statusPrompt(statusPayloadT())), " ")

	for _, want := range []string{
		"IMMEDIATELY after that commit",
		"NOTHING in between",
		"ONLY completion signal",
		"must be one command",
		"Only AFTER the verdict is recorded",
		"half-closeout",
		"MUST carry a Window: line",
		"FULL 32-hex task id",
		"cannot close a re-dispatched window",
	} {
		if !strings.Contains(collapsed, want) {
			t.Fatalf("prompt lacks %q (verdict-immediately contract missing)", want)
		}
	}
}

// TestHeadWindowReportTable pins the resume preflight's matcher (the
// reported-but-never-completed cure): a committed top-level docs/status
// window report naming EVERY window task ID is the resume signal; a
// subdirectory closeout, a partial ID match, an uncommitted worktree file,
// an archived report, a top-level non-report file (the README.md index
// quotes the IDs verbatim and tree order sorts it before the date-named
// reports, so reversed iteration would examine it first) and git plumbing
// failures never are — the preflight degrades to "no signal" and the
// prompt's dispatch-time dedup stays the fallback.
func TestHeadWindowReportTable(t *testing.T) {
	t.Parallel()

	window := []StatusCompletion{
		{TaskID: "0001a", Item: "one"},
		{TaskID: "0001b", Item: "two"},
	}

	newRepo := func(t *testing.T, files map[string]string, commit bool) string {
		t.Helper()

		repo := t.TempDir()
		setupGitRepo(t, repo)

		for rel, body := range files {
			path := filepath.Join(repo, rel)
			if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}

		if commit {
			commitAllT(t, repo, "window report")
		}

		return repo
	}

	tests := []struct {
		name   string
		files  map[string]string
		commit bool
		window []StatusCompletion
		want   string
	}{
		{
			name: "committed report naming every id is the signal",
			files: map[string]string{
				"docs/status/2026-12-31_14-09_window.md": "# window\n- task 0001a: one\n- task 0001b: two\n",
			},
			commit: true,
			window: window,
			want:   "docs/status/2026-12-31_14-09_window.md",
		},
		{
			name: "newest matching report wins",
			files: map[string]string{
				"docs/status/2026-12-31_14-09_window.md":   "- task 0001a: one\n- task 0001b: two\n",
				"docs/status/2027-01-01_14-41_reverify.md": "re-verification: - task 0001a: one - task 0001b: two\n",
			},
			commit: true,
			window: window,
			want:   "docs/status/2027-01-01_14-41_reverify.md",
		},
		{
			name: "partial id match is no signal",
			files: map[string]string{
				"docs/status/2026-12-31_14-09_window.md": "- task 0001a: one\n",
			},
			commit: true,
			window: window,
			want:   "",
		},
		{
			name: "uncommitted report is no signal",
			files: map[string]string{
				"docs/status/2026-12-31_14-09_window.md": "- task 0001a: one\n- task 0001b: two\n",
			},
			commit: false,
			window: window,
			want:   "",
		},
		{
			name: "tasks closeout never covers a window",
			files: map[string]string{
				"docs/status/tasks/2026-12-31_task-0001a.md": "0001a\n0001b\n",
			},
			commit: true,
			window: window,
			want:   "",
		},
		{
			name: "archived report is retired history",
			files: map[string]string{
				"docs/status/archived/2026-12-31_14-09_window.md": "0001a\n0001b\n",
			},
			commit: true,
			window: window,
			want:   "",
		},
		{
			name: "README index naming every id never outranks the report",
			files: map[string]string{
				"docs/status/2027-01-01_14-41_reverify.md": "- task 0001a: one - task 0001b: two\n",
				"docs/status/README.md":                    "# Index\n- 2027-01-01: task 0001a one; task 0001b two\n",
			},
			commit: true,
			window: window,
			want:   "docs/status/2027-01-01_14-41_reverify.md",
		},
		{
			name: "README-only index mentions are no signal",
			files: map[string]string{
				"docs/status/README.md": "task 0001a: one\n task 0001b: two\n",
			},
			commit: true,
			window: window,
			want:   "",
		},
		{
			name:   "id appears nowhere is no signal",
			commit: true,
			window: []StatusCompletion{{TaskID: "ffff", Item: "ghost"}},
			want:   "",
		},
		{
			name:   "empty window is no signal",
			commit: true,
			window: nil,
			want:   "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			repo := newRepo(t, tt.files, tt.commit)

			if got := headWindowReport(repo, tt.window); got != tt.want {
				t.Fatalf("headWindowReport = %q, want %q", got, tt.want)
			}
		})
	}

	t.Run("no git repo is no signal", func(t *testing.T) {
		t.Parallel()

		if got := headWindowReport(t.TempDir(), window); got != "" {
			t.Fatalf("headWindowReport = %q, want empty outside a git repo", got)
		}
	})
}

// TestStatusExecutorResumeCompletesWithoutAgent pins the zero-cost cure for
// the reported-but-never-completed class: when a committed window report at
// HEAD already names the dispatch's task IDs, the executor completes from
// that evidence — the stub agent (which fails loudly if dispatched) never
// runs, the verdict channel is not needed, and the detail carries
// resumed=true naming the committed report with its verify receipt. The
// gate still gates: a pre-existing red tree is the baseline class
// (retryable requeue without burn), never a completion and never permanent.
func TestStatusExecutorResumeCompletesWithoutAgent(t *testing.T) {
	t.Parallel()

	newResumeRepo := func(t *testing.T) string {
		t.Helper()

		repo := t.TempDir()
		setupGitRepo(t, repo)

		path := filepath.Join(repo, "docs/status/2026-12-31_14-09_window.md")
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("# window\n- task t-1: done\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		commitAllT(t, repo, "docs(status): done-prompt window report")

		return repo
	}

	tests := []struct {
		name    string
		verify  string
		wantErr bool
	}{
		{name: "passing gate completes the resume", verify: "test -f docs/status/2026-12-31_14-09_window.md"},
		{name: "pre-existing red gate requeues retryable", verify: "exit 7", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			repo := newResumeRepo(t)

			e := &StatusExecutor{Agent: &AgentExecutor{Bin: makeStubAgent(t, "echo 'agent must never run on a resume' >&2; exit 99")}}

			ctx, sink := NewSink(context.Background())
			err := e.Execute(ctx, statusTaskT(t, StatusPayload{
				Repo:      repo,
				Project:   "demo",
				Completed: []StatusCompletion{{TaskID: "t-1", Item: "item"}},
				Verify:    tt.verify,
			}))

			if tt.wantErr {
				if err == nil {
					t.Fatal("resume over a pre-existing red gate must fail")
				}

				if _, ok := errors.AsType[*VerifyGateError](err); !ok {
					t.Fatalf("pre-existing red gate must classify as the VerifyGateError baseline class, got: %v", err)
				}

				if _, ok := errors.AsType[*PermanentError](err); ok {
					t.Fatal("baseline gate failure must be retryable")
				}

				return
			}

			if err != nil {
				t.Fatalf("Execute: %v", err)
			}

			var got StatusResult
			if err := json.Unmarshal(sink.Detail(), &got); err != nil {
				t.Fatalf("sink detail %s: %v", sink.Detail(), err)
			}

			if !got.Resumed || got.Report != "docs/status/2026-12-31_14-09_window.md" {
				t.Fatalf("detail = %+v, want resumed completion naming the committed report", got)
			}

			if got.Verify == nil {
				t.Fatal("resume completion must carry the verify receipt")
			}
		})
	}
}

// TestStatusPromptCarriesBandDriftSection pins the T36 parity: the
// done-prompt report contract includes the ADR-0015 band-drift section,
// and the session-close mint (same StatusPayload + executor) inherits it
// structurally.
func TestStatusPromptCarriesBandDriftSection(t *testing.T) {
	t.Parallel()

	prompt := statusPrompt(StatusPayload{Repo: "demo", Completed: []StatusCompletion{
		{TaskID: "000test", Item: "ship the thing"},
	}})

	for _, want := range []string{"BAND DRIFT", "task.reprioritized", "none recorded"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt lacks %q (band-drift section missing)", want)
		}
	}
}

// TestStatusPromptCarriesCheckpointEarly pins the silent-death cure
// (2026-10-30 03-35 done-prompt report §e2): workers 53564/21570 each held
// the done-prompt claim ~45min+ with ZERO recoverable artifacts; the
// contract must order a skeleton report + TODO appends committed EARLY so a
// lease-expiry release leaves recoverable progress.
func TestStatusPromptCarriesCheckpointEarly(t *testing.T) {
	t.Parallel()

	prompt := statusPrompt(StatusPayload{Repo: "demo", Completed: []StatusCompletion{
		{TaskID: "000test", Item: "ship the thing"},
	}})

	for _, want := range []string{
		"Checkpoint early",
		"report skeleton",
		"git commit --amend",
		"never leave zero artifacts",
		"the Window: line listing every window task's",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt lacks %q (checkpoint-early section missing)", want)
		}
	}
}

// TestStatusPromptCarriesWindowDedup pins the dispatch-time window-report
// dedup (2026-11-02 twenty-seventh dispatch §e6/§f1: the twenty-sixth and
// twenty-seventh dispatches covered the identical 17-task window hours
// apart): the done-prompt contract must order a cheap same-window index
// check before the full derivation, and a hit must downgrade the pass to
// verification-only (re-greps plus a journal read, no re-derivation).
func TestStatusPromptCarriesWindowDedup(t *testing.T) {
	t.Parallel()

	prompt := statusPrompt(StatusPayload{Repo: "demo", Completed: []StatusCompletion{
		{TaskID: "000test", Item: "ship the thing"},
	}})

	for _, want := range []string{
		"Dispatch-time window dedup",
		"docs/status/README.md",
		"SAME-WINDOW report",
		"verification-only pass",
		"no re-derivation",
		"band drift",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt lacks %q (window-dedup section missing)", want)
		}
	}
}
