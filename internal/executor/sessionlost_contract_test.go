//go:build unix

package executor

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// TestContractMissingSessionFailsLoudly is an opt-in contract smoke against
// the REAL crush binary. The sessionLost detector in sessionlost.go is the
// only thing standing between a lost session and a burned attempt: it reads
// crush's final error line to tell a resumed run whose session is gone apart
// from a real failure. That wording is not a stable contract, so a crush
// upgrade can silently flip every lost session into a burned attempt. This
// smoke triggers the lost session for real and fails loudly when the wording
// has moved, so sessionlost.go can be re-pinned before it matters.
//
// It must never run against whatever crush happens to be on PATH in a normal
// go test, so it only runs when TQ_CRUSH_CONTRACT_BIN names the binary to
// probe, for example:
//
//	TQ_CRUSH_CONTRACT_BIN=$(command -v crush) go test ./ -run TestContractMissingSessionFailsLoudly
func TestContractMissingSessionFailsLoudly(t *testing.T) {
	binary := os.Getenv("TQ_CRUSH_CONTRACT_BIN")
	if binary == "" {
		t.Skip(
			"TQ_CRUSH_CONTRACT_BIN is not set: the crush contract smoke is opt-in, set it to a crush binary to run it",
		)
	}

	// Every writable location the child could reach is pointed into a throwaway
	// root, so the real user config and the real session database stay untouched.
	root := t.TempDir()
	home := filepath.Join(root, "home")
	work := filepath.Join(root, "work")
	cfg := filepath.Join(root, "cfg")
	data := filepath.Join(root, "data")
	state := filepath.Join(root, "state")

	cache := filepath.Join(root, "cache")
	for _, dir := range []string{home, work, cfg, data, state, cache} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("create temp dir %s: %v", dir, err)
		}
	}

	// crush refuses to start without a configured provider BEFORE it looks the
	// session up, so the isolated config has to declare a dummy one. Its base
	// URL uses port 9, which is unroutable on purpose: if a future crush ever
	// made a provider call on this path, the last output line would change and
	// the test would fail, which is the wanted signal.
	const crushrc = `option metrics false
provider add tqtest --type completions --base-url "http://127.0.0.1:9/v1" --api-key dummy-key
model add tqtest/m-old --name "M Old" --context-window 200000
model large tqtest/m-old
model small tqtest/m-old
`
	if err := os.WriteFile(filepath.Join(cfg, "crushrc"), []byte(crushrc), 0o600); err != nil {
		t.Fatalf("write isolated crushrc: %v", err)
	}

	// A well-formed but nonexistent session UUID makes crush exit at the
	// session lookup, BEFORE any provider call.
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, binary, "run",
		"--verbose",
		"--cwd", work,
		"--session", "00000000-0000-4000-8000-000000000000",
		"--", "contract probe")
	cmd.Dir = work
	// The environment is built from scratch, not copied from the parent:
	// nothing from the real user setup may leak into the probe.
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + home,
		"XDG_CONFIG_HOME=" + filepath.Join(home, "config"),
		"XDG_CACHE_HOME=" + cache,
		"XDG_STATE_HOME=" + state,
		"CRUSH_GLOBAL_CONFIG=" + cfg,
		"CRUSH_GLOBAL_DATA=" + data,
	}

	output := &bytes.Buffer{}
	cmd.Stdout = output
	cmd.Stderr = output

	runErr := cmd.Run()
	if runErr == nil {
		t.Fatalf(
			"crush run with a lost session exited 0, want exit 1 before any provider call; output:\n%s",
			output.String(),
		)
	}

	exitErr, ok := errors.AsType[*exec.ExitError](runErr)
	if !ok {
		t.Fatalf(
			"crush run with a lost session failed without an exit status: %v; output:\n%s",
			runErr,
			output.String(),
		)
	}

	if code := exitErr.ExitCode(); code != 1 {
		t.Fatalf("crush run with a lost session exited %d, want 1; output:\n%s", code, output.String())
	}

	if !sessionLost(output.String()) {
		t.Fatalf(
			"crush's session-not-found wording changed: the last line no longer matches \"Session not found: <id>.\" or \"Session \\\"<id>\\\" not found.\", so sessionlost.go must be re-pinned; output:\n%s",
			output.String(),
		)
	}
}
