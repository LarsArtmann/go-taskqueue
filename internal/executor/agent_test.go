//go:build unix

package executor

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/larsartmann/go-taskqueue/internal/journal"
	"github.com/larsartmann/go-taskqueue/internal/queue"
	"github.com/larsartmann/go-taskqueue/internal/task"
)

// makeStubAgent writes an executable stand-in for the crush binary that
// ignores its arguments and runs body with cwd = repo dir.
func makeStubAgent(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "stub-agent")

	script := "#!/bin/sh\n" + body + "\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatalf("write stub agent: %v", err)
	}

	return path
}

// setupGitRepo moved to gittest_test.go (untagged) so the cross-platform
// gitscan tests stay compilable on windows.

func agentTaskT(t *testing.T, p AgentPayload) task.Task {
	t.Helper()

	payload, err := RenderAgentPayload(p)
	if err != nil {
		t.Fatalf("render payload: %v", err)
	}

	return task.Task{Type: TaskTypeAgent, Payload: payload}
}

// noGlobalCrushConfig pins the autonomy probe's global-config leg OFF for
// one test. The probe reads the HOME directory, so on a host that has a
// user-global crush.json the refusal these tests expect would flip.
func noGlobalCrushConfig(t *testing.T) {
	t.Helper()

	restore := userGlobalCrushConfig
	userGlobalCrushConfig = func() bool { return false }

	t.Cleanup(func() { userGlobalCrushConfig = restore })
}

func TestAgentExecutorRefusesDirtyTree(t *testing.T) {
	ctx := context.Background()
	repo := t.TempDir()
	setupGitRepo(t, repo)

	if err := os.WriteFile(filepath.Join(repo, "wip.txt"), []byte("human work"), 0o644); err != nil {
		t.Fatal(err)
	}

	e := &AgentExecutor{Bin: makeStubAgent(t, "echo should-not-run > ran.txt")}

	err := e.Execute(ctx, agentTaskT(t, AgentPayload{Repo: repo, Prompt: "hi"}))
	if err == nil || !strings.Contains(err.Error(), "uncommitted changes") {
		t.Fatalf("want dirty-tree refusal, got %v", err)
	}

	// The sentinel renders as a DISTINCT bracketed suffix after the
	// porcelain tail — "... wip.txt [dirty tree]" — so journal greps for
	// the refusal stay stable (the bare-words-glued-to-tail shape was
	// unreadable and ungreppable).
	if !strings.HasSuffix(err.Error(), " [dirty tree]") {
		t.Fatalf("refusal must end with the bracketed sentinel suffix, got: %q", err.Error())
	}

	if !errors.Is(err, ErrDirtyTree) {
		t.Fatalf("refusal lost the ErrDirtyTree chain: %v", err)
	}

	pre, ok := errors.AsType[*PreflightError](err)
	if !ok {
		t.Fatalf("err = %T, want *PreflightError", err)
	}

	if !pre.DirtyTree() {
		t.Errorf("DirtyTree() = false for a dirty-tree refusal: %v", err)
	}

	if _, err := os.Stat(filepath.Join(repo, "ran.txt")); err == nil {
		t.Fatal("agent ran despite dirty tree")
	}
}

func TestAgentExecutorDirtyTreeOverride(t *testing.T) {
	ctx := context.Background()
	repo := t.TempDir()
	setupGitRepo(t, repo)

	if err := os.WriteFile(filepath.Join(repo, "wip.txt"), []byte("human work"), 0o644); err != nil {
		t.Fatal(err)
	}

	no := false

	e := &AgentExecutor{Bin: makeStubAgent(t, "true")}
	if err := e.Execute(ctx, agentTaskT(t, AgentPayload{Repo: repo, Prompt: "hi", RequireClean: &no})); err != nil {
		t.Fatalf("Execute with require_clean=false: %v", err)
	}
}

func TestAgentExecutorNonGitRepoSkipsCleanCheck(t *testing.T) {
	ctx := context.Background()
	repo := t.TempDir()

	e := &AgentExecutor{Bin: makeStubAgent(t, "true")}
	if err := e.Execute(ctx, agentTaskT(t, AgentPayload{Repo: repo, Prompt: "hi"})); err != nil {
		t.Fatalf("non-git repo must skip clean check: %v", err)
	}
}

func TestAgentExecutorVerifyFailure(t *testing.T) {
	ctx := context.Background()
	repo := t.TempDir()
	e := &AgentExecutor{Bin: makeStubAgent(t, "true")}

	err := e.Execute(ctx, agentTaskT(t, AgentPayload{Repo: repo, Prompt: "hi", Verify: "false"}))
	if err == nil || !strings.Contains(err.Error(), "verify failed") {
		t.Fatalf("want verify failure, got %v", err)
	}
}

func TestAgentExecutorDefaultVerifyGoRepo(t *testing.T) {
	ctx := context.Background()

	repo := t.TempDir()
	if err := os.WriteFile(
		filepath.Join(repo, "go.mod"),
		[]byte("module demo.example.com/x\n\ngo 1.26\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(
		filepath.Join(repo, "main.go"),
		[]byte("package main\n\nfunc main() {}\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}

	e := &AgentExecutor{Bin: makeStubAgent(t, "true")}
	if err := e.Execute(ctx, agentTaskT(t, AgentPayload{Repo: repo, Prompt: "hi"})); err != nil {
		t.Fatalf("default go verify should pass on clean module: %v", err)
	}
}

func TestAgentExecutorDefaultVerifyDetectsBreakage(t *testing.T) {
	ctx := context.Background()

	repo := t.TempDir()
	if err := os.WriteFile(
		filepath.Join(repo, "go.mod"),
		[]byte("module demo.example.com/x\n\ngo 1.26\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(
		filepath.Join(repo, "main.go"),
		[]byte("package main\n\nfunc main() {}\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	// Stub agent "breaks" the repo: valid module gains an invalid file.
	e := &AgentExecutor{Bin: makeStubAgent(t, "echo 'package main func broken {' > broken.go")}

	err := e.Execute(ctx, agentTaskT(t, AgentPayload{Repo: repo, Prompt: "hi"}))
	if err == nil || !strings.Contains(err.Error(), "verify failed") {
		t.Fatalf("want default verify to catch broken go code, got %v", err)
	}
}

func TestAgentExecutorContextCancelKillsAgent(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	repo := t.TempDir()

	start := time.Now()
	e := &AgentExecutor{Bin: makeStubAgent(t, "echo evidence-marker-7f3a; sleep 30")}

	err := e.Execute(ctx, agentTaskT(t, AgentPayload{Repo: repo, Prompt: "hi"}))
	if err == nil || !strings.Contains(err.Error(), "cancelled") {
		t.Fatalf("want cancel error, got %v", err)
	}
	// The captured output must survive the cancel: it IS the failure
	// evidence the worker pins into task.failed (regression guard for the
	// go-retry migration, where DoWithValue dropped the value on error).
	if !strings.Contains(err.Error(), "evidence-marker-7f3a") {
		t.Fatalf("err = %v: cancel path lost the captured output tail", err)
	}

	if elapsed := time.Since(start); elapsed > 10*time.Second {
		t.Fatalf("cancellation took %s; agent not killed promptly", elapsed)
	}
}

func TestAgentPayloadSafetyFieldsRoundTrip(t *testing.T) {
	raw := `{"repo":"/tmp/r","prompt":"p","verify":"go test ./...","require_clean":false,"timeout_minutes":10}`

	var p AgentPayload
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if p.Verify != "go test ./..." || p.RequireClean == nil || *p.RequireClean || p.TimeoutMinutes != 10 {
		t.Fatalf("round trip lost safety fields: %+v", p)
	}
}

// TestAgentPayloadVersionGate pins the forward-compatibility rule: a
// versioned payload above what this binary understands fails as a
// PERMANENT error (dead-letter, no retry burn), while unversioned payloads
// keep decoding as v1.
func TestAgentPayloadVersionGate(t *testing.T) {
	t.Parallel()

	e := &AgentExecutor{}

	future := task.Task{Type: TaskTypeAgent, Payload: []byte(`{"v":2,"repo":"/tmp/r","prompt":"p"}`)}

	err := e.Execute(context.Background(), future)
	if err == nil || !strings.Contains(err.Error(), "payload version 2") {
		t.Fatalf("want unknown-version permanent error, got %v", err)
	}

	if _, ok := errors.AsType[*PermanentError](err); !ok {
		t.Fatalf("unknown payload version must be permanent, got %v", err)
	}

	v1 := task.Task{Type: TaskTypeAgent, Payload: []byte(`{"repo":"/tmp/nonexistent-v1","prompt":"p"}`)}

	err = e.Execute(context.Background(), v1)
	if err != nil && strings.Contains(err.Error(), "payload version") {
		t.Fatalf("unversioned payload must decode as v1, got %v", err)
	}
}

// TestAgentExecutorArgvContract pins the exact command line handed to the
// agent binary. crush (v0.92) accepts --cwd/--quiet/--model/--session after
// the run subcommand but has NO --yolo flag there — an arg-order regression
// here means every autonomous pool run dies with "Unknown flag" (this exact
// bug shipped once; the stub ignores argv, so only this test catches it).
func TestAgentExecutorArgvContract(t *testing.T) {
	dir := t.TempDir()
	argsLog := filepath.Join(dir, "argv.log")
	bin := filepath.Join(dir, "argv-agent")

	script := "#!/bin/sh\nprintf '%s\n' \"$@\" > \"" + argsLog + "\"\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatalf("write stub: %v", err)
	}

	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, ".crushrc"), []byte("permissions allow view\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	e := &AgentExecutor{Bin: bin, Yolo: true}
	if err := e.Execute(context.Background(), agentTaskT(t, AgentPayload{
		Repo: repo, Prompt: "do it", Model: "prov/m1",
	})); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	raw, err := os.ReadFile(argsLog)
	if err != nil {
		t.Fatal(err)
	}

	got := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")

	// The work prompt is the LAST argv element: the payload prompt plus
	// the verdict rail (M8 bridge). The rail embeds the per-run temp path
	// AND newlines (the stub logs one line per element, so the prompt
	// spans the remaining lines) — rejoin the tail and pin prefix+shape.
	wantPrefix := []string{"run", "--verbose", "--cwd", repo, "--model", "prov/m1", "--"}
	if len(got) < len(wantPrefix)+1 {
		t.Fatalf("argv = %v, want %v + the work prompt", got, wantPrefix)
	}

	for i := range wantPrefix {
		if got[i] != wantPrefix[i] {
			t.Fatalf("argv[%d] = %q, want %q (full: %v)", i, got[i], wantPrefix[i], got)
		}
	}

	prompt := strings.Join(got[len(wantPrefix):], "\n")
	if !strings.HasPrefix(
		prompt,
		"do it\n\nVerdict channel: record your final structured verdict before exiting by running: tq verdict --file /tmp/tq-verdict-",
	) {
		t.Fatalf("work prompt must be the payload prompt + the verdict rail: %q", prompt)
	}

	if !strings.Contains(
		prompt,
		"'<one-line result JSON>' — the queue reads this file; it is the ONLY verdict channel (a stdout line is never parsed)",
	) {
		t.Fatalf("work prompt lost the verdict rail wording: %q", prompt)
	}

	// The owner-question rail follows the verdict rail (same always-on
	// channel contract; task id and question path render per-run).
	if !strings.Contains(
		prompt,
		"Owner-question channel: if you need an owner ruling before finishing, run: tq ask --task ",
	) {
		t.Fatalf("work prompt lost the owner-question rail: %q", prompt)
	}

	if !strings.HasSuffix(prompt, "— the task parks without attempt burn until the answer arrives.") {
		t.Fatalf("work prompt rail tail changed: %q", prompt)
	}
}

// TestAgentPromptTaskIDSubstitution pins the {{TASK_ID}} placeholder: the
// queue task ID only exists at execution time, so prompt contracts carry the
// placeholder and the executor must resolve it to the task's real ID before
// the agent runs (agents then put Task-Queue-ID footers in their commits,
// making git log ↔ tq facts cross-reference; 21:40 report §e3).
func TestAgentPromptTaskIDSubstitution(t *testing.T) {
	dir := t.TempDir()
	argsLog := filepath.Join(dir, "argv.log")
	bin := filepath.Join(dir, "argv-agent")

	script := "#!/bin/sh\nprintf '%s\n' \"$@\" > \"" + argsLog + "\"\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatalf("write stub: %v", err)
	}

	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, ".crushrc"), []byte("permissions allow view\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	e := &AgentExecutor{Bin: bin}
	tk := agentTaskT(t, AgentPayload{Repo: repo, Prompt: "work item\n\nTask-Queue-ID: {{TASK_ID}}"})

	tk.ID = task.ID("000001a0fixedidforthesubstitutiontest")
	if err := e.Execute(context.Background(), tk); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	raw, err := os.ReadFile(argsLog)
	if err != nil {
		t.Fatal(err)
	}

	// The stub logs one line per argv element; the substituted prompt is
	// the final argument. The verdict rail follows the payload prompt, so
	// the resolved {{TASK_ID}} is pinned by containment (the rail's temp
	// path is per-run).
	want := "work item\n\nTask-Queue-ID: " + tk.ID.String()
	if !strings.Contains(string(raw), want) {
		t.Fatalf("argv log = %q, want the resolved prompt %q ({{TASK_ID}} resolved)", string(raw), want)
	}
}

// TestAgentCrushServerSeam pins the L1 client-server seam
// (AgentExecutor.CrushServer): when set, the work-run argv gains
// `-H <unix://socket>` and the agent env gains CRUSH_CLIENT_SERVER=1;
// a scheme-less path is NORMALIZED to unix:// (crush rejects bare paths
// with "Invalid host URL" — caught live by the pool smoke's V2.10 leg);
// when empty, neither appears (today's in-process path — the rollback
// contract). Pinned via a stub that dumps argv AND its environment.
func TestAgentCrushServerSeam(t *testing.T) {
	for _, tc := range []struct {
		name    string
		server  string
		wantArg bool
	}{
		{name: "seam off keeps today's argv", server: "", wantArg: false},
		{name: "seam on routes via -H", server: "/tmp/crush-pool.sock", wantArg: true},
		{name: "full URL passes through unchanged", server: "unix:///tmp/s.sock", wantArg: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			argsLog := filepath.Join(dir, "argv.log")
			envLog := filepath.Join(dir, "env.log")
			bin := filepath.Join(dir, "argv-env-agent")

			script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"" + argsLog + "\"\nenv > \"" + envLog + "\"\n"
			if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
				t.Fatalf("write stub: %v", err)
			}

			repo := t.TempDir()
			if err := os.WriteFile(
				filepath.Join(repo, ".crushrc"),
				[]byte("permissions allow view\n"),
				0o644,
			); err != nil {
				t.Fatal(err)
			}

			e := &AgentExecutor{Bin: bin, CrushServer: tc.server}
			if err := e.Execute(
				context.Background(),
				agentTaskT(t, AgentPayload{Repo: repo, Prompt: "hi"}),
			); err != nil {
				t.Fatalf("Execute: %v", err)
			}

			raw, err := os.ReadFile(argsLog)
			if err != nil {
				t.Fatal(err)
			}

			argv := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
			hasHost := false
			wantHost := crushHostFlag(tc.server)

			for i, a := range argv {
				if a == "-H" && i+1 < len(argv) && argv[i+1] == wantHost {
					hasHost = true
				}
			}

			if hasHost != tc.wantArg {
				t.Fatalf("argv %v: -H %s presence = %v, want %v", argv, wantHost, hasHost, tc.wantArg)
			}

			// Work turns ALWAYS run --verbose now: the session-id line the
			// session-retry ladder needs (and the routed severed-stream WARN,
			// the rc-0-lie discriminator) are both quiet-suppressed. The
			// stub argv carries exactly one of the two verbs.
			routedVerb := ""

			for _, a := range argv {
				if a == "--verbose" || a == "--quiet" {
					routedVerb = a
				}
			}

			if routedVerb != "--verbose" {
				t.Fatalf("argv %v: run verb = %q, want %q", argv, routedVerb, "--verbose")
			}

			envRaw, err := os.ReadFile(envLog)
			if err != nil {
				t.Fatal(err)
			}

			wantEnv := "CRUSH_CLIENT_SERVER=1"

			hasEnv := strings.Contains(string(envRaw), wantEnv)
			if hasEnv != tc.wantArg {
				t.Fatalf("env has %q = %v, want %v", wantEnv, hasEnv, tc.wantArg)
			}
		})
	}
}

// TestVerdictRailBakedIntoPrompts pins the M8 bridge: when the verdict
// channel exists, BOTH the work prompt and the closeout prompt carry the
// rail naming the per-run path (`tq verdict --file <path>`), and the env
// channel stays byte-identical (TQ_RESULT_FILE exported as before) — the
// rail is additive, so local runs keep today's contract while routed
// runs (whose bash tool cannot see the env) still find the channel.
// TestAskDBChannelInjected pins the dispatched owner-question channel:
// TQ_DB stays denylist-stripped (the production journal is not an
// agent's business), but the pool's journal rides TQ_ASK_DB so
// `tq ask --task <id>` routes home instead of dead-ending on
// ./tasks.db ("task: not found", the 2026-11-09 §a7 class).
func TestAskDBChannelInjected(t *testing.T) {
	dir := t.TempDir()
	envLog := filepath.Join(dir, "env.log")

	stub := "#!/bin/sh\n" +
		"env >> \"" + envLog + "\"\n" +
		"echo 'Created session for non-interactive run session_id=stub-sess-1'\n"

	bin := filepath.Join(dir, "askdb-agent")
	if err := os.WriteFile(bin, []byte(stub), 0o755); err != nil {
		t.Fatalf("write stub: %v", err)
	}

	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, ".crushrc"), []byte("permissions allow view\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Setenv("TQ_DB", "/pool/production/tasks.db")

	e := &AgentExecutor{Bin: bin, AskDB: "/pool/production/tasks.db"}
	if err := e.Execute(
		context.Background(),
		agentTaskT(t, AgentPayload{Repo: repo, Prompt: "do the work"}),
	); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	envRaw, err := os.ReadFile(envLog)
	if err != nil {
		t.Fatal(err)
	}

	env := string(envRaw)

	if !strings.Contains(env, "TQ_ASK_DB=/pool/production/tasks.db") {
		t.Fatalf("agent env lacks the ask channel TQ_ASK_DB — dispatched asks dead-end on ./tasks.db:\n%s", env)
	}

	for line := range strings.SplitSeq(env, "\n") {
		if key, _, found := strings.Cut(line, "="); found && key == "TQ_DB" {
			t.Fatalf("TQ_DB leaked into the agent env: %s", line)
		}
	}
}

func TestVerdictRailBakedIntoPrompts(t *testing.T) {
	dir := t.TempDir()
	argsLog := filepath.Join(dir, "argv.log")
	envLog := filepath.Join(dir, "env.log")

	// One stub, two turns: dump argv+env APPEND-mode (the closeout turn
	// overwrites the work turn otherwise) and emit the session-id line the
	// closeout seam extracts.
	stub := "#!/bin/sh\n" +
		"printf '%s\\n' \"$@\" >> \"" + argsLog + "\"\n" +
		"echo '---' >> \"" + argsLog + "\"\n" +
		"env >> \"" + envLog + "\"\n" +
		"echo '---' >> \"" + envLog + "\"\n" +
		"echo 'Created session for non-interactive run session_id=stub-sess-1'\n"

	bin := filepath.Join(dir, "rail-agent")
	if err := os.WriteFile(bin, []byte(stub), 0o755); err != nil {
		t.Fatalf("write stub: %v", err)
	}

	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, ".crushrc"), []byte("permissions allow view\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	e := &AgentExecutor{
		Bin:            bin,
		CloseoutPrompt: "close out task {{TASK_ID}}",
	}
	if err := e.Execute(
		context.Background(),
		agentTaskT(t, AgentPayload{Repo: repo, Prompt: "do the work"}),
	); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	raw, err := os.ReadFile(argsLog)
	if err != nil {
		t.Fatal(err)
	}

	invocations := strings.Split(strings.TrimRight(string(raw), "\n"), "---\n")
	if len(invocations) < 2 { // trailing split leaves an empty tail
		t.Fatalf("want 2 stub invocations (work + closeout), got %d:\n%s", len(invocations)-1, raw)
	}

	paths := make([]string, 0, 2)

	for i, inv := range invocations[:2] {
		lines := strings.Split(strings.TrimRight(inv, "\n"), "\n")
		prompt := ""

		for j, l := range lines {
			if l == "--" && j+1 < len(lines) {
				prompt = strings.Join(lines[j+1:], "\n")
			}
		}

		if prompt == "" {
			t.Fatalf("invocation %d: no prompt after -- in %q", i, inv)
		}

		if !strings.Contains(prompt, "tq verdict --file ") {
			t.Fatalf("invocation %d prompt lacks the verdict rail: %q", i, prompt)
		}

		idx := strings.Index(prompt, "tq verdict --file ") + len("tq verdict --file ")
		rest := prompt[idx:]

		end := strings.Index(rest, " ")
		if end < 0 {
			end = len(rest)
		}

		paths = append(paths, rest[:end])
	}

	if paths[0] != paths[1] {
		t.Fatalf("work and closeout rails name different paths: %q vs %q", paths[0], paths[1])
	}

	if !strings.Contains(paths[0], "tq-verdict-") {
		t.Fatalf("rail path %q is not the per-run verdict temp file", paths[0])
	}

	envRaw, err := os.ReadFile(envLog)
	if err != nil {
		t.Fatal(err)
	}

	if got := strings.Count(string(envRaw), "TQ_RESULT_FILE="+paths[0]); got < 2 {
		t.Fatalf("env channel must stay exported on BOTH turns, got %d hits for %s", got, paths[0])
	}

	// The question rail rides the same bridge (work executor, not a
	// second-opinion clone): both prompts name tq ask --file <path>.
	askRail := "tq ask --task "
	if got := strings.Count(string(raw), askRail); got < 2 {
		t.Fatalf("question rail must ride BOTH prompts, got %d hits", got)
	}
}

// TestQuestionRailSkipsSecondOpinionClones pins the channel gate: the
// question rail (unlike the verdict rail, which every paid turn records)
// appears ONLY for executors that carry the question channel — a
// second-opinion clone must never learn it can park on an owner question.
func TestQuestionRailSkipsSecondOpinionClones(t *testing.T) {
	dir := t.TempDir()
	argsLog := filepath.Join(dir, "argv.log")

	stub := "#!/bin/sh\n" +
		"printf '%s\\n' \"$*\" >> \"" + argsLog + "\"\n" +
		"echo '---8<---' >> \"" + argsLog + "\"\n"

	bin := filepath.Join(dir, "ask-agent")
	if err := os.WriteFile(bin, []byte(stub), 0o755); err != nil {
		t.Fatalf("write stub: %v", err)
	}

	for _, tc := range []struct {
		name     string
		second   bool
		wantRail bool
	}{
		{name: "work executor learns the ask rail", second: false, wantRail: true},
		{name: "second-opinion clone never sees it", second: true, wantRail: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(argsLog, nil, 0o600); err != nil {
				t.Fatal(err)
			}

			repo := t.TempDir()
			if err := os.WriteFile(
				filepath.Join(repo, ".crushrc"),
				[]byte("permissions allow view\n"),
				0o644,
			); err != nil {
				t.Fatal(err)
			}

			e := &AgentExecutor{Bin: bin, secondOpinion: tc.second}
			if err := e.Execute(
				context.Background(),
				agentTaskT(t, AgentPayload{Repo: repo, Prompt: "do it"}),
			); err != nil {
				t.Fatalf("Execute: %v", err)
			}

			raw, err := os.ReadFile(argsLog)
			if err != nil {
				t.Fatal(err)
			}

			has := strings.Contains(string(raw), "tq ask --task ")
			if has != tc.wantRail {
				t.Fatalf("ask rail present = %v, want %v (log: %q)", has, tc.wantRail, raw)
			}

			// The verdict rail is unconditional either way.
			if !strings.Contains(string(raw), "tq verdict --file ") {
				t.Fatalf("verdict rail must ride every paid turn: %q", raw)
			}
		})
	}
}

// TestAgentExecutorYoloWithoutRepoAutonomyFailsFast verifies the guard that
// keeps unattended pools from burning their attempt budget on runs that can
// never act: yolo requested, but the repo has no project-local crush config
// to grant permissions.
func TestAgentExecutorYoloWithoutRepoAutonomyFailsFast(t *testing.T) {
	noGlobalCrushConfig(t)

	repo := t.TempDir() // no .crushrc, no .crush.json
	e := &AgentExecutor{Bin: makeStubAgent(t, "echo should-not-run > ran.txt"), Yolo: true}

	err := e.Execute(context.Background(), agentTaskT(t, AgentPayload{Repo: repo, Prompt: "hi"}))
	if err == nil || !strings.Contains(err.Error(), "autonomy") || !strings.Contains(err.Error(), ".crushrc") {
		t.Fatalf("want autonomy guidance error, got %v", err)
	}

	if _, err := os.Stat(filepath.Join(repo, "ran.txt")); err == nil {
		t.Fatal("agent ran despite missing autonomy config")
	}
}

// TestExecWithTransientRetry pins the ETXTBSY absorption: transient
// "text file busy" exec failures retry (kernel 7.2 reproduced them with no
// writer holding the file), everything else passes through on attempt one.
func TestExecWithTransientRetry(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		errs       []error
		wantCalls  int
		wantErr    bool
		wantOutput string
	}{
		{name: "success first try", errs: nil, wantCalls: 1, wantOutput: "ok"},
		{
			name:       "etxtbsy then success",
			errs:       []error{syscall.ETXTBSY},
			wantCalls:  2,
			wantOutput: "ok",
		},
		{
			name:       "three etxtbsy give up",
			errs:       []error{syscall.ETXTBSY, syscall.ETXTBSY, syscall.ETXTBSY},
			wantCalls:  3,
			wantErr:    true,
			wantOutput: "partial",
		},
		{
			name:      "other errno passes through",
			errs:      []error{syscall.ENOENT},
			wantCalls: 1,
			wantErr:   true,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			calls := 0
			out, err := execWithTransientRetry(func() (string, error) {
				calls++
				if calls-1 < len(tt.errs) {
					return "partial", tt.errs[calls-1]
				}

				return tt.wantOutput, nil
			})

			if calls != tt.wantCalls {
				t.Errorf("calls = %d, want %d", calls, tt.wantCalls)
			}

			if tt.wantErr && tt.name == "three etxtbsy give up" && !errors.Is(err, syscall.ETXTBSY) {
				// Wrap-chain guard: retry exhaustion must keep the original
				// errno reachable via errors.Is so callers can classify it.
				t.Errorf("err = %v: ETXTBSY no longer reachable through the wrap chain", err)
			}

			if (err != nil) != tt.wantErr {
				t.Errorf("err = %v, wantErr %v", err, tt.wantErr)
			}

			if err == nil && out != tt.wantOutput {
				t.Errorf("out = %q, want %q", out, tt.wantOutput)
			}
		})
	}
}

// TestAgentInputContractMissesArePermanent pins the money-saving rule: any
// failure that a retry would reproduce verbatim must come back as a
// *PermanentError so the worker dead-letters after ONE attempt.
func TestAgentInputContractMissesArePermanent(t *testing.T) {
	ctx := context.Background()
	e := &AgentExecutor{}

	cases := []struct {
		name string
		tk   task.Task
	}{
		{"empty payload", task.Task{Type: TaskTypeAgent}},
		{"bad json", task.Task{Type: TaskTypeAgent, Payload: []byte("{oops")}},
		{"missing repo field", task.Task{Type: TaskTypeAgent, Payload: []byte(`{"prompt":"p"}`)}},
	}
	for _, tc := range cases {
		err := e.Execute(ctx, tc.tk)
		if _, ok := errors.AsType[*PermanentError](err); !ok {
			t.Errorf("%s: want permanent, got %v", tc.name, err)
		}
	}

	missingDir := filepath.Join(t.TempDir(), "missing")

	payload, _ := RenderAgentPayload(AgentPayload{Repo: missingDir, Prompt: "hi"})
	if _, ok := errors.AsType[*PermanentError](e.Execute(ctx, task.Task{Type: TaskTypeAgent, Payload: payload})); !ok {
		t.Error("missing repo dir: want permanent (retrying cannot create it)")
	}

	// Agent-run and verify failures stay transient: a fresh attempt is the fix.
	repo := t.TempDir()

	flaky := &AgentExecutor{Bin: makeStubAgent(t, "false")}
	if _, ok := errors.AsType[*PermanentError](
		flaky.Execute(ctx, agentTaskT(t, AgentPayload{Repo: repo, Prompt: "hi"})),
	); ok {
		t.Error("agent run failure must stay transient")
	}

	verifyFail := &AgentExecutor{Bin: makeStubAgent(t, "true")}
	if _, ok := errors.AsType[*PermanentError](
		verifyFail.Execute(ctx, agentTaskT(t, AgentPayload{Repo: repo, Prompt: "hi", Verify: "false"})),
	); ok {
		t.Error("verify failure must stay transient")
	}
}

// TestAgentDirtyTreeAndAutonomyArePreflight pins the preflight classes: a
// dirty tree and a missing autonomy config are ENVIRONMENT problems, not
// task problems — the executor must refuse to start with a *PreflightError
// so the worker requeues without burning an attempt (the human may commit
// or add a config any minute). A global crush config satisfies the probe.
func TestAgentDirtyTreeAndAutonomyArePreflight(t *testing.T) {
	noGlobalCrushConfig(t)

	ctx := context.Background()
	repo := t.TempDir()
	setupGitRepo(t, repo)

	if err := os.WriteFile(filepath.Join(repo, "wip.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	e := &AgentExecutor{Bin: makeStubAgent(t, "true")}

	err := e.Execute(ctx, agentTaskT(t, AgentPayload{Repo: repo, Prompt: "hi"}))
	if _, ok := errors.AsType[*PreflightError](err); !ok {
		t.Errorf("dirty tree must be preflight, got %v", err)
	}

	autonomyRepo := t.TempDir()

	err = e.Execute(ctx, agentTaskT(t, AgentPayload{Repo: autonomyRepo, Prompt: "hi", Yolo: true}))
	if _, ok := errors.AsType[*PreflightError](err); !ok {
		t.Errorf("missing autonomy config must be preflight, got %v", err)
	}

	// D32: the user-global crush config satisfies the autonomy probe.
	restore := userGlobalCrushConfig
	userGlobalCrushConfig = func() bool { return true }

	t.Cleanup(func() { userGlobalCrushConfig = restore })

	if err := e.Execute(ctx, agentTaskT(t, AgentPayload{Repo: autonomyRepo, Prompt: "hi", Yolo: true})); err != nil {
		t.Errorf("global crush config must satisfy the autonomy probe, got %v", err)
	}
}

// TestVerifyStrategy pins the verify precedence: the repo's .tq-verify file
// wins over the payload and over auto-detection; auto-detection maps stack
// markers to real gate commands (a repo with a Makefile but no test target
// fails the gate, by design — no vacuous passes).
func TestVerifyStrategy(t *testing.T) {
	cases := []struct {
		name    string
		files   map[string]string
		wantCmd string
	}{
		{
			"go module",
			map[string]string{"go.mod": "module x\n"},
			"export GOEXPERIMENT=jsonv2; go build ./... && go test ./... -count=1 && " + ScopedGofmtStage +
				" && for f in $(find . -mindepth 2 -name go.mod -not -path '*/vendor/*');" +
				" do (cd \"${f%/*}\" && go build ./... && go test ./... -count=1) || exit 1; done",
		},
		// Multi-module detection is root-marker based: the command is the
		// same regardless of nested go.mod files, and the table writer
		// cannot create nested dirs. The nested-module behavior is
		// exercised for real by TestDefaultVerifyCoversNestedModules.
		{"package.json", map[string]string{"package.json": "{}"}, "npm test --silent"},
		{"makefile", map[string]string{"Makefile": "all:\n\ttrue\n"}, "make test"},
		{"flake", map[string]string{"flake.nix": "{}"}, "nix build && nix flake check"},
		{"cargo", map[string]string{"Cargo.toml": "[package]\n"}, "cargo test --quiet"},
		{"unknown stack detects nothing", nil, ""},
	}
	for _, tc := range cases {
		dir := t.TempDir()
		for f, c := range tc.files {
			if err := os.WriteFile(filepath.Join(dir, f), []byte(c), 0o644); err != nil {
				t.Fatal(err)
			}
		}

		if got := autoDetectVerify(dir); got != tc.wantCmd {
			t.Errorf("%s: autoDetectVerify = %q, want %q", tc.name, got, tc.wantCmd)
		}
	}

	// Precedence: file wins over payload, payload wins over detection.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".tq-verify"), []byte("  false  \n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	got := verifyFor(dir, &AgentPayload{Verify: "true"}, false)
	if got != "false" {
		t.Fatalf("verifyFor with file = %q, want the file command (payload and detection lose)", got)
	}

	// End-to-end: the file's command actually gates the run (verify fails).
	e := &AgentExecutor{Bin: makeStubAgent(t, "true")}

	err := e.Execute(context.Background(), agentTaskT(t, AgentPayload{Repo: dir, Prompt: "hi", Verify: "true"}))
	if err == nil || !strings.Contains(err.Error(), `verify failed ("false")`) {
		t.Fatalf(".tq-verify file must win and gate the run, got %v", err)
	}

	// No file, no payload, no markers: verify is a no-op, not an error.
	empty := t.TempDir()
	if err := e.Execute(context.Background(), agentTaskT(t, AgentPayload{Repo: empty, Prompt: "hi"})); err != nil {
		t.Fatalf("verify-less repo must pass when the agent succeeds, got %v", err)
	}

	// Reresolve drops the enqueue-time pin: detection owns the gate, the
	// file still outranks everything. This is --reresolve-verify, the
	// remedy doctor --hygiene points stale pins at.
	dir2 := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir2, "go.mod"), []byte("module x\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if got := verifyFor(dir2, &AgentPayload{Verify: "echo stale-pin"}, true); got != autoDetectVerify(dir2) {
		t.Fatalf("verifyFor reresolve = %q, want auto-detection (stale pin ignored)", got)
	}

	if err := os.WriteFile(filepath.Join(dir2, ".tq-verify"), []byte("false\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if got := verifyFor(dir2, &AgentPayload{Verify: "echo stale-pin"}, true); got != "false" {
		t.Fatalf("verifyFor reresolve with file = %q, want the file command (file outranks reresolve)", got)
	}
}

// TestReresolveVerifyClaimsNewGateAfterFlip is the claim-time proof the
// 06-43 report §f5 item asked for: the flag wiring (agent-pool / worker
// --agents → AgentExecutor.ReresolveVerify → runVerify) must actually
// change which gate a claim runs — not just parse. The repo's verify
// contract flips AFTER the task was enqueued with the old pin; both parts
// gate the full Execute path, not verifyFor alone.
func TestReresolveVerifyClaimsNewGateAfterFlip(t *testing.T) {
	ctx := context.Background()

	repo := t.TempDir()
	if err := os.WriteFile(
		filepath.Join(repo, "go.mod"),
		[]byte("module demo.example.com/flip\n\ngo 1.26\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(
		filepath.Join(repo, "main.go"),
		[]byte("package main\n\nfunc main() {}\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}

	// Enqueue-time contract: the repo's gate and the payload pin agree
	// (the harvester pins the repo's current gate at harvest time).
	oldPin := "exit 61"
	if err := os.WriteFile(filepath.Join(repo, ".tq-verify"), []byte(oldPin+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Flip 1: the .tq-verify content changes before the claim. The claim
	// with reresolve must run the file's NEW command, never the stale pin
	// (the file outranks the pin either way — reresolve only matters once
	// the file is gone, flip 2 below).
	newGate := "exit 51"
	if err := os.WriteFile(filepath.Join(repo, ".tq-verify"), []byte(newGate+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	e := &AgentExecutor{Bin: makeStubAgent(t, "true"), ReresolveVerify: true}

	err := e.Execute(ctx, agentTaskT(t, AgentPayload{Repo: repo, Prompt: "hi", Verify: oldPin}))
	if err == nil || !strings.Contains(err.Error(), `verify failed ("exit 51")`) {
		t.Fatalf("claim after a .tq-verify flip must gate on the NEW command, got %v", err)
	}

	// Flip 2: the file goes away entirely (contract rotated into
	// auto-detection) — the stale-pin-fires class doctor --hygiene warns
	// about. Same repo state, same payload, ONLY the flag differs:
	// without it the enqueue-time pin fires; with it the repo's new
	// auto-detected gate owns the claim and passes on the clean module.
	if err := os.Remove(filepath.Join(repo, ".tq-verify")); err != nil {
		t.Fatal(err)
	}

	stale := &AgentExecutor{Bin: makeStubAgent(t, "true")}

	err = stale.Execute(ctx, agentTaskT(t, AgentPayload{Repo: repo, Prompt: "hi", Verify: oldPin}))
	if err == nil || !strings.Contains(err.Error(), `verify failed ("exit 61")`) {
		t.Fatalf("without reresolve the enqueue-time pin must fire, got %v", err)
	}

	reresolved := &AgentExecutor{Bin: makeStubAgent(t, "true"), ReresolveVerify: true}
	if err := reresolved.Execute(
		ctx,
		agentTaskT(t, AgentPayload{Repo: repo, Prompt: "hi", Verify: oldPin}),
	); err != nil {
		t.Fatalf("with reresolve the claim must gate on the repo's new auto-detected gate, got %v", err)
	}
}

// TestMintedGoVerifyIsEnvSelfContained pins the env prelude on minted Go
// verify commands: the pool unit carries no GOEXPERIMENT, so a bare
// `go build` mint dies on encoding/json/v2 build constraints and judges
// finished work on a broken gate. Non-Go stacks stay untouched, the prelude
// is idempotent, and a command managing GOEXPERIMENT itself is never doubled.
func TestMintedGoVerifyIsEnvSelfContained(t *testing.T) {
	t.Parallel()

	goDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(goDir, "go.mod"), []byte("module x\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	got := autoDetectVerify(goDir)
	if !strings.HasPrefix(got, goEnvPrelude) {
		t.Errorf("minted Go verify must carry the env prelude, got %q", got)
	}

	if again := withGoEnvPrelude(got); again != got {
		t.Errorf("prelude must be idempotent, got %q", again)
	}

	if managed := withGoEnvPrelude(
		"GOEXPERIMENT=nojsonv2 go test ./...",
	); managed != "GOEXPERIMENT=nojsonv2 go test ./..." {
		t.Errorf("command managing GOEXPERIMENT must not be rewritten, got %q", managed)
	}

	for _, stack := range []struct {
		file, content, want string
	}{
		{"package.json", "{}", "npm test --silent"},
		{"Makefile", "all:\n\ttrue\n", "make test"},
		{"flake.nix", "{}", "nix build && nix flake check"},
		{"Cargo.toml", "[package]\n", "cargo test --quiet"},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, stack.file), []byte(stack.content), 0o644); err != nil {
			t.Fatal(err)
		}

		if got := autoDetectVerify(dir); got != stack.want {
			t.Errorf("%s stack: autoDetectVerify = %q, want untouched %q", stack.file, got, stack.want)
		}
	}
}

func TestAgentVersion(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	stub := filepath.Join(dir, "versioned-agent")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\necho 'crush v0.92.1'\necho 'extra line'\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	version, err := AgentVersion(context.Background(), stub)
	if err != nil {
		t.Fatalf("AgentVersion: %v", err)
	}

	if version != "crush v0.92.1" {
		t.Errorf("version = %q, want first stdout line only", version)
	}

	if _, err := AgentVersion(context.Background(), filepath.Join(dir, "missing")); err == nil {
		t.Error("missing binary must error, not return empty success")
	}
}

// TestMachineWideAgentCapSerializes: with MaxConcurrent=1 two concurrent
// agent executions must not overlap (flock slots), and both still succeed.
func TestMachineWideAgentCapSerializes(t *testing.T) {
	// Not parallel: t.Setenv pins TQ_AGENT_SLOT_DIR.
	t.Setenv("TQ_AGENT_SLOT_DIR", t.TempDir())

	dir := t.TempDir()
	log := filepath.Join(dir, "run.log")

	// Each run logs start, waits, logs end: overlapping runs interleave
	// start/start before end/end.
	stub := filepath.Join(dir, "slow-agent")

	script := "#!/bin/sh\necho start >> " + log + "\nsleep 0.4\necho end >> " + log + "\n"
	if err := os.WriteFile(stub, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	exec := &AgentExecutor{Bin: stub, MaxConcurrent: 1}

	run := func() error {
		payload, err := RenderAgentPayload(AgentPayload{Repo: dir, Prompt: "go"})
		if err != nil {
			return err
		}

		return exec.Execute(context.Background(), task.Task{ID: "t-cap", Type: TaskTypeAgent, Payload: payload})
	}

	var wg sync.WaitGroup

	errs := make(chan error, 2)

	for range 2 {
		wg.Go(func() {
			errs <- run()
		})
	}

	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Fatalf("execute under cap: %v", err)
		}
	}

	body, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}

	lines := strings.Split(strings.TrimSpace(string(body)), "\n")

	// Serialized: strictly start,end,start,end. Overlap would show two
	// adjacent "start" lines.
	want := []string{"start", "end", "start", "end"}
	if strings.Join(lines, ",") != strings.Join(want, ",") {
		t.Fatalf("run log = %v, want %v (cap must serialize runs)", lines, want)
	}
}

func TestDefaultVerifyCoversNestedModules(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, content string) {
		t.Helper()

		path := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module x\n\ngo 1.26\n")
	write("x.go", "package main\n\nfunc main() {}\n")
	write("sub/go.mod", "module x/sub\n\ngo 1.26\n")
	write("sub/sub.go", "package sub\n\nconst OK = true\n")
	write("vendor/keep.txt", "")

	cmdStr := defaultVerify(dir)
	if cmdStr == "" {
		t.Fatal("defaultVerify returned empty for a Go repo")
	}

	// The default command must reject a failing nested module test: the
	// root ./... gate cannot even see it.
	write(
		"sub/sub_fail_test.go",
		"package sub\n\nimport \"testing\"\n\nfunc TestBroken(t *testing.T) { t.Fatal(\"broken\") }\n",
	)

	if err := runIn(dir, cmdStr); err == nil {
		t.Fatal("verify passed despite a failing nested-module test")
	}

	write("sub/sub_fail_test.go", "package sub\n\nimport \"testing\"\n\nfunc TestOK(t *testing.T) {}\n")

	out, err := runInOutput(dir, cmdStr)
	if err != nil {
		t.Fatalf("verify failed on a healthy multi-module tree: %v\n%s", err, out)
	}

	if !strings.Contains(out, "x/sub") {
		t.Fatalf("verify output lacks evidence the nested module was tested:\n%s", out)
	}
}

// TestAgentExecutorCloseoutTurn pins the two-turn contract: with
// CloseoutPrompt set, the work turn runs verbose (for the session id) and a
// second run resumes the exact session with the resolved close-out prompt;
// without it, exactly one quiet run happens (the argv contract above).
func TestAgentExecutorCloseoutTurn(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	argsLog := filepath.Join(dir, "argv.log")
	bin := filepath.Join(dir, "closeout-agent")

	script := `#!/bin/sh
printf '%s\n' "$*" >> "` + argsLog + `"
echo '---8<---' >> "` + argsLog + `"
n=$(( $(cat "` + filepath.Join(dir, "calls") + `" 2>/dev/null || echo 0) + 1 ))
echo "$n" > "` + filepath.Join(dir, "calls") + `"
if [ "$n" = "1" ]; then
	printf 'INFO Created session for non-interactive run session_id=sess-1234\n'
fi
printf 'TQ_RESULT: {"files_changed":["x.go"]}\n'
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatalf("write stub: %v", err)
	}

	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, ".crushrc"), []byte("permissions allow view\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	e := &AgentExecutor{Bin: bin, Yolo: true, CloseoutPrompt: "closeout review {{TASK_ID}}"}
	if err := e.Execute(context.Background(), agentTaskT(t, AgentPayload{Repo: repo, Prompt: "do it"})); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	raw, err := os.ReadFile(argsLog)
	if err != nil {
		t.Fatal(err)
	}

	// The verdict rail makes each invocation multi-line (its text carries
	// newlines), so invocations are separated by a marker line.
	blocks := strings.Split(strings.TrimRight(string(raw), "\n"), "---8<---")

	blocks = blocks[:len(blocks)-1] // trailing empty after the last marker
	if len(blocks) != 2 {
		t.Fatalf("want 2 agent invocations (work + closeout), got %d: %q", len(blocks), blocks)
	}

	work := strings.Split(strings.TrimSpace(blocks[0]), "\n")
	if len(work) == 0 || !strings.Contains(work[0], "--verbose") || strings.Contains(work[0], "--session") {
		t.Fatalf("work turn must run verbose without --session: %q", blocks[0])
	}

	closeout := strings.Split(strings.TrimSpace(blocks[1]), "\n")
	if len(closeout) == 0 || !strings.Contains(closeout[0], "--session sess-1234") ||
		!strings.Contains(closeout[0], "closeout review ") {
		t.Fatalf("closeout turn must resume the extracted session with the resolved prompt: %q", blocks[1])
	}
}

// TestDefaultCloseoutPromptTodoAppendCap pins the O7 2026-10-05 cap: the
// close-out prompt bounds TODO_LIST.md appends at 10 per closeout (mirroring
// the status prompt's HARD CAP 10), so a batched window cannot re-inflate the
// backlog it just drained, and re-worded duplicates are dedup-checked away.
func TestDefaultCloseoutPromptTodoAppendCap(t *testing.T) {
	t.Parallel()

	for _, want := range []string{
		"HARD CAP 10 new unchecked items",
		"Dedup-check existing unchecked items first",
	} {
		if !strings.Contains(DefaultCloseoutPrompt, want) {
			t.Errorf("DefaultCloseoutPrompt lacks TODO-append cap pin %q", want)
		}
	}
}

// runIn runs a shell line inside dir. The caller's cwd must never leak in:
// from this package's dir the verify line would re-run this very suite,
// recursing until the test timeout.
func runIn(dir, cmdLine string) error {
	cmd := exec.Command("sh", "-c", cmdLine)
	cmd.Dir = dir

	return cmd.Run()
}

// TestAgentExecutorRateLimitClassifiedAndGated pins the provider-exhaustion
// contract end-to-end: a run whose output reports a 429 usage limit (the
// Z.ai shape from the 2026-09-11 dead-lettered task) returns a
// *RateLimitError carrying the parsed wait — NOT a plain failure — and the
// executor's gate then refuses the NEXT run without invoking the agent
// binary again, until the gate window elapses.
func TestAgentExecutorRateLimitClassifiedAndGated(t *testing.T) {
	repo := t.TempDir()
	setupGitRepo(t, repo)

	reset := time.Now().Add(2 * time.Hour).Format("2006-01-02 15:04:05")
	stub := makeStubAgent(t, fmt.Sprintf(
		`echo 'WARN Provider request failed, retrying retry_delay=5s status_code=429 title="too many requests" message="Usage limit reached for 5 hour. Your limit will reset at %s"'; echo ran >> ran.log; exit 1`,
		reset,
	))

	noClean := false // stub writes ran.log/work.log into the repo; the rate-limit pins are not the clean-tree preflight's business
	e := &AgentExecutor{Bin: stub}

	err := e.Execute(
		context.Background(),
		agentTaskT(t, AgentPayload{Repo: repo, Prompt: "hi", RequireClean: &noClean}),
	)
	if err == nil {
		t.Fatal("Execute must fail on a rate-limited run")
	}

	rl, ok := errors.AsType[*RateLimitError](err)
	if !ok {
		t.Fatalf("err = %v (%T), want *RateLimitError", err, err)
	}

	if rl.RetryAfter <= 0 || rl.RetryAfter > 2*time.Hour+rateLimitGrace+time.Minute {
		t.Fatalf("RetryAfter = %s, want ~2h + grace", rl.RetryAfter)
	}

	if !strings.Contains(rl.Error(), "429") {
		t.Fatalf("error text must keep the 429 evidence: %q", rl.Error())
	}

	// While the gate holds, the next Execute must refuse WITHOUT spawning
	// the stub (the ran.log line count stays at 1).
	err = e.Execute(context.Background(), agentTaskT(t, AgentPayload{Repo: repo, Prompt: "hi", RequireClean: &noClean}))

	gated, ok := errors.AsType[*RateLimitError](err)
	if !ok {
		t.Fatalf("gated err = %v (%T), want *RateLimitError", err, err)
	}

	if gated.RetryAfter <= 0 || gated.RetryAfter > 2*time.Hour+rateLimitGrace {
		t.Fatalf("gated RetryAfter = %s, want the remaining window", gated.RetryAfter)
	}

	ran, err := os.ReadFile(filepath.Join(repo, "ran.log"))
	if err != nil {
		t.Fatal(err)
	}

	if lines := strings.Count(strings.TrimRight(string(ran), "\n"), "\n") + 1; lines != 1 {
		t.Fatalf("agent binary ran %d times, want 1 (gate must refuse without spawning)", lines)
	}

	// Gate elapsed: the executor probes again (the stub runs, fails, and
	// re-arms the gate from fresh evidence).
	e.rateLimitUntil.Store(time.Now().Add(-time.Second).UnixNano())

	if err := e.Execute(
		context.Background(),
		agentTaskT(t, AgentPayload{Repo: repo, Prompt: "hi", RequireClean: &noClean}),
	); err == nil {
		t.Fatal("post-gate run must re-classify from fresh evidence")
	} else if _, ok := errors.AsType[*RateLimitError](
		err,
	); !ok {
		t.Fatalf("post-gate err = %v, want *RateLimitError from a fresh probe", err)
	}
}

// TestCloseoutRateLimitResumesNotReRuns pins the f15 fix: a 429 during the
// CLOSE-OUT turn requeues the task without burning an attempt, and the
// re-claim RESUMES at closeout — the work turn must NOT run a second time
// (it already succeeded and cost real agent tokens).
func TestCloseoutRateLimitResumesNotReRuns(t *testing.T) {
	// Isolate the sidecar rung from an inherited TQ_LOG_DIR: every
	// zero-id task in the package shares one sidecar name in a real log
	// dir, so an unisolated failure sidecar feeds the next test's ladder.
	t.Setenv("TQ_LOG_DIR", t.TempDir())

	repo := t.TempDir()
	setupGitRepo(t, repo)

	reset := time.Now().Add(2 * time.Hour).Format("2006-01-02 15:04:05")
	stub := makeStubAgent(t, `
is_closeout=
prev=
for a in "$@"; do
	[ "$prev" = "--session" ] && is_closeout=1
	prev="$a"
done
if [ -z "$is_closeout" ]; then
	n=$(($(cat work.log 2>/dev/null | wc -l) + 1))
	echo "run $n" >> work.log
	echo "session: sess-$n"
	echo 'TQ_RESULT: {"verdict":"complete"}'
	exit 0
fi
n=$(($(cat closeout.log 2>/dev/null | wc -l) + 1))
echo "closeout $n" >> closeout.log
if [ "$n" = "1" ]; then
	echo 'WARN Provider request failed status_code=429 message="Usage limit reached for 5 hour. Your limit will reset at RESET_TS"'
	exit 1
fi
echo 'TQ_RESULT: {"verdict":"complete"}'
exit 0
`)
	stub = strings.Replace(stub, "RESET_TS", reset, 1)

	noClean := false // stub writes work.log/closeout.log into the repo; this pin is not the clean-tree preflight's business
	e := &AgentExecutor{Bin: stub, CloseoutPrompt: "self-review"}
	tk := agentTaskT(t, AgentPayload{Repo: repo, Prompt: "hi", RequireClean: &noClean})

	// First Execute: work turn succeeds, closeout hits the 429 →
	// *RateLimitError (requeue without attempt burn).
	err := e.Execute(context.Background(), tk)

	rl, ok := errors.AsType[*RateLimitError](err)
	if !ok {
		t.Fatalf("closeout 429 classified as %v (%T), want *RateLimitError", err, err)
	}

	if !rl.ResumeCloseout {
		t.Fatal("closeout 429 must carry ResumeCloseout so the requeue fact pins the resume (16-00 f31)")
	}

	if rl.RetryAfter <= 0 {
		t.Fatalf("RetryAfter = %s, want positive", rl.RetryAfter)
	}

	// Re-claim: resumes at closeout; the WORK turn must not re-run.
	if err := e.Execute(context.Background(), tk); err != nil {
		t.Fatalf("resumed execute: %v", err)
	}

	work, err := os.ReadFile(filepath.Join(repo, "work.log"))
	if err != nil {
		t.Fatal(err)
	}

	if lines := len(nonEmptyLines(string(work))); lines != 1 {
		t.Fatalf("work turn ran %d times, want 1 (resume must skip the paid work turn)", lines)
	}

	closeoutLog, err := os.ReadFile(filepath.Join(repo, "closeout.log"))
	if err != nil {
		t.Fatal(err)
	}

	if lines := len(nonEmptyLines(string(closeoutLog))); lines != 2 {
		t.Fatalf("closeout ran %d times, want 2 (429 turn + resumed turn)", lines)
	}
}

func nonEmptyLines(s string) []string {
	var out []string

	for l := range strings.SplitSeq(strings.TrimRight(s, "\n"), "\n") {
		if l != "" {
			out = append(out, l)
		}
	}

	return out
}

func runInOutput(dir, cmdLine string) (string, error) {
	cmd := exec.Command("sh", "-c", cmdLine)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()

	return string(out), err
}

// TestCloseoutRateLimitResumesAfterRestart pins the durable half of the
// closeout resume: the owed close-out is a FACT, not process state. The
// first executor parks on a closeout 429; a SECOND executor instance — the
// restart, whose closeoutPending map is cold — re-claims through the task's
// journal trail (the requeue fact carries resume_closeout + the session)
// and resumes the closeout turn. The work turn must not re-run on the
// restart path either (13:29 f15 / 2026-12-12 §f11-13).
func TestCloseoutRateLimitResumesAfterRestart(t *testing.T) {
	// Same isolation as the map-path twin: a real log dir's zero-id
	// sidecar would feed this test's session-retry ladder.
	t.Setenv("TQ_LOG_DIR", t.TempDir())

	repo := t.TempDir()
	setupGitRepo(t, repo)

	reset := time.Now().Add(2 * time.Hour).Format("2006-01-02 15:04:05")
	stub := makeStubAgent(t, `
is_closeout=
prev=
for a in "$@"; do
	[ "$prev" = "--session" ] && is_closeout=1
	prev="$a"
done
if [ -z "$is_closeout" ]; then
	n=$(($(cat work.log 2>/dev/null | wc -l) + 1))
	echo "run $n" >> work.log
	echo "session: sess-$n"
	echo 'TQ_RESULT: {"verdict":"complete"}'
	exit 0
fi
n=$(($(cat closeout.log 2>/dev/null | wc -l) + 1))
echo "closeout $n" >> closeout.log
if [ "$n" = "1" ]; then
	echo 'WARN Provider request failed status_code=429 message="Usage limit reached for 5 hour. Your limit will reset at RESET_TS"'
	exit 1
fi
echo 'TQ_RESULT: {"verdict":"complete"}'
exit 0
`)
	stub = strings.Replace(stub, "RESET_TS", reset, 1)

	noClean := false // stub writes work.log/closeout.log into the repo; this pin is not the clean-tree preflight's business
	parked := &AgentExecutor{Bin: stub, CloseoutPrompt: "self-review"}
	tk := agentTaskT(t, AgentPayload{Repo: repo, Prompt: "hi", RequireClean: &noClean})

	if _, ok := errors.AsType[*RateLimitError](parked.Execute(context.Background(), tk)); !ok {
		t.Fatal("first execute err must be *RateLimitError from the closeout 429")
	}

	// The restart's journal: the worker recorded the closeout park as a
	// requeue fact carrying resume_closeout and the session (the shape
	// TestRequeueFactCarriesResumeCloseout pins on the store side).
	trail := &fakeTrail{facts: []journal.Fact{
		requeuedFact(t, queue.RequeueEvidence{
			Reason:         "agent closeout failed: 429",
			RetryIn:        60000,
			Class:          queue.RequeueClassRateLimit,
			ResumeCloseout: true,
			Session:        "sess-1",
		}),
	}}

	// A fresh executor instance: the restart. Its closeoutPending map is
	// cold — only the journal rung can route this re-claim.
	restarted := &AgentExecutor{Bin: stub, CloseoutPrompt: "self-review"}
	if err := restarted.Execute(WithFactTrail(context.Background(), trail), tk); err != nil {
		t.Fatalf("resumed execute after restart: %v", err)
	}

	work, err := os.ReadFile(filepath.Join(repo, "work.log"))
	if err != nil {
		t.Fatal(err)
	}

	if lines := len(nonEmptyLines(string(work))); lines != 1 {
		t.Fatalf("work turn ran %d times after the restart, want 1 (the journal rung must skip the paid work turn)", lines)
	}

	closeoutLog, err := os.ReadFile(filepath.Join(repo, "closeout.log"))
	if err != nil {
		t.Fatal(err)
	}

	if lines := len(nonEmptyLines(string(closeoutLog))); lines != 2 {
		t.Fatalf("closeout ran %d times, want 2 (429 turn + restart-resumed turn)", lines)
	}
}

// makeSessionLostStub writes the shared stand-in for the session-lost
// tests: every invocation appends its argv (one element per line) and a
// lone "---" separator line to argvLog. A run whose argv carries --session
// answers with crush's padded "Session not found" block (blank lines,
// space filler, the ERROR banner, the trailing-space padded message) for
// lostSession and exits 1, exactly as the lipgloss banner reaches stdout;
// a fresh run prints the Created-session line for freshSession and exits
// freshExit.
func makeSessionLostStub(t *testing.T, argvLog, lostSession, freshSession string, freshExit int) string {
	t.Helper()

	script := `#!/bin/sh
printf '%s\n' "$@" >> "` + argvLog + `"
echo '---' >> "` + argvLog + `"
for arg in "$@"; do
	if [ "$arg" = "--session" ]; then
		printf '\n\n        \n   ERROR  \n        \n  Session not found: ` + lostSession + `.                     \n'
		exit 1
	fi
done
echo 'Created session for non-interactive run session_id=` + freshSession + `'
exit ` + strconv.Itoa(freshExit) + `
`

	path := filepath.Join(t.TempDir(), "session-lost-agent")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatalf("write stub: %v", err)
	}

	return path
}

// stubInvocations splits an argv log written by makeSessionLostStub into
// one block per invocation (the "---" separator lines).
func stubInvocations(t *testing.T, argvLog string) []string {
	t.Helper()

	raw, err := os.ReadFile(argvLog)
	if err != nil {
		t.Fatal(err)
	}

	invocations := []string{}
	current := strings.Builder{}

	for line := range strings.SplitSeq(string(raw), "\n") {
		if line == "---" {
			invocations = append(invocations, current.String())
			current.Reset()

			continue
		}

		current.WriteString(line + "\n")
	}

	if len(invocations) == 0 {
		t.Fatalf("argv log %s holds no invocations:\n%s", argvLog, raw)
	}

	return invocations
}

// TestSessionLostWorkTurnFallsBackFresh pins the work turn's lost-session
// fallback: crush exits 1 with "Session not found" BEFORE any provider
// call, so the executor drops the dead --session pair and re-runs the turn
// fresh instead of failing the attempt. Exactly one fallback, never a
// loop, and the fresh invocation carries no session at all.
func TestSessionLostWorkTurnFallsBackFresh(t *testing.T) {
	logDir := t.TempDir()
	t.Setenv("TQ_LOG_DIR", logDir) // isolate from an inherited log dir

	dir := t.TempDir()
	argvLog := filepath.Join(dir, "argv.log")
	bin := makeSessionLostStub(t, argvLog, "gone-1", "fresh-1", 0)

	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, ".crushrc"), []byte("permissions allow view\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	e := &AgentExecutor{Bin: bin}
	tk := agentTaskT(t, AgentPayload{Repo: repo, Prompt: "do the work", Session: "gone-1"})
	tk.ID = task.ID("000001a0sessionlostfresh00000001")

	if err := e.Execute(context.Background(), tk); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	invocations := stubInvocations(t, argvLog)
	if len(invocations) != 2 {
		t.Fatalf("want exactly 2 invocations (lost resume + fresh), got %d:\n%v", len(invocations), invocations)
	}

	if !strings.Contains(invocations[0], "\n--session\ngone-1\n") {
		t.Fatalf("first invocation must resume gone-1: %q", invocations[0])
	}

	if strings.Contains(invocations[1], "--session") {
		t.Fatalf("fresh fallback must run without --session: %q", invocations[1])
	}

	// The fallback must never be silent: the marker line rides the output
	// tail into the success sidecar.
	body, err := os.ReadFile(filepath.Join(logDir, tk.ID.String()+".log"))
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(body), "[tq] session gone-1 not found in crush; re-running fresh\n") {
		t.Fatalf("output must carry the fresh-fallback marker:\n%s", body)
	}
}

// TestSessionLostWorkTurnFallbackFailureIsFresh pins the failure shape: a
// fresh fallback run that ALSO fails the attempt as usual, but the
// argv log proves there was no loop, and the sidecar's trailer names the
// FRESH run's session: the lost id must never be re-pinned, or the next
// retry would resume the same missing session forever.
func TestSessionLostWorkTurnFallbackFailureIsFresh(t *testing.T) {
	logDir := t.TempDir()
	t.Setenv("TQ_LOG_DIR", logDir)

	dir := t.TempDir()
	argvLog := filepath.Join(dir, "argv.log")
	bin := makeSessionLostStub(t, argvLog, "gone-1", "fresh-2", 2)

	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, ".crushrc"), []byte("permissions allow view\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	tk := agentTaskT(t, AgentPayload{Repo: repo, Prompt: "do the work", Session: "gone-1"})
	tk.ID = task.ID("000001a0sessionlostfail00000001")

	e := &AgentExecutor{Bin: bin}
	if err := e.Execute(context.Background(), tk); err == nil {
		t.Fatal("Execute must fail when the fresh fallback run fails too")
	}

	invocations := stubInvocations(t, argvLog)
	if len(invocations) != 2 {
		t.Fatalf("want exactly 2 invocations (one fallback, never a loop), got %d:\n%v", len(invocations), invocations)
	}

	body, err := os.ReadFile(filepath.Join(logDir, tk.ID.String()+".log"))
	if err != nil {
		t.Fatal(err)
	}

	if !strings.HasSuffix(string(body), "\nsession: fresh-2\n") {
		t.Fatalf("failure sidecar must END with the fresh session's trailer, got:\n%s", body)
	}
}

// TestRetrySessionPrefersSidecarTrailer pins the trailer-first read: the
// "session: <id>" line writeFailureSidecar appends at the END of the
// sidecar is authoritative, and session lines an agent printed into the
// body are only the fallback.
func TestRetrySessionPrefersSidecarTrailer(t *testing.T) {
	t.Setenv("TQ_LOG_DIR", t.TempDir())

	dir := os.Getenv("TQ_LOG_DIR")

	tk := task.Task{ID: task.ID("t-trailer"), Attempts: 1}
	if err := os.WriteFile(
		filepath.Join(dir, tk.ID.String()+".log"),
		[]byte("session: agent-echo\nwork output\nsession: trailer-id\n"),
		0o644,
	); err != nil {
		t.Fatalf("write sidecar: %v", err)
	}

	if got := retrySession(context.Background(), tk); got != "trailer-id" {
		t.Fatalf("retrySession = %q, want trailer-id (the trailer at the END of the sidecar wins)", got)
	}

	tk.Attempts = 2
	if got := retrySession(context.Background(), tk); got != "" {
		t.Fatalf("second burned retry: retrySession = %q, want empty (fresh rung)", got)
	}
}

// TestCloseoutSessionLostSkipsCloseout pins the close-out degrade: when
// the session the work turn opened is gone by close-out time, the typed
// CloseoutSessionLostError degrades to a logged skip instead of failing
// the attempt the successful work turn already paid for.
func TestCloseoutSessionLostSkipsCloseout(t *testing.T) {
	logDir := t.TempDir()
	t.Setenv("TQ_LOG_DIR", logDir)

	dir := t.TempDir()
	argvLog := filepath.Join(dir, "argv.log")
	bin := makeSessionLostStub(t, argvLog, "sess-1", "sess-1", 0)

	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, ".crushrc"), []byte("permissions allow view\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	e := &AgentExecutor{Bin: bin, CloseoutPrompt: "close out task {{TASK_ID}}"}
	tk := agentTaskT(t, AgentPayload{Repo: repo, Prompt: "do the work"})
	tk.ID = task.ID("000001a0closeoutlostskip000001")

	if err := e.Execute(context.Background(), tk); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	invocations := stubInvocations(t, argvLog)
	if len(invocations) != 2 {
		t.Fatalf("want exactly 2 invocations (work + closeout), got %d:\n%v", len(invocations), invocations)
	}

	if !strings.Contains(invocations[1], "\n--session\nsess-1\n") {
		t.Fatalf("closeout turn must resume sess-1: %q", invocations[1])
	}

	// The skip is logged into the output that reaches the evidence.
	body, err := os.ReadFile(filepath.Join(logDir, tk.ID.String()+".log"))
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(body), "[tq] closeout skipped: session sess-1 not found in crush\n") {
		t.Fatalf("output must carry the closeout-skip marker:\n%s", body)
	}
}

// TestCloseoutTurnNeverOverlapsWorkTurn pins the one-process-per-session
// invariant at the closeout seam (research note 2026-12-13, L1: local-mode
// `crush run` has no session lock — two processes on one session
// interleave the stored transcript, each sees the other's open tool call
// as orphaned, and each can print the other's reply). The close-out turn
// resumes the work turn's session, so the executor must never start it
// before the work turn's process is done: the stub's first (work) turn
// sleeps and records start/end seconds, and the close-out's start may not
// precede the work turn's end.
func TestCloseoutTurnNeverOverlapsWorkTurn(t *testing.T) {
	t.Setenv("TQ_LOG_DIR", t.TempDir())

	turnsLog := filepath.Join(t.TempDir(), "turns.log")

	script := `#!/bin/sh
log="` + turnsLog + `"
echo "start $(date +%s)" >> "$log"
case " $* " in
	*--session*) ;;
	*) sleep 2 ;;
esac
echo "Created session for non-interactive run session_id=sess-order"
echo "end $(date +%s)" >> "$log"
exit 0
`
	bin := filepath.Join(t.TempDir(), "order-agent")
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatalf("write stub: %v", err)
	}

	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, ".crushrc"), []byte("permissions allow view\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	e := &AgentExecutor{Bin: bin, CloseoutPrompt: "close out task {{TASK_ID}}"}
	tk := agentTaskT(t, AgentPayload{Repo: repo, Prompt: "do the work"})
	tk.ID = task.ID("000001a0closeoutorder000001")

	if err := e.Execute(context.Background(), tk); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	raw, err := os.ReadFile(turnsLog)
	if err != nil {
		t.Fatalf("read turns log: %v", err)
	}

	var starts, ends []int

	for line := range strings.SplitSeq(string(raw), "\n") {
		prefix, sec, found := strings.Cut(line, " ")
		if !found {
			continue
		}

		n, perr := strconv.Atoi(strings.TrimSpace(sec))
		if perr != nil {
			t.Fatalf("turns log line %q: %v", line, perr)
		}

		switch prefix {
		case "start":
			starts = append(starts, n)
		case "end":
			ends = append(ends, n)
		}
	}

	if len(starts) != 2 || len(ends) != 2 {
		t.Fatalf("want 2 start + 2 end lines, got %d/%d:\n%s", len(starts), len(ends), raw)
	}

	if ends[0]-starts[0] < 1 {
		t.Fatalf("work turn slept too briefly to pin anything: start=%d end=%d", starts[0], ends[0])
	}

	if starts[1] < ends[0] {
		t.Fatalf(
			"closeout started (%d) before the work turn ended (%d): two processes on one session — the L1 transcript-interleave class",
			starts[1],
			ends[0],
		)
	}
}

// TestSessionLostResumedCloseoutSkipsCloseout pins the RESUMED close-out
// degrade: a parked close-out whose session crush no longer has logs the
// skip and completes the attempt instead of failing it, and the paid work
// turn does NOT re-run.
func TestSessionLostResumedCloseoutSkipsCloseout(t *testing.T) {
	logDir := t.TempDir()
	t.Setenv("TQ_LOG_DIR", logDir)

	dir := t.TempDir()
	argvLog := filepath.Join(dir, "argv.log")
	bin := makeSessionLostStub(t, argvLog, "sess-gone", "sess-gone", 0)

	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, ".crushrc"), []byte("permissions allow view\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	e := &AgentExecutor{Bin: bin, CloseoutPrompt: "close out task {{TASK_ID}}"}
	tk := agentTaskT(t, AgentPayload{Repo: repo, Prompt: "do the work"})
	tk.ID = task.ID("000001a0resumedcloseout0000001")

	e.ParkCloseoutForTest(tk.ID.String(), repo, "sess-gone")

	if err := e.Execute(context.Background(), tk); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	invocations := stubInvocations(t, argvLog)
	if len(invocations) != 1 {
		t.Fatalf(
			"resumed closeout must not re-run the work turn, got %d invocations:\n%v",
			len(invocations),
			invocations,
		)
	}

	if !strings.Contains(invocations[0], "\n--session\nsess-gone\n") {
		t.Fatalf("resumed closeout must resume sess-gone: %q", invocations[0])
	}

	body, err := os.ReadFile(filepath.Join(logDir, tk.ID.String()+".log"))
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(body), "[tq] closeout skipped: session sess-gone not found in crush\n") {
		t.Fatalf("output must carry the closeout-skip marker:\n%s", body)
	}
}
