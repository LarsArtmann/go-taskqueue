#!/usr/bin/env bash
# webui-shot.sh — canonical UX-pass capture harness (2026-11-28 batch item 3).
#
# Captures the seeded dashboard as diffable PNG evidence instead of the
# ad-hoc /tmp screenshots a UX pass used to leave behind: dashboard light +
# dark, the board view, one real task detail page, and the 390px mobile
# viewport. Every capture is guarded against the dead-server blank class
# (check_png) and the guard's FAIL lines are pinned by --self-test.
#
# Outputs: $OUT_DIR (default: a fresh mktemp dir, printed on success) —
# pass OUT_DIR=docs/screenshots for the docs set.
# Browser: CHROME_BIN > PATH > /tmp/tq-chromium-shot (the canonical
# cached `nix build nixpkgs#chromium`, shared with ci-local's browser
# gates and the webui Go gates), else the recipe with a clear error.
# Ports: a concurrent agent's dashboard can hold any pinned port, so the
# default derives one from the script's PID; tq only prints "dashboard on
# <url>" after ITS socket is bound, so the URL line's presence is the
# proof the captured host is the seeded one (a bind failure prints an
# ERROR line and no URL — the guard below turns that fatal rather than
# photographing someone else's dashboard).
set -euo pipefail
cd "$(dirname "$0")/.."
REPO_ROOT="$(pwd)"

OUT_DIR="${OUT_DIR:-$(mktemp -d /tmp/webui-shots-XXXXXX)}"
mkdir -p "$OUT_DIR"

TMP="$(mktemp -d)"
trap '[ -n "${SERVE_PID:-}" ] && kill "$SERVE_PID" 2>/dev/null || true; rm -rf "$TMP"' EXIT

# A dead-server or error-page capture is a near-uniform small PNG; a real
# dashboard render at 1440px wide is orders of magnitude larger (task
# 000001a137f7cb2c §f1: the run used to print "wrote" and exit 0 on garbage).
MIN_PNG_BYTES="${MIN_PNG_BYTES:-20000}"

check_png() {
	local name="$1" path="$2"
	if [ ! -s "$path" ]; then
		echo "FAIL: $name capture missing or empty: $path (server down or renderer failed?)" >&2
		return 1
	fi
	local size
	size=$(wc -c <"$path")
	if [ "$size" -lt "$MIN_PNG_BYTES" ]; then
		echo "FAIL: $name capture is trivially small (${size} bytes < ${MIN_PNG_BYTES}) — likely a dead-server blank/error capture, not the dashboard" >&2
		return 1
	fi
}

# --self-test (fleet convention: countable gates pinned): check_png's FAIL
# lines via /tmp fixtures — tiny PNG against MIN_PNG_BYTES=999999 must fail
# with the trivially-small line, a missing file with the missing-or-empty
# line, and a large-enough fixture must pass. No browser, no server.
if [[ "${1:-}" == "--self-test" ]]; then
	tiny="$TMP/tiny.png"
	printf '\x89PNG\r\n\x1a\ntruncated-fixture' >"$tiny"
	# 25 bytes exactly (8-byte PNG signature + fixture text): pinned in the
	# FAIL-line assertion below.
	big="$TMP/big.png"
	head -c 30000 /dev/zero >"$big"
	local_rc=0
	out="$(MIN_PNG_BYTES=999999 check_png tiny "$tiny" 2>&1)" || local_rc=$?
	if [ "$local_rc" -ne 1 ]; then
		echo "FAIL: self-test trivially-small branch (want rc=1, got rc=$local_rc)" >&2
		printf '%s\n' "$out" >&2
		exit 1
	fi
	case "$out" in
	*"FAIL: tiny capture is trivially small (25 bytes < 999999)"*) ;;
	*)
		echo "FAIL: self-test trivially-small FAIL line not pinned" >&2
		printf '%s\n' "$out" >&2
		exit 1
		;;
	esac
	missing_rc=0
	out="$(MIN_PNG_BYTES=20000 check_png ghost "$TMP/nope.png" 2>&1)" || missing_rc=$?
	if [ "$missing_rc" -ne 1 ] || ! grep -q 'FAIL: ghost capture missing or empty' <<<"$out"; then
		echo "FAIL: self-test missing-file branch (want rc=1 + missing-or-empty FAIL line, got rc=$missing_rc)" >&2
		printf '%s\n' "$out" >&2
		exit 1
	fi
	if ! MIN_PNG_BYTES=20000 check_png big "$big" 2>/dev/null; then
		echo "FAIL: self-test positive branch (30k fixture must pass at MIN_PNG_BYTES=20000)" >&2
		exit 1
	fi
	echo "ok: check_png self-test (trivially-small FAIL line + missing-or-empty FAIL line + positive pass)"
	exit 0
fi

BROWSER="${CHROME_BIN:-}"
if [ -z "$BROWSER" ]; then
	for candidate in chromium chromium-browser google-chrome google-chrome-stable chrome-headless-shell; do
		if command -v "$candidate" >/dev/null 2>&1; then
			BROWSER="$candidate"
			break
		fi
	done
fi
if [ -z "$BROWSER" ] && [ -x /tmp/tq-chromium-shot/bin/chromium ]; then
	BROWSER=/tmp/tq-chromium-shot/bin/chromium
fi
if [ -z "$BROWSER" ] && command -v nix >/dev/null 2>&1; then
	echo "no browser found; realizing the pinned recipe: nix build nixpkgs#chromium -o /tmp/tq-chromium-shot" >&2
	if nix build nixpkgs#chromium -o /tmp/tq-chromium-shot >/dev/null 2>&1; then
		BROWSER=/tmp/tq-chromium-shot/bin/chromium
	fi
fi
if [ -z "$BROWSER" ]; then
	echo "error: no chromium-family browser found (set CHROME_BIN); captures need a real renderer" >&2
	echo "  fix (reproducible recipe, 2026-09-16 instrument-shot spike §a8): nix build nixpkgs#chromium -o /tmp/tq-chromium-shot && $0" >&2
	exit 1
fi

# A concurrent agent's dashboard can hold any pinned port; :0 + the
# printed URL sidesteps the race entirely — tq only prints "dashboard on
# <url>" after ITS socket is bound, so the captured host is provably the
# seeded one (a bind failure would print an ERROR line and no URL).
SHOTS_ADDR="${SHOTS_ADDR:-127.0.0.1:$((18000 + $$ % 20000))}"
SERVE_LOG="$TMP/serve.log"
"$REPO_ROOT/scripts/build-tq.sh" "$TMP/tq"
TQ_DB="$TMP/shots.db" "$TMP/tq" enqueue --type sh --project demo --payload '"true"' >/dev/null
"$TMP/tq" serve --db "$TMP/shots.db" --addr "$SHOTS_ADDR" >"$SERVE_LOG" 2>&1 &
SERVE_PID=$!

SERVE_URL=""
for _ in $(seq 1 30); do
	SERVE_URL="$(grep -oE 'http://[0-9.]+:[0-9]+' "$SERVE_LOG" 2>/dev/null | head -1 || true)"
	[ -n "$SERVE_URL" ] && break
	sleep 0.2
done 2>/dev/null || true
if [ -z "$SERVE_URL" ]; then
	echo "error: tq serve never printed a dashboard URL on $SHOTS_ADDR (bind failed? port held by another process?) — set SHOTS_ADDR=<addr> and retry; serve log:" >&2
	cat "$SERVE_LOG" >&2 || true
	exit 1
fi
if ! curl -sf "$SERVE_URL/" >/dev/null 2>&1; then
	echo "WARN: tq serve printed $SERVE_URL but never answered after the poll window — continuing; captures will fail with the underlying browser error" >&2
fi

shoot() {
	local name="$1" scheme="$2" size="$3" path_url="$4"
	local extra=()
	if [ "$scheme" != "auto" ]; then
		extra=(--force-prefers-color-scheme="$scheme")
	fi
	"$BROWSER" --headless --disable-gpu --no-sandbox \
		--window-size="$size" --screenshot="$OUT_DIR/$name.png" \
		"${extra[@]}" \
		"$SERVE_URL$path_url" >/dev/null 2>&1
	check_png "$name" "$OUT_DIR/$name.png"
	echo "wrote $OUT_DIR/$name.png"
}

shoot dashboard-light light 1440,2400 "/"
shoot dashboard-dark dark 1440,2400 "/"
shoot board-light light 1440,2400 "/?view=board"

# Detail page: a REAL task id from the seeded database (round-5 d1 — the
# old piped-JSON-fragment URL always 404'd).
if ! command -v jq >/dev/null 2>&1; then
	echo "error: jq needed to pick the detail task id" >&2
	exit 1
fi
DETAIL_ID="$(TQ_DB="$TMP/shots.db" "$TMP/tq" tasks --json 2>/dev/null | jq -r '.[0].id // empty')"
if [ -z "$DETAIL_ID" ]; then
	echo "error: no task in the screenshot database to open" >&2
	exit 1
fi
shoot task-detail light 1440,1200 "/task/$DETAIL_ID"

# Mobile: 390px viewport, the narrow-operator check the UX pass measured.
shoot dashboard-390 light 390,844 "/"

echo "captures complete: $OUT_DIR"
