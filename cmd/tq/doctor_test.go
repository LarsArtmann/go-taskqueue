package main

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/larsartmann/go-taskqueue/internal/config"
	"github.com/larsartmann/go-taskqueue/internal/dlqfix"
	"github.com/larsartmann/go-taskqueue/internal/executor"
	"github.com/larsartmann/go-taskqueue/internal/harvest"
	"github.com/larsartmann/go-taskqueue/internal/journal"
	"github.com/larsartmann/go-taskqueue/internal/queue"
	"github.com/larsartmann/go-taskqueue/internal/queue/sqlite"
	"github.com/larsartmann/go-taskqueue/internal/readmodel"
	"github.com/larsartmann/go-taskqueue/internal/session"
	"github.com/larsartmann/go-taskqueue/internal/status"
	"github.com/larsartmann/go-taskqueue/internal/task"
)

func doctorTestStore(t *testing.T) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "q.db")

	s, err := sqlite.Open(path)
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}

	defer func() { _ = s.Close() }()

	return path
}

// openDoctorStore opens the doctor's scratch store for a test and registers
// its close with the test — the shared prolog of the doctor tests. The path
// comes back too: runDoctor re-opens the same file by deployment
// description.
func openDoctorStore(t *testing.T) (*sqlite.Store, string, context.Context) {
	t.Helper()

	path := doctorTestStore(t)

	s, err := sqlite.Open(path)
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}

	t.Cleanup(func() { _ = s.Close() })

	return s, path, context.Background()
}

func resultByName(results []checkResult, name string) checkResult {
	for _, r := range results {
		if r.Name == name {
			return r
		}
	}

	return checkResult{Name: name, Status: "missing", Detail: "not found"}
}

func TestDoctorHealthyEmptyDB(t *testing.T) {
	path := doctorTestStore(t)

	// Point the agent-binary check at the test binary itself: worst==ok
	// must not depend on `crush` being installed on the host (the nix
	// sandbox has no crush — its checkPhase caught this assumption). The
	// tool:git/tool:go checks are likewise host-PATH-dependent, so they are
	// excluded from the worst computation.
	self, err := filepath.Abs(os.Args[0])
	if err != nil {
		t.Fatalf("abs test binary: %v", err)
	}

	// The version probe would run `self --version` and honestly warn;
	// stub it so worst==ok stays about the database, not the host binary.
	orig := doctorProbeCrushVersion

	t.Cleanup(func() { doctorProbeCrushVersion = orig })

	doctorProbeCrushVersion = func(context.Context, string) (string, error) {
		return "crush version v" + doctorCrushProvenVersion, nil
	}

	results, err := runDoctor(context.Background(), doctorOptions{Deployment: config.SQLite(path), AgentBin: self})
	if err != nil {
		t.Fatalf("runDoctor: %v", err)
	}

	if worst := doctorWorst(doctorIgnoreTools(results)); worst != checkOK {
		t.Fatalf("worst = %s, want ok; results: %+v", worst, results)
	}

	for _, name := range []string{"db", "wal", "queue", "worker"} {
		if r := resultByName(results, name); r.Status != checkOK {
			t.Errorf("%s = %s (%s), want ok", name, r.Status, r.Detail)
		}
	}
}

func TestDoctorFlagsDeadWorker(t *testing.T) {
	s, path, ctx := openDoctorStore(t)

	// A pending task nobody claims, plus a running task whose lease died
	// with its worker: the classic "pool is down" signature.
	if _, err := s.Enqueue(ctx, task.New{Type: "sh"}); err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	if _, _, err := s.ClaimDue(ctx, "dead-worker", time.Millisecond); err != nil {
		t.Fatalf("claim: %v", err)
	}

	// The lease dies here; no heartbeat ever extends it.
	time.Sleep(20 * time.Millisecond)

	if _, err := s.Enqueue(ctx, task.New{Type: "sh"}); err != nil {
		t.Fatalf("enqueue second: %v", err)
	}

	results, err := runDoctor(ctx, doctorOptions{Deployment: config.SQLite(path)})
	if err != nil {
		t.Fatalf("runDoctor: %v", err)
	}

	if r := resultByName(results, "worker"); r.Status != checkFail {
		t.Errorf("worker = %s (%s), want fail (pending work, no heartbeats)", r.Status, r.Detail)
	}

	if r := resultByName(results, "queue"); r.Status != checkWarn {
		t.Errorf("queue = %s (%s), want warn (expired lease unreclaimed)", r.Status, r.Detail)
	}

	if worst := doctorWorst(results); worst != checkFail {
		t.Errorf("worst = %s, want fail", worst)
	}
}

// TestDoctorParkedNamesEarliestRelease pins the 16-00 f34 observability:
// when tasks are parked by a provider rate limit, the doctor's parked
// check names the earliest not_before ("earliest release 19:40") so the
// operator knows when to look again.
func TestDoctorParkedNamesEarliestRelease(t *testing.T) {
	s, _, ctx := openDoctorStore(t)

	park := func(delay time.Duration) {
		t.Helper()

		tk, err := s.Enqueue(ctx, task.New{Type: "agent"})
		if err != nil {
			t.Fatalf("enqueue: %v", err)
		}

		if _, claimW1, err := s.ClaimDue(ctx, "w1", time.Minute); err != nil {
			t.Fatalf("claim: %v", err)
		} else if err := s.Requeue(ctx, tk.ID, claimW1, "rate limited", delay, false, "rate-limit", ""); err != nil {
			t.Fatalf("requeue: %v", err)
		}
	}

	park(2 * time.Hour)
	park(time.Hour)

	parkedFlag := true

	var earliest time.Time

	if parked, err := s.List(ctx, queue.Filter{Parked: &parkedFlag}); err != nil {
		t.Fatalf("list parked: %v", err)
	} else {
		for _, tk := range parked {
			if earliest.IsZero() || tk.NotBefore.Before(earliest) {
				earliest = tk.NotBefore
			}
		}
	}

	if earliest.IsZero() {
		t.Fatal("no parked not_before found — fixture broken")
	}

	r := doctorParked(ctx, s)

	if r.Status != checkWarn {
		t.Errorf("parked = %s, want warn", r.Status)
	}

	// Mirror doctorParked's day-aware layout: crossing midnight flips the
	// format to "Jan 2 15:04" (the 23:xx flake). In(time.Now().Location())
	// equals Local() but keeps gosmopolitan quiet about time.Local.
	localNow := time.Now()

	layout := "15:04"
	if earliest.In(localNow.Location()).Day() != localNow.Day() {
		layout = "Jan 2 15:04"
	}

	want := "earliest release " + earliest.In(localNow.Location()).Format(layout)
	if !strings.Contains(r.Detail, want) {
		t.Errorf("parked detail = %q, want it to name %q", r.Detail, want)
	}
}

func TestDoctorBudgetAtCap(t *testing.T) {
	s, path, ctx := openDoctorStore(t)
	for range 2 {
		if _, err := s.Enqueue(ctx, task.New{Type: "sh"}); err != nil {
			t.Fatalf("enqueue: %v", err)
		}
	}

	results, err := runDoctor(ctx, doctorOptions{Deployment: config.SQLite(path), DailyBudget: 2})
	if err != nil {
		t.Fatalf("runDoctor: %v", err)
	}

	if r := resultByName(results, "budget"); r.Status != checkWarn {
		t.Errorf("budget = %s (%s), want warn at cap", r.Status, r.Detail)
	}
}

func TestDoctorCorruptDB(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "broken.db")

	if err := os.WriteFile(path, []byte("this is definitely not a sqlite database"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := runDoctor(context.Background(), doctorOptions{Deployment: config.SQLite(path)})
	if err == nil {
		t.Fatal("runDoctor on a corrupt file must fail")
	}
}

func TestDoctorRepoAutonomy(t *testing.T) {
	dir := t.TempDir()

	healthy := filepath.Join(dir, "healthy")
	if err := os.MkdirAll(filepath.Join(healthy, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(
		filepath.Join(healthy, "TODO_LIST.md"),
		[]byte("## Work\n\n- [ ] item\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(healthy, ".crushrc"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	bare := filepath.Join(dir, "bare")
	if err := os.MkdirAll(bare, 0o755); err != nil {
		t.Fatal(err)
	}

	path := doctorTestStore(t)

	results, err := runDoctor(
		context.Background(),
		doctorOptions{Deployment: config.SQLite(path), Repos: healthy + "," + bare},
	)
	if err != nil {
		t.Fatalf("runDoctor: %v", err)
	}

	if r := resultByName(results, "repo:healthy"); r.Status != checkOK {
		t.Errorf("repo:healthy = %s (%s), want ok", r.Status, r.Detail)
	}

	if r := resultByName(results, "autonomy:healthy"); r.Status != checkOK {
		t.Errorf("autonomy:healthy = %s (%s), want ok", r.Status, r.Detail)
	}

	if r := resultByName(results, "repo:bare"); r.Status != checkWarn {
		t.Errorf("repo:bare = %s (%s), want warn", r.Status, r.Detail)
	}

	if r := resultByName(results, "autonomy:bare"); r.Status != checkWarn {
		t.Errorf("autonomy:bare = %s (%s), want warn", r.Status, r.Detail)
	}
}

// doctorIgnoreTools drops the tool:<name>, verdict-channel and
// tag-ancestry checks: tool checks reflect the host PATH (tq/git/go
// reachability) and tag-ancestry reflects the host checkout's release-tag
// lineage — neither is hermetic (the nix sandbox and CI runners ship none
// of the tools, and CI checkouts legitimately carry tags HEAD cannot
// reach while a lineage fork heals).
func doctorIgnoreTools(results []checkResult) []checkResult {
	var kept []checkResult

	for _, r := range results {
		if strings.HasPrefix(r.Name, "tool:") || r.Name == "verdict-channel" || r.Name == "tag-ancestry" {
			continue
		}

		kept = append(kept, r)
	}

	return kept
}

// TestDoctorTagAncestry pins the release-hygiene check against a real
// fixture repo (the host checkout's lineage is not hermetic, so the
// aggregate tests exclude the check): a reachable tag is ok, an
// orphaned-lineage tag warns naming it.
func TestDoctorTagAncestry(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}

	dir := t.TempDir()

	git := func(t *testing.T, args ...string) {
		t.Helper()

		cmd := exec.Command("git", args...)
		cmd.Dir = dir

		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com",
			"GIT_EDITOR=true",
		)

		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
		}
	}

	git(t, "init", "-b", "main")
	git(t, "commit", "--allow-empty", "-m", "base")
	git(t, "tag", "-m", "v0.1.0", "v0.1.0")

	t.Chdir(dir)

	if r := doctorTagAncestry(); r.Status != checkOK {
		t.Errorf("reachable lineage: %s = %s (%s), want ok", r.Name, r.Status, r.Detail)
	}

	// An orphan branch carrying a release tag: the forked-lineage shape.
	git(t, "checkout", "--orphan", "side")
	git(t, "commit", "--allow-empty", "-m", "fork")
	git(t, "tag", "-m", "v0.2.0", "v0.2.0")
	git(t, "checkout", "main")

	r := doctorTagAncestry()
	if r.Status != checkWarn {
		t.Errorf("forked lineage: %s = %s (%s), want warn", r.Name, r.Status, r.Detail)
	}

	if !strings.Contains(r.Detail, "v0.2.0") {
		t.Errorf("warn detail %q must name the unreachable tag", r.Detail)
	}

	git(t, "tag", "-d", "v0.2.0")

	if r := doctorTagAncestry(); r.Status != checkOK {
		t.Errorf("healed lineage: %s = %s (%s), want ok", r.Name, r.Status, r.Detail)
	}
}

func TestDoctorToolPathChecks(t *testing.T) {
	empty := t.TempDir()
	t.Setenv("PATH", empty)

	opts := doctorOptions{Deployment: config.SQLite(doctorTestStore(t))}

	self, err := filepath.Abs(os.Args[0])
	if err != nil {
		t.Fatalf("abs test binary: %v", err)
	}

	opts.AgentBin = self

	results := doctorEnvironment(context.Background(), opts)

	for _, name := range []string{"tool:git", "tool:go"} {
		r := resultByName(results, name)
		if r.Status != checkWarn {
			t.Errorf("%s = %s (%s), want warn (empty PATH)", name, r.Status, r.Detail)
		}
	}
}

// TestClassifyGoEnvProbe pins the env-lie verdict table: bare-build failure
// with a working experiment build is the FAIL (one-line fix, never an
// attempt burn); both failing is a toolchain gap (warn); a clean bare build
// is ok regardless of the forced-experiment arm.
func TestClassifyGoEnvProbe(t *testing.T) {
	t.Parallel()

	const constraintErr = "package probe imports encoding/json/v2: build constraints exclude all Go files"

	cases := []struct {
		name        string
		bareErr     string
		envErr      string
		wantStatus  string
		wantInDetal []string
	}{
		{
			"clean env",
			"", "",
			checkOK,
			[]string{"no env lie"},
		},
		{
			"env lie",
			constraintErr, "",
			checkFail,
			[]string{"ENV-LIE", "export GOEXPERIMENT=jsonv2", "Environment=GOEXPERIMENT=jsonv2"},
		},
		{
			"toolchain cannot build jsonv2 at all",
			constraintErr, "go: updates to go.mod needed; requires go >= 1.27",
			checkWarn,
			[]string{"toolchain/version gate"},
		},
		{
			"bare ok wins even if forced arm failed",
			"", "anything",
			checkOK,
			nil,
		},
	}

	for _, tc := range cases {
		got := classifyGoEnvProbe(tc.bareErr, tc.envErr)
		if got.Status != tc.wantStatus {
			t.Errorf("%s: status = %s, want %s (detail %q)", tc.name, got.Status, tc.wantStatus, got.Detail)
		}

		for _, want := range tc.wantInDetal {
			if !strings.Contains(got.Detail, want) {
				t.Errorf("%s: detail %q missing %q", tc.name, got.Detail, want)
			}
		}
	}
}

// TestDoctorEnvironmentIncludesGoEnvCheck pins the wiring: the doctor's
// environment sweep reports a go-env result (stubbed hermetically — the
// real probe needs a go toolchain and is covered separately).
func TestDoctorEnvironmentIncludesGoEnvCheck(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	orig := doctorProbeGoEnv

	t.Cleanup(func() { doctorProbeGoEnv = orig })

	doctorProbeGoEnv = func(context.Context) checkResult {
		return checkResult{Name: "go-env", Status: checkFail, Detail: "ENV-LIE (stub)"}
	}

	results := doctorEnvironment(context.Background(), doctorOptions{Deployment: config.SQLite(doctorTestStore(t))})

	r := resultByName(results, "go-env")
	if r.Status != checkFail || !strings.Contains(r.Detail, "ENV-LIE") {
		t.Errorf("go-env check = %+v, want stubbed ENV-LIE fail", r)
	}
}

// TestDoctorGoEnvProbeReal exercises the real probe when a toolchain is
// present (nix checkPhase, dev shells): any sane verdict is acceptable —
// the environment decides — but the probe must produce a classified result
// and never panic or hang. GOCACHE is isolated so sandboxed homes cannot
// poison the run.
func TestDoctorGoEnvProbeReal(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go not on PATH")
	}

	dir := t.TempDir()
	cache := filepath.Join(t.TempDir(), "gocache")

	env := append(os.Environ(), "GOCACHE="+cache)

	ambErr, capErr := runGoEnvProbe(context.Background(), dir, env)
	got := classifyGoEnvProbe(ambErr, capErr)

	switch got.Status {
	case checkOK, checkWarn, checkFail:
		if got.Detail == "" {
			t.Fatalf("probe verdict %s must carry a detail", got.Status)
		}
	default:
		t.Fatalf("probe produced unknown status %q (%s)", got.Status, got.Detail)
	}
}

func TestDoctorJSONShape(t *testing.T) {
	path := doctorTestStore(t)

	results, err := runDoctor(context.Background(), doctorOptions{Deployment: config.SQLite(path)})
	if err != nil {
		t.Fatalf("runDoctor: %v", err)
	}

	payload, err := json.Marshal(map[string]any{"status": doctorWorst(results), "checks": results})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	if !strings.Contains(string(payload), `"name":"db"`) {
		t.Errorf("json payload missing db check: %s", payload)
	}
}

func TestDoctorMarkOrphans(t *testing.T) {
	s, path, ctx := openDoctorStore(t)

	enq, err := s.Enqueue(ctx, task.New{Type: "sh"})
	if err != nil {
		t.Fatal(err)
	}

	if _, _, err := s.ClaimDue(ctx, "victim", time.Millisecond); err != nil {
		t.Fatal(err)
	}

	time.Sleep(5 * time.Millisecond) // lease dies

	results, err := runDoctor(ctx, doctorOptions{Deployment: config.SQLite(path), MarkOrphans: true})
	if err != nil {
		t.Fatalf("runDoctor: %v", err)
	}

	r := resultByName(results, "mark-orphans")
	if r.Status != checkOK || !strings.Contains(r.Detail, "1 stranded") {
		t.Errorf("mark-orphans = %s (%s), want ok with 1 stranded", r.Status, r.Detail)
	}

	// The fact is in the journal, exactly once.
	facts, err := s.Facts(ctx, 0, 0)
	if err != nil {
		t.Fatal(err)
	}

	count := 0

	for _, f := range facts {
		if f.TaskID == enq.ID.String() && f.Type == "task.orphaned" {
			count++
		}
	}

	if count != 1 {
		t.Fatalf("task.orphaned facts = %d, want 1", count)
	}
}

func TestDoctorWatermarkLiveness(t *testing.T) {
	s, err := sqlite.Open(filepath.Join(t.TempDir(), "q.db"))
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	defer func() { _ = s.Close() }()

	ctx := context.Background()

	// No cursors: the consumers never ran here — idle, not sick. Every
	// known journal consumer must appear (13-15 §e: the frozen sweepers
	// were invisible until the table named them).
	results := doctorWatermarkLiveness(ctx, s)
	for _, name := range []string{
		"review-sweeper", "status-sweeper", "dlqfix-sweeper",
		"prioritize-sweeper", "incident-policy",
	} {
		if r := resultByName(results, name); r.Status != checkOK {
			t.Errorf("%s = %s (%s), want ok", name, r.Status, r.Detail)
		}
	}

	// A cursor below the head is the "sweeper not running" signature.
	payload, err := json.Marshal(map[string]string{"cmd": "true"})
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}

	if _, err := s.Enqueue(ctx, task.New{Type: "sh", Project: "demo", Payload: payload}); err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	if err := s.SaveWatermark(ctx, status.ConsumerKey, 1); err != nil {
		t.Fatalf("save watermark: %v", err)
	}

	if err := s.SaveWatermark(ctx, dlqfix.ConsumerKey, 1); err != nil {
		t.Fatalf("save dlqfix watermark: %v", err)
	}

	if _, err := s.Enqueue(ctx, task.New{Type: "sh", Project: "demo", Payload: payload}); err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	results = doctorWatermarkLiveness(ctx, s)

	if r := resultByName(results, "status-sweeper"); r.Status != checkWarn {
		t.Errorf("status-sweeper = %s (%s), want warn (cursor lags the head)", r.Status, r.Detail)
	}

	if r := resultByName(results, "dlqfix-sweeper"); r.Status != checkWarn {
		t.Errorf("dlqfix-sweeper = %s (%s), want warn (cursor lags the head)", r.Status, r.Detail)
	}

	if r := resultByName(results, "review-sweeper"); r.Status != checkOK {
		t.Errorf("review-sweeper = %s (%s), want ok (never ran)", r.Status, r.Detail)
	}
}

// TestDoctorProjectionWorkerDeath pins the B9.3 surface: no marker is
// ok, a standing marker (a fold worker exhausted its restart budget;
// the death reads as lag 0 so the cursor checks cannot see it) is a
// WARN naming the restart remedy.
func TestDoctorProjectionWorkerDeath(t *testing.T) {
	t.Parallel()

	dbPath := filepath.Join(t.TempDir(), "q.db")

	results := doctorProjectionWorkerDeath(dbPath)
	if r := resultByName(results, "projection-worker"); r.Status != checkOK {
		t.Errorf("absent marker = %s (%s), want ok", r.Status, r.Detail)
	}

	stamp := readmodel.WorkerFailedMarker{
		Projection: readmodel.CursorConsumer,
		FailedAt:   time.Now().UTC().Add(-2 * time.Hour),
	}
	if err := readmodel.WriteWorkerFailedMarker(dbPath, stamp); err != nil {
		t.Fatalf("stage marker: %v", err)
	}

	results = doctorProjectionWorkerDeath(dbPath)

	r := resultByName(results, "projection-worker")
	if r.Status != checkWarn {
		t.Fatalf("standing marker = %s (%s), want warn", r.Status, r.Detail)
	}

	for _, want := range []string{"restart budget", "restart the serve/api host"} {
		if !strings.Contains(r.Detail, want) {
			t.Errorf("detail %q misses %q", r.Detail, want)
		}
	}
}

// TestDoctorStaleItems pins the B9.4 check: a pending task joined to an
// already-ticked TODO_LIST item is the zombie a pool would execute as
// done work; an open item alone stays ok; no projects dir skips the
// check entirely.
func TestDoctorStaleItems(t *testing.T) {
	t.Parallel()

	root := t.TempDir()

	if err := os.MkdirAll(filepath.Join(root, "demo"), 0o755); err != nil {
		t.Fatalf("mkdir demo: %v", err)
	}

	todo := filepath.Join(root, "demo", "TODO_LIST.md")
	if err := os.WriteFile(
		todo,
		[]byte("# Backlog\n\n- [x] Ship the widget\n- [ ] Polish the widget\n"),
		0o644,
	); err != nil {
		t.Fatalf("write todo: %v", err)
	}

	s, err := sqlite.Open(filepath.Join(t.TempDir(), "q.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	defer func() { _ = s.Close() }()

	ctx := context.Background()

	if got := doctorStaleItems(ctx, s, ""); got != nil {
		t.Fatalf("empty projects dir = %v, want no rows", got)
	}

	if r := resultByName(doctorStaleItems(ctx, s, root), "stale-items"); r.Status != checkOK {
		t.Errorf("open items only = %s (%s), want ok", r.Status, r.Detail)
	}

	key := harvest.ItemKey("demo", "Ship the widget")

	payload, err := json.Marshal(map[string]string{"dedup": key})
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}

	if _, err := s.Enqueue(ctx, task.New{Type: "agent", Project: "demo", Payload: payload}); err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	results := doctorStaleItems(ctx, s, root)

	r := resultByName(results, "stale-items")
	if r.Status != checkWarn {
		t.Fatalf("ticked zombie = %s (%s), want warn", r.Status, r.Detail)
	}

	if !strings.Contains(r.Detail, "prune-stale") {
		t.Errorf("detail %q misses the prune-stale remedy", r.Detail)
	}

	if len(r.Items) != 1 || !strings.Contains(r.Items[0], "ticked — Ship the widget") {
		t.Errorf("items = %v, want the ticked widget row", r.Items)
	}
}

// TestDoctorRepoCoverageOrphanAndCovered pins the PENDING-forever check:
// a project whose directory is missing under the projects root warns with
// its pending count; a covered project and an empty journal stay ok.
func TestDoctorRepoCoverageOrphanAndCovered(t *testing.T) {
	t.Parallel()

	root := t.TempDir()

	s, err := sqlite.Open(filepath.Join(t.TempDir(), "coverage.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = s.Close() }()

	ctx := context.Background()

	if err := os.MkdirAll(filepath.Join(root, "covered"), 0o755); err != nil {
		t.Fatalf("mkdir covered: %v", err)
	}

	for _, project := range []string{"covered", "ghosted"} {
		if _, err := s.Enqueue(ctx, task.New{
			Type:    "agent",
			Project: project,
			Payload: []byte(`{"repo":"` + project + `","prompt":"p"}`),
		}); err != nil {
			t.Fatalf("enqueue %s: %v", project, err)
		}
	}

	results := doctorRepoCoverage(ctx, s, root)
	got := resultByName(results, "repo-coverage")

	if got.Status != checkWarn {
		t.Fatalf("status = %q, want warn (ghosted project must surface)", got.Status)
	}

	if !strings.Contains(got.Detail, "ghosted") || !strings.Contains(got.Detail, "1 pending task(s)") {
		t.Fatalf("detail = %q, want ghosted project with pending count", got.Detail)
	}

	if strings.Contains(got.Detail, "covered (") {
		t.Fatalf("detail = %q: existing project must not be reported", got.Detail)
	}

	empty, err := sqlite.Open(filepath.Join(t.TempDir(), "empty.db"))
	if err != nil {
		t.Fatalf("open empty: %v", err)
	}
	defer func() { _ = empty.Close() }()

	ok := doctorRepoCoverage(ctx, empty, root)
	if got := resultByName(ok, "repo-coverage"); got.Status != checkOK {
		t.Fatalf("empty journal status = %q (%s), want ok", got.Status, got.Detail)
	}

	if got := doctorRepoCoverage(ctx, empty, ""); got != nil {
		t.Fatalf("empty projects dir must disable the check (nil), got %+v", got)
	}
}

func TestDoctorVerifyPinsFlagsStalePins(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	root := t.TempDir()

	for repo, gate := range map[string]string{
		"repo-current": "echo current-gate",
		"repo-same":    "echo same-gate",
		"repo-gone":    "", // no .tq-verify; a go.mod below makes auto-detect own the gate
	} {
		if err := os.MkdirAll(filepath.Join(root, repo), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", repo, err)
		}

		if gate != "" {
			if err := os.WriteFile(filepath.Join(root, repo, ".tq-verify"), []byte(gate+"\n"), 0o600); err != nil {
				t.Fatalf("write .tq-verify in %s: %v", repo, err)
			}
		}
	}

	if err := os.WriteFile(filepath.Join(root, "repo-gone", "go.mod"), []byte("module gone\n"), 0o600); err != nil {
		t.Fatalf("write go.mod: %v", err)
	}

	s, err := sqlite.Open(filepath.Join(t.TempDir(), "pins.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = s.Close() }()

	enqueued := map[string]task.Task{}

	for name, tc := range map[string]struct {
		typ, payload string
	}{
		"staleOverride": {"agent", `{"repo":"repo-current","verify":"echo old-gate"}`},
		"staleFires":    {"agent", `{"repo":"repo-gone","verify":"echo pre-split-gate"}`},
		"current":       {"agent", `{"repo":"repo-same","verify":"echo same-gate"}`},
		"unpinned":      {"agent", `{"repo":"repo-same","prompt":"p"}`},
		"review":        {"review", `{"repo":"repo-same"}`},
	} {
		tt, err := s.Enqueue(ctx, task.New{Type: tc.typ, Payload: []byte(tc.payload)})
		if err != nil {
			t.Fatalf("enqueue %s: %v", name, err)
		}

		enqueued[name] = tt
	}

	got := resultByName(doctorVerifyPins(ctx, s, root), "verify-pins")

	if got.Status != checkWarn {
		t.Fatalf("status = %q (%s), want warn (two stale pins must surface)", got.Status, got.Detail)
	}

	for _, id := range []task.ID{enqueued["staleOverride"].ID, enqueued["staleFires"].ID} {
		if !strings.Contains(got.Detail, string(id)) {
			t.Errorf("detail must name stale task %s: %s", id, got.Detail)
		}
	}

	if strings.Contains(got.Detail, string(enqueued["current"].ID)) {
		t.Errorf("current pin %s must not be reported: %s", enqueued["current"].ID, got.Detail)
	}

	if !strings.Contains(got.Detail, "--reresolve-verify") {
		t.Errorf("detail must point at the reresolve remedy: %s", got.Detail)
	}

	if !strings.Contains(got.Detail, "STALE PIN WILL FIRE") || !strings.Contains(got.Detail, "overrides it") {
		t.Errorf("detail must separate the firing class from the overridden class: %s", got.Detail)
	}

	// With only current + unpinned tasks in the store, the check flips to
	// ok and counts just the pinned ones.
	fresh, err := sqlite.Open(filepath.Join(t.TempDir(), "fresh.db"))
	if err != nil {
		t.Fatalf("open fresh: %v", err)
	}
	defer func() { _ = fresh.Close() }()

	for _, payload := range []string{`{"repo":"repo-same","verify":"echo same-gate"}`, `{"repo":"repo-same","prompt":"p"}`} {
		if _, err := fresh.Enqueue(ctx, task.New{Type: "agent", Payload: []byte(payload)}); err != nil {
			t.Fatalf("enqueue fresh: %v", err)
		}
	}

	ok := resultByName(doctorVerifyPins(ctx, fresh, root), "verify-pins")

	if ok.Status != checkOK {
		t.Fatalf("fresh status = %q (%s), want ok", ok.Status, ok.Detail)
	}

	if !strings.Contains(ok.Detail, "1 pending agent task(s) pin a verify command") {
		t.Errorf("fresh detail must count only pinned tasks: %s", ok.Detail)
	}
}

// TestDoctorVerifyPinsFlagsKnownStalePatterns pins the f46-audit-as-gate
// dimension (09-39 §e3): a pending agent task whose pin matches a known-
// stale minted form warns on CONTENT alone — no repo directory required —
// while the current mint stays clean.
func TestDoctorVerifyPinsFlagsKnownStalePatterns(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	s, err := sqlite.Open(filepath.Join(t.TempDir(), "stale-patterns.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = s.Close() }()

	enqueued := map[string]task.Task{}

	for name, tc := range map[string]struct {
		typ, payload string
	}{
		"rootOnly":      {"agent", `{"repo":"no-such-repo","verify":"go build ./... && go test ./... -count=1"}`},
		"unscopedGofmt": {"agent", `{"repo":"no-such-repo","verify":"export GOEXPERIMENT=jsonv2; go build ./... && go test ./... -count=1 && test -z \"$(gofmt -l .)\""}`},
		"current":       {"agent", `{"repo":"no-such-repo","verify":"export GOEXPERIMENT=jsonv2; go build ./... && go test ./... -count=1 && test -z \"$(gofmt -l . | git check-ignore --stdin -v --non-matching | grep '^::')\" && for f in $(find . -mindepth 2 -name go.mod -not -path '*/vendor/*'); do (cd \"${f%/*}\" && go build ./... && go test ./... -count=1) || exit 1; done"}`},
	} {
		tt, err := s.Enqueue(ctx, task.New{Type: tc.typ, Payload: []byte(tc.payload)})
		if err != nil {
			t.Fatalf("enqueue %s: %v", name, err)
		}

		enqueued[name] = tt
	}

	// projectsDir "" — the repos do not exist, proving the pattern check is
	// repo-independent.
	got := resultByName(doctorVerifyPins(ctx, s, ""), "verify-pins")

	if got.Status != checkWarn {
		t.Fatalf("status = %q (%s), want warn (known-stale pin must surface)", got.Status, got.Detail)
	}

	if !strings.Contains(got.Detail, string(enqueued["rootOnly"].ID)) {
		t.Errorf("detail must name the stale-pattern task %s: %s", enqueued["rootOnly"].ID, got.Detail)
	}

	if !strings.Contains(got.Detail, string(enqueued["unscopedGofmt"].ID)) {
		t.Errorf("detail must name the unscoped-gofmt task %s: %s", enqueued["unscopedGofmt"].ID, got.Detail)
	}

	for _, want := range []string{"known-stale verify pin", "root-module-only gate", "unscoped gofmt stage"} {
		if !strings.Contains(got.Detail, want) {
			t.Errorf("detail must carry %q: %s", want, got.Detail)
		}
	}

	if strings.Contains(got.Detail, string(enqueued["current"].ID)) {
		t.Errorf("current-mint pin %s must not be reported: %s", enqueued["current"].ID, got.Detail)
	}
}

// TestDoctorOpenSessions pins the stale-open-session visibility check
// (03-28 §f9): a session that began and never closed surfaces as a WARN
// naming the session and pointing at the explicit close path, while a
// clean store is ok. The check is observation-only — its detail must
// carry the never-auto-close disclaimer.
func TestDoctorOpenSessions(t *testing.T) {
	s, path, ctx := openDoctorStore(t)

	// Bare store: no open sessions, check is ok.
	results, err := runDoctor(ctx, doctorOptions{Deployment: config.SQLite(path)})
	if err != nil {
		t.Fatalf("runDoctor: %v", err)
	}

	if r := resultByName(results, "open-sessions"); r.Status != checkOK {
		t.Errorf("bare store open-sessions = %s (%s), want ok", r.Status, r.Detail)
	}

	if err := session.Begin(ctx, s, "sess-abc", "/tmp/repo", "repo"); err != nil {
		t.Fatalf("session begin: %v", err)
	}

	results, err = runDoctor(ctx, doctorOptions{Deployment: config.SQLite(path)})
	if err != nil {
		t.Fatalf("runDoctor: %v", err)
	}

	r := resultByName(results, "open-sessions")

	if r.Status != checkWarn {
		t.Errorf("open-sessions = %s (%s), want warn", r.Status, r.Detail)
	}

	if !strings.Contains(r.Detail, "sess-abc") {
		t.Errorf("detail must name the open session: %s", r.Detail)
	}

	if !strings.Contains(r.Detail, "never auto-closes") {
		t.Errorf("detail must carry the never-auto-close disclaimer: %s", r.Detail)
	}

	if err := s.AppendFact(ctx, journal.Fact{TaskID: "session:sess-abc", Type: journal.SessionClosed}); err != nil {
		t.Fatalf("append closed fact: %v", err)
	}

	results, err = runDoctor(ctx, doctorOptions{Deployment: config.SQLite(path)})
	if err != nil {
		t.Fatalf("runDoctor: %v", err)
	}

	if r := resultByName(results, "open-sessions"); r.Status != checkOK {
		t.Errorf("post-close open-sessions = %s (%s), want ok", r.Status, r.Detail)
	}
}

func TestParseCrushVersion(t *testing.T) {
	t.Parallel()

	cases := []struct {
		out  string
		want string
		ok   bool
	}{
		{"crush version v0.96.1", "0.96.1", true},
		{"crush version 0.94.1", "0.94.1", true},
		{"v1.2", "1.2", true},
		{"", "", false},
		{"crush version dev", "", false},
		{"no version here", "", false},
	}

	for _, tc := range cases {
		got, ok := parseCrushVersion(tc.out)
		if ok != tc.ok || got != tc.want {
			t.Errorf("parseCrushVersion(%q) = %q,%v want %q,%v", tc.out, got, ok, tc.want, tc.ok)
		}
	}
}

func TestCompareCrushVersions(t *testing.T) {
	t.Parallel()

	cases := []struct {
		a, b string
		want int
	}{
		{"0.96.1", "0.94.1", 1},
		{"0.94.1", "0.94.1", 0},
		{"0.94.0", "0.94.1", -1},
		{"0.95", "0.94.9", 1},
		{"1", "0.99.99", 1},
	}

	for _, tc := range cases {
		if got := compareCrushVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("compareCrushVersions(%s, %s) = %d want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestDoctorCrushVersionCheck(t *testing.T) {
	t.Parallel()

	orig := doctorProbeCrushVersion

	t.Cleanup(func() { doctorProbeCrushVersion = orig })

	cases := []struct {
		name       string
		out        string
		err        error
		wantStatus string
		wantIn     []string
	}{
		{
			"at proven pin", "crush version v" + doctorCrushProvenVersion, nil,
			checkOK,
			[]string{doctorCrushProvenVersion},
		},
		{
			"above floor but off the proven pin", "crush version v0.96.1", nil,
			checkWarn,
			[]string{"0.96.1", doctorCrushProvenVersion, "crush-server-route.sh"},
		},
		{
			"below floor", "crush version v0.92.0", nil,
			checkWarn,
			[]string{"below the 0.94.1 floor"},
		},
		{
			"unparseable", "something odd", nil,
			checkWarn,
			[]string{"unparseable"},
		},
		{
			"probe fails", "", context.DeadlineExceeded,
			checkWarn,
			[]string{"version floor check skipped"},
		},
	}

	for _, tc := range cases {
		doctorProbeCrushVersion = func(context.Context, string) (string, error) {
			return tc.out, tc.err
		}

		got := doctorCrushVersionCheck(context.Background(), "crush")
		if got.Status != tc.wantStatus {
			t.Errorf("%s: status = %s want %s (detail %q)", tc.name, got.Status, tc.wantStatus, got.Detail)
		}

		for _, want := range tc.wantIn {
			if !strings.Contains(got.Detail, want) {
				t.Errorf("%s: detail %q missing %q", tc.name, got.Detail, want)
			}
		}
	}
}

func TestDoctorCrushManagedBlockPin(t *testing.T) {
	t.Parallel()

	writeCrushrc := func(t *testing.T, content string) string {
		t.Helper()

		path := filepath.Join(t.TempDir(), ".crushrc")
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write .crushrc: %v", err)
		}

		return path
	}

	cases := []struct {
		name       string
		content    string
		wantStatus string
		wantIn     []string
	}{
		{
			"max pinned",
			"# >>> tq bootstrap (managed) >>>\nmodel large zai/glm-5.3-flash --reasoning-effort max\n# <<< tq bootstrap (managed) <<<\n",
			checkOK,
			[]string{"--reasoning-effort max"},
		},
		{
			"legacy xhigh pin",
			"# >>> tq bootstrap (managed) >>>\nmodel large zai/glm-5.3-flash --reasoning-effort xhigh\n# <<< tq bootstrap (managed) <<<\n",
			checkWarn,
			[]string{"--reasoning-effort xhigh", "the pool wants max"},
		},
		{
			"wrong effort",
			"# >>> tq bootstrap (managed) >>>\nmodel large zai/glm-5.3-flash --reasoning-effort high\n# <<< tq bootstrap (managed) <<<\n",
			checkWarn,
			[]string{"--reasoning-effort high"},
		},
		{
			"no effort pin",
			"# >>> tq bootstrap (managed) >>>\npermissions allow view\n# <<< tq bootstrap (managed) <<<\n",
			checkWarn,
			[]string{"pins no --reasoning-effort"},
		},
		{
			"no managed block",
			"model large zai/glm-5.3-flash --reasoning-effort xhigh\n",
			checkWarn,
			[]string{"no tq managed block"},
		},
		{
			"deliberate outside-block max pin (the SystemNix --think shape)",
			"model large zai/glm-5.4 --think --reasoning-effort max\n# >>> tq bootstrap (managed) >>>\npermissions allow view\n# <<< tq bootstrap (managed) <<<\n",
			checkOK,
			[]string{"effective pin --reasoning-effort max", "outside the managed block"},
		},
		{
			"outside-block xhigh is still drift",
			"model large zai/glm-5.3-flash --think --reasoning-effort xhigh\n# >>> tq bootstrap (managed) >>>\npermissions allow view\n# <<< tq bootstrap (managed) <<<\n",
			checkWarn,
			[]string{"outside the managed block", "--reasoning-effort xhigh", "the pool wants max"},
		},
		{
			"stale file-last xhigh overrides the block's max pin",
			"# >>> tq bootstrap (managed) >>>\nmodel large zai/glm-5.3-flash --reasoning-effort max\n# <<< tq bootstrap (managed) <<<\nmodel large zai/glm-5.4 --reasoning-effort xhigh\n",
			checkWarn,
			[]string{"after the managed block", "--reasoning-effort xhigh", "the pool wants max", "re-emit the line with max"},
		},
		{
			"file-last max below the block keeps the pin ok",
			"# >>> tq bootstrap (managed) >>>\nmodel large zai/glm-5.3-flash --reasoning-effort max\n# <<< tq bootstrap (managed) <<<\nmodel large zai/glm-5.4 --reasoning-effort max\n",
			checkOK,
			[]string{"managed block pins --reasoning-effort max"},
		},
	}

	for _, tc := range cases {
		got := doctorCrushManagedBlock("demo", writeCrushrc(t, tc.content))
		if got.Status != tc.wantStatus {
			t.Errorf("%s: status = %s want %s (detail %q)", tc.name, got.Status, tc.wantStatus, got.Detail)
		}

		for _, want := range tc.wantIn {
			if !strings.Contains(got.Detail, want) {
				t.Errorf("%s: detail %q missing %q", tc.name, got.Detail, want)
			}
		}
	}
}

// TestDoctorEnvironmentIncludesCrushVersionCheck pins the wiring: the
// environment sweep reports a crush-version result when the agent binary
// is found (stubbed probe — the real binary is covered by the live smoke).
func TestDoctorEnvironmentIncludesCrushVersionCheck(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	self, err := filepath.Abs(os.Args[0])
	if err != nil {
		t.Fatalf("abs test binary: %v", err)
	}

	orig := doctorProbeCrushVersion

	t.Cleanup(func() { doctorProbeCrushVersion = orig })

	doctorProbeCrushVersion = func(_ context.Context, bin string) (string, error) {
		return "crush version v" + doctorCrushProvenVersion + " (" + bin + ")", nil
	}

	results := doctorEnvironment(context.Background(), doctorOptions{
		Deployment: config.SQLite(doctorTestStore(t)),
		AgentBin:   self,
	})

	r := resultByName(results, "crush-version")
	if r.Status != checkOK || !strings.Contains(r.Detail, doctorCrushProvenVersion) {
		t.Errorf("crush-version check = %+v, want ok naming the stubbed proven-pin version", r)
	}
}

// fakeBinDir makes name an executable stub in a fresh temp dir and
// returns the dir (usable as a PATH entry) — nix checkPhase safe.
func fakeBinDir(t *testing.T, names ...string) string {
	t.Helper()

	dir := t.TempDir()
	for _, name := range names {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	return dir
}

func TestParseSystemdUnitEnv(t *testing.T) {
	t.Parallel()

	envFile := filepath.Join(t.TempDir(), "pool.env")
	if err := os.WriteFile(
		envFile,
		[]byte("# comment\nGOEXPERIMENT=\"jsonv2\"\n; also comment\nTQ_DB=/mnt/pool/tq.db\n"),
		0o600,
	); err != nil {
		t.Fatalf("write env file: %v", err)
	}

	unit := "[Service]\n" +
		"Environment=PATH=/run/current-system/sw/bin\n" +
		"Environment=\"A=B C\" 'D=E' X=Y\n" +
		"Environment=A2=B2\n" +
		"EnvironmentFile=" + envFile + "\n" +
		"EnvironmentFile=-/nonexistent/optional.env\n"

	env, err := parseSystemdUnitEnv("tq-agent-pool.service", unit)
	if err != nil {
		t.Fatalf("parseSystemdUnitEnv: %v", err)
	}

	want := map[string]string{
		"PATH":         "/run/current-system/sw/bin",
		"A":            "B C",
		"D":            "E",
		"X":            "Y",
		"A2":           "B2",
		"GOEXPERIMENT": "jsonv2",
		"TQ_DB":        "/mnt/pool/tq.db",
	}
	for k, v := range want {
		if env[k] != v {
			t.Errorf("env[%q] = %q, want %q", k, env[k], v)
		}
	}
}

func TestParseSystemdUnitEnvRequiredFileMissing(t *testing.T) {
	t.Parallel()

	_, err := parseSystemdUnitEnv("u.service", "EnvironmentFile=/nonexistent/required.env\n")
	if err == nil || !strings.Contains(err.Error(), "required.env") {
		t.Errorf("err = %v, want failure naming required.env", err)
	}
}

func TestDoctorServiceContext(t *testing.T) {
	binDir := fakeBinDir(t, "crush", "go")

	orig := doctorReadServiceUnit

	t.Cleanup(func() { doctorReadServiceUnit = orig })

	var gotUnit string

	doctorReadServiceUnit = func(_ context.Context, unit string) (string, error) {
		gotUnit = unit

		return "Environment=PATH=" + binDir + "\nEnvironment=GOEXPERIMENT=jsonv2\n", nil
	}

	results := doctorServiceContext(context.Background(), doctorOptions{ServiceUnit: "tq-agent-pool"})

	if gotUnit != "tq-agent-pool.service" {
		t.Errorf("unit resolved to %q, want tq-agent-pool.service", gotUnit)
	}

	if r := resultByName(results, "svc:crush"); r.Status != checkOK {
		t.Errorf("svc:crush = %+v, want ok (stub on unit PATH)", r)
	}

	if r := resultByName(results, "svc:go"); r.Status != checkOK {
		t.Errorf("svc:go = %+v, want ok", r)
	}

	if r := resultByName(results, "svc:git"); r.Status != checkWarn {
		t.Errorf("svc:git = %+v, want warn (not on the unit PATH)", r)
	}

	if r := resultByName(results, "svc:goexp"); r.Status != checkOK {
		t.Errorf("svc:goexp = %+v, want ok", r)
	}
}

func TestDoctorServiceContextEnvLie(t *testing.T) {
	orig := doctorReadServiceUnit

	t.Cleanup(func() { doctorReadServiceUnit = orig })

	doctorReadServiceUnit = func(_ context.Context, unit string) (string, error) {
		return "Environment=PATH=/usr/bin:/bin\n", nil
	}

	results := doctorServiceContext(context.Background(), doctorOptions{ServiceUnit: "u.service"})

	if r := resultByName(results, "svc:goexp"); r.Status != checkWarn || !strings.Contains(r.Detail, "jsonv2") {
		t.Errorf("svc:goexp = %+v, want warn naming jsonv2", r)
	}

	if r := resultByName(results, "svc-unit"); r.Status != checkOK {
		t.Errorf("svc-unit = %+v, want ok", r)
	}
}

func TestDoctorServiceContextUnreadableUnit(t *testing.T) {
	orig := doctorReadServiceUnit

	t.Cleanup(func() { doctorReadServiceUnit = orig })

	doctorReadServiceUnit = func(_ context.Context, unit string) (string, error) {
		return "", errors.New("exit status 1")
	}

	results := doctorServiceContext(context.Background(), doctorOptions{ServiceUnit: "nope"})

	if r := resultByName(results, "svc-unit"); r.Status != checkWarn {
		t.Errorf("svc-unit = %+v, want warn", r)
	}
}

func TestLookupOnPath(t *testing.T) {
	t.Parallel()

	binDir := fakeBinDir(t, "tool")

	if got := lookupOnPath("/nonexistent:"+binDir+":", "tool"); got == "" {
		t.Error("lookupOnPath missed an existing executable")
	}

	if got := lookupOnPath(binDir, "absent"); got != "" {
		t.Errorf("lookupOnPath(absent) = %q, want empty", got)
	}
}

// TestDoctorVerifyPinsMergesVerdicts pins the verdict merge (row: the
// known-stale pattern verdict must not suppress the repo-ladder check):
// a pin that is BOTH pattern-stale AND overridden by the repo's current
// .tq-verify reports the repo verdict FIRST with the pattern reasons
// folded in, so neither half of the signal is lost.
func TestDoctorVerifyPinsMergesVerdicts(t *testing.T) {
	ctx := context.Background()

	repoDir := t.TempDir()
	if err := os.WriteFile(
		filepath.Join(repoDir, ".tq-verify"),
		[]byte("export GOEXPERIMENT=jsonv2; go build ./... && go test ./... -count=1\n"),
		0o600,
	); err != nil {
		t.Fatalf("write .tq-verify: %v", err)
	}

	s, err := sqlite.Open(filepath.Join(t.TempDir(), "merge-verdicts.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = s.Close() }()

	payload := fmt.Sprintf(`{"repo":%q,"verify":"go build ./... && go test ./... -count=1"}`, repoDir)
	if _, err := s.Enqueue(ctx, task.New{Type: "agent", Payload: []byte(payload)}); err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	got := resultByName(doctorVerifyPins(ctx, s, filepath.Dir(repoDir)), "verify-pins")

	if got.Status != checkWarn {
		t.Fatalf("status = %q (%s), want warn", got.Status, got.Detail)
	}

	if !strings.Contains(got.Detail, "currently overrides") {
		t.Errorf("detail must carry the repo verdict first: %s", got.Detail)
	}

	if !strings.Contains(got.Detail, "known-stale verify pin") {
		t.Errorf("detail must fold in the pattern reasons: %s", got.Detail)
	}

	if len(got.Items) < 2 {
		t.Errorf("items must carry the summary + the per-task row, got %v", got.Items)
	}
}

// TestDoctorDLQRepair pins the M12 guard: dead letters with zero autopsies
// ever minted warn (the P3 silence class — the repair loop is off), the
// first autopsy silences it, and a healthy store stays ok. The minting
// behavior itself (dlq-fix on means autopsies appear, exactly one per dead
// agent task, never for non-agent deaths) is pinned by the dlqfix sweep
// suite (TestSweeperMintsOneAutopsyPerDeadAgentTask and siblings).
func TestDoctorDLQRepair(t *testing.T) {
	ctx := context.Background()

	path := filepath.Join(t.TempDir(), "dlq-repair.db")

	s, err := sqlite.Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = s.Close() }()

	if r := doctorDLQRepair(ctx, s); r.Status != checkOK {
		t.Errorf("healthy store = %s (%s), want ok", r.Status, r.Detail)
	}

	dead, err := s.Enqueue(ctx, task.New{Type: "agent", Project: "demo", MaxAttempts: 1})
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	_, claim, err := s.ClaimDue(ctx, "w1", time.Minute)
	if err != nil {
		t.Fatalf("claim: %v", err)
	}

	if err := s.Fail(ctx, dead.ID, claim, "verify failed", 0, nil); err != nil {
		t.Fatalf("fail: %v", err)
	}

	r := doctorDLQRepair(ctx, s)
	if r.Status != checkWarn {
		t.Fatalf("landfill without autopsies = %s (%s), want warn", r.Status, r.Detail)
	}

	if !strings.Contains(r.Detail, "--dlq-fix") {
		t.Errorf("warn detail should name the flag: %s", r.Detail)
	}

	if _, err := s.Enqueue(ctx, task.New{Type: executor.TaskTypeDLQFix, Project: "demo"}); err != nil {
		t.Fatalf("enqueue autopsy: %v", err)
	}

	if r := doctorDLQRepair(ctx, s); r.Status != checkOK {
		t.Errorf("store with an autopsy = %s (%s), want ok", r.Status, r.Detail)
	}
}

func TestDoctorWorktreeOrphans(t *testing.T) {
	t.Parallel()

	s, err := sqlite.Open(filepath.Join(t.TempDir(), "q.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	defer func() { _ = s.Close() }()

	ctx := context.Background()

	if got := doctorWorktreeOrphans(ctx, s, ""); got != nil {
		t.Fatalf("empty projects dir = %v, want no rows", got)
	}

	root := t.TempDir()

	dead := filepath.Join(root, ".tq-worktrees", "demo", "dead")
	if err := os.MkdirAll(dead, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	r := resultByName(doctorWorktreeOrphans(ctx, s, root), "worktree-orphans")
	if r.Status != checkWarn {
		t.Fatalf("orphan remnant = %s (%s), want warn", r.Status, r.Detail)
	}

	if len(r.Items) != 1 || !strings.Contains(r.Items[0], "tq/dead") {
		t.Fatalf("items = %v, want the tq/dead branch named", r.Items)
	}
}

// TestDoctorParkedNamesExhaustedProvider pins the parked-surface provider
// tag on the doctor surface (2026-10-15 01-15 §f4): when the parked set's
// requeue evidence carries a provider, the parked check names it —
// "parked by zai — WAITING, not broken".
func TestDoctorParkedNamesExhaustedProvider(t *testing.T) {
	s, _, ctx := openDoctorStore(t)

	park := func(provider string) {
		t.Helper()

		tk, err := s.Enqueue(ctx, task.New{Type: "agent"})
		if err != nil {
			t.Fatalf("enqueue: %v", err)
		}

		_, claim, err := s.ClaimDue(ctx, "w1", time.Minute)
		if err != nil {
			t.Fatalf("claim: %v", err)
		}

		if err := s.Requeue(ctx, tk.ID, claim, "rate limited", time.Hour, false, "rate-limit", provider); err != nil {
			t.Fatalf("requeue: %v", err)
		}
	}

	park("zai")

	r := doctorParked(ctx, s)
	if r.Status != checkWarn {
		t.Errorf("parked = %s, want warn", r.Status)
	}

	if want := "parked by zai — WAITING, not broken"; !strings.Contains(r.Detail, want) {
		t.Fatalf("detail = %q, want it to contain %q", r.Detail, want)
	}

	park("openai")

	if r := doctorParked(ctx, s); !strings.Contains(r.Detail, "parked by openai, zai — WAITING") {
		t.Fatalf("detail = %q, want both providers sorted", r.Detail)
	}
}

// TestCappedProviderList pins the one-line cap on the doctor parked check's
// provider list: up to three providers name inline, a pathological set
// collapses the remainder into "+N more" (2026-10-27 07-28 closeout §f20).
func TestCappedProviderList(t *testing.T) {
	if got := cappedProviderList(map[string]bool{"zai": true}); got != "zai" {
		t.Fatalf("single = %q, want zai", got)
	}

	if got := cappedProviderList(
		map[string]bool{"zai": true, "openai": true, "anthropic": true, "gemini": true},
	); got != "anthropic, gemini, openai +1 more" {
		t.Fatalf("four = %q, want three named + 1 more", got)
	}

	many := map[string]bool{}

	for i := range 7 {
		many[fmt.Sprintf("p%d", i)] = true
	}

	got := cappedProviderList(many)

	if want := "p0, p1, p2 +4 more"; got != want {
		t.Fatalf("seven = %q, want %q", got, want)
	}
}
