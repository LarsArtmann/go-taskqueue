package executor

import (
	"regexp"
	"slices"
	"strings"
)

// effortPinRejectedRe matches crush's client-side reasoning-effort
// rejection, prefix-anchored because the trailing wording (the accepted
// values list) is catalog-dependent. Observed verbatim on 2026-12-31
// (task 000001a2cac6, attempts 2 and 3):
//
//	Model "glm-5.3-flash" does not support reasoning effort "xhigh", accepted values: low, high, max.
var effortPinRejectedRe = regexp.MustCompile(`^Model "[^"]+" does not support reasoning effort "`)

// effortPinRejected reports whether a failed crush run died on the
// client-side reasoning-effort rejection: the .crushrc-managed pin
// (crushrc.go) names an effort level the current model catalog no longer
// has, and crush exits 1 BEFORE any provider call. The identical retry
// fails identically — a permanent class, not a transient one — and the
// fix is the repo's `tq bootstrap` migrating the pin, never a retry.
//
// Same last-lines contract as sessionLost: only the LAST three non-empty
// lines may match, so an agent echoing the words mid-transcript (these
// autopsies quote them) never counts. Three lines, not one, because
// lipgloss may close its ERROR banner box with border lines after the
// message.
func effortPinRejected(output string) bool {
	cleaned := sessionLostANSI.ReplaceAllString(output, "")

	tail := make([]string, 0, 3)
	for line := range strings.SplitSeq(cleaned, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}

		if len(tail) == 3 {
			tail[0], tail[1] = tail[1], tail[2]
			tail[2] = trimmed
		} else {
			tail = append(tail, trimmed)
		}
	}

	for _, line := range slices.Backward(tail) {
		if effortPinRejectedRe.MatchString(line) {
			return true
		}
	}

	return false
}
