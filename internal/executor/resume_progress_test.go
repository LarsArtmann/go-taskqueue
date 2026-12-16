//go:build unix

package executor

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/larsartmann/go-taskqueue/internal/journal"
	"github.com/larsartmann/go-taskqueue/internal/queue"
)

// runResumeLadder drives one real agent turn through the session-retry
// ladder against the stub crush binary: the trail reader carries the given
// facts, the progress verdict is ruled by the stubbed sessionProgressLookup,
// and the stub logs its argv. TQ_LOG_DIR points at an empty temp dir so the
// sidecar rung degrades to fresh deterministically. Returns the stub
// invocations and the sink, so the caller can pin both the resumed-run
// shape (the argv) and the calibration shape (the sink).
func runResumeLadder(t *testing.T, facts []journal.Fact, made, known bool) ([]string, *Sink) {
	t.Helper()

	argvLog := filepath.Join(t.TempDir(), "argv.log")

	stub := makeStubAgent(t,
		"printf '%s\\n' \"$@\" >> \""+argvLog+"\"\n"+
			"echo '---' >> \""+argvLog+"\"\n"+
			"echo 'Created session for non-interactive run session_id=sess-1'")

	t.Setenv("TQ_LOG_DIR", t.TempDir())

	restore := sessionProgressLookup
	sessionProgressLookup = func(_ context.Context, _, _ string) (bool, bool) {
		return made, known
	}

	t.Cleanup(func() { sessionProgressLookup = restore })

	sinkCtx, sink := NewSink(context.Background())
	ctx := WithFactTrail(sinkCtx, &fakeTrail{facts: facts})

	payload := AgentPayload{Repo: t.TempDir(), Prompt: "do the work"}

	executor := &AgentExecutor{Bin: stub}
	if err := executor.Execute(ctx, agentTaskT(t, payload)); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	invocations := stubInvocations(t, argvLog)
	if len(invocations) != 1 {
		t.Fatalf("got %d stub invocations, want 1:\n%s",
			len(invocations), strings.Join(invocations, "\n---\n"))
	}

	return invocations, sink
}

// TestResumeRequiresProgress pins the ladder's progress rule end to end:
// a picked session is resumed only when the lookup says it already produced
// model output, and the sink's resume shape (ResumedSession,
// PriorFirstToken) agrees with what the argv actually ran. A run the rule
// sent fresh still carries the ladder's "no" verdict, so the dataset can
// tell it apart from a run that had no previous session at all.
func TestResumeRequiresProgress(t *testing.T) {
	for _, testCase := range []struct {
		name        string
		facts       []journal.Fact
		made        bool
		known       bool
		wantSession bool
		wantResumed bool
		wantPrior   string
	}{
		{
			name:        "progress yes",
			facts:       []journal.Fact{requeuedFact(t, queue.RequeueEvidence{Reason: "retry", Session: "sess-old"})},
			made:        true,
			known:       true,
			wantSession: true,
			wantResumed: true,
			wantPrior:   "yes",
		},
		{
			name:        "progress no",
			facts:       []journal.Fact{requeuedFact(t, queue.RequeueEvidence{Reason: "retry", Session: "sess-old"})},
			made:        false,
			known:       true,
			wantSession: false,
			wantResumed: false,
			wantPrior:   "no",
		},
		{
			name:        "progress unknown",
			facts:       []journal.Fact{requeuedFact(t, queue.RequeueEvidence{Reason: "retry", Session: "sess-old"})},
			made:        false,
			known:       false,
			wantSession: true,
			wantResumed: true,
			wantPrior:   "unknown",
		},
		{
			name:        "no previous session",
			facts:       []journal.Fact{requeuedFact(t, queue.RequeueEvidence{Reason: "retry"})},
			wantSession: false,
			wantResumed: false,
			wantPrior:   "",
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			invocations, sink := runResumeLadder(t, testCase.facts, testCase.made, testCase.known)

			want := []string{}
			lack := []string{}

			if testCase.wantSession {
				want = append(want, "--session sess-old")
			} else {
				lack = append(lack, "--session")
			}

			assertInvocationArgs(t, testCase.name, invocations[0], want, lack)

			if got := sink.ResumedSession(); got != testCase.wantResumed {
				t.Fatalf("ResumedSession = %v, want %v", got, testCase.wantResumed)
			}

			if got := sink.PriorFirstToken(); got != testCase.wantPrior {
				t.Fatalf("PriorFirstToken = %q, want %q", got, testCase.wantPrior)
			}
		})
	}
}

// TestResumeWithProgress pins the helper's verdict table directly, without
// a stub run: an empty session resumes nothing, a readable session maps to
// its verdict, and an unreadable one keeps the older resume behavior.
func TestResumeWithProgress(t *testing.T) {
	restore := sessionProgressLookup

	t.Cleanup(func() { sessionProgressLookup = restore })

	for _, testCase := range []struct {
		name        string
		session     string
		made        bool
		known       bool
		wantResume  string
		wantVerdict string
	}{
		{
			name:        "empty session resumes nothing",
			wantResume:  "",
			wantVerdict: "",
		},
		{
			name:        "made progress resumes",
			session:     "sess-1",
			made:        true,
			known:       true,
			wantResume:  "sess-1",
			wantVerdict: "yes",
		},
		{
			name:        "no progress goes fresh",
			session:     "sess-1",
			made:        false,
			known:       true,
			wantResume:  "",
			wantVerdict: "no",
		},
		{
			name:        "unreadable session resumes anyway",
			session:     "sess-1",
			made:        false,
			known:       false,
			wantResume:  "sess-1",
			wantVerdict: "unknown",
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			sessionProgressLookup = func(_ context.Context, _, _ string) (bool, bool) {
				return testCase.made, testCase.known
			}

			resume, priorFirstToken := resumeWithProgress(context.Background(), t.TempDir(), testCase.session)
			if resume != testCase.wantResume || priorFirstToken != testCase.wantVerdict {
				t.Fatalf("resumeWithProgress(%q) = (%q, %q), want (%q, %q)",
					testCase.session, resume, priorFirstToken, testCase.wantResume, testCase.wantVerdict)
			}
		})
	}
}
