#!/usr/bin/env bash
# FEATURES pinned-version gate: every `<module-path> vX.Y.Z` claim in
# FEATURES.md must re-derive from a go.mod require line. Version prose with
# no re-derivation rots silently — two stale pins (templ-components
# v1.17.0 vs actual v1.28.0, go-health-dashboard v0.8.1 vs v0.15.0)
# survived ~11 minor versions with no gate noticing (2026-12-12 done-prompt
# window §d7/§e6). A dep bump that outdates a FEATURES claim now fails
# here instead of at the next reader.
#
# Claim shape: a whitespace-delimited token ending ` vX.Y.Z` whose LEFT
# token is a Go module path — first segment carries a dot (a domain) and a
# `/` separates it from the path. `scripts/release.sh vX.Y.Z` (no domain
# segment) and `historical v0.3.0–v0.4.2` (no ` v` before the range, no
# module token) are prose, never claims.
#
# Derivation source: every go.mod in the repo (root + sub-modules,
# ADR-0011). A claim matches when SOME go.mod requires that exact module at
# that exact version (direct or `// indirect` — both reflect the selected
# graph). A version no go.mod requires is stale.
#
# Countable-gate convention: the end-of-run summary is PINNED and the
# negative battery runs through --self-test with the TQ_FEATURES_VERSIONS_FILE
# (fixture features doc) and TQ_FEATURES_VERSIONS_GOMOD (fixture dir holding
# go.mod files) env hooks.
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1

# extract_claims FILE: print `<module> <version>` per pinned claim, one per
# line. Module token = first segment dotted (domain) + slash + path; an
# optional closing backtick may sit between path and version (FEATURES
# writes \`module\` vX.Y.Z inside its tables); the ` vX.Y.Z` must follow.
extract_claims() {
	local f=$1
	grep -oE '[A-Za-z0-9_-]+\.[A-Za-z0-9_.-]+(/[A-Za-z0-9_./-]+)?`? v[0-9]+\.[0-9]+\.[0-9]+' "$f" 2>/dev/null |
		sed 's/` v/ v/; s/ v/ /'
}

# find_gomods: the derivation source — every go.mod in the repo, or the
# env-hooked fixture dir under --self-test.
find_gomods() {
	if [ -n "${TQ_FEATURES_VERSIONS_GOMOD:-}" ]; then
		find "$TQ_FEATURES_VERSIONS_GOMOD" -name go.mod
	else
		find . -name go.mod -not -path './.git/*'
	fi
}

# required_versions MODULE: the versions SOME go.mod requires MODULE at
# (comma-joined, deduped). Module metacharacters are escaped; the version
# is awk field 2 (the `// indirect` comment trails field 3+).
required_versions() {
	local module=$1 v gomod found=""
	local pattern="${module//./\.}"
	while IFS= read -r gomod; do
		while IFS= read -r v; do
			[ -n "$v" ] || continue
			case ",$found," in *",$v,"*) ;; *) found="${found:+$found,}$v" ;; esac
		done < <(grep -hE "^[[:space:]]*${pattern}[[:space:]]+v[0-9]+\.[0-9]+\.[0-9]+" "$gomod" 2>/dev/null | awk '{print $2}')
	done < <(find_gomods)
	[ -n "$found" ] && printf '%s\n' "$found"
	return 0
}

run_gate() {
	local features=$1 claim module version actual fail=0 seen=0
	while IFS= read -r claim; do
		[ -n "$claim" ] || continue
		seen=$((seen + 1))
		module="${claim% *}"
		version="${claim#* }"
		actual="$(required_versions "$module")"
		if [ -z "$actual" ]; then
			echo "STALE VERSION: $features cites $module v$version; no go.mod requires it (unpinned claim — derive from go.mod or drop the number)"
			fail=$((fail + 1))
			continue
		fi
		if ! grep -qx "v$version" <<<"$(tr ',' '\n' <<<"$actual")"; then
			echo "STALE VERSION: $features cites $module v$version; go.mod requires $actual"
			fail=$((fail + 1))
		fi
	done < <(extract_claims "$features")
	echo "features-versions: $seen claims checked / $fail stale"
	[ "$fail" -gt 0 ] && return 1
	return 0
}

if [ "${1:-}" = "--self-test" ]; then
	tmp="$(mktemp -d)"
	trap 'rm -rf "$tmp"' EXIT
	self_abs="$(cd "$(dirname "$0")" && pwd)/$(basename "$0")"
	mkdir -p "$tmp/mods/inner"
	# Fixture go.mods: lib at v1.28.0 (root direct + sub-module indirect —
	# both spellings must derive), inner at v2.0.1; `unpinned` required
	# nowhere.
	cat >"$tmp/mods/go.mod" <<'EOF'
module example.com/root

go 1.27

require (
	example.com/lib v1.28.0
	example.com/inner v2.0.1
)
EOF
	cat >"$tmp/mods/inner/go.mod" <<'EOF'
module example.com/inner/sub

go 1.27

require example.com/lib v1.28.0 // indirect
EOF
	# Fixture features doc: two matching claims, one stale-version claim
	# (the live 2026-12-12 instance shape: hand-pinned v1.17.0 vs go.mod
	# v1.28.0), one unpinned-module claim, plus the two prose decoys the
	# shape rule must skip (scripts/release.sh vX.Y.Z + the historical
	# en-dash range).
	cat >"$tmp/FEATURES.md" <<'EOF'
| A | themed with `example.com/lib` v1.28.0 |
| B | uses example.com/inner v2.0.1 |
| C | cites example.com/lib v1.17.0 |
| D | cites example.com/unpinned v9.9.9 |
| E | runner is scripts/release.sh vX.Y.Z — prose, not a claim |
| F | historical v0.3.0–v0.4.2 facade tags |
EOF
	rc=0
	out="$(TQ_FEATURES_VERSIONS_FILE="$tmp/FEATURES.md" TQ_FEATURES_VERSIONS_GOMOD="$tmp/mods" "$self_abs" 2>&1)" || rc=$?
	if [ "$rc" -ne 1 ]; then
		echo "features-versions self-test FAIL: want rc=1 (2 stale claims), got rc=$rc"
		echo "$out"
		exit 1
	fi
	if ! grep -qF 'cites example.com/unpinned v9.9.9; no go.mod requires it' <<<"$out"; then
		echo "features-versions self-test FAIL: unpinned-module branch line missing:"
		echo "$out"
		exit 1
	fi
	if ! grep -qF 'cites example.com/lib v1.17.0; go.mod requires v1.28.0' <<<"$out"; then
		echo "features-versions self-test FAIL: stale-version branch line missing:"
		echo "$out"
		exit 1
	fi
	if ! grep -q 'features-versions: 4 claims checked / 2 stale' <<<"$out"; then
		echo "features-versions self-test FAIL: summary pin wrong (want '4 claims checked / 2 stale'):"
		echo "$out"
		exit 1
	fi
	# Clean branch: all claims match, decoys skipped → rc=0.
	cat >"$tmp/FEATURES.md" <<'EOF'
| A | themed with `example.com/lib` v1.28.0 |
| B | uses example.com/inner v2.0.1 |
| E | runner is scripts/release.sh vX.Y.Z |
EOF
	rc=0
	out="$(TQ_FEATURES_VERSIONS_FILE="$tmp/FEATURES.md" TQ_FEATURES_VERSIONS_GOMOD="$tmp/mods" "$self_abs" 2>&1)" || rc=$?
	if [ "$rc" -ne 0 ] || ! grep -q 'features-versions: 2 claims checked / 0 stale' <<<"$out"; then
		echo "features-versions self-test FAIL: clean branch want rc=0 + '2 claims checked / 0 stale', got rc=$rc:"
		echo "$out"
		exit 1
	fi
	echo "features-versions self-test ok (summary pin + stale/unpinned/decoy/clean branches pinned)"
	exit 0
fi

features="${TQ_FEATURES_VERSIONS_FILE:-FEATURES.md}"
[ -f "$features" ] || {
	echo "MISSING: $features"
	exit 1
}

run_gate "$features"
