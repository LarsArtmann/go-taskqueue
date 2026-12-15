//go:build unix

package executor

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/larsartmann/go-taskqueue/internal/task"
)

// The session every stub in this file reports, and the shape the
// marshalled failure evidence gives it.
const (
	seamSessionID = "sess-1"

	seamSessionLine = "Created session for non-interactive run session_id=" + seamSessionID

	// seamSessionKey is how FailureEvidence names the session on the wire:
	// the text the task.failed fact carries.
	seamSessionKey = `"session":"` + seamSessionID + `"`
)

// seamSinkCase is one row of TestRunAgentStampsSessionIntoSink's table.
type seamSinkCase struct {
	name string
	// taskID keeps the per-case sidecar names apart (the subtests share the
	// isolated log dir).
	taskID string
	// stubExitCode is the stub's exit code after it printed the session line.
	stubExitCode int
	// verify is the payload's gate; empty leaves a bare repo with nothing to verify.
	verify string
	// wantErr is the fragment Execute's error must carry; empty means Execute must pass.
	wantErr string
	// wantEvidence is whether the sink must hold failure evidence naming the session.
	wantEvidence bool
}

// TestRunAgentStampsSessionIntoSink pins the session seam end to end.
// runAgent is the ONE seam every agent executor passes, and it stamps the
// turn's session into the context's sink on both outcomes; the worker then
// reads sink.Session() for the task.failed and task.requeued facts, and the
// evidence setters copy the same id into the failure evidence. A path that
// stopped stamping (a return ahead of SetSession, a success path that skips
// it) would publish facts without the session while the failure sidecar
// still carries it, and the two records would disagree. Every case goes
// through the real Execute with the sink context, so the pin covers the
// executor's own failure setters, not only the sink.
func TestRunAgentStampsSessionIntoSink(t *testing.T) {
	// Same isolation as the session-lost tests: with an inherited log dir
	// a stale sidecar would turn the fresh work turn into a resumed run.
	t.Setenv("TQ_LOG_DIR", t.TempDir())

	cases := []seamSinkCase{
		{
			name:         "work turn fails",
			taskID:       "seam-sink-work-turn-fails",
			stubExitCode: 1,
			wantErr:      "agent run failed",
			wantEvidence: true,
		},
		{
			name:         "verify fails",
			taskID:       "seam-sink-verify-fails",
			verify:       "false",
			wantErr:      "agent verify failed",
			wantEvidence: true,
		},
		{name: "success", taskID: "seam-sink-success"},
	}

	for _, testCase := range cases { //nolint:paralleltest // the subtests share the parent's TQ_LOG_DIR isolation
		t.Run(testCase.name, func(t *testing.T) {
			runSinkSessionCase(t, testCase)
		})
	}
}

// runSinkSessionCase executes one table row and pins the seam on it: the
// sink carries the turn's session on every outcome, and only the failing
// outcomes carry failure evidence, naming that same session.
func runSinkSessionCase(t *testing.T, testCase seamSinkCase) {
	t.Helper()

	stub := makeStubAgent(t, "echo '"+seamSessionLine+"'\nexit "+strconv.Itoa(testCase.stubExitCode))
	executor := &AgentExecutor{Bin: stub}

	work := agentTaskT(t, AgentPayload{Repo: t.TempDir(), Prompt: "do the work", Verify: testCase.verify})
	work.ID = task.ID(testCase.taskID)

	ctx, sink := NewSink(context.Background())
	err := executor.Execute(ctx, work)

	if testCase.wantErr == "" {
		if err != nil {
			t.Fatalf("Execute: %v", err)
		}
	} else if err == nil || !strings.Contains(err.Error(), testCase.wantErr) {
		t.Fatalf("Execute error = %v, want an error naming %q", err, testCase.wantErr)
	}

	if got := sink.Session(); got != seamSessionID {
		t.Fatalf("sink.Session() = %q, want %q: the worker copies it onto the task facts", got, seamSessionID)
	}

	raw := sink.Failure()
	if !testCase.wantEvidence {
		if raw != nil {
			t.Fatalf("a passing run must record no failure evidence, got: %s", raw)
		}

		return
	}

	if raw == nil {
		t.Fatal("Execute failed, but the sink holds no failure evidence")
	}

	if !strings.Contains(string(raw), seamSessionKey) {
		t.Fatalf("failure evidence must name the turn's session %s, got: %s", seamSessionKey, raw)
	}
}

// The lifecycle stub's log grammar: every line is exactly one event.
const (
	stubEventStart = "start"
	stubEventEnd   = "end"

	// closeoutHold is the work turn's hold-open window, in seconds as the
	// stub's `sleep` takes them. The work process stays alive that long
	// after it printed its session line, which is the moment an overlapping
	// close-out would know enough to start. Without the hold the work
	// process writes its end line microseconds after its start line, and a
	// close-out spawned too early could still land after it in the log and
	// pass the ordering pin by timing luck.
	closeoutHold = "0.2"
)

// stubProcessEvent is one line of the lifecycle stub's log: an agent
// process announcing that it started (with its argv) or that it is about
// to exit.
type stubProcessEvent struct {
	// line is the event's 0-based position in the log: the order the
	// processes wrote their lines.
	line int
	// kind is stubEventStart or stubEventEnd.
	kind string
	// pid is the stub's own pid ($$): what tells the two processes apart.
	pid string
	// argv is the invocation's arguments, newlines flattened to spaces
	// (start events only).
	argv string
}

// makeLifecycleStub writes the stand-in for the close-out ordering pin.
// Every process appends two lines to processLog: "start <pid> <argv>" as
// its first action and "end <pid>" as its last, so the log's line order is
// the order the processes lived. The argv is flattened to a single line
// because the prompt rails carry newlines: one invocation would otherwise
// span several log lines and the order would be ambiguous.
func makeLifecycleStub(t *testing.T, processLog string) string {
	t.Helper()

	script := `printf '` + stubEventStart + ` %s %s\n' "$$" "$(printf '%s' "$*" | tr '\n' ' ')" >> "` + processLog + `"
echo '` + seamSessionLine + `'
is_resume=
for arg in "$@"; do
	if [ "$arg" = "--session" ]; then
		is_resume=1
	fi
done
if [ -z "$is_resume" ]; then
	sleep ` + closeoutHold + `
fi
printf '` + stubEventEnd + ` %s\n' "$$" >> "` + processLog + `"`

	return makeStubAgent(t, script)
}

// readStubProcessEvents parses the lifecycle stub's log in write order. The
// raw log rides along for failure messages.
func readStubProcessEvents(t *testing.T, processLog string) ([]stubProcessEvent, string) {
	t.Helper()

	raw, err := os.ReadFile(processLog)
	if err != nil {
		t.Fatalf("read the stub process log: %v", err)
	}

	events := make([]stubProcessEvent, 0, 4) // two processes, two lines each

	// Every log line is one event, so the events parsed so far are exactly
	// the lines above this one: their count is the line index.
	for text := range strings.SplitSeq(strings.TrimRight(string(raw), "\n"), "\n") {
		kind, rest, found := strings.Cut(text, " ")
		if !found || (kind != stubEventStart && kind != stubEventEnd) {
			t.Fatalf("stub process log line %d is not a start or end event: %q\n%s",
				len(events)+1, text, raw)
		}

		event := stubProcessEvent{line: len(events), kind: kind}
		event.pid, event.argv, _ = strings.Cut(rest, " ")

		events = append(events, event)
	}

	if len(events) == 0 {
		t.Fatalf("stub process log %s holds no events", processLog)
	}

	return events, string(raw)
}

// exitEventFor returns the exit event of the process with the given pid.
func exitEventFor(ends []stubProcessEvent, pid string) (stubProcessEvent, bool) {
	for _, event := range ends {
		if event.pid == pid {
			return event, true
		}
	}

	return stubProcessEvent{}, false
}

// TestCloseoutNeverOverlapsWorkTurn pins the serialization of the two
// conversation turns. A close-out resumes the work turn's session, and
// local crush mode has no session lock: two processes driving the same
// session at once would interleave their turns, so the close-out process
// may only start after the work turn's process has exited. The stub logs
// its own lifecycle, so the log's line order is the order the processes
// lived; the pin reads it back in order and requires the work process's
// end line to precede the close-out's start line.
func TestCloseoutNeverOverlapsWorkTurn(t *testing.T) {
	// Same isolation as the session-lost tests: with an inherited log dir
	// a stale sidecar would turn the fresh work turn into a resumed run.
	t.Setenv("TQ_LOG_DIR", t.TempDir())

	const (
		closeoutID     = "seam-closeout-1"
		closeoutPrompt = "close out task {{TASK_ID}}"
	)

	processLog := filepath.Join(t.TempDir(), "process.log")
	executor := &AgentExecutor{Bin: makeLifecycleStub(t, processLog), CloseoutPrompt: closeoutPrompt}

	work := agentTaskT(t, AgentPayload{Repo: t.TempDir(), Prompt: "do the work"})
	work.ID = task.ID(closeoutID)

	if err := executor.Execute(context.Background(), work); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	events, raw := readStubProcessEvents(t, processLog)

	starts := make([]stubProcessEvent, 0, 2) // in log order
	ends := make([]stubProcessEvent, 0, 2)

	for _, event := range events {
		switch event.kind {
		case stubEventStart:
			starts = append(starts, event)
		case stubEventEnd:
			ends = append(ends, event)
		}
	}

	if len(starts) != 2 || len(ends) != 2 {
		t.Fatalf("want exactly two agent processes (the work turn, then the close-out), got %d starts and %d ends:\n%s",
			len(starts), len(ends), raw)
	}

	// The turns are told apart by what they were launched as, not by log
	// order: the work turn opens the session (no --session), the close-out
	// resumes one. Log order would mislabel them exactly when this pin
	// trips, because an overlapping close-out may be the process that
	// started first.
	var workTurn, closeoutTurn stubProcessEvent

	for _, start := range starts {
		if strings.Contains(start.argv, "--session ") {
			closeoutTurn = start
		} else {
			workTurn = start
		}
	}

	if workTurn.kind == "" || closeoutTurn.kind == "" {
		t.Fatalf("want one fresh work turn and one close-out resuming a session, got:\n%s", raw)
	}

	// Two distinct processes ran: pids identify them, so the close-out was
	// a second agent process, not the work turn's.
	if workTurn.pid == closeoutTurn.pid {
		t.Fatalf(
			"the work turn and the close-out must be two distinct processes, both logged pid %s:\n%s",
			workTurn.pid,
			raw,
		)
	}

	workExit, ok := exitEventFor(ends, workTurn.pid)
	if !ok {
		t.Fatalf("the work turn's process %s never logged its exit:\n%s", workTurn.pid, raw)
	}

	if _, ok := exitEventFor(ends, closeoutTurn.pid); !ok {
		t.Fatalf("the close-out's process %s never logged its exit:\n%s", closeoutTurn.pid, raw)
	}

	if workExit.line > closeoutTurn.line {
		t.Fatalf(
			"the close-out turn must start only after the work turn's process exited: close-out pid %s started at log line %d, "+
				"before work pid %s ended at line %d:\n%s",
			closeoutTurn.pid,
			closeoutTurn.line+1,
			workTurn.pid,
			workExit.line+1,
			raw,
		)
	}

	// The close-out answers in the work turn's conversation: it resumes the
	// session the work turn opened and carries the resolved close-out
	// prompt.
	for _, want := range []string{"--session " + seamSessionID, "close out task " + closeoutID} {
		if !strings.Contains(closeoutTurn.argv, want) {
			t.Errorf(
				"the close-out turn must resume the work turn's session with the close-out prompt, its argv lacks %q: %q",
				want,
				closeoutTurn.argv,
			)
		}
	}
}
