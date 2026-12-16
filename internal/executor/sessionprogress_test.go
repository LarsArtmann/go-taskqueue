package executor

import (
	"context"
	"testing"

	crushdata "github.com/LarsArtmann/go-crush-data"
)

func TestSessionMadeProgress(t *testing.T) {
	tests := []struct {
		name     string
		messages []crushdata.Message
		want     bool
	}{
		{
			name: "assistant text is progress",
			messages: []crushdata.Message{
				{Role: crushdata.RoleAssistant, Parts: []crushdata.Part{crushdata.TextPart{Text: "x"}}},
			},
			want: true,
		},
		{
			name: "assistant reasoning is progress",
			messages: []crushdata.Message{
				{
					Role:  crushdata.RoleAssistant,
					Parts: []crushdata.Part{crushdata.ReasoningPart{Thinking: "considering"}},
				},
			},
			want: true,
		},
		{
			name: "assistant tool call is progress",
			messages: []crushdata.Message{
				{
					Role:  crushdata.RoleAssistant,
					Parts: []crushdata.Part{crushdata.ToolCallPart{Name: "bash", Input: "{}"}},
				},
			},
			want: true,
		},
		{
			name: "assistant with only an error finish is not progress",
			messages: []crushdata.Message{
				{Role: crushdata.RoleAssistant, Parts: []crushdata.Part{crushdata.FinishPart{Reason: "error"}}},
			},
			want: false,
		},
		{
			name: "user text and assistant finish-only is not progress",
			messages: []crushdata.Message{
				{Role: crushdata.RoleUser, Parts: []crushdata.Part{crushdata.TextPart{Text: "go on"}}},
				{Role: crushdata.RoleAssistant, Parts: []crushdata.Part{crushdata.FinishPart{Reason: "error"}}},
			},
			want: false,
		},
		{
			name:     "no messages is not progress",
			messages: nil,
			want:     false,
		},
		{
			name: "assistant with only an unknown part is not progress",
			messages: []crushdata.Message{
				{Role: crushdata.RoleAssistant, Parts: []crushdata.Part{crushdata.UnknownPart{Type: "mystery"}}},
			},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sessionMadeProgress(tt.messages); got != tt.want {
				t.Fatalf("sessionMadeProgress() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSessionProgressUnknownIsNotGuessed(t *testing.T) {
	// Discovery resolves CRUSH_GLOBAL_DATA first, so pointing it at an
	// empty directory leaves the projects.json registry missing: discovery
	// fails cleanly and the real registry is never read.
	t.Setenv("CRUSH_GLOBAL_DATA", t.TempDir())

	// go-crush-data v0.6.0 never reads CRUSH_GLOBAL_CONFIG; set anyway so
	// the test stays hermetic if a future release starts consulting it.
	t.Setenv("CRUSH_GLOBAL_CONFIG", t.TempDir())

	// discover.go's GlobalDataDir falls back to XDG_DATA_HOME when
	// CRUSH_GLOBAL_DATA is empty: isolating it too pins the resolution
	// order the override above relies on.
	t.Setenv("XDG_DATA_HOME", t.TempDir())

	made, known := sessionProgress(context.Background(), t.TempDir(), "no-such-session")

	if made {
		t.Fatal("sessionProgress reported progress for a session it could not read")
	}

	if known {
		t.Fatal("sessionProgress claimed knowledge of a session it could not read")
	}
}
