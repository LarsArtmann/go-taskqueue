#!/usr/bin/env bash
# OTEL span smoke (2026-12-12 done-prompt window §f4): boots `tq serve`
# with TQ_OTEL=console against a scratch journal, enqueues tasks, and
# asserts the readmodel projectionhost's spans land on stderr —
# `projectionhost.handle_event` + `projectionhost.drain` per folded fact
# (the F003 waiver retirement's evidence, captured once live 2026-12-12 and
# previously quoted only in .cqrs-lint.json comments — this smoke keeps it
# reproducible after refactors).
#
# TQ_BIN points at a prebuilt binary; unset, the script builds from source.
set -euo pipefail
cd "$(dirname "$0")/../.."
REPO_ROOT="$(pwd)"

TMP="$(mktemp -d)"
# shellcheck source=_lib.sh
source "$(dirname "$0")/_lib.sh"
SMOKE_FAILED=""
fail_smoke() {
	SMOKE_FAILED=1
	echo "FAIL: $*" >&2
	[ -f "$TMP/serve.log" ] && {
		echo "--- $TMP/serve.log (tail) ---" >&2
		tail -n 40 "$TMP/serve.log" >&2 || true
	}
	exit 1
}
cleanup() {
	stop_serve
	if [ -n "$SMOKE_FAILED" ] || [ "${OTEL_SMOKE_KEEP:-}" = "1" ]; then
		echo "TMP kept for autopsy: $TMP" >&2
		return
	fi
	rm -rf "$TMP"
}
trap cleanup EXIT

if [ -n "${TQ_BIN:-}" ]; then
	echo "== using prebuilt tq: $TQ_BIN"
	cp "$TQ_BIN" "$TMP/tq"
	chmod +x "$TMP/tq"
else
	echo "== build tq"
	"$REPO_ROOT/scripts/build-tq.sh" "$TMP/tq"
fi

export TQ_DB="$TMP/tasks.db"
export TQ_OTEL=console

PORT="${OTEL_SMOKE_PORT:-$(free_port)}"

echo "== serve with TQ_OTEL=console (spans stream to stderr = serve.log)"
scratch_serve "$TMP/tq" "$TMP/serve.log" --addr "127.0.0.1:$PORT"
wait_dashboard "$TMP/serve.log" || fail_smoke "tq serve never logged 'dashboard on'"

echo "== enqueue 2 tasks (each enqueue is one fact the fold must handle)"
"$TMP/tq" enqueue --type sh --project otel-smoke --payload "echo one" || fail_smoke "enqueue one failed"
"$TMP/tq" enqueue --type sh --project otel-smoke --payload "echo two" || fail_smoke "enqueue two failed"

echo "== assert the projectionhost spans appear in the console exporter output"
found_event=""
found_drain=""
found_projection_name=""
for _ in $(seq 1 60); do
	grep -q "projectionhost.handle_event" "$TMP/serve.log" 2>/dev/null && found_event=1
	grep -q "projectionhost.drain" "$TMP/serve.log" 2>/dev/null && found_drain=1
	grep -q "readmodel" "$TMP/serve.log" 2>/dev/null && found_projection_name=1
	[ -n "$found_event" ] && [ -n "$found_drain" ] && [ -n "$found_projection_name" ] && break
	sleep 0.5
done
[ -n "$found_event" ] || fail_smoke "projectionhost.handle_event span never appeared (fold worker emitted nothing)"
[ -n "$found_drain" ] || fail_smoke "projectionhost.drain span never appeared"
[ -n "$found_projection_name" ] || fail_smoke "readmodel projection name never appeared in span attributes"

echo "smoke ok: TQ_OTEL=console serves export projectionhost.handle_event + projectionhost.drain spans with the readmodel projection name"
