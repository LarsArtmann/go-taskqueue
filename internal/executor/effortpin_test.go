package executor

import (
	"errors"
	"strings"
	"testing"

	errorfamily "github.com/larsartmann/go-error-family"
)

// TestEffortPinRejected pins the effort-pin detector to crush's
// client-side reasoning-effort rejection, captured verbatim from task
// 000001a2cac6 (2026-12-31): the .crushrc pin --reasoning-effort xhigh
// outlived the zai catalog's rename of the top level to max, so the
// resumed closeout turn exited 1 BEFORE any provider call, was classed
// transient, and the identical retry burned two more full-batch attempts.
// Equally important are the near-misses that must NOT count: the same
// words quoted mid-transcript by an agent (autopsy evidence carries them)
// and a benign failure whose output merely mentions reasoning effort.
func TestEffortPinRejected(t *testing.T) {
	t.Parallel()

	// The real captured stderr of the closeout turn's resume (attempt 3):
	// lipgloss pads the ERROR banner to the terminal width.
	lipglossCloseout := `
INFO  Continuing session for non-interactive run session_id=7f3eab0b-14cf-4b18-925e-4da6d69d06d8

   ERROR  

  Model "glm-5.3-flash" does not support reasoning effort "xhigh", accepted values: low, high, max.
`

	// The startup-resume shape (attempt 2): same banner after the catwalk
	// fetch lines, plus ANSI color on the message line.
	lipglossStartup := "INFO  Fetching Catwalk providers\n" +
		"INFO  Continuing session for non-interactive run session_id=7f3eab0b-14cf-4b18-925e-4da6d69d06d8\n" +
		"          \n   ERROR  \n          \n" +
		"  \x1b[31mModel \"glm-5.3-flash\" does not support reasoning effort \"xhigh\", accepted values: low, high, max.\x1b[0m\n"

	cases := []struct {
		name string
		out  string
		want bool
	}{
		{name: "bare line", out: "Model \"glm-5.3-flash\" does not support reasoning effort \"xhigh\", accepted values: low, high, max.\n", want: true},
		{name: "observed closeout lipgloss block", out: lipglossCloseout, want: true},
		{name: "observed startup block, colored message", out: lipglossStartup, want: true},
		{name: "different model and effort", out: "Model \"glm-5.4\" does not support reasoning effort \"medium\", accepted values: low, high, max.\n", want: true},
		{
			name: "banner box closed with a border line after the message",
			out:  "   ERROR  \n  Model \"glm-5.3-flash\" does not support reasoning effort \"xhigh\", accepted values: low, high, max.\n  ╰──────────────────────╯\n",
			want: true,
		},
		{
			name: "echoed mid-transcript is agent output",
			out:  "The autopsy evidence said: Model \"glm-5.3-flash\" does not support reasoning effort \"xhigh\", accepted values: low, high, max.\nall good, exiting 1 for another reason\n",
			want: false,
		},
		{
			name: "phrase outside the last-three-lines window",
			out:  "Model \"glm-5.3-flash\" does not support reasoning effort \"xhigh\".\nctx: 429 later\ncleanup ran\nshutting down\n",
			want: false,
		},
		{name: "benign rate-limit failure", out: "WARN Provider request failed, retrying retry_delay=5s status_code=429\nAgent stream returned error error=\"retry error: too many requests: Rate limit reached for requests\"\n", want: false},
		{name: "session-lost wording is a different detector", out: "Session not found: 00000000-0000-4000-8000-000000000000.\n", want: false},
		{name: "empty output", out: "", want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := effortPinRejected(tc.out); got != tc.want {
				t.Fatalf("effortPinRejected = %v, want %v; output:\n%s", got, tc.want, tc.out)
			}
		})
	}
}

// TestEffortPinPermanentShape pins the classification contract the wiring
// must keep: the detector feeds Permanent (executor.permanent /
// errorfamily.Rejection), the class that dead-letters after ONE attempt
// instead of re-paying the batch per transient retry.
func TestEffortPinPermanentShape(t *testing.T) {
	t.Parallel()

	cause := errors.New(strings.TrimSpace(
		"agent closeout failed: crush rejected the pinned reasoning effort before any provider call (stale .crushrc pin after a catalog rename — run tq bootstrap)"))
	err := Permanent(cause)

	pe, ok := errors.AsType[*PermanentError](err)
	if !ok {
		t.Fatalf("Permanent(cause) = %T, want *PermanentError", err)
	}

	if pe.ErrorFamily() != errorfamily.Rejection {
		t.Fatalf("ErrorFamily = %v, want Rejection", pe.ErrorFamily())
	}

	if !strings.Contains(pe.Error(), "tq bootstrap") {
		t.Fatalf("error text must carry the operator fix hint, got: %s", pe.Error())
	}
}
