#!/usr/bin/env bash
# Installs the docs-honesty pre-commit hook (round-10 T25) and the
# Task-Queue-ID commit-msg trailer guard (plan Round 11 T10): every commit
# must keep docs/status/*.md fully indexed with honest DATE rows, TODO_LIST.md
# must not gain unblocked owner-gated items, a staged app.css must be
# the minified tailwind artifact (2026-09-13 css drift guard), and a
# commit message carrying a
# Task-Queue-ID trailer must carry exactly ONE, well-formed, and sit in
# the FINAL trailer block — a duplicate or malformed footer silently
# corrupts the queue↔git cross-reference (the f26 three-ID cluster is the
# cautionary tale), and a footer placed above an attribution block
# (Crush/Co-Authored-By) is invisible to git's trailer parser and so to
# the queue's commit derivation (04-13 §d3; 04-31 §f8). Catches the
# failure classes of 2026-09-08/09/10 at WRITE time instead of gate time.
# Idempotent; uninstall with: rm .git/hooks/pre-commit .git/hooks/commit-msg
set -euo pipefail
cd "$(dirname "$0")/.."

pre_commit=".git/hooks/pre-commit"

cat >"$pre_commit" <<'EOF'
#!/usr/bin/env bash
# Installed by scripts/install-pre-commit.sh — local docs-honesty guard
# + app.css drift guard (2026-09-13). Checks run sequentially: the old
# `exec A && exec B` chain never reached B (exec replaces the shell), so
# the TODO gate was dead code until now.
./scripts/check-status-index.sh || exit 1
./scripts/check-todo-list.sh || exit 1

# app.css drift guard: fires ONLY when app.css is staged. Mechanism
# decision (facade-adoption plan T6): pre-commit hook, not a daemon
# path-exclusion — the daemon's config is not repo-owned; hooks are, and
# the installer is the established write-time-guard pattern. With nix:
# the staged file must be byte-equal to what `nix run .#webui-css`
# rebuilds (on drift the rebuild lands on disk, the commit blocks —
# re-stage and retry). Without nix: a line-count heuristic (the
# 2026-09-11 incident shipped a 6,302-line unminified rebuild; the
# minified artifact is a handful of lines).
if git diff --cached --name-only --diff-filter=ACMR | grep -qx 'internal/webui/static/app.css'; then
	css=internal/webui/static/app.css
	if command -v nix >/dev/null 2>&1; then
		before="$(mktemp)"
		cp "$css" "$before"
		if ! nix run .#webui-css; then
			echo "FAIL: nix run .#webui-css failed — cannot verify the staged app.css" >&2
			exit 1
		fi
		if ! diff -q "$before" "$css" >/dev/null; then
			echo "FAIL: staged app.css is not what nix run .#webui-css produces." >&2
			echo "  The rebuilt artifact is now on disk — re-stage it and retry the commit." >&2
			exit 1
		fi
	else
		lines="$(wc -l <"$css")"
		if [ "$lines" -gt 40 ]; then
			echo "FAIL: staged app.css has $lines lines — that is an unminified rebuild." >&2
			echo "  Run nix run .#webui-css, re-stage, retry (full byte gate: scripts/check-webui-css.sh)." >&2
			exit 1
		fi
	fi
fi

# Zero-byte source guard (2026-11-02): a footer-less daemon sweep once
# committed an EMPTY internal/executor/statusresume.go (c785820d) that
# broke every executor module gate for ~20 minutes. A zero-byte staged
# source file is never a legitimate commit. Quarantine (move aside into
# .git/zero-byte-quarantine/ — outside the tree, invisible to the next
# sweep) + refuse: the commit that would ship the empty file is blocked,
# the tree self-heals on the next sweep, and the bytes (none) are kept
# inspectable. Scope: staged ADDITIONS of *.go/*.templ/*.sh only — a
# modification can never empty an existing file without the deletion
# filter catching it, and non-source empty files (e.g. .gitkeep) are
# legitimate.
zero_byte_quarantine=".git/zero-byte-quarantine"
while IFS= read -r zf; do
	if [ -e "$zf" ] && [ ! -s "$zf" ]; then
		mkdir -p "$zero_byte_quarantine"
		qts=$(date +%Y%m%dT%H%M%S)
		qname="${qts}_$(printf '%s' "$zf" | tr / _)"
		mv "$zf" "$zero_byte_quarantine/$qname"
		echo "FAIL: staged source file is ZERO-BYTE: $zf" >&2
		echo "  Quarantined to $zero_byte_quarantine/$qname" >&2
		echo "  A zero-byte source file breaks every module gate ('expected 'package', found 'EOF'" >&2
		echo "  class). If this was intentional (rare), restore the file from the quarantine" >&2
		echo "  path, give it content, and re-stage. The next sweep sees a clean tree." >&2
		exit 1
	fi
done < <(git diff --cached --name-only --diff-filter=A | grep -E '\.(go|templ|sh)$' || true)

# Facade-parity gate (ADR-0016, row 1885): "parity BEFORE staging" was
# memory-enforced until the 9c07fce1 skew landed 2 MISSING-ALIAS findings
# unnoticed. Fires only when staged paths touch a facade module dir; the
# gate itself is go/parser over the pinned pairs (~0.2s warm).
if git diff --cached --name-only | grep -qE '^(task|journal|queue|executor|worker)/'; then
	if ! ./scripts/check-facade-parity.sh >/dev/null 2>&1; then
		echo "FAIL: staged changes touch a facade module dir but facade parity is BROKEN:" >&2
		./scripts/check-facade-parity.sh >&2 || true
		echo "  Add the missing re-export alias in the SAME commit (ADR-0016: every new internal export gains its facade alias in the same change)." >&2
		exit 1
	fi
fi

exit 0
EOF
chmod +x "$pre_commit"

commit_msg=".git/hooks/commit-msg"

cat >"$commit_msg" <<'EOF'
#!/usr/bin/env bash
# Installed by scripts/install-pre-commit.sh — Task-Queue-ID trailer guard.
# The footer is the queue↔git cross-reference: EXACTLY ONE per commit, and
# it must be a verbatim queue-assigned task ID (hex, 16+ chars). Multiple
# or malformed footers make `tq facts`/`tq show` commits-per-ID ambiguous.
# It must ALSO sit in the FINAL trailer block: git's trailer parser — the
# queue's `%(trailers)` commit-derivation channel (executor.GitLogScanner)
# — reads only the last paragraph, so a footer above an attribution block
# (Crush/Co-Authored-By) never attributes and invites re-dispatch (git
# >= 2.15, the same floor as the queue's trailer scanning). And the footer
# must be the LAST non-empty (non-comment) line: a footer followed by
# another trailer still parses but breaks the footer-as-final-line
# contract (2026-10-14 05-16 report §d1/§e1/§f4).
msg="$1"

count=$(grep -ciE '^Task-Queue-ID:' "$msg" || true)

if [ "$count" -gt 1 ]; then
	echo "FAIL: $count Task-Queue-ID trailers in the commit message — exactly one allowed" >&2
	grep -inE '^Task-Queue-ID:' "$msg" >&2
	exit 1
fi

if [ "$count" -eq 1 ]; then
	value=$(grep -iE '^Task-Queue-ID:' "$msg" | head -1 | cut -d: -f2- | tr -d '[:space:]')
	if ! echo "$value" | grep -qE '^[a-f0-9]{16,}$'; then
		echo "FAIL: Task-Queue-ID trailer value '$value' is not a queue task ID (hex, 16+ chars)" >&2
		echo "  Copy the ID VERBATIM from the task prompt (never merge or pick between IDs)." >&2
		exit 1
	fi

	last=$(grep -vE '^#' "$msg" | grep -v '^[[:space:]]*$' | tail -1)
	if ! echo "$last" | grep -qiE '^Task-Queue-ID:'; then
		echo "FAIL: the Task-Queue-ID footer is not the LAST non-empty line of the message" >&2
		echo "  Last line: $last" >&2
		echo "  Move the footer to dead last, AFTER any Generated-with/Assisted-by" >&2
		echo "  block — a footer stranded above attribution is invisible to git trailers" >&2
		grep -inE '^Task-Queue-ID:' "$msg" >&2
		exit 1
	fi

	if ! parsed="$(git interpret-trailers --parse "$msg" 2>&1)"; then
		echo "FAIL: git interpret-trailers --parse failed (git >= 2.15 required — the same floor as the queue's trailer scanning):" >&2
		echo "  $parsed" >&2
		exit 1
	fi
	if ! echo "$parsed" | grep -qiE '^Task-Queue-ID:'; then
		echo "FAIL: the Task-Queue-ID trailer is not in the FINAL trailer block of the message" >&2
		echo "  git's trailer parser — the queue's commit-attribution channel — reads only" >&2
		echo "  the last paragraph, so a footer above an attribution block (Crush/" >&2
		echo "  Co-Authored-By) is invisible and the task will re-dispatch. Move the" >&2
		echo "  footer so it is the last line of the message, after the attribution." >&2
		grep -inE '^Task-Queue-ID:' "$msg" >&2
		exit 1
	fi
fi

exit 0
EOF
chmod +x "$commit_msg"

# Pre-push push-timing guard (push-timing contract, pinned by check-push-timing.sh --self-test): refuse pushing footer-less
# `chore:` daemon commits with an AUTHOR date younger than TQ_PUSH_MIN_AGE
# (default 600s; committer dates are rebase-reset, so they cannot measure
# sweep age) —
# an in-flight task can still heal them (scripts/heal-daemon-sweep.sh);
# pushing mid-fold unattributes the sweep's substance permanently
# (c7e95833 class, 2026-10-15 00-44 report d1/g1). The bytes are pinned
# by `scripts/check-push-timing.sh --self-test` in ci-local.
pre_push=".git/hooks/pre-push"

cat >"$pre_push" <<'EOF'
#!/usr/bin/env bash
# Installed by scripts/install-pre-commit.sh — push-timing guard.
./scripts/check-push-timing.sh
EOF
chmod +x "$pre_push"

echo "installed $pre_commit (status-index + TODO + app.css gates), $commit_msg (Task-Queue-ID trailer guard), and $pre_push (push-timing guard)"
