package executor

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// sessionLostANSI strips ANSI CSI escape sequences (color, cursor moves):
// crush paints its error banner through lipgloss, so the escape codes
// would otherwise hide the wording from the matchers below.
var sessionLostANSI = regexp.MustCompile("\x1b\\[[0-9;?]*[ -/]*[@-~]")

var (
	// sessionLostLocal is crush's final line when the resumed session is
	// gone locally (wording verified on v0.105.0 and v1.0.0).
	sessionLostLocal = regexp.MustCompile(`^Session not found: \S+\.$`)

	// sessionLostServer is the same diagnosis through the thin client,
	// where the session lives on the shared crush server.
	sessionLostServer = regexp.MustCompile(`^Session "[^"]+" not found\.$`)

	// sessionLostChild is crush's refusal to resume a session id that
	// resolves to a subagent's child session (an agent-tool call's
	// `<messageID>$$<toolCallID>` row) — the shape a stale sidecar can
	// pin when the captured id was a child turn, never a resumable root.
	sessionLostChild = regexp.MustCompile(`^cannot continue (?:an agent tool|a child) session: \S+$`)
)

// sessionLost reports whether a crush run's output ends with the
// session-not-found error. A resumed run whose session crush no longer
// has exits 1 BEFORE any provider call, so retrying it costs a prompt
// but never an attempt; the wording is crush's final error line, so only
// the LAST non-empty line counts: an agent can print anything earlier in
// its own output, including these very words. Both wordings are matched,
// local mode and thin client, exactly as crush prints them.
func sessionLost(output string) bool {
	cleaned := sessionLostANSI.ReplaceAllString(output, "")

	lines := strings.Split(cleaned, "\n")
	for _, line := range slices.Backward(lines) {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}

		return sessionLostLocal.MatchString(trimmed) || sessionLostServer.MatchString(trimmed) ||
			sessionLostChild.MatchString(trimmed)
	}

	return false
}

// CloseoutSessionLostError is the typed outcome of a close-out turn whose
// session crush no longer has. The WORK turn already succeeded, so the
// callers degrade to a logged close-out skip instead of failing the attempt.
type CloseoutSessionLostError struct {
	Session string
}

func (e *CloseoutSessionLostError) Error() string {
	return fmt.Sprintf(
		"closeout session not found in crush [%s]: the close-out is skipped, the work turn stands",
		e.Session,
	)
}
