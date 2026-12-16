package executor

import (
	"os"
	"path/filepath"
	"strings"
)

// The marker lines duplicate tqManagedStart/tqManagedEnd in cmd/tq because
// the executor cannot import cmd/tq (package main); if the writer's markers
// ever change, these must change with them.
const (
	crushManagedStart = "# >>> tq bootstrap (managed) >>>"
	crushManagedEnd   = "# <<< tq bootstrap (managed) <<<"
)

// RepoCrushModel returns the model and the reasoning effort that the
// tq-managed block of a repo's .crushrc pins for the large model slot.
//
// Why this exists: a resumed crush run keeps the session's last-attempted
// model, so the rc file is the only way the executor can learn which model
// the repo wants right now. The managed-block format is owned by the
// `tq bootstrap` writer in cmd/tq (ensureCrushConfig), so the parser here
// must stay in lockstep with it.
//
// ok reports whether a model id was found inside the managed block. A
// missing or unreadable .crushrc, a missing managed block, or a block that
// pins no `model large` line all yield ("", "", false). Comment lines are
// skipped, a `model small` line never counts, a `model large` line outside
// the block never counts, and when the block carries several `model large`
// lines the last one wins, because the rc applies its lines in order.
func RepoCrushModel(repoDir string) (model, effort string, ok bool) {
	raw, readErr := os.ReadFile(filepath.Join(repoDir, ".crushrc"))
	if readErr != nil {
		return "", "", false
	}

	inBlock := false

	for line := range strings.SplitSeq(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)

		switch trimmed {
		case crushManagedStart:
			inBlock = true

			continue
		case crushManagedEnd:
			inBlock = false

			continue
		}

		if !inBlock || trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		fields := strings.Fields(line)
		if len(fields) < 3 || fields[0] != "model" || fields[1] != "large" {
			continue
		}

		model = fields[2]
		ok = true
		effort = ""

		for fieldIdx := 3; fieldIdx+1 < len(fields); fieldIdx++ {
			if fields[fieldIdx] == "--reasoning-effort" {
				effort = fields[fieldIdx+1]

				break
			}
		}
	}

	return model, effort, ok
}
