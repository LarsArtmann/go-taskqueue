package executor

import (
	"context"
	"encoding/json/v2"
	"strings"
	"testing"
)

// TestSinkSessionRoundTrip pins the sink's session channel: a fresh sink
// carries no session, SetSession stores the attempt's session on the same
// sink the context holds, an empty call never clears it (a retried attempt
// that learned nothing must not erase the previous session), a later
// non-empty call overwrites it, and a context without a sink makes the
// setter a safe no-op (plain executors, tests).
func TestSinkSessionRoundTrip(t *testing.T) {
	t.Parallel()

	ctx, sink := NewSink(context.Background())

	if got := sink.Session(); got != "" {
		t.Fatalf("fresh sink Session() = %q, want empty", got)
	}

	SetSession(ctx, "sess-1")

	if got := sink.Session(); got != "sess-1" {
		t.Fatalf("Session() after SetSession = %q, want sess-1", got)
	}

	SetSession(ctx, "")

	if got := sink.Session(); got != "sess-1" {
		t.Fatalf("empty SetSession changed the session to %q, want sess-1", got)
	}

	SetSession(ctx, "sess-2")

	if got := sink.Session(); got != "sess-2" {
		t.Fatalf("Session() after overwrite = %q, want sess-2", got)
	}

	SetSession(context.Background(), "x") // no sink in the context: must not panic
}

// TestFailureEvidenceCarriesSinkSession pins the failure-path copy: evidence
// that carries no session inherits the sink's session before the marshal, so
// the task.failed fact names the attempt's session without a second writer,
// while evidence that already carries an explicit session keeps it and a
// sink without a session emits no key at all.
func TestFailureEvidenceCarriesSinkSession(t *testing.T) {
	t.Parallel()

	ctx, sink := NewSink(context.Background())
	SetSession(ctx, "sess-1")

	setFailureEvidence(ctx, FailureEvidence{Stage: "agent"})

	raw := sink.Failure()
	if !strings.Contains(string(raw), `"session":"sess-1"`) {
		t.Fatalf("Failure() = %s, want the session key with sess-1", raw)
	}

	var decoded FailureEvidence
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	if decoded.Session != "sess-1" {
		t.Fatalf("decoded Session = %q, want sess-1", decoded.Session)
	}

	setFailureEvidence(ctx, FailureEvidence{Stage: "agent", Session: "explicit"})

	if got := string(sink.Failure()); !strings.Contains(got, `"session":"explicit"`) {
		t.Fatalf("explicit session not kept: %s", got)
	}

	plainCtx, plainSink := NewSink(context.Background())
	setFailureEvidence(plainCtx, FailureEvidence{Stage: "agent"})

	if got := string(plainSink.Failure()); strings.Contains(got, "session") {
		t.Fatalf("evidence without a session emits a session key: %s", got)
	}
}

// TestFailureEvidenceSessionJSONLegacy pins the field's absence contract:
// facts written before the field decode with an empty session, marshalling
// session-less evidence emits no key, and a session alone is not failure
// evidence (IsZero stays true), so legacy readers keep their older source.
func TestFailureEvidenceSessionJSONLegacy(t *testing.T) {
	t.Parallel()

	var legacy FailureEvidence
	if err := json.Unmarshal([]byte(`{"stage":"agent"}`), &legacy); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	if legacy.Session != "" {
		t.Fatalf("legacy fact Session = %q, want empty", legacy.Session)
	}

	cases := []struct {
		name       string
		evidence   FailureEvidence
		wantKey    bool
		wantIsZero bool
	}{
		{
			name:       "stage only emits no session key",
			evidence:   FailureEvidence{Stage: "agent"},
			wantKey:    false,
			wantIsZero: false,
		},
		{
			name:       "session alone is not failure evidence",
			evidence:   FailureEvidence{Session: "s"},
			wantKey:    true,
			wantIsZero: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			raw, err := json.Marshal(tc.evidence)
			if err != nil {
				t.Fatalf("Marshal: %v", err)
			}

			if got := strings.Contains(string(raw), `"session"`); got != tc.wantKey {
				t.Fatalf("Marshal(%+v) = %s, session key present = %v, want %v", tc.evidence, raw, got, tc.wantKey)
			}

			if got := tc.evidence.IsZero(); got != tc.wantIsZero {
				t.Fatalf("IsZero(%+v) = %v, want %v", tc.evidence, got, tc.wantIsZero)
			}
		})
	}
}
