package executor

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSummarizeCalibration(t *testing.T) {
	tests := []struct {
		name    string
		dataset string
		check   func(t *testing.T, s CalibrationSummary)
	}{
		{
			name:    "empty file is zero rows, not an error",
			dataset: "",
			check: func(t *testing.T, s CalibrationSummary) {
				t.Helper()

				if s.Rows != 0 || len(s.ByKind) != 0 {
					t.Fatalf("Rows=%d ByKind=%d, want 0/0", s.Rows, len(s.ByKind))
				}
			},
		},
		{
			name: "malformed line counts, valid rows still sum",
			dataset: `{"task_id":"t1","kind":"review","at":1,"verdict":{"verdict":"approve"},"commit_count":2,"cost_usd":1.5}` + "\n" +
				"not json at all\n" +
				`{"task_id":"t2","kind":"review","at":2,"verdict":{"verdict":"request_changes"}}` + "\n",
			check: func(t *testing.T, s CalibrationSummary) {
				t.Helper()

				if s.Rows != 2 || s.Malformed != 1 {
					t.Fatalf("Rows=%d Malformed=%d, want 2/1", s.Rows, s.Malformed)
				}

				if len(s.ByKind) != 1 || s.ByKind[0].Kind != "review" {
					t.Fatalf("ByKind=%+v, want one review entry", s.ByKind)
				}

				st := s.ByKind[0]
				if st.VerdictValues["approve"] != 1 || st.VerdictValues["request_changes"] != 1 {
					t.Fatalf("VerdictValues=%+v", st.VerdictValues)
				}

				if st.ApproveRows != 1 || st.ApproveWithCommits != 1 {
					t.Fatalf("ApproveRows=%d ApproveWithCommits=%d, want 1/1", st.ApproveRows, st.ApproveWithCommits)
				}

				if st.TotalCostUSD != 1.5 {
					t.Fatalf("TotalCostUSD=%v, want 1.5", st.TotalCostUSD)
				}
			},
		},
		{
			name: "attestation refusals and no-receipt rows classify",
			dataset: `{"task_id":"t1","kind":"agent","at":1,"verify":{"command":"make","rc":1,"ok":0,"fail":2},"attestation":{"ok":false,"refusal":"count-mismatch"}}` + "\n" +
				`{"task_id":"t2","kind":"agent","at":2,"verify":{"command":"make","rc":0,"ok":1,"fail":0}}` + "\n" +
				`{"task_id":"t3","kind":"agent","at":3,"attestation":{"ok":true}}` + "\n" +
				`{"task_id":"t4","kind":"status","at":4,"verdict":{"report":"docs/status/x.md","next_items":3}}` + "\n",
			check: func(t *testing.T, s CalibrationSummary) {
				t.Helper()

				if s.Rows != 4 {
					t.Fatalf("Rows=%d, want 4", s.Rows)
				}

				agent := s.ByKind[0]
				if agent.Kind != "agent" || agent.AttestedOK != 1 {
					t.Fatalf("agent stats=%+v, want AttestedOK=1", agent)
				}

				if agent.AttestationRefusals["count-mismatch"] != 1 ||
					agent.AttestationRefusals[AttestationNoReceipt] != 1 {
					t.Fatalf("refusals=%+v, want one count-mismatch and one no-receipt", agent.AttestationRefusals)
				}

				status := s.ByKind[1]
				if status.Kind != "status" || status.VerdictValues["(none)"] != 1 {
					t.Fatalf("status stats=%+v, want one (none) verdict", status)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), CalibrationDataset)
			if err := os.WriteFile(path, []byte(tt.dataset), 0o600); err != nil {
				t.Fatalf("write dataset: %v", err)
			}

			got, err := SummarizeCalibration(path)
			if err != nil {
				t.Fatalf("SummarizeCalibration: %v", err)
			}

			if !strings.HasSuffix(got.Path, CalibrationDataset) {
				t.Fatalf("Path=%q, want dataset suffix", got.Path)
			}

			tt.check(t, got)
		})
	}
}

func TestSummarizeCalibrationMissingFile(t *testing.T) {
	if _, err := SummarizeCalibration(filepath.Join(t.TempDir(), "absent.jsonl")); err == nil {
		t.Fatal("missing dataset must error, not summarize zero")
	}
}

// TestSummarizeCalibrationRateLimitObservability pins the reader half of
// the rate-limit observability row: the ResetParses distribution sums
// only rows that carry one, and the --requeue-class filter slices the
// dataset to the park family — exact on rows that carry requeue_class,
// provider-window fallback on legacy rows that predate the field.
func TestSummarizeCalibrationRateLimitObservability(t *testing.T) {
	dataset := strings.Join([]string{
		// rate-limit row: reset parsed.
		`{"task_id":"t1","kind":"agent","at":1,"failure":{"stage":"agent","class":"provider-window"},"reset_parse":"parsed","requeue_class":"rate-limit"}`,
		// gate-parked sibling: capped.
		`{"task_id":"t2","kind":"agent","at":2,"failure":{"stage":"agent","class":"provider-window"},"reset_parse":"capped","requeue_class":"rate-limit-gate"}`,
		// rate-limit row without a timestamp: unparsed.
		`{"task_id":"t3","kind":"agent","at":3,"failure":{"stage":"agent","class":"provider-window"},"reset_parse":"unparsed","requeue_class":"rate-limit"}`,
		// completion row: no rate-limit fields at all.
		`{"task_id":"t4","kind":"agent","at":4,"commit_count":1}`,
		// failure of another family.
		`{"task_id":"t5","kind":"agent","at":5,"failure":{"stage":"verify","class":"environment"}}`,
		// LEGACY rate-limit row: predates both fields, class only.
		`{"task_id":"t6","kind":"agent","at":6,"failure":{"stage":"agent","class":"provider-window"}}`,
	}, "\n") + "\n"

	path := filepath.Join(t.TempDir(), CalibrationDataset)
	if err := os.WriteFile(path, []byte(dataset), 0o600); err != nil {
		t.Fatalf("write dataset: %v", err)
	}

	all, err := SummarizeCalibration(path)
	if err != nil {
		t.Fatalf("SummarizeCalibration: %v", err)
	}

	if all.Rows != 6 {
		t.Fatalf("Rows=%d, want 6", all.Rows)
	}

	parses := all.ByKind[0].ResetParses
	if parses[ResetParsed] != 1 || parses[ResetCapped] != 1 || parses[ResetUnparsed] != 1 {
		t.Fatalf("ResetParses=%+v, want one parsed/capped/unparsed each", parses)
	}

	for _, want := range []struct {
		class    string
		wantRows int
	}{
		// rate-limit: t1, t3 + legacy t6 (the provider-window fallback).
		{class: "rate-limit", wantRows: 3},
		// rate-limit-gate: t2 + legacy t6.
		{class: "rate-limit-gate", wantRows: 2},
		// the failure-taxonomy spelling matches only the LEGACY rows:
		// rows carrying requeue_class match their exact class alone.
		{class: "provider-window", wantRows: 1},
		{class: "budget", wantRows: 0},
	} {
		t.Run("filter="+want.class, func(t *testing.T) {
			got, err := SummarizeCalibrationFiltered(path, want.class)
			if err != nil {
				t.Fatalf("SummarizeCalibrationFiltered: %v", err)
			}

			if got.Rows != want.wantRows {
				t.Fatalf("Rows=%d, want %d", got.Rows, want.wantRows)
			}

			if want.wantRows > 0 && len(got.ByKind[0].ResetParses) == 0 && want.class != "provider-window" {
				t.Fatal("filtered summary lost the ResetParses distribution")
			}
		})
	}
}

func TestTrimCalibrationDataset(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, CalibrationDataset)

	row := `{"task_id":"t1","kind":"agent","at":1}` + "\n"

	var seed strings.Builder
	for range 100 {
		seed.WriteString(row)
	}

	if err := os.WriteFile(path, []byte(seed.String()), 0o600); err != nil {
		t.Fatalf("seed dataset: %v", err)
	}

	trimmed, err := TrimCalibrationDataset(dir, 2048)
	if err != nil {
		t.Fatalf("TrimCalibrationDataset: %v", err)
	}

	if !trimmed {
		t.Fatal("oversized dataset must report a trim")
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reread: %v", err)
	}

	if int64(len(data)) > 2048+int64(len(row)) {
		t.Fatalf("trimmed size %d exceeds cap+row", len(data))
	}

	if !bytes.HasPrefix(data, []byte(`{"task_id"`)) {
		t.Fatal("trim must land on a line boundary, never a torn row")
	}

	if !bytes.HasSuffix(data, []byte(row)) {
		t.Fatal("trim must keep the newest rows")
	}

	if trimmed, err := TrimCalibrationDataset(dir, 1<<30); err != nil || trimmed {
		t.Fatalf("under-cap trim=%v err=%v, want false/nil", trimmed, err)
	}

	if trimmed, err := TrimCalibrationDataset(t.TempDir(), 1024); err != nil || trimmed {
		t.Fatalf("absent-file trim=%v err=%v, want false/nil", trimmed, err)
	}
}
