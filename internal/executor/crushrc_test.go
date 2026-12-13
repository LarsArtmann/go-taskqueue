package executor

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRepoCrushModel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		content    string
		omitFile   bool
		wantModel  string
		wantEffort string
		wantOK     bool
	}{
		{
			name: "real example from this repo's .crushrc",
			content: `permissions allow view ls grep glob edit write bash fetch download todos

# PreToolUse hook fleet (scripts/hooks/, --self-test pins both): converts
# this repo's recurring session-shell/gate-death classes into instant
export TQ_HOOK_DENY_LOG="$HOME/.cache/tq-hook-deny.log"
# >>> tq bootstrap (managed) >>>
permissions allow view ls grep glob edit multiedit write bash fetch download todos
option metrics false
model large zai/glm-5.3-flash --reasoning-effort xhigh
# <<< tq bootstrap (managed) <<<`,
			wantModel:  "zai/glm-5.3-flash",
			wantEffort: "xhigh",
			wantOK:     true,
		},
		{
			name: "model line without an effort",
			content: `# >>> tq bootstrap (managed) >>>
model large zai/glm-5.4
# <<< tq bootstrap (managed) <<<`,
			wantModel: "zai/glm-5.4",
			wantOK:    true,
		},
		{
			name: "marker lines with leading spaces",
			content: `    # >>> tq bootstrap (managed) >>>
model large zai/glm-5.3-flash --reasoning-effort xhigh
    # <<< tq bootstrap (managed) <<<`,
			wantModel:  "zai/glm-5.3-flash",
			wantEffort: "xhigh",
			wantOK:     true,
		},
		{
			name: "extra spaces between fields",
			content: `# >>> tq bootstrap (managed) >>>
model   large   zai/glm-5.3-flash   --reasoning-effort   xhigh
# <<< tq bootstrap (managed) <<<`,
			wantModel:  "zai/glm-5.3-flash",
			wantEffort: "xhigh",
			wantOK:     true,
		},
		{
			name: "model large line outside the block never counts",
			content: `model large zai/old --reasoning-effort low
option metrics false`,
		},
		{
			name: "block without a model line",
			content: `# >>> tq bootstrap (managed) >>>
permissions allow view ls grep glob edit write bash fetch download todos
option metrics false
# <<< tq bootstrap (managed) <<<`,
		},
		{
			name: "last model large line wins, effort resets with it",
			content: `# >>> tq bootstrap (managed) >>>
model large zai/glm-5.3-flash --reasoning-effort xhigh
model large zai/glm-5.4
# <<< tq bootstrap (managed) <<<`,
			wantModel: "zai/glm-5.4",
			wantOK:    true,
		},
		{
			name: "model small line in the block never counts",
			content: `# >>> tq bootstrap (managed) >>>
model small zai/x
# <<< tq bootstrap (managed) <<<`,
		},
		{
			name:     "missing .crushrc",
			omitFile: true,
		},
		{
			name: "commented model line inside the block is ignored",
			content: `# >>> tq bootstrap (managed) >>>
# model large zai/ghost --reasoning-effort high
# <<< tq bootstrap (managed) <<<`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			repoDir := t.TempDir()

			if !test.omitFile {
				if err := os.WriteFile(filepath.Join(repoDir, ".crushrc"), []byte(test.content), 0o644); err != nil {
					t.Fatalf("write .crushrc: %v", err)
				}
			}

			gotModel, gotEffort, gotOK := RepoCrushModel(repoDir)

			if gotModel != test.wantModel || gotEffort != test.wantEffort || gotOK != test.wantOK {
				t.Errorf("RepoCrushModel() = (%q, %q, %v), want (%q, %q, %v)",
					gotModel, gotEffort, gotOK, test.wantModel, test.wantEffort, test.wantOK)
			}
		})
	}
}
