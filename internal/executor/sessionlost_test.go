package executor

import (
	"strings"
	"testing"
)

// TestSessionLost pins the session-lost detector to crush's exact final
// line, both wordings (local mode and thin client), against the observed
// lipgloss stderr block. Equally important are the near-misses that must
// NOT count: the same words printed mid-transcript by an agent (only the
// LAST non-empty line may match), the ambiguous-session failure, and
// trailing text after the period.
func TestSessionLost(t *testing.T) {
	t.Parallel()

	// The real captured stderr of `crush run --session <gone-id>`: lipgloss
	// pads the ERROR banner and the message to the terminal width, so the
	// block carries blank lines, indented filler lines and trailing spaces.
	lipglossLocal := `
              
      ERROR  
                
      Session not found: 00000000-0000-4000-8000-000000000000.                                                                

`

	cases := []struct {
		name string
		out  string
		want bool
	}{
		{name: "local wording alone", out: "Session not found: 00000000-0000-4000-8000-000000000000.\n", want: true},
		{
			name: "thin client wording alone",
			out:  "Session \"00000000-0000-4000-8000-000000000000\" not found.\n",
			want: true,
		},
		{name: "observed lipgloss block, local wording", out: lipglossLocal, want: true},
		{
			name: "lipgloss block with the message line in color codes",
			out:  "\n      ERROR  \n                \n      \x1b[31mSession not found: 00000000-0000-4000-8000-000000000000.\x1b[0m                                                          \n\n",
			want: true,
		},
		{name: "leading spaces before the line", out: "      Session not found: abc.\n", want: true},
		{
			name: "child-session wording, agent-tool shape",
			out:  "cannot continue an agent tool session: 9f2c1a44$$call_mock_11\n",
			want: true,
		},
		{
			name: "child-session wording, plain child shape",
			out:  "cannot continue a child session: 9f2c1a44-1111-4222-8333-444455556666\n",
			want: true,
		},
		{
			name: "child-session wording mid-transcript is agent output",
			out:  "I saw: cannot continue a child session: abc\nall good\n",
			want: false,
		},
		{
			name: "the words mid-transcript are agent output, not the verdict",
			out:  "INFO  Starting run\nI think this session is broken: Session not found: abc.\ndone, exiting 0\n",
			want: false,
		},
		{
			name: "ambiguous session is a different failure",
			out:  "session ID 'abc' is ambiguous (2 matches)\n",
			want: false,
		},
		{name: "no id after the wording", out: "Session not found\n", want: false},
		{name: "empty", out: "", want: false},
		{name: "whitespace only", out: "  \n\t\n  \n", want: false},
		{name: "trailing text after the period", out: "Session not found: abc. retrying\n", want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := sessionLost(tc.out); got != tc.want {
				t.Errorf("sessionLost(%q) = %v, want %v", tc.out, got, tc.want)
			}
		})
	}
}

// TestCloseoutSessionLostErrorMessage pins the operator-facing message:
// the session id (journal and evidence greps key on it) and the word
// skipped, because the message must say the WORK turn stands.
func TestCloseoutSessionLostErrorMessage(t *testing.T) {
	t.Parallel()

	err := &CloseoutSessionLostError{Session: "s_gone1"}
	msg := err.Error()

	if !strings.Contains(msg, "s_gone1") {
		t.Errorf("error text %q lacks the session id", msg)
	}

	if !strings.Contains(msg, "skipped") {
		t.Errorf("error text %q lacks the skipped wording", msg)
	}
}
