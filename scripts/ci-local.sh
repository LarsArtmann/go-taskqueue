#!/usr/bin/env bash
# Local replicant of the full CI pipeline (.github/workflows/ci.yml) — the
# pre-push gate. Same steps, same order, same flags as CI, plus the nix job
# on a fully tracked tree. A green run here on the tree you are about to
# push is the contract: the 2026-09-07 red-master incident happened because
# nix was checked on a different tree than the one pushed and pushes went
# out unverified. Run it right before `git push`.
set -euo pipefail
cd "$(dirname "$0")/.."

# Receipt parity (row 1730): the full battery's output tees to a dated
# /var/tmp receipt (the root-gate TQ_ROOT_GATE_RECEIPT pattern) so
# scrollback-citation gaps never apply to this gate. Rotation keeps the
# newest TQ_CI_LOCAL_KEEP_RECEIPTS (default 20); override
# TQ_CI_LOCAL_RECEIPT for tests.
. scripts/lib/receipt.sh
ci_local_receipt="${TQ_CI_LOCAL_RECEIPT:-/var/tmp/tq-ci-local-$(date +%Y-%m-%d_%H-%M).log}"
receipt_rotate "$ci_local_receipt" "${TQ_CI_LOCAL_KEEP_RECEIPTS:-20}" "$(dirname "$ci_local_receipt")"/tq-ci-local-*.log
exec > >(tee "$ci_local_receipt") 2>&1
echo "ci-local receipt: $ci_local_receipt"

# Receipt-rotation self-test (fleet convention: countable gates pinned)
bash scripts/lib/receipt.sh --self-test

# encoding/json/v2 needs GOEXPERIMENT=jsonv2 on go 1.26 — do NOT rely on
# ~/.config/go/env (a fresh machine, a service env or a read-only store
# symlink can drop it; that exact dependence made CI red while local was
# green, 2026-09-11). One export covers every step below, incl. the
# sub-module loops which inherit the environment.
export GOEXPERIMENT=jsonv2

# go.mod declares a toolchain floor while this host's shell may pin
# GOTOOLCHAIN=local on an older binary — without a pin every go step dies
# with "go.mod requires go >= <floor>" outside the flake devShell (same
# failure class as the GOEXPERIMENT export above, hit 2026-09-22). The
# pin comes from ONE source: check-toolchain-pins --print-floor reads the
# shared go.mod floor — the exact value the gate proves equals the
# setup-go pins CI runs — so local govulncheck and every other step see
# the same advisories the pinned CI runner sees (2026-10-25: a bare auto
# left local govulncheck on the host toolchain and hid the post-fix
# truth until a manual GOTOOLCHAIN=go1.27.3). Falls back to auto if the
# floor cannot be read, or is minor-form (`go 1.27`, the fleet directive
# form since 2026-11-24): a toolchain name needs a patch version, and
# `go1.27` is refused ("a language version but not a toolchain version"),
# which left every `go env` below empty and the GOROOT probe reading the
# refusal as a half-extracted toolchain.
ci_local_floor="$(./scripts/check-toolchain-pins.sh --print-floor 2>/dev/null || true)"
if [[ "$ci_local_floor" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
	export GOTOOLCHAIN="go$ci_local_floor"
	echo "GOTOOLCHAIN pinned to go$ci_local_floor (go.mod floor == setup-go pin, one source)"
else
	echo "check-toolchain-pins --print-floor gave '${ci_local_floor:-nothing}' (a toolchain name needs major.minor.patch); falling back to GOTOOLCHAIN=auto" >&2
	export GOTOOLCHAIN=auto
fi

# Pool-session env scrub (TODO row 333): agent-session shells inherit the
# pool runAgent environment. A gate child that reads $TQ_QUESTION_FILE
# (the executor's question-channel probe), $TQ_DB (the PRODUCTION journal
# path) or any other TQ_* channel var sees pool state instead of the clean
# env CI runners have, and the transient-retry wrapper then mislabels the
# failure "concurrent edit in flight" — every agent-run window re-paid the
# diagnosis (2026-09-27 05-34 §c burn). Scrub the known TQ_* channels up
# front so this replicant sees exactly what CI sees; unsetting inside this
# process propagates to every child gate, and smokes that need a journal
# export their own scratch TQ_DB.
for tq_env in TQ_QUESTION_FILE TQ_RESULT_FILE TQ_DB TQ_REDACT TQ_LOG_DIR TQ_PAP_API_KEY TQ_PAP_URL; do
	unset "$tq_env"
done

step() { printf '\n== %s\n' "$*"; }

# Step zero (row 448): a store-symlinked GOCACHE or a half-extracted
# toolchain masquerades as stdlib breakage and burned three windows
# (2026-10-03 00-08/00-25 §b). Fail HERE as an environment error instead.
step "host env probe (GOCACHE/GOROOT sanity)"
echo "disk: $(df -h / | awk 'NR==2{print $4" free on "$6}')"
# Sixth report e4 (row 1739): four battery runs died into a full tmpfs
# before any guard existed. Refuse up front when /tmp is under a floor
# (the build cache and scratch fixtures all land there). Overridable for
# testing via TQ_TMP_FREE_KB; floor default 2 GiB.
tmp_free_kb="${TQ_TMP_FREE_KB:-$(df -k /tmp | awk 'NR==2{print $4}')}"
tmp_floor_kb="${TQ_TMP_FLOOR_KB:-$((2 * 1024 * 1024))}"
if [ "$tmp_free_kb" -lt "$tmp_floor_kb" ]; then
	echo "FAIL: /tmp has only $((tmp_free_kb / 1024)) MiB free (floor $((tmp_floor_kb / 1024)) MiB) — the ENOSPC wall class. Free space or export TQ_TMP_FLOOR_KB." >&2
	exit 1
fi
echo "GOCACHE=$(go env GOCACHE)"
echo "GOROOT=$(go env GOROOT)"
case "$(go env GOCACHE)" in
/nix/store/*)
	echo "FAIL: GOCACHE points into /nix/store (host symlink ENOSPCs) — export GOCACHE=/tmp/go-build-cache (AGENTS.md: host GOCACHE/GOROOT hazards)." >&2
	exit 1
	;;
esac
if [ ! -d "$(go env GOROOT)/src/unsafe" ]; then
	echo "FAIL: $(go env GOROOT)/src/unsafe missing — half-extracted toolchain (chmod -R u+w + trash the cached toolchain, or GOTOOLCHAIN=local)." >&2
	exit 1
fi

# 15-39 report f9/e2: a concurrent session's mid-edit state transiently breaks
# the tree-reading Go gates (the `undefined: atomic` class) and kills
# 10-minute runs with a confusing red. On failure, poll (sleep 45s, retry) up
# to 3 times before giving up; a gate still red after that fails with explicit
# context instead of looking like a real regression. Deliberately NOT wrapped:
# the nix steps (they measure the staged tree — a foreign break there is about
# to be pushed and must fail) and the smokes (each owns its own cleanup;
# extending the wrapper there is a deliberate follow-up, not drive-by). The
# env defaults exist so the loop can be exercised without sleeping.
TRANSIENT_POLL_SECS="${TRANSIENT_POLL_SECS:-45}"
TRANSIENT_MAX_POLLS="${TRANSIENT_MAX_POLLS:-3}"

with_transient_retry() {
	local label="$1"
	shift
	local polls=0
	while ! "$@"; do
		polls=$((polls + 1))
		if [ "$polls" -gt "$TRANSIENT_MAX_POLLS" ]; then
			echo "FAIL: $label still failing after $TRANSIENT_MAX_POLLS retry polls (${TRANSIENT_POLL_SECS}s apart)."
			echo "If the errors above are in files you did not edit, a concurrent edit was likely in flight — let it land (or re-run this gate on a quiet tree) before judging the work."
			return 1
		fi
		echo "WARN: $label failed — possible concurrent edit in flight; retry poll $polls/$TRANSIENT_MAX_POLLS in ${TRANSIENT_POLL_SECS}s"
		sleep "$TRANSIENT_POLL_SECS"
	done
	if [ "$polls" -gt 0 ]; then
		echo "OK: $label healed on retry poll $polls."
	fi
}

# Deliberately NOT wrapped: check-ci measures LANDED GitHub Actions state via
# gh — a red remote run does not heal on a 45s poll (01-46 report f6).
step "master CI state (check-ci; CI_CHECK=off to bypass)"
CHECK_CI_SELF_TEST=1 ./scripts/check-ci.sh
./scripts/check-ci.sh

# Pin the retry helper BEFORE any gate rides on it (01-46 report f2): the
# self-test exercises the shipped bytes of with_transient_retry, so an edit
# that breaks the poll counter, the context message or argument forwarding
# fails here instead of mid-run.
step "transient-retry self-test (with_transient_retry behavior pin)"
./scripts/check-transient-retry.sh

# Pin the shared verify wrapper the same way (row 132): the root-gate lib
# extraction and the byte-parity between scripts/verify.sh's battery and the
# shipped `.tq-verify` fail here, not at the next agent gate death.
step "verify-wrapper self-test (flake-retry semantics + .tq-verify parity pin)"
./scripts/check-verify.sh

# Pin the Task-Queue-ID commit-msg hook the same way (row 112): the installer
# heredoc is the shipped artifact; placement/count/format semantics fail here,
# not at the next real commit.
step "commit-msg hook self-test (Task-Queue-ID trailer placement pin)"
./scripts/check-commit-msg-hook.sh

# Pin the session-start master-CI probe the same way (23-28 b2/f2): a red
# master must be REPORTED and the ritual must still complete — a bare probe
# call would abort every session start under set -e.
step "session-start probe self-test (red-master tolerance pin)"
./scripts/check-session-start-probe.sh

# The WITH-ARGS branch pin for the same ritual (smoke/session-start.sh,
# hermetic scratch repo): without a wiring surface the guard-wiring gate
# flags it orphaned — the pin runs here, not only when someone remembers.
step "session-start with-args pin (hermetic scratch repo)"
./scripts/smoke/session-start.sh

# Footer-attribution self-test (heal tail-run contract): span commits must
# carry trailer-parseable Task-Queue-ID footers; wired here per the fleet
# convention (countable gate summaries pinned, never folklore).
step "footer-attribution self-test (heal tail-run contract)"
./scripts/check-footer-attribution.sh --self-test

# Pin the push-timing pre-push guard the same way (check-push-timing): the installer
# heredoc is the shipped bytes; the fresh-footer-less-daemon refusal and
# summary format fail here, not at the next real push.
step "push-timing guard self-test (pre-push refusal pin)"
./scripts/check-push-timing.sh --self-test

# Stub-first-line-shebang invariant (check-stub-shebang): every smoke heredoc
# embedding #!/bin/sh must carry it as the FIRST body line — the
# exec-format-error class (sixth window §e2); the gate's first live run
# caught two blank-first-line stubs in session-start.sh.
step "stub-shebang gate (exec-format-error class pin)"
./scripts/check-stub-shebang.sh --self-test
./scripts/check-stub-shebang.sh

# templ header gate (check-templ-header): every committed *_templ.go header
# version must equal go.mod's templ — the host PATH templ (0.3.1123) skews
# against the flake's templCliOverride pin (0.3.1100), so a generate run
# outside the nix shell plants skewed headers (2026-11-13 report §e5).
step "templ header gate (generator/runtime skew pin)"
./scripts/check-templ-header.sh --self-test
./scripts/check-templ-header.sh

# AGENTS.md byte budget at gate time (check-agents-size): derives its budget
# from the cmd/tq TestAgentsDocSizeGuard const (single source of truth — no
# twin drift) and prints the top sections to prune, so a red trip is a
# 2-minute targeted fix instead of a test failure two windows later.
step "agents-size self-test (derived-budget + negative battery)"
./scripts/check-agents-size.sh --self-test
step "AGENTS.md size budget (agentsDocMaxBytes twin)"
./scripts/check-agents-size.sh

# Pin the heal-daemon-sweep refusal rails the same way (row 431): the
# fixture exercises the heal + every refusal, so a rotted rail fails here
# instead of during a real daemon-sweep recovery.
step "heal-daemon-sweep self-test (refusal rail pin)"
./scripts/heal-daemon-sweep.sh --self-test

# Footer-record reachability (dispatch 000001a15bcff9bb §e2): every SHA
# cited by a dispatch attribution record stays an ancestor of HEAD — the
# b1706caf reset-away stranded three records reflog-only before this
# existed.
step "footer-record reachability (protected-records roster)"
./scripts/check-footer-record-reachability.sh

# Daemon doc gate (02-02 §g3): if a footer-less daemon sweep touched a
# doc-gated surface since origin/master, the cheap doc gates run NOW —
# a mid-window sweep is caught before the expensive steps pay for a red
# tree (~18h doc-refs red was the cost class). Self-test pins the sweep
# selection first.
step "daemon-sweep doc gate self-test (selection pin)"
DAEMON_DOC_GATE_SELF_TEST=1 ./scripts/check-daemon-sweep-docs.sh

step "daemon-sweep doc gate (footer-less doc-gated sweeps)"
./scripts/check-daemon-sweep-docs.sh

step "prompt-const fold gate self-test (selection pin)"
PROMPT_CONST_GATE_SELF_TEST=1 ./scripts/check-prompt-const-folds.sh

step "prompt-const fold gate (footer-less prompt-const sweeps)"
./scripts/check-prompt-const-folds.sh

# Fleet countable-gate batch (self-test ALWAYS ahead of its real gate —
# check-gate-ordering.sh enforces the ordering property mechanically).
step "fleet gate-ordering guard self-test (ORDERING property pin)"
./scripts/check-gate-ordering.sh --self-test

step "fleet gate-ordering guard (self-test ahead of real gate)"
./scripts/check-gate-ordering.sh

step "smoke-coverage freshness gate self-test (name-coverage pin)"
./scripts/check-smoke-coverage.sh --self-test

step "stub-agent smoke lib self-test (prologue + file-only rail pin)"
./scripts/smoke/lib/stub-agent.sh --self-test

step "crush-server smoke lib self-test (sourcing contract over a fake crush)"
./scripts/smoke/lib/crush-server.sh --self-test

step "gate-fixture lib self-test (write round-trips + expect pins)"
./scripts/lib/gate-fixture.sh --self-test

step "exec-bits gate self-test (summary pin + 644 negative)"
./scripts/check-smoke-exec-bits.sh --self-test

step "exec-bits gate (every scripts/**/*.sh executable)"
./scripts/check-smoke-exec-bits.sh

step "smoke-coverage freshness gate (leg-to-assertion index)"
./scripts/check-smoke-coverage.sh

step "worktree-consumer allowlist self-test (audit pin)"
./scripts/check-worktree-consumers.sh --self-test

step "worktree-consumer allowlist (OR-over-store audit)"
./scripts/check-worktree-consumers.sh

step "tracked-ignored path guard self-test (fold-lock class pin)"
./scripts/check-tracked-ignored.sh --self-test

step "tracked-ignored path guard (daemon-sweep class)"
./scripts/check-tracked-ignored.sh

# erraudit HARD gate (owner ruling 2026-10-27; wiring ruled 2026-10-28):
# per-module lint under the ruled disable set; self-test first (fleet
# countable-gate contract).
step "erraudit gate self-test (summary + negative-path pins)"
./scripts/check-erraudit.sh --self-test

step "erraudit gate (per-module, ruled disable set)"
./scripts/check-erraudit.sh

# DLQ sidecar citation gate (row 54): unchecked TODO rows + living md must
# not cite the pre-fix DLQPathFor(<x>.DBPath) derivation; self-test first
# (fleet countable-gate contract).
step "dlq-sidecar-citations gate self-test (summary + negative-path pins)"
./scripts/check-dlq-sidecar-citations.sh --self-test

step "dlq-sidecar-citations gate (pre-fix shape sweep)"
./scripts/check-dlq-sidecar-citations.sh

# Clean-room module@tag verifier (check-subtag): countable gate per the
# fleet convention — self-test pins the fixture rails (GOPRIVATE /
# fresh-GOMODCACHE / GOWORK / get-args / insteadOf + missing-tag refusal).
# The real-gate leg needs network + a real tag, so only the self-test is
# wired here (the live proof runs per-release; TODO row 1907 owns the
# release.sh wiring).
step "clean-room subtag verifier self-test (fixture rails pin)"
./scripts/check-subtag.sh --self-test

# docs-gates doctrine gate (2026-11-06): org docs-health battery over this
# repo (.docs-gates.json tunes the doctrine — rationale in AGENTS.md §Relation
# to other projects). Host-tool optional: an absent binary self-SKIPs rc=0
# (hermetic CI); self-test first (fleet countable-gate contract).
step "docs-gates gate self-test (summary + negative-path pins)"
./scripts/check-docs-gates.sh --self-test

step "docs-gates gate (doctrine battery, tuned config)"
./scripts/check-docs-gates.sh

# Hook fleet hard gates (T7/H6-H8, ruling R5 2026-10-30): both PreToolUse
# hooks' pinned self-tests AND benign corpora, with the countable summary
# grepped (fleet contract). Batteries are fully sandboxed (clean tmp repos,
# no host state) so they ride no transient-retry wrap; negative paths ride
# the in-self-test env hooks (TQ_BENIGN_CORPUS_FILE, TQ_HOOK_DENY_LOG).
# Soak rule (H8): if either gate proves flaky within 7 days of this wiring,
# demote it to the advisory lint block — never delete the pin.
step "tq-bash-guard hook self-test (deny/advise/silent battery)"
hout="$(./scripts/hooks/tq-bash-guard.sh --self-test)" || {
	printf '%s\n' "$hout" >&2
	exit 1
}
printf '%s\n' "$hout" | grep -q '^tq-bash-guard self-test ok ([0-9]* cases' || {
	echo "FAIL: summary not pinned: $hout" >&2
	exit 1
}

step "tq-bash-guard benign corpus (fleet FP boundary)"
hout="$(./scripts/hooks/tq-bash-guard.sh --benign-corpus)" || {
	printf '%s\n' "$hout" >&2
	exit 1
}
printf '%s\n' "$hout" | grep -q '^tq-bash-guard benign corpus ok ([0-9]* commands silent)$' || {
	echo "FAIL: corpus summary not pinned: $hout" >&2
	exit 1
}

step "tq-edit-advice hook self-test (per-path advice battery)"
hout="$(./scripts/hooks/tq-edit-advice.sh --self-test)" || {
	printf '%s\n' "$hout" >&2
	exit 1
}
printf '%s\n' "$hout" | grep -q '^tq-edit-advice self-test ok ([0-9]* cases' || {
	echo "FAIL: summary not pinned: $hout" >&2
	exit 1
}

step "tq-edit-advice benign corpus (silent-path boundary)"
hout="$(./scripts/hooks/tq-edit-advice.sh --benign-corpus)" || {
	printf '%s\n' "$hout" >&2
	exit 1
}
printf '%s\n' "$hout" | grep -q '^tq-edit-advice benign corpus ok ([0-9]* paths silent)$' || {
	echo "FAIL: corpus summary not pinned: $hout" >&2
	exit 1
}

step "hook-fp triage check self-test (deny-log shape pin)"
./scripts/check-hook-fp-triage.sh --self-test

# --- CI test job (exact ci.yml order; lint advisory exactly like CI) -------

step "vet"
with_transient_retry "vet" go vet ./...

step "build"
with_transient_retry "build" go build ./...

step "windows cross-compile (build + vet)"
with_transient_retry "windows build (root)" env GOOS=windows go build ./...
with_transient_retry "windows vet (root)" env GOOS=windows go vet ./...
# Root ./... never descends into nested modules — every sub-module needs its
# own cross-compile gate or Windows-only code could rot invisibly. The list
# is disk-derived so newly added modules are gated without editing this
# script.
mods="$(./scripts/for-each-module.sh)"
for m in $mods; do
	with_transient_retry "windows cross-compile ($m)" bash -c 'cd "$1" && GOWORK=off GOOS=windows go build ./... && GOWORK=off GOOS=windows go vet ./...' _ "$m" || exit 1
done
# cmd/tq is its own replace-free module (ADR-0017): gated through the
# devmod shim instead of the generic per-module loops above.
with_transient_retry "cmd/tq windows gate" env CMD_TQ_OS=windows ./scripts/test-cmd-tq.sh

step "tests (-race)"
with_transient_retry "tests (-race)" go test ./... -count=1 -race -timeout 120s

step "module isolation gates (GOWORK=off per sub-module)"
for m in $mods; do
	echo "== $m"
	with_transient_retry "module gate ($m)" bash -c 'cd "$1" && GOWORK=off go build ./... && GOWORK=off go vet ./... && GOWORK=off go test ./... -count=1 -timeout 120s' _ "$m" || exit 1
done
# cmd/tq module (ADR-0017) — replace-free go.mod, devmod shim gate.
with_transient_retry "cmd/tq gate" ./scripts/test-cmd-tq.sh

step "embed example builds on facade paths (adopter on-ramp rot guard)"
with_transient_retry "embed example (facade paths)" bash -c 'cd examples/embed && GOWORK=off go build ./... && GOWORK=off go vet ./...' || exit 1

# Embed-adoptions tidy gate (twentyfifth-dispatch §e1): catch the tag-wave/
# go.sum-refresh class at push time (countable convention).
step "check-embed-tidy self-test (adopter tidy drift)"
./scripts/check-embed-tidy.sh --self-test || exit 1
with_transient_retry "embed tidy (adopter graph)" ./scripts/check-embed-tidy.sh || exit 1

# Embed replace-block sync gate (facade-retirement batch
# 000001a2093ef4b1): embed's KEEP-FOREVER replace block is the ONE
# hand-maintained tq graph list feeding both the embed example build and
# the consumer-store-impl HEAD leg's live derivation -- the gate pins
# requires-vs-replaces coverage, replace-target liveness, and the smoke's
# derivation (countable convention).
step "check-embed-replace-sync self-test (replace block, module graph, smoke derivation)"
./scripts/check-embed-replace-sync.sh --self-test || exit 1
./scripts/check-embed-replace-sync.sh || exit 1

# Fleet convention (2026-10-24, TODO 01-12 §e7/§g2): countable gate
# summaries are PINNED, not advisory — the self-test fails here, not at the
# next silent counter rot. Self-test FIRST, then the real gate (dep-bump
# pattern) — a rotted pin never lets an unpinned gate pass first.
step "check-go-mods self-test (go-mods summary + negative counter battery)"
./scripts/check-go-mods.sh --self-test

step "go.mod hygiene (replaces, pins, toolchain alignment, mod verify)"
./scripts/check-go-mods.sh

# go-floor gate (CV row: mirror of CV's go-floor-gate.sh, inverted): a
# tracked go.work floor BELOW the max module floor is the stale-workspace
# masking class that cost the 70338631 deploy blocker. Self-test first
# (fleet convention), then the real gate.
step "go-floor gate self-test (stale go.work discrimination)"
./scripts/check-go-floor.sh --self-test
step "go-floor gate (go.work >= max module floor)"
./scripts/check-go-floor.sh

# Toolchain pin alignment (2026-10-25 TODO: the 1.27.3 sweep needed four
# hand-synced sources — go.mod floors, setup-go pins in ci.yml+fuzz.yml,
# flake goTarballVersion). Self-test first (fleet convention), then the
# real gate.
step "check-toolchain-pins self-test (summary pin + negative battery)"
./scripts/check-toolchain-pins.sh --self-test

step "toolchain pin alignment (go.mod floors == setup-go pins == flake)"
./scripts/check-toolchain-pins.sh

# Dep-bump drift (b886a677 class): per-module tidies must match the
# committed graph — the 2026-10-07 03:12 bump without tidy cost a
# multi-hour red window. Self-test first (drift-detection pin), then
# the real gate; GOMOD_SYNC_OFF=1 is the network-tolerant escape.
step "dep-bump drift self-test (tidy sync detection pin)"
./scripts/check-gomod-sync.sh --self-test

step "dep-bump drift (per-module tidy vs committed tree + cqrs parity)"
./scripts/check-gomod-sync.sh

# vendorHash drift (T22): the flake pin vs the module graph, realized via
# the FAST go-modules FOD (seconds, not a full build); drift prints the
# got->flake.nix recipe. Self-test pins the drift branch + recipe + ok
# summary (countable-gate convention); the real gate skips nix-less hosts.
step "vendor-hash drift self-test (drift branch + recipe + ok summary pins)"
./scripts/check-vendor-hash.sh --self-test

step "vendor-hash drift (flake pin vs module graph; skips nix-less hosts)"
./scripts/check-vendor-hash.sh

# Facade parity self-test first (fleet countable-gate contract: the pin
# fails here, not at the next silent summary rot).
step "facade parity self-test (summary format pin + fixture skew battery)"
./scripts/check-facade-parity.sh --self-test

step "facade parity (ADR-0016: facades mirror internal exports)"
./scripts/check-facade-parity.sh

# Fleet convention (2026-10-24, TODO 01-12 §e7/§g2): countable gate
# summaries are PINNED, not advisory — the self-test fails here, not at the
# next silent counter rot. Self-test FIRST (dep-bump pattern).
step "check-dead-exports self-test (dead-exports summary + negative counter battery)"
./scripts/check-dead-exports.sh --self-test

step "dead-export audit (advisory report)"
./scripts/check-dead-exports.sh

step "mirror-clone gate self-test (summary format pin + baseline-identity + hidden-view battery)"
./scripts/check-mirror-clones.sh --self-test

step "mirror-clone gate (advisory until the companion extraction lands; MIRROR_CLONES_STRICT=1 gates)"
./scripts/check-mirror-clones.sh

step "rename-hygiene scan (advisory; quoted literals shadowing removed identifiers)"
./scripts/check-rename-hygiene.sh

# Frozen-date fixture gate (04-03 §f3/§g3 sweep): smoke + testdata must
# compute calendar dates at run time — a frozen literal rots silently
# (the ratelimit-e2e 4-day fallback degradation).
step "frozen-date fixture gate self-test (run-time dates pin)"
./scripts/check-frozen-dates.sh --self-test
step "frozen-date fixture gate (smoke + testdata compute dates at run time)"
./scripts/check-frozen-dates.sh

step "module-proxy + pkg.go.dev publishability audit (advisory; network-tolerant SKIP)"
# KNOWN_FLAKY: pkg.go.dev render fetches flaked HTTP-000000 three times on
# 2026-11-23 while every proxy leg stayed ok — always green on retry. One
# retry, named; a persistent 404 still fails loud on both attempts.
./scripts/check-pkg-proxy.sh || {
	echo "pkg-proxy retry (transient HTTP-000000 class, 2026-11-23 ×3)"
	./scripts/check-pkg-proxy.sh
}

step "clean-room consumer compile (advisory in ci-local; HARD gate in release.sh)"
./scripts/check-cleanroom-install.sh

# I/O surface gate — the ci.yml step's local twin (window-3 §f5/§f16): every
# production I/O call site must be declared in docs/architecture/io-surface/
# (manifest enforcement: "gate"). Was CI-only, so an IO-declaring change
# landed red on master instead of at the local gate.
step "io-surface claims check (the ci.yml step's local twin)"
go run github.com/larsartmann/io-surface/cmd/io-surface@v0.5.1 check --root .

step "out-of-tree consumer install (proxy @latest; HARD gate in CI consumer job)"
./scripts/smoke/consumer-install.sh

# Proxy-surface sentinel probes (row-113, 2026-09-27 04-05 report §c/§e/§f):
# per-facade @latest tag in a /tmp scratch module, build+run the sentinel
# probe — the rc-captured "proxy consumers receive X" fact. check-pkg-proxy
# pins the listing, consumer-install pins the compile; this RUNS the
# sentinels. Network gate: network absence can only SKIP; NEVER flake
# checkPhase (hermeticity rule). Self-test first (countable-gate ordering).
step "proxy-surface self-test (summary format pin + ok/skip/fail + default-probe body batteries)"
./scripts/check-proxy-surface.sh --self-test

step "proxy-surface sentinel probes (per facade @latest; network-tolerant SKIP)"
./scripts/check-proxy-surface.sh

# Store-implementability (2026-11-23 embed-guard replacement): the HEAD-
# truth leg — an out-of-tree scratch module implements every queue.Store
# method against the facades via local-tree replaces, so a signature that
# stops being facade-reachable fails at the push, not at the tag wave.
# The proxy @latest leg rides the CI consumer job (release truth).
step "out-of-tree Store-implementability (local-tree replaces; HEAD truth)"
TQ_STORE_IMPL_REPLACE=1 ./scripts/smoke/consumer-store-impl.sh

step "release proxy-wait loop offline test (both die branches)"
./scripts/smoke/proxy-wait.sh

step "new-module scaffold smoke (go.mod + dependabot parity at the source)"
./scripts/smoke/new-module.sh

# Fleet convention (2026-10-24, TODO 01-12 §e7/§g2): countable gate
# summaries are PINNED, not advisory — the self-test fails here, not at the
# next silent counter rot. Self-test FIRST (dep-bump pattern).
step "check-script-syntax self-test (syntax summary + negative counter battery)"
./scripts/check-script-syntax.sh --self-test

step "script syntax gate (bash -n + shellcheck, zero findings)"
./scripts/check-script-syntax.sh

# Poll-loudness gate (2026-10-25, TODO: 5d7e2dc0 silent-retry class): every
# poll/absorption loop in scripts/ must carry a FAIL/WARN/die near its
# exhaust path. Self-test first (fleet convention), then the real gate.
step "check-poll-loudness self-test (summary pin + negative counter battery)"
./scripts/check-poll-loudness.sh --self-test

step "poll-loudness gate (every poll loop has a loud exhaust path)"
./scripts/check-poll-loudness.sh

step "check-webui-js self-test (summary pin + negative-path battery)"
./scripts/check-webui-js.sh --self-test
step "webui JS unit harness (app.js swap-guard + state re-apply; docs/webui-live-contract.md)"
./scripts/check-webui-js.sh

step "webui a11y + render-budget browser gates (axe serious/critical + layout ceilings)"
# The Go tests skip without a browser; resolve one so the gates actually
# bite here (env → PATH → cached nix build; a failed resolution is
# announced, never silent). Violations/overflow failures fail the battery.
TQ_BROWSER_BIN="${TQ_CHROME_BIN:-${CHROME_BIN:-}}"
if [ -z "$TQ_BROWSER_BIN" ]; then
	for candidate in chromium chromium-browser google-chrome google-chrome-stable chrome-headless-shell; do
		if command -v "$candidate" >/dev/null 2>&1; then
			TQ_BROWSER_BIN="$(command -v "$candidate")"
			break
		fi
	done
fi
if [ -z "$TQ_BROWSER_BIN" ] && [ -x /tmp/tq-chromium-shot/bin/chromium ]; then
	TQ_BROWSER_BIN=/tmp/tq-chromium-shot/bin/chromium
fi
if [ -z "$TQ_BROWSER_BIN" ]; then
	echo "SKIP (announced): no chromium-family browser — nix build nixpkgs#chromium -o /tmp/tq-chromium-shot wires the a11y/render-budget gates on this host" >&2
else
	export TQ_CHROME_BIN="$TQ_BROWSER_BIN"
fi
go test ./internal/webui/ -run 'TestA11yAxeSeededPages|TestRenderBudgetLayout|TestTokenContrast|TestFactToneContrast' -count=1
unset TQ_CHROME_BIN

step "fixture-attribution meta-gate (every check-* fixture heredoc names its pinned branch)"
./scripts/check-fixture-attribution.sh --self-test
./scripts/check-fixture-attribution.sh

step "flag-count guard (per-command registration pin; growth is conscious)"
./scripts/check-flag-count.sh

step "gosec self-test (version branches + Files:0 parse pin, canned stubs)"
./scripts/check-gosec.sh --self-test

step "gosec post-config gate (pinned v2.29.0, triage-encoded excludes, Files>0 asserted)"
./scripts/check-gosec.sh

step "gofmt"
# Seatbelt: a re-planted (gitignored) vendor/ tree must never gate —
# upstream deps carry their own (non-gofmt) style. `|| true`: grep
# exits 1 on zero matches and set -e would kill the step on success.
unformatted="$(gofmt -l . | grep -v '^vendor/' || true)"
if [ -n "$unformatted" ]; then
	echo "$unformatted"
	echo "FAIL: run gofmt -w on the files above"
	exit 1
fi

# Gate, not advisory: a schema-invalid key in .golangci.yml silently
# disables linter settings (07-39 report f3) — config verify catches that
# before the advisory runs pretend the policy applied.
step "lint config verify (schema-invalid keys are silent)"
# Pin hygiene: scripts/lib/tool-pins.sh is the ONE version pin source for
# tool versions shared with ci.yml (the GOSEC_VERSION pattern). A
# malformed pin line would make CI's grep+cut derivation install a
# broken ref, so the format is a hard gate here; an installed
# golangci-lint that disagrees with the pin is advisory (hosts ship it
# from nixpkgs, CI installs the pin — drift is signal, not a local
# failure).
pins="$(mktemp)"
if ! grep -E '^[A-Z_]+=[A-Za-z0-9._-]+$' scripts/lib/tool-pins.sh >"$pins" || ! grep -q '^GOLANGCI_LINT_VERSION=' "$pins"; then
	echo "FAIL: scripts/lib/tool-pins.sh malformed — every line must be NAME=value ([A-Za-z0-9._-]); ci.yml derives its installs from it"
	rm -f "$pins"
	exit 1
fi
lint_pin="$(grep '^GOLANGCI_LINT_VERSION=' "$pins" | cut -d= -f2)"
rm -f "$pins"
lint_bin_for_pin="$(command -v golangci-lint || true)"
if [ -n "$lint_bin_for_pin" ]; then
	lint_installed="$("$lint_bin_for_pin" --version 2>/dev/null | grep -oE 'version [0-9]+\.[0-9]+\.[0-9]+' | awk '{print "v" $2}')"
	if [ -n "$lint_installed" ] && [ "$lint_installed" != "$lint_pin" ]; then
		echo "WARN: golangci-lint $lint_installed on PATH != pinned $lint_pin (scripts/lib/tool-pins.sh) — analyzer drift can gate-kill; bump the pin or the host package"
	fi
fi
if command -v golangci-lint >/dev/null 2>&1; then
	golangci-lint config verify
else
	"$(go env GOPATH)/bin/golangci-lint" config verify
fi

# Advisory, not a gate: the ~400-finding repo baseline (wrapcheck,
# varnamelen, paralleltest, ...) is documented in AGENTS.md. Any failure
# inside this block — including golangci-lint being missing — must not
# fail the run, mirroring CI's continue-on-error on the whole step.
step "lint (advisory — CI runs continue-on-error)"
lint() {
	if command -v golangci-lint >/dev/null 2>&1; then
		# O9 (2026-10-05): the lint loop carries a ≤10-minute budget. The
		# sequential disk-derived loop measured ~10 min warm-cache at HEAD
		# (root 99s + 20 modules, 4-core host) and every cold start pays it
		# again (CI restores no golangci-lint cache), so the module list
		# fans out. Same runs, same config, same advisory semantics (rc=1
		# is findings, rc≥2 is a WARN line); output order preserved: root,
		# then for-each-module order, then cmd/tq below. TQ_LINT_JOBS
		# overrides the worker count (default nproc).
		LINT_BIN="$(command -v golangci-lint)"
		export LINT_BIN
		lint_jobs="${TQ_LINT_JOBS:-$(nproc)}"
		lint_d="$(mktemp -d)"
		(
			trap 'rm -rf "$lint_d"' EXIT
			(
				{
					echo "== root"
					"$LINT_BIN" run ./...
				} >"$lint_d/root.out" 2>&1
				echo "$?" >"$lint_d/root.rc"
			) &
			printf '%s\n' "$mods" | xargs -P "$lint_jobs" -n1 bash -c '
				d="$1"; m="$2"
				key="$(printf %s "$m" | tr / _)"
				{ echo "== $m"; cd "$m" && GOWORK=off "$LINT_BIN" run ./...; } > "$d/$key.out" 2>&1
				echo "$?" > "$d/$key.rc"
			' _ "$lint_d" || true
			wait || true
			cat "$lint_d/root.out"
			for m in $mods; do
				key="$(printf %s "$m" | tr / _)"
				if [ ! -f "$lint_d/$key.rc" ]; then
					echo "== $m"
					echo "WARN: lint worker for $m produced no output (advisory — continuing)"
					continue
				fi
				cat "$lint_d/$key.out"
				lint_rc="$(cat "$lint_d/$key.rc")"
				if [ "$lint_rc" -ge 2 ]; then
					echo "WARN: lint in $m exited rc=$lint_rc (advisory — findings exit 1; continuing)"
				fi
			done
		)
		# cmd/tq (ADR-0017) through the devmod + devwork shims: golangci-lint
		# rejects -modfile in its internal env probes, so the tooling run goes
		# through the derived go.work instead (the lib owns both shims).
		(
			source scripts/lib/cmd-tq-devmod.sh
			cmdtq_devmod
			cmdtq_devwork
			trap cmdtq_devmod_cleanup EXIT
			cd cmd/tq
			GOWORK="$CMD_TQ_WORK" golangci-lint run ./...
		)
	else
		# Single source for the pin: .github/workflows/ci.yml owns the
		# version; ci-local derives it so the two can never drift (M55).
		pin="$(grep -oE 'golangci-lint/v2/cmd/golangci-lint@v[0-9.]+' .github/workflows/ci.yml | head -1 | cut -d@ -f2)"
		echo "golangci-lint not on PATH — installing the CI-pinned version (${pin:-unknown})"
		go install "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@${pin}"
		"$(go env GOPATH)/bin/golangci-lint" run ./...
	fi
}
if lint_out="$(lint 2>&1)"; then
	echo "lint: no findings"
else
	echo "$lint_out"
	lint_findings="$(printf '%s\n' "$lint_out" | grep -c '\.go:[0-9][0-9]*:[0-9][0-9]*:' || true)"
	echo "lint summary: ${lint_findings:-0} findings (advisory baseline ~400, AGENTS.md) — continuing"
fi

# CI turns findings on lines changed since the base revision into real
# annotations (scripts/lint-annotations.sh) because golangci-lint v2 emits
# no annotation commands itself. Run the same scoping here so the pre-push
# gate sees what CI would annotate.
step "lint annotations (new findings only, advisory)"
if command -v jq >/dev/null 2>&1; then
	if ! LINT_BASE="HEAD~1" ./scripts/lint-annotations.sh; then
		echo "lint-annotations failed — advisory only, continuing"
	fi
else
	echo "jq not on PATH — skipped locally (CI runners ship jq)"
fi

# Round-13 T5: the advisory sea is documented, but GROWTH beyond it is a
# gate failure (new findings in touched code, or a policy change that must
# regenerate the baseline deliberately). Shrink is advisory-only.
step "lint baseline gate (growth fails, shrink advisory)"
if command -v golangci-lint >/dev/null 2>&1 || [[ -x "$(go env GOPATH)/bin/golangci-lint" ]]; then
	PATH="$(go env GOPATH)/bin:$PATH" ./scripts/lint-baseline.sh --check
else
	echo "golangci-lint unavailable — baseline gate skipped (CI installs the pinned version)"
fi

# Branching-flow dupe accepted-baseline gate (2026-10-05 review f12): fails on
# a duplicate-type group nobody has adjudicated; the accepted groups live in
# docs/dupe-type-accepted-ledger.md + .dupe-baseline.txt. Shrink is advisory.
# Runner inventory (derived 2026-10-25 from the repo, TODO row 1019): this
# gate is DEV-HOST-ONLY — ci.yml runs 8 jobs on GitHub-hosted
# ubuntu-latest/windows-latest runners, installs golangci-lint but NOT
# branching-flow, and has no nix (unlike actionlint's nix fallback below);
# flake.nix doesn't package branching-flow either. The bare-PATH probe
# therefore never hits on CI: the dupe baseline is silently skipped on
# every CI run and enforced only where the dev host carries the binary.
step "dupe baseline gate (new actionable groups fail, shrink advisory)"
if command -v branching-flow >/dev/null 2>&1 && command -v jq >/dev/null 2>&1; then
	./scripts/dupe-baseline.sh --check
else
	echo "branching-flow or jq unavailable — dupe baseline gate skipped (dev-host-only: CI runners carry neither branching-flow nor nix)"
fi

step "actionlint (GitHub Actions workflows)"
if command -v actionlint >/dev/null 2>&1; then
	actionlint .github/workflows/*.yml
else
	nix shell nixpkgs#actionlint -c actionlint .github/workflows/*.yml
fi

# Pin the *_templ.go exclusion BEFORE the gate rides on it (row 110): two
# windows verified the one property by hand (11-30 self-review, row-110) —
# an edit that breaks the templ exclusion or the 120 cap fails here.
step "line-length gate self-test (templ exclusion pin)"
./scripts/lint-lll-changed.sh --self-test

step "line-length gate (changed lines only, 120 cols)"
./scripts/lint-lll-changed.sh

step "harvest-parse guard"
with_transient_retry "harvest-parse guard" go test ./internal/harvest/ -run TestRepoTodoListParses -count=1

step "web UI live smoke"
./scripts/smoke/webui.sh

step "legacy-serve-upgrade live smoke (auto-upgrade -> readmodel default -> GracefulClose)"
./scripts/smoke/legacy-serve-upgrade.sh

step "web UI css drift (committed app.css must equal the tailwind rebuild)"
./scripts/check-webui-css.sh

step "status-loop live smoke"
./scripts/smoke/status-loop.sh

step "status-rewind live smoke (watermarks set 0 -> re-sweep -> done-guard skips)"
./scripts/smoke/status-rewind.sh

step "dogfood-once live smoke (stub agent; TQ_DOGFOOD=1 adds the real-agent proof)"
./scripts/smoke/dogfood-once.sh

step "worktree-per-agent live smoke (scratch repo; --worktrees merge/reap proof)"
./scripts/smoke/worktree.sh

step "bootstrap --install smoke"
./scripts/smoke/bootstrap-install.sh

step "readme install-snippet smoke (README-as-contract rot guard)"
./scripts/smoke/readme-install.sh

step "archive-evidence smoke (scratch-repo branch pin + check-ignore semantics probe)"
./scripts/smoke/archive-evidence.sh

step "fullcore embed smoke (sqlite, scratch TQ_DB)"
./scripts/smoke/fullcore.sh

step "help-text smoke (no parenthesized-identifier artifacts in tq help)"
./scripts/smoke/help-text.sh

step "multi-repo live smoke (two pools, one DB, per-project exclusivity)"
./scripts/smoke/multi-repo.sh

step "papdashboard bridge e2e smoke (stub dashboard; alert raise + rescue resolve)"
./scripts/smoke/papdashboard-e2e.sh

step "papdashboard questions e2e smoke (ask -> forward -> answer -> unblock -> resume)"
./scripts/smoke/questions-e2e.sh

step "rate-limit e2e smoke (429 parks the task without burning an attempt)"
./scripts/smoke/ratelimit-e2e.sh

step "api lockout smoke (live socket: 3x401 -> 429+Retry-After -> expiry 200)"
./scripts/smoke/api.sh

step "redaction smoke (stub agent leaks fake tokens; sidecar + evidence + audit)"
./scripts/smoke/redaction.sh

step "calibration smoke (stub agent completes a turn; CalibrationRow join keys pinned)"
./scripts/smoke/calibration.sh

step "review-loop e2e smoke (stub reviewer; approve + request_changes + autofix)"
./scripts/smoke/reviews.sh

step "session-close bridge smoke (begin → footer commit → close → replay-safe second close)"
./scripts/smoke/session-close.sh

step "loop-detector smoke (30-claim churn fixture flagged; healthy journal silent)"
./scripts/smoke/loop-detector.sh

step "doctor --hygiene smoke (scratch DB: stale verify pin surfaces as WARN via --json)"
./scripts/smoke/doctor-hygiene.sh

step "dep-sweep e2e smoke (stub planner: mint -> DAG -> go get/commit/tag -> convergence)"
./scripts/smoke/dep-sweep.sh

step "dlq evidence-stage e2e smoke (scratch DB: sh-failure evidence -> term spec with negation)"
./scripts/smoke/dlq-evidence-stage.sh

# Host-tool smoke (initdb): spins a scratch trust-auth cluster and runs the
# postgresv4 conformance suite with FAIL-on-skip. ci.yml cannot run it
# (runners lack postgres tooling) — this is its only wired home.
step "postgres conformance smoke (scratch cluster; skips initdb-less hosts)"
if command -v initdb >/dev/null 2>&1; then
	./scripts/smoke/postgres-conform.sh
else
	echo "SKIP: initdb not on PATH — postgres conformance smoke is host-pinned"
fi

# Host-tool smokes (crush binary): the L1 client/server seam's wire legs +
# the pool-side E-gap legs, both zero-spend by construction (mock provider,
# XDG-isolated scratch). ci.yml cannot run them (runners lack crush) —
# this is their only wired home.
step "crush client/server route smoke (wire legs; skips crush-less hosts)"
if command -v crush >/dev/null 2>&1; then
	./scripts/smoke/crush-server-route.sh
else
	echo "SKIP: crush not on PATH — crush route smoke is host-pinned"
fi

step "crush shared-server memory smoke (L4 measurement; skips crush-less hosts)"
if command -v crush >/dev/null 2>&1; then
	TQ_DB=/tmp/tq-ci-scratch.db ./scripts/smoke/crush-server-memory.sh
else
	echo "SKIP: crush not on PATH — crush memory smoke is host-pinned"
fi

step "crush pool supervisor smoke (routed 429 + keeper; skips crush-less hosts)"
if command -v crush >/dev/null 2>&1; then
	./scripts/smoke/crush-pool-supervisor.sh
else
	echo "SKIP: crush not on PATH — crush pool smoke is host-pinned"
fi

# Advisory (2026-09-14 O5 ruling): journal-drift audit smoke over a seeded
# fixture — reported, never a hard gate on task state.
step "journal-drift audit smoke (advisory)"
if ./scripts/smoke/journal-drift.sh; then
	echo "journal-drift smoke: PASS"
else
	echo "WARNING: journal-drift audit smoke failed (advisory — not gating)"
fi

step "release-gates smoke (fixture go.mods, positive + negative)"
# Runner parity: no global git identity locally either. /dev/null alone is
# NOT enough — this host auto-detects identity from the passwd GECOS and
# commits anyway; user.useConfigOnly makes identity-blindness strict, so a
# dropped -c user.* flag in the smoke fails here the way it does on runners.
GIT_CONFIG_GLOBAL=/dev/null \
	GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=user.useConfigOnly GIT_CONFIG_VALUE_0=true \
	./scripts/smoke/release-gates.sh

# Round-13 T8: the version surfaces are one set (flake attr = ldflags source;
# CHANGELOG latest release never older). Red-probed 2026-09-12.
step "version-agreement gate"
./scripts/check-version-agreement.sh

step "doc-reference check"
./scripts/check-doc-refs.sh

# Dead-SHA citation gate (task 000001a0bcc86662ffff2bfdefc2ec7ee49f):
# a real-but-unreachable commit SHA cited in the living docs fails the gate
# unless baselined (scripts/dead-sha-baseline.txt) or recorded as old→new.
step "dead-sha citation self-test (gate semantics pin)"
./scripts/check-dead-sha-refs.sh --self-test

step "dead-sha citation check"
./scripts/check-dead-sha-refs.sh

# Line-cite drift gate (2026-11-01 OKF window): the sibling of the dead-SHA
# check for the OTHER half of citation rot — a living doc's `path.go:NNN`
# claim is re-read and fails when the path is gone, the line is past EOF, or
# the identifier the line names is nowhere near the cited line. Pre-existing
# drift is grandfathered in scripts/cite-drift-baseline.txt.
step "cite-drift self-test (gate semantics pin)"
./scripts/check-cite-drift.sh --self-test

step "cite-drift citation check"
./scripts/check-cite-drift.sh

# Research-note shape gate (2026-11-01 OKF window): every template-era note in
# docs/research/ carries a source-verified citation TABLE and a non-empty
# Verification trail — the two sections whose absence made the OKF note
# unverifiable while it claimed to be verified. Notes predating the template are
# grandfathered in scripts/research-note-shape-grandfathered.txt.
step "research-note shape self-test (gate semantics pin)"
./scripts/check-research-note-shape.sh --self-test

step "research-note shape check"
./scripts/check-research-note-shape.sh

# Daemon-commit attribution gate (task 000001a109757cf3d260a0de4e2700000000,
# 00-55 report f2): a footer-less auto-commit sweep that touched files
# outside docs/status/ fails the gate unless its sha is baselined in
# scripts/daemon-sweep-baseline.txt. Heal a fresh sweep (heal-daemon-sweep.sh
# when unpushed, a footered marker commit when pushed) or grandfather the sha
# deliberately; never blanket-ignore. History-deterministic, so deliberately
# NOT wrapped in with_transient_retry: a landed sweep does not heal on a 45s
# poll.
step "daemon-sweep attribution self-test (gate semantics pin)"
./scripts/check-daemon-attribution.sh --self-test

step "daemon-sweep attribution gate (new unattributed shipping sweeps fail)"
./scripts/check-daemon-attribution.sh

# Round-13 T16: RELEASE.md's cited modes/gates/mechanisms pinned to
# scripts/release.sh reality (06-55 f3/e1 drift class).
# Pin the drift smoke's alarm the same way (2026-10-08 §e2): a mutated doc
# copy must trip it, so a reshaped needle or lost `drift=1` fails here
# instead of rotting the smoke into always-green.
step "release-doc drift self-test (mutated-copy alarm pin)"
./scripts/check-release-docs.sh --self-test

step "release-doc drift check"
./scripts/check-release-docs.sh

step "status-index self-test (live-row counter pin)"
./scripts/check-status-index.sh --self-test

step "status-index check"
./scripts/check-status-index.sh

# Advisory closeout-presence gate (2026-12-12 done-prompt window §f2): a
# Task-Queue-ID footer commit whose task has no docs/status/tasks/ closeout
# report is a closeout-less completion (live instance: task
# 000001a265ce9c67bef4…, four footer commits, zero report). WARN-only by
# decision: the hard-gate flip and any exemption class ride the owner
# ruling (TODO row 2355) — this step never blocks.
step "closeout-presence check (advisory WARN; closeout-less completion)"
./scripts/check-closeout-presence.sh

step "archive-eligibility self-test (mechanical archive-bar pin; TODO row 281)"
./scripts/check-archive-eligibility.sh --self-test

# Advisory phrase-drift guard (row-110 batch, TODO row 313): index-row quoted
# spans must exist in the cited report body (03-37 drift class). WARN-only;
# hard-gate flip is a separate follow-up row.
step "index-row phrase drift (advisory WARN; annotate-never-rewrite)"
./scripts/check-index-phrase-drift.sh --self-test
./scripts/check-index-phrase-drift.sh

# Advisory tick-claim guard (TODO rows 1057/1058, 18-44 closeout §e2):
# aggregate tick claims ("rows N-M ticked") verified against TODO_LIST at
# the claim's own authorship tree (ADD commit / pickaxe span commit);
# explicit tick-commit citations override. WARN-only; hard-gate flip is a
# separate follow-up row.
step "tick-claim check (advisory WARN; tick-claims cite the tick commit)"
./scripts/check-tick-claims.sh --self-test
./scripts/check-tick-claims.sh

# Advisory rewrite-rate probe (2026-11-03 rows 20/21): the nightly wiring
# rides fuzz.yml, which may not run for this PRIVATE repo — local periodicity
# needs ci-local. WARN-only; the probe exits 1 on hot days, never gates.
step "rewrite-rate probe (advisory WARN; reflog rewrite events/day)"
if ! ./scripts/rewrite-rate-probe.sh; then
	echo "WARN: rewrite-rate probe flagged hot days (advisory — continuing)"
fi

# Advisory dead-sha baseline shrink pass (dry, no --write) with snapshot
# check: surfaces baselined tokens with a now-reachable twin AND diffs the
# verdicts against the committed last-shrink snapshot so drift between runs
# is visible. WARN-only; gate stays green throughout.
step "dead-sha shrink dry pass + drift check (advisory WARN)"
if ! ./scripts/check-dead-sha-refs.sh --shrink --check; then
	echo "WARN: dead-sha shrink pass drifted vs the last-shrink snapshot (advisory — continuing)"
fi

# Security-invariant drift gate: the "learned checks may only narrow" promise
# must hold in BOTH SECURITY.md prose and executor.MergeFindings code — a
# rename or wording drift degrades the promise to stale prose (turnstone
# gate-placement rule; 2026-10-09 task).
step "security-invariant self-test (both drift mutations caught)"
./scripts/check-security-invariants.sh --self-test

step "security-invariant drift check (learned-checks-narrow, prose + code)"
./scripts/check-security-invariants.sh

# Report-body secret gate (closeout x security grid cell, GAP 2026-10-23):
# agent-authored closeout/status prose gets the same provider-token sweep
# the executor applies to tails/evidence/sidecars — hard FAIL; pattern
# classes pinned to redact.go's secretPatterns table, documented SMOKETEST
# fake allowlisted by extraction.
step "report-body secret gate self-test (summary pin + clean/dirty/fake battery)"
./scripts/check-report-secrets.sh --self-test

step "report-body secret gate (docs/status prose vs secretPatterns)"
./scripts/check-report-secrets.sh

# Orphaned-guard audit (15-39 report c7/f5, e1): every check-*/smoke script
# must be wired (this file, ci.yml, or flake.nix) — the check-webui-css
# lesson generalized into a gate.
# Fleet convention (2026-10-24, TODO 01-12 §e7/§g2): countable gate
# summaries are PINNED, not advisory — the self-test fails here, not at the
# next silent counter rot. Self-test FIRST (dep-bump pattern).
step "check-guard-wiring self-test (guard-wiring summary + negative counter battery)"
./scripts/check-guard-wiring.sh --self-test

step "guard-wiring check (no orphaned check-*/smoke scripts)"
./scripts/check-guard-wiring.sh

# Module-loop capture audit: every `for m in $mods` loop in this file and
# ci.yml must be fed by the for-each-module.sh enumeration — a revert to
# word-position substitution would silently drop new sub-modules from the
# gates (TODO_LIST 2026-09-19 07:00 verify window row).
step "module-loop capture check (for-each-module feed)"
./scripts/check-module-loop-capture.sh

# Negative-test fixtures: every failure class fires through the gate and
# INCOMPLETE/STALE survive precedence (00-10 report §f1).
step "asset-archive ghost check self-test (failure-class pin)"
./scripts/check-ghost-archives.sh --self-test
step "asset-archive ghost check"
./scripts/check-ghost-archives.sh

step "TODO_LIST honesty self-test (advisory/structural exit semantics pin)"
./scripts/check-todo-list.sh --self-test

step "TODO_LIST honesty check"
./scripts/check-todo-list.sh

# Landed-but-unticked sweep (dispatch 000001a19e59e52e219b2608422000000000,
# TODO row 1292): probes open rows' backticked symbols at HEAD and prints
# advisory candidates — the report, not a gate red.
step "landed-but-unticked sweep self-test (summary pin + negative counter battery)"
./scripts/check-unticked.sh --self-test

step "landed-but-unticked sweep (advisory candidates over open TODO rows)"
./scripts/check-unticked.sh

step "FEATURES/ROADMAP cross-check"
./scripts/check-features-roadmap.sh

# Pareto M4: FEATURES rows citing CI run ids must cite GREEN runs — a red
# citation means the feature table claims evidence that no longer holds.
step "FEATURES CI-freshness check"
./scripts/check-features-ci.sh

# FEATURES pinned-version gate (2026-12-12 done-prompt window §f1): every
# `<module-path> vX.Y.Z` claim re-derives from a go.mod require — the two
# stale hand-pins (templ-components v1.17.0, go-health-dashboard v0.8.1)
# survived ~11 minor versions with no gate; a dep bump that outdates a
# claim now fails here, forcing the doc sync in the same change.
step "FEATURES pinned-version check"
./scripts/check-features-versions.sh

# Advisory (Pareto M5): cqrs-lint over internal/journal/cqrs, the ADR-0014
# go-cqrs-lite seam (.cqrs-lint.json pins the read-only/library intent).
# Provenance: cmd/cqrs-lint/v4 in the OWNER-LOCAL go-cqrs-lite checkout — not
# a flake input, so the step SKIPs without it. NON-BLOCKING by decision
# (TODO row, 08-00 §c1 / 08-21 §c1): a hard-gate flip needs (a) a soak
# window of clean CI runs and (b) a hermetic tool source (flake input or
# nix package) — both are separate rulings, do not flip silently here.
step "cqrs-lint (advisory)"
if [ -d "${HOME}/projects/go-cqrs-lite/cmd/cqrs-lint/v4" ]; then
	if (cd "${HOME}/projects/go-cqrs-lite/cmd/cqrs-lint/v4" && go build -o /tmp/cqrs-lint-bin .) &&
		/tmp/cqrs-lint-bin internal/journal/cqrs; then
		echo "cqrs-lint clean"
	else
		echo "ADVISORY (non-blocking): cqrs-lint reported findings or failed to build/run"
	fi
else
	echo "SKIP: local go-cqrs-lite checkout not found (${HOME}/projects/go-cqrs-lite)"
fi

# Budget-meter smoke (2026-11-13 done-prompt report f12): boots
# `tq serve --daily-budget N` against its own scratch TQ_DB and asserts the
# rendered stats page carries the live budget meter — the CLI flag →
# webui.Config → BudgetView wire end to end in a real binary. Wired 2026-11-23
# when guard-wiring flagged the smoke orphaned (wire or delete; it is a real
# wire proof).
step "budget-meter smoke (daily-budget wire, self-scratch DB)"
./scripts/smoke/budget-meter.sh

# OTEL span smoke (2026-12-12 done-prompt report f4): boots `tq serve` with
# TQ_OTEL=console over its own scratch TQ_DB and asserts the readmodel
# projectionhost's spans reach the console exporter — the F003 waiver
# retirement's evidence kept reproducible after refactors.
step "otel-span smoke (TQ_OTEL=console projection spans, self-scratch DB)"
./scripts/smoke/otel-spans.sh

# --- CI nix job, on a fully tracked tree ------------------------------------
# Flakes only see git-tracked files, so stage everything first and then prove
# no untracked stragglers remain BEFORE nix sees the tree. Measuring nix on a
# different tree than the one pushed was the red-master root cause; staging
# makes the local nix gates see exactly the working tree being pushed.

step "stage tree for nix (git add -A)"
git add -A
strays="$(git ls-files --others --exclude-standard)"
if [ -n "$strays" ]; then
	echo "$strays"
	echo "FAIL: untracked files remain after git add -A"
	exit 1
fi

step "nix build"
nix build

step "nix flake check"
nix flake check

# A swallowed build once produced an empty-but-"successful" output path;
# the binary existing is the cheap proof the build delivered something.
test -x result/bin/tq || {
	echo "FAIL: nix build left no binary at result/bin/tq"
	exit 1
}

echo
echo "ALL CI GATES GREEN — this exact tree is what CI will see. Safe to push."
