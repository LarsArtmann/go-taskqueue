//go:build unix

package executor

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/larsartmann/go-taskqueue/internal/task"
)

// writeRecorder puts a wrapper on disk under dir: it appends one line, its
// arguments joined by blanks, to a log beside it, drops everything but the
// gate's own last three arguments and runs them — the shape of a runner such
// as systemd-run, which takes its own options before the command it starts.
func writeRecorder(t *testing.T, dir string) string {
	t.Helper()

	log := filepath.Join(dir, "wrapper-args")
	path := filepath.Join(dir, "recorder")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> " + log + "\nn=$#\nshift $((n-3))\nexec \"$@\"\n"

	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatalf("write recorder: %v", err)
	}

	return path
}

// assertLog is the log as the recorder wrote it, one line per start.
func assertLog(t *testing.T, path string, want ...string) {
	t.Helper()

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}

	got := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if strings.Join(got, "\x1f") != strings.Join(want, "\x1f") {
		t.Fatalf("%s holds %q, want %q", path, got, want)
	}
}

// mustRead is a file the test expects to exist.
func mustRead(t *testing.T, path string) string {
	t.Helper()

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}

	return string(raw)
}

// twoCommitRepo is a repository whose HEAD has one commit on top of base:
// what a gate sees after an attempt that changed the tree.
func twoCommitRepo(t *testing.T) (dir, base string) {
	t.Helper()

	dir = t.TempDir()
	setupGitRepo(t, dir)
	base = gitHeadRev(dir)

	if err := os.WriteFile(filepath.Join(dir, "work.txt"), []byte("the attempt\n"), 0o644); err != nil {
		t.Fatalf("write work: %v", err)
	}

	commitAll(t, dir, "work")

	return dir, base
}

// TestVerifyGateSeesTheRunItJudges pins the gate's run context: the task, the
// tree and the rev the attempt started from, so a repo's gate can scope
// itself to the run's own diff.
func TestVerifyGateSeesTheRunItJudges(t *testing.T) {
	repo, base := twoCommitRepo(t)
	seen := filepath.Join(t.TempDir(), "seen")
	id := task.ID("gate-context-test")

	verify := `printf '%s|%s|%s' "$TQ_TASK_ID" "$TQ_RUN_DIR" "$TQ_BASE_REV" > ` + seen
	if _, err := runVerify(context.Background(), id, repo, &AgentPayload{Verify: verify}, false, base); err != nil {
		t.Fatalf("runVerify: %v", err)
	}

	if got, want := mustRead(t, seen), string(id)+"|"+repo+"|"+base; got != want {
		t.Fatalf("gate saw %q, want %q", got, want)
	}
}

// TestVerifyGateWithoutBaseLeavesItUnset pins the other half: a run the queue
// has no base for hands the gate an empty TQ_BASE_REV, never another value.
func TestVerifyGateWithoutBaseLeavesItUnset(t *testing.T) {
	repo := t.TempDir()
	setupGitRepo(t, repo)
	seen := filepath.Join(t.TempDir(), "seen")
	id := task.ID("gate-context-nobase-test")

	verify := `printf '%s|%s|%s' "$TQ_TASK_ID" "$TQ_RUN_DIR" "$TQ_BASE_REV" > ` + seen
	if _, err := runVerify(context.Background(), id, repo, &AgentPayload{Verify: verify}, false, ""); err != nil {
		t.Fatalf("runVerify: %v", err)
	}

	if got, want := mustRead(t, seen), string(id)+"|"+repo+"|"; got != want {
		t.Fatalf("gate saw %q, want %q", got, want)
	}
}

// TestVerifyWrapperCarriesTheGate pins the wrapper contract: the gate's own
// `sh -c <verify>` is what the wrapper is given, nothing more.
func TestVerifyWrapperCarriesTheGate(t *testing.T) {
	repo := t.TempDir()
	setupGitRepo(t, repo)

	dir := t.TempDir()
	recorder := writeRecorder(t, dir)

	if _, err := runVerify(
		context.Background(),
		task.ID("gate-wrapper-test"),
		repo,
		&AgentPayload{Verify: "true"},
		false,
		"",
		withVerifyWrapper(recorder),
	); err != nil {
		t.Fatalf("runVerify: %v", err)
	}

	assertLog(t, filepath.Join(dir, "wrapper-args"), "sh -c true")
}

// TestVerifyWrapperNamesTheTask pins the one placeholder a wrapper line
// carries: {task} is the id of the task being verified.
func TestVerifyWrapperNamesTheTask(t *testing.T) {
	repo := t.TempDir()
	setupGitRepo(t, repo)

	dir := t.TempDir()
	recorder := writeRecorder(t, dir)
	id := task.ID("gate-wrapper-task-test")

	if _, err := runVerify(
		context.Background(),
		id,
		repo,
		&AgentPayload{Verify: "true"},
		false,
		"",
		withVerifyWrapper(recorder+" {task} --"),
	); err != nil {
		t.Fatalf("runVerify: %v", err)
	}

	assertLog(t, filepath.Join(dir, "wrapper-args"), string(id)+" -- sh -c true")
}

// TestVerifyWrapperCarriesTheBaselineProbe pins the probe: a gate that fails
// is re-run at the base rev through the SAME wrapper, so a pool that bounds
// its gate bounds that second run too — an unwrapped probe would put the
// heavy command right back into the pool. The probe judges the same task
// (TQ_TASK_ID) at the base rev, and its {task} word is <id>-baseline.
func TestVerifyWrapperCarriesTheBaselineProbe(t *testing.T) {
	repo, base := twoCommitRepo(t)

	dir := t.TempDir()
	recorder := writeRecorder(t, dir)
	visits := filepath.Join(dir, "gate-runs")
	verify := `printf '%s %s %s\n' "$TQ_RUN_DIR" "$TQ_TASK_ID" "$TQ_BASE_REV" >> ` + visits + `; exit 1`
	id := task.ID("gate-baseline-wrapper-test")

	_, err := runVerify(
		context.Background(),
		id,
		repo,
		&AgentPayload{Verify: verify},
		false,
		base,
		withVerifyWrapper(recorder+" {task} --"),
	)
	if err == nil {
		t.Fatal("want the gate-dead error, got nil")
	}

	gateErr, ok := errors.AsType[*VerifyGateError](err)
	if !ok || gateErr.Class != VerifyGateDead {
		t.Fatalf("want a %s gate error, got %v", VerifyGateDead, err)
	}

	// Each start logs one line, so two lines are the run's gate and the probe.
	assertLog(t,
		filepath.Join(dir, "wrapper-args"),
		string(id)+" -- sh -c "+verify,
		string(id)+verifyBaselineSuffix+" -- sh -c "+verify,
	)

	runs := strings.Split(strings.TrimSuffix(mustRead(t, visits), "\n"), "\n")
	if len(runs) != 2 {
		t.Fatalf("gate ran %d time(s), want 2: %q", len(runs), runs)
	}

	// Each visit names the tree it judged, the task and the base rev.
	gateRun := strings.Fields(runs[0])
	if len(gateRun) != 3 || gateRun[0] != repo || gateRun[1] != string(id) || gateRun[2] != base {
		t.Fatalf("the run's gate judged %q, want %q %s %s", runs[0], repo, id, base)
	}

	probe := strings.Fields(runs[1])
	if len(probe) != 3 || !strings.Contains(probe[0], "tq-verify-baseline-") ||
		probe[1] != string(id) || probe[2] != base {
		t.Fatalf("the probe judged %q, want a baseline worktree, the task %s at %s", runs[1], id, base)
	}
}

// TestVerifyWrapperMissingIsTheGateDying pins how a broken wrapper reads: the
// gate cannot start at the base rev either, so the task is requeued as
// gate-dead and keeps its attempt.
func TestVerifyWrapperMissingIsTheGateDying(t *testing.T) {
	repo, base := twoCommitRepo(t)

	_, err := runVerify(
		context.Background(),
		task.ID("gate-wrapper-missing-test"),
		repo,
		&AgentPayload{Verify: "true"},
		false,
		base,
		withVerifyWrapper("/nonexistent/tq-verify-wrapper"),
	)
	if err == nil {
		t.Fatal("want a gate error, got nil")
	}

	gateErr, ok := errors.AsType[*VerifyGateError](err)
	if !ok || gateErr.Class != VerifyGateDead {
		t.Fatalf("want a %s gate error (no attempt burned), got %v", VerifyGateDead, err)
	}
}
