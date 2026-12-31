//go:build unix

package executor

import "testing"

// TestExtractSessionID pins the trailer-first extraction: a trailing
// fully-anchored "session: <id>" line (the executor's sidecar trailer)
// outranks any earlier session line the agent echoed into the body, the
// verbose markers cover both fresh (Created) and resumed (Continuing)
// runs, and a mid-body session line loses to a Created marker — prose an
// agent printed must never re-pin a stale id over the real session.
func TestExtractSessionID(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		body string
		want string
	}{
		{
			name: "created session verbose marker",
			body: "INFO Created session for non-interactive run session_id=abc-123",
			want: "abc-123",
		},
		{
			name: "continuing session verbose marker",
			body: "INFO Continuing session for non-interactive run session_id=def-456",
			want: "def-456",
		},
		{
			name: "failure trailer outranks an earlier session line",
			body: "working\nsession: agent-echo\nsome output\nsession: trailer-id",
			want: "trailer-id",
		},
		{
			name: "mid-body session line loses to the created marker",
			body: "session: stale-echo\nINFO Created session for non-interactive run session_id=real-id\ndone",
			want: "real-id",
		},
		{
			name: "plain session line",
			body: "session: abc",
			want: "abc",
		},
		{
			name: "no marker anywhere",
			body: "INFO Running in non-interactive mode\nall done",
			want: "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := ExtractSessionID(tc.body); got != tc.want {
				t.Fatalf("ExtractSessionID(%q) = %q, want %q", tc.body, got, tc.want)
			}
		})
	}
}

// TestSidecarSession pins the failure-sidecar trailer scan: the trailer
// the executor appends last is authoritative over any "session:" text the
// agent printed earlier, and a body without the trailer falls back to the
// ordinary extraction (verbose markers) so resumed runs stay attributable.
func TestSidecarSession(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		body string
		want string
	}{
		{
			name: "trailer outranks an earlier agent session line",
			body: "session: agent-echo\ntrace output\nsession: trailer-id",
			want: "trailer-id",
		},
		{
			name: "spaced trailer with a trailing newline",
			body: "trace output\n   session: spaced-id  \n",
			want: "spaced-id",
		},
		{
			name: "no trailer falls back to the created marker",
			body: "INFO Created session for non-interactive run session_id=abc-123\ndone",
			want: "abc-123",
		},
		{
			name: "no trailer falls back to the continuing marker",
			body: "INFO Continuing session for non-interactive run session_id=def-456\ndone",
			want: "def-456",
		},
		{
			name: "neither trailer nor marker",
			body: "plain output\nmore output",
			want: "",
		},
		{
			name: "a line merely containing the text is no trailer",
			body: "he said session: x",
			want: "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := sidecarSession(tc.body); got != tc.want {
				t.Fatalf("sidecarSession(%q) = %q, want %q", tc.body, got, tc.want)
			}
		})
	}
}
