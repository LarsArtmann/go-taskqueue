package executor

import (
	"context"
	"os"
	"os/exec"
	"strings"

	"github.com/larsartmann/go-taskqueue/internal/task"
)

// Every verify gate receives the run it judges beside the pool's own
// environment: the task whose attempt it closes, the tree that attempt left,
// and the rev the attempt started from (absent when the queue has no base for
// the run). A gate that knows its base can scope itself to the run's own diff
// instead of re-proving the whole tree.
const (
	verifyTaskIDEnv  = "TQ_TASK_ID"
	verifyRunDirEnv  = "TQ_RUN_DIR"
	verifyBaseRevEnv = "TQ_BASE_REV"
)

// verifyTaskPlaceholder is the wrapper word that stands for the id of the
// task being verified.
const verifyTaskPlaceholder = "{task}"

// verifyBaselineSuffix marks the {task} word of the baseline probe, so a
// wrapper that names a unit per gate gives the probe its own name beside the
// run's gate.
const verifyBaselineSuffix = "-baseline"

// verifyOption adjusts how one gate run starts.
type verifyOption func(*verifyConfig)

type verifyConfig struct {
	wrapper string
}

// withVerifyWrapper starts the gate through wrapper: a command line split on
// whitespace whose {task} word names the task being verified. The gate's own
// `sh -c <verify>` follows as the wrapper's arguments, so a wrapper can place
// the gate in a cgroup, sandbox or schedule of its own — the SystemNix pool
// bounds itself at a fraction of what a flake evaluation holds, and a gate
// that outgrows its pool took the pool down with it. The baseline probe
// starts through the same wrapper. A wrapper that detaches its child from the
// caller bounds that child itself: cancelling the run ends the wrapper, not
// what it started.
func withVerifyWrapper(commandLine string) verifyOption {
	return func(cfg *verifyConfig) { cfg.wrapper = commandLine }
}

// newVerifyCommand builds the gate command: the run context, the working
// directory, and the wrapper when one is set. Empty means the gate is a
// direct child of the pool.
func newVerifyCommand(
	ctx context.Context,
	wrapper, verify, dir string,
	id task.ID,
	baseRev string,
) *exec.Cmd {
	return buildVerifyCommand(ctx, wrapper, verify, dir, id, baseRev, string(id))
}

// newBaselineProbeCommand is the same gate, re-run at the base rev: the task
// it judges is unchanged, and its {task} word carries verifyBaselineSuffix.
func newBaselineProbeCommand(
	ctx context.Context,
	wrapper, verify, dir string,
	id task.ID,
	baseRev string,
) *exec.Cmd {
	return buildVerifyCommand(ctx, wrapper, verify, dir, id, baseRev, string(id)+verifyBaselineSuffix)
}

func buildVerifyCommand(
	ctx context.Context,
	wrapper, verify, dir string,
	id task.ID,
	baseRev, taskWord string,
) *exec.Cmd {
	argv := verifyCommandLine(wrapper, verify, taskWord)
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		verifyTaskIDEnv+"="+string(id),
		verifyRunDirEnv+"="+dir,
	)

	if baseRev != "" {
		cmd.Env = append(cmd.Env, verifyBaseRevEnv+"="+baseRev)
	}

	return cmd
}

// verifyCommandLine is the gate's argv: `sh -c <verify>`, or that line behind
// the words of the wrapper, whose {task} word is taskWord.
func verifyCommandLine(wrapper, verify, taskWord string) []string {
	gate := []string{"sh", "-c", verify}

	line := strings.TrimSpace(wrapper)
	if line == "" {
		return gate
	}

	return append(strings.Fields(strings.ReplaceAll(line, verifyTaskPlaceholder, taskWord)), gate...)
}
