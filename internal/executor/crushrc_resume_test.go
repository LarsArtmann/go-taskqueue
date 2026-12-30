//go:build unix

package executor

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The .crushrc bodies the resume tests swap in: the repo owner's own
// header line, then the tq-managed block the `tq bootstrap` writer owns
// (markers must stay in lockstep with crushManagedStart/crushManagedEnd in
// crushrc.go). The full block pins a model AND a reasoning effort; the
// variant without an effort line and the block-less body cover the cases
// where the override must degrade.
const (
	crushRCManagedFull = "permissions allow view\n" +
		crushManagedStart + "\n" +
		"permissions allow view\n" +
		"option metrics false\n" +
		"model large zai/glm-5.4 --reasoning-effort xhigh\n" +
		crushManagedEnd + "\n"

	crushRCManagedNoEffort = "permissions allow view\n" +
		crushManagedStart + "\n" +
		"model large zai/glm-5.4\n" +
		crushManagedEnd + "\n"

	crushRCNoManagedBlock = "permissions allow view\n"
)

// writeCrushRC installs .crushrc content into the test repo, standing in
// for the file `tq bootstrap` maintains and the repo owner edits between
// runs.
func writeCrushRC(t *testing.T, repoDir, content string) {
	t.Helper()

	if err := os.WriteFile(filepath.Join(repoDir, ".crushrc"), []byte(content), 0o644); err != nil {
		t.Fatalf("write .crushrc: %v", err)
	}
}

// assertInvocationArgs pins one stub invocation's argv: every want
// substring must be present and every lack substring absent. The argv log
// holds one argument per line, so the invocation is whitespace-normalized
// before the substring checks (this turns the "--model" newline
// "zai/glm-5.4" shape into the greppable pair).
func assertInvocationArgs(t *testing.T, stage, invocation string, want, lack []string) {
	t.Helper()

	argv := strings.Join(strings.Fields(invocation), " ")

	for _, substring := range want {
		if !strings.Contains(argv, substring) {
			t.Errorf("%s invocation lacks %q:\n%s", stage, substring, invocation)
		}
	}

	for _, substring := range lack {
		if strings.Contains(argv, substring) {
			t.Errorf("%s invocation must not contain %q:\n%s", stage, substring, invocation)
		}
	}
}

// TestResumeHonorsRepoCrushModel pins the resume-model override: a RESUMED
// crush run keeps the session's last-attempted model (crush pins the model
// to the session's last assistant row, even an error row), so a repo whose
// .crushrc switched models to escape an exhausted provider window would
// silently hit the same wall unless the executor re-pins --model, riding
// --reasoning-effort alongside because a bare --model resets the effort to
// the provider default. A FRESH run needs nothing: crush reads the repo's
// .crushrc itself. A payload-pinned model always wins, on the work turn
// and (via the pinnedModel parameter) on the close-out turn.
func TestResumeHonorsRepoCrushModel(t *testing.T) {
	for _, testCase := range []struct {
		name           string
		crushRC        string
		payload        AgentPayload
		closeoutPrompt string
		firstHas       []string
		firstLacks     []string
		secondHas      []string
		secondLacks    []string
	}{
		{
			name:     "resumed work turn re-pins the rc model and effort",
			crushRC:  crushRCManagedFull,
			payload:  AgentPayload{Session: "s1"},
			firstHas: []string{"--model zai/glm-5.4", "--reasoning-effort xhigh", "--session s1"},
		},
		{
			name:       "fresh work turn leaves the model to crush",
			crushRC:    crushRCManagedFull,
			firstLacks: []string{"--model", "--reasoning-effort"},
		},
		{
			name:       "payload-pinned model beats the rc override",
			crushRC:    crushRCManagedFull,
			payload:    AgentPayload{Session: "s1", Model: "zai/pinned"},
			firstHas:   []string{"--model zai/pinned", "--session s1"},
			firstLacks: []string{"zai/glm-5.4", "--reasoning-effort"},
		},
		{
			name:       "rc block without an effort pins the model only",
			crushRC:    crushRCManagedNoEffort,
			payload:    AgentPayload{Session: "s1"},
			firstHas:   []string{"--model zai/glm-5.4", "--session s1"},
			firstLacks: []string{"--reasoning-effort"},
		},
		{
			name:       "repo without a managed block resumes unpinned",
			crushRC:    crushRCNoManagedBlock,
			payload:    AgentPayload{Session: "s1"},
			firstLacks: []string{"--model", "--reasoning-effort"},
		},
		{
			name:           "closeout after a fresh work turn re-pins the rc model",
			crushRC:        crushRCManagedFull,
			closeoutPrompt: "close out task {{TASK_ID}}",
			firstLacks:     []string{"--model", "--reasoning-effort"},
			secondHas:      []string{"--session sess-1", "--model zai/glm-5.4", "--reasoning-effort xhigh"},
		},
		{
			name:           "closeout after a payload-pinned work turn keeps that model",
			crushRC:        crushRCManagedFull,
			payload:        AgentPayload{Model: "zai/pinned"},
			closeoutPrompt: "close out task {{TASK_ID}}",
			secondHas:      []string{"--session sess-1"},
			secondLacks:    []string{"zai/glm-5.4", "--reasoning-effort"},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			// Isolate the sidecar rung from an inherited TQ_LOG_DIR (the
			// pool exports one): every subtest here shares the zero task
			// id, so a real log dir would let one subtest's success
			// sidecar (its body carries the stub's Created-session line)
			// feed the next subtest's session-retry ladder.
			t.Setenv("TQ_LOG_DIR", t.TempDir())

			dir := t.TempDir()
			argvLog := filepath.Join(dir, "argv.log")

			// One stub, two turns: dump argv APPEND-mode (the closeout
			// turn would overwrite the work turn otherwise) and emit the
			// session-id line the closeout seam extracts.
			stub := makeStubAgent(t,
				"printf '%s\\n' \"$@\" >> \""+argvLog+"\"\n"+
					"echo '---' >> \""+argvLog+"\"\n"+
					"echo 'Created session for non-interactive run session_id=sess-1'")

			repo := t.TempDir()
			writeCrushRC(t, repo, testCase.crushRC)

			payload := testCase.payload
			payload.Repo = repo
			payload.Prompt = "do the work"

			executor := &AgentExecutor{Bin: stub, CloseoutPrompt: testCase.closeoutPrompt}
			if err := executor.Execute(context.Background(), agentTaskT(t, payload)); err != nil {
				t.Fatalf("Execute: %v", err)
			}

			invocations := stubInvocations(t, argvLog)

			wantInvocations := 1
			if testCase.closeoutPrompt != "" {
				wantInvocations = 2
			}

			if len(invocations) < wantInvocations {
				t.Fatalf("got %d stub invocations, want %d:\n%s",
					len(invocations), wantInvocations, strings.Join(invocations, "\n---\n"))
			}

			assertInvocationArgs(t, "first", invocations[0], testCase.firstHas, testCase.firstLacks)

			if testCase.closeoutPrompt != "" {
				assertInvocationArgs(t, "second", invocations[1], testCase.secondHas, testCase.secondLacks)
			}
		})
	}
}
