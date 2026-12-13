#!/usr/bin/env bash
# Closeout-report presence gate (2026-12-12 done-prompt window §f2): every
# Task-Queue-ID footer commit inside the lookback window names a queue task;
# that task's close contract owes a docs/status/tasks/<ts>_task-<id>.md
# closeout report. A footer commit whose task id has NO report file is a
# closeout-less completion — the live instance: task
# 000001a265ce9c67bef4431ae5c100000000 completed 2026-12-12 with four footer
# commits and zero report (first since the row-1116 retro-closeout
# precedent).
#
# Advisory by decision (2026-12-12 window §g2, TODO row 2355): the hard-gate
# flip and any exemption class for docs-only/policy tasks ride the owner
# ruling — this gate only WARNs, it never blocks.
#
# Scope: hex task ids only (`^[0-9a-f]{20,}$`) — session-scope slugs
# (20261011-a4-…), `none (…)` and other prose trailer values are exempt.
# Report matching is PREFIX-based on the first 20 hex chars (the dispatch
# payload once carried a 37-char id with an extra trailing zero — 12-12
# window §a note — so exact-match greps would false-positives).
#
# Countable-gate convention: the end-of-run summary is PINNED and the
# negative battery runs through --self-test with the
# TQ_CLOSEOUT_TRAILERS_FILE (fixture trailer ids, one per line) and
# TQ_CLOSEOUT_TASKS_DIR (fixture tasks dir) env hooks — no git needed.
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1

LOOKBACK="${TQ_CLOSEOUT_LOOKBACK:-7.days}"
tasks_dir="${TQ_CLOSEOUT_TASKS_DIR:-docs/status/tasks}"

# collect_ids: distinct hex task ids from Task-Queue-ID trailers of commits
# inside the lookback window. Fixture file overrides (self-test).
collect_ids() {
	if [ -n "${TQ_CLOSEOUT_TRAILERS_FILE:-}" ]; then
		cat "$TQ_CLOSEOUT_TRAILERS_FILE"
	else
		git log --since="$LOOKBACK" --format='%(trailers:key=Task-Queue-ID,valueonly)'
	fi |
		sed 's/^[[:space:]]*//; s/[[:space:]]*$//' |
		grep -E '^[0-9a-f]{20,}$' |
		sort -u
}

run_gate() {
	local id present=0 missing=0
	while IFS= read -r id; do
		[ -n "$id" ] || continue
		if ls "$tasks_dir" 2>/dev/null | grep -q "task-${id:0:20}"; then
			present=$((present + 1))
		else
			missing=$((missing + 1))
			echo "CLOSEOUT MISSING: task $id (footer commits inside lookback; no $tasks_dir/<ts>_task-<id>.md report; advisory — hard-gate flip + exemption class ride the owner ruling, TODO row 2355)"
		fi
	done < <(collect_ids)
	echo "closeout presence: $present present / $missing missing (lookback $LOOKBACK)"
	echo "advisory (WARN-only; closeout-less-completion ruling is TODO row 2355) — continuing"
	exit 0
}

if [ "${1:-}" = "--self-test" ]; then
	tmp="$(mktemp -d)"
	trap 'rm -rf "$tmp"' EXIT
	self_abs="$(cd "$(dirname "$0")" && pwd)/$(basename "$0")"
	mkdir -p "$tmp/tasks"
	# Fixture ids: one WITH a closeout file, the 37-char extra-trailing-zero
	# variant of the same id (its prefix-20 resolves onto the same report —
	# the prefix-match contract), one session slug and one prose value (both
	# exempt by the id-shape filter).
	: >"$tmp/tasks/2026-12-12_14-29_task-000001a26a151cec824a5aab944600000000.md"
	: >"$tmp/tasks/2026-12-11_09-00_task-000001a265ce9c67bef4431ae5c100000000.md"
	cat >"$tmp/trailers.txt" <<'EOF'
000001a26a151cec824a5aab944600000000
000001a265ce9c67bef4431ae5c1000000000
20261011-a4-prompt-rewrite
none (session report finalization, no queue task)
EOF
	rc=0
	out="$(TQ_CLOSEOUT_TRAILERS_FILE="$tmp/trailers.txt" TQ_CLOSEOUT_TASKS_DIR="$tmp/tasks" "$self_abs" 2>&1)" || rc=$?
	if [ "$rc" -ne 0 ]; then
		echo "closeout-presence self-test FAIL: advisory gate must exit 0, got rc=$rc"
		echo "$out"
		exit 1
	fi
	if ! grep -q 'closeout presence: 2 present / 0 missing' <<<"$out"; then
		echo "closeout-presence self-test FAIL: summary pin wrong (want '2 present / 0 missing'):"
		echo "$out"
		exit 1
	fi
	# Negative path: a footered id with NO matching report file warns and
	# counts; slug/prose ids stay exempt.
	cat >"$tmp/trailers.txt" <<'EOF'
000001a2deadbeefcafe0123456789abcdef000
20261011-a4-prompt-rewrite
none (plan C3, docs/planning/x.md)
EOF
	out="$(TQ_CLOSEOUT_TRAILERS_FILE="$tmp/trailers.txt" TQ_CLOSEOUT_TASKS_DIR="$tmp/tasks" "$self_abs" 2>&1)"
	if ! grep -qF 'CLOSEOUT MISSING: task 000001a2deadbeefcafe0123456789abcdef000' <<<"$out"; then
		echo "closeout-presence self-test FAIL: missing-report branch line missing:"
		echo "$out"
		exit 1
	fi
	if ! grep -q 'closeout presence: 0 present / 1 missing' <<<"$out"; then
		echo "closeout-presence self-test FAIL: negative summary pin wrong (want '0 present / 1 missing'):"
		echo "$out"
		exit 1
	fi
	if grep -q '20261011-a4\|none (plan' <<<"$out"; then
		echo "closeout-presence self-test FAIL: slug/prose ids leaked into the check:"
		echo "$out"
		exit 1
	fi
	echo "closeout-presence self-test ok (summary + missing/present/prefix-match/slug-exempt/prose-exempt branches pinned, advisory rc=0)"
	exit 0
fi

run_gate
