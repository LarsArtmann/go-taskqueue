# Status Report — 2026-12-11 — git-sync push failure cured + push-timing guard rebase fix

**Scope line.** This session VERIFIED: the failed `git sync` diagnosis chain (live `git
rev-list`/`git cat-file`/`rev-parse` reproduction of the `Invalid revision range` error), the
guard change (`scripts/check-push-timing.sh --self-test` run green in-session, output pinned
below), the push itself (`git town continue` → `push-timing summary: 11 commits checked,
0 refused` → `f180d36f..4011b0db master -> master`), final tree state (`git status -sb`:
`## master...origin/master`, clean; `git town status`: "finished successfully"), and the
guard's first live foreign-case verdict (`./scripts/check-push-timing.sh --check 08b545b6` →
`ALLOWED (age=7991s)`). This session did NOT verify: the full `ci-local.sh` battery, shellcheck
(`check-script-syntax.sh`) over the two edited scripts, `install-pre-commit.sh` end-to-end in a
scratch clone, the file CONTENTS of the 10 rebased daemon commits and 2 pulled remote commits
I pushed (age/subject checked, diffs not read), the two dependabot branch updates seen at
fetch, and the intent behind the foreign `flake.lock` sweep `08b545b6` — all listed in §c/§f.
No Go code changed; no test suite besides the gate's `--self-test` was exercised because no
Go surfaces were touched. Pinned at report time: `4011b0db`.

## Session narrative (receipts)

1. User's `git sync` had failed ~31 min earlier: `[master] git push` →
   `fatal: Invalid revision range f180d36f…..749c2d1b…` → unfinished git-town state. (749c2d1b→08b545b6: that sweep's post-rebase counterpart, identical flake.lock content; fork pair verified 2026-12-13)
2. First diagnosis WRONG: `git rev-parse` exit-0 on both SHAs led me to state "both SHAs exist
   locally". `rev-parse` passes full 40-hex SHAs through WITHOUT checking object existence;
   `git cat-file -t f180d36f` → `could not get object info`. The SHA was the REMOTE's tip,
   never fetched. Retracted in-session; the trap is not yet written down anywhere durable (§f1).
3. Reproduced the hook death exactly: `printf '<local> <remote>' | .git/hooks/pre-push` → rc=128,
   because the pre-push hook walks `git rev-list <remote-sha>..<local-sha>` and rev-list needs the
   objects. `git fetch origin` cured it and revealed divergence: master ahead 10 (daemon sweeps),
   behind 2 (`f180d36f`, `10494967`, both `test(fuzz): grow nightly seed corpora`).
4. `git town abort` → unknown command (this git-town only has `undo`/`continue`/`skip`; the
   failure text had said so). `git town undo` cleared the stale state correctly (refused master
   as perennial, no damage).
5. Fresh `git sync`: rebase landed, then the push-timing guard refused ALL 10 commits as
   "1s old" (`push-timing summary: 10 commits checked, 10 refused`). Root cause: the guard
   measured sweep age by **committer** date (`%ct`), and every rebase resets committer dates to
   now — author dates (the real sweep ages, 2663s–368537s) are preserved. A diverged sync with
   unpushed daemon history could NEVER push first-try under the old gate.
6. Fix (commit `4011b0db`, 3 files, +39/−7): `%ct` → `%at` in `check_commit` and the `--check`
   path; header + installer comments document the author-date contract; self-test gains a
   rebased-class fixture (past-window author + fresh committer → must be ALLOWED), the
   mid-history range-walk pin moves 4→5 commits checked, summary line gains the rebased leg.
   Self-test output pinned:
   `push-timing self-test ok (summary format pin + range-walk battery: backdated allowed, fresh
   refused, healed allowed, rebased old-author/fresh-committer allowed, mid-history fresh under
   allowed tip refused, new-branch zero-remote refused; --check dry-run: refused with age+heal,
   allowed pin, unknown sha exit 2)`.
7. Daemon race, third live occurrence: my three edits were swept footer-less
   (`9e3813b4` check-push-timing.sh, `5f7c3864` install-pre-commit.sh, `e13a7798` CHANGELOG.md; squashed into the attributed fix commit: 9e3813b4→4011b0db, 5f7c3864→4011b0db, e13a7798→4011b0db — per-file stats identical, verified 2026-12-13)
   before I could commit. The 4th sweep in the span, `08b545b6` (flake.lock, author age 7991s),
   was FOREIGN (not mine) and was left untouched per the never-revert-foreign-work rule. My three
   were squashed via `git reset --soft HEAD~3` + one attributed commit `4011b0db` (contiguous,
   exactly-mine, unpushed).
8. `git town continue` → push green: `11 commits checked, 0 refused` (10 rebased sweeps by author
   age, foreign sweep by 7991s author age, fix commit by non-daemon subject) →
   `f180d36f..4011b0db master -> master`. Tags up-to-date. Sync finished successfully.

## a) FULLY DONE

- **Failed `git sync` cured end-to-end** — diagnosed (two stacked causes), fetched, state
  cleared, re-synced (rebase), fixed, pushed `f180d36f..4011b0db`; `git town status`: finished
  successfully; working tree clean, master == origin/master.
- **Push-timing guard root-cause fix** (`4011b0db`): sweep age = author date (`%at`) in both
  code paths, contract documented in the script header and `scripts/install-pre-commit.sh`
  comment. Heal-window semantics unchanged: a genuinely fresh sweep is still refused.
- **Self-test battery extended** with the rebase class (new fixture, new assertion, range-walk
  summary pin 4→5, summary-line pin updated) — ran green in-session (output pinned above).
- **CHANGELOG** `### Internal` row added (O14-compliant: repo-internal tooling, no operator
  surface).
- **Daemon-theft recovery**: my three swept edits squashed into the attributed fix commit;
  foreign `flake.lock` sweep preserved untouched.
- **Guard validated on its first live foreign case**: `--check 08b545b6` →
  `ALLOWED (age=7991s)` — exactly the verdict the author-date semantics should give a 2.2h-old
  foreign sweep (the old `%ct` logic would have refused it if rebased).
- **Final state verified**: `git status -sb` clean + in sync; `git town status` clean.

## b) PARTIALLY DONE

- **Daemon-sweep-age concept alignment**: the guard now keys on author date, but
  `scripts/archive-evidence.sh:214` still identifies the daemon's sweep by `%ct` (with pinned
  smoke tests). Works for freshly-created commits (author==committer) but misreads rebased ones
  (committer > true creation). Same concept, two date fields = split brain — identified, NOT
  aligned (§f2). `heal-daemon-sweep.sh` has NO `%ct`/`%at` date gate (grepped) — unaffected.
- **Verification depth**: the gate's own `--self-test` is green, but the repo-level syntax/CI
  layers over the two edited scripts were never run (§f4/§f5): `check-script-syntax.sh`
  (shellcheck), `ci-local.sh` preflight (which invokes the self-test leg), and an end-to-end
  `install-pre-commit.sh` run proving the edited installer still emits a working hook.
- **Session learnings written down**: the rev-parse pass-through trap and the
  author-vs-committer rebase lesson live in this report and the script comments only — the
  AGENTS.md §Known Issues rows are NOT yet written (deferred to honor "report + wait"; §f1).
- **Session closeout convention**: interactive session, no TQ task, no `$TQ_RESULT_FILE`, so no
  `tq verdict` was recorded ("report without verdict = half-closeout" is task-scoped; whether
  interactive sessions need a documented closeout contract is owner question g2).

## c) NOT STARTED

- **Post-push content audit** of the 10 rebased daemon commits I pushed (age and subject
  verified, diffs never read) and of the 2 pulled remote fuzz commits (`f180d36f`,
  `10494967` — identical subjects, sanity unverified). §f7/§f8.
- **Dependabot triage**: fetch showed `origin/dependabot/go_modules/internal/queue/sqlitev4/
  minor-and-patch-f168878ca1` force-updated and two new dependabot branches. Untouched (§f10).
- **Guard triage UX**: an unknown remote-side SHA still dies as a raw `fatal: Invalid revision
  range` rc=128 with zero guidance ("remote moved — git fetch first"). The original failure
  mode, now understood, is still unfriendly (§f3, pending ruling g3).
- **Brutal-self-review series continuation**: last HTML episode `docs/reviews/
  2026-10-07_06-55_brutal-self-review.html` (2 months ago); this report is the session-scoped
  successor in `.md` per the user's explicit format instruction (the HTML kit was not used).

## d) TOTALLY FUCKED UP

- **The pre-fix push-timing guard design**: a guard that ages sweeps by committer date turns
  EVERY routine `git-town sync` over a diverged remote with unpushed daemon history into a
  guaranteed 10-minute push block ("1s old" on 44-minute-old sweeps). Live receipt this
  session: `10 commits checked, 10 refused`. FIXED in `4011b0db` — listed because the design
  class (a pinned guard blind to ordinary git history surgery) is what fucked up the user's
  push, not the sync itself.
- **The failure's triage UX**: the hook surfaced a raw git fatal for a missing remote-side
  object — nothing told the operator "the remote moved, fetch first". Cost: a stalled
  unfinished-sync state sitting 31 minutes plus this entire debugging session.
- **Daemon commit-theft, 3rd live occurrence** (after 2026-11-24's two): three mid-session
  edits swept footer-less within <60s each; recovery needed `reset --soft` history surgery.
  The owner-gated detection row (UNBLOCKED-OWNER-GATED in TODO_LIST) is still unbuilt and the
  class keeps hitting sessions — today it cost a squash and nearly cost attribution of a gate
  fix.
- **My own first diagnosis was wrong and I stated it as fact**: "both SHAs exist locally"
  (from rev-parse's pass-through). It was materially false; `cat-file` overturned it two calls
  later. No durable lesson exists yet (§f1). No other false claims: every number in the final
  summary (push range, self-test line, refusal counts) is a pinned command output.

## e) WHAT WE SHOULD IMPROVE (brutal answers)

- **What I forgot**: (1) the memory-write-at-discovery protocol — the two reusable lessons
  (rev-parse trap, `%at`-vs-`%ct` rebase behavior) should have gone to AGENTS.md when found,
  not been deferred; (2) the Edit→commit→battery ordering — I ran the self-test on a dirty tree
  (a hook had to warn me); (3) committing each edit batch immediately — the daemon's <60s sweeps
  are documented in AGENTS.md and I got robbed three times anyway; (4) inspecting WHAT I pushed.
- **Stupid we do anyway**: the heal window is a blunt age gate instead of fold-state awareness;
  the daemon takes STAGED files too, making any multi-edit session a theft victim; interactive
  sessions have no closeout contract while task sessions are heavily contracted.
- **What I could have done better**: batch the three edits into one `multiedit`+commit cycle;
  `git town --version` before inventing an `abort` subcommand; `cat-file -e` for existence;
  read the two remote commits before rebasing onto them.
- **What we should still improve**: one documented date-field doctrine ("daemon sweep age =
  AUTHOR date, committer date is rebase-reset") cited by every consumer (guard done;
  archive-evidence pending); friendly refusals in guards that can fail on repo-state rather
  than push-content.
- **Split brains**: exactly one found in scope — `%at` (guard, fixed today) vs `%ct`
  (archive-evidence.sh:214 + smoke pins). Not audited beyond the touched concept.
- **Ghost systems**: none found in scope; no ghost hunt was performed (out of the session's
  scope per instruction).
- **Scope-creep check**: "fix" the sync legitimately included the guard fix — the gate bug was
  the proximate blocker of the requested sync, the change is small, pinned, and self-tested.
  The CHANGELOG row and installer comment are its required companions (fleet gate-growth
  convention). No unrelated surface was touched.
- **Tests**: the countable-gate convention held — behavior change landed with its self-test
  pins in the same commit. Missing legs: unknown-remote-sha range case, and no repo-wide gate
  re-run yet.

## f) Up to 50 things we should get done next

Nothing below is harvested (owner: WAIT FOR INSTRUCTIONS). Every item carries `fresh:skip` so
the docs-gates annotate pass treats this list as pending owner review. Format: item — Impact /
Size. Items 1–12 are session-fresh; 13–30 are pre-existing live rows I witnessed firing this
session (cited, not re-minted).

1. <!-- fresh:skip --> Write the AGENTS.md §Known Issues rows: (a) `git rev-parse` passes full
   40-hex SHAs through without object-existence checks — existence needs `git cat-file -e`;
   (b) rebase resets committer dates, so any committer-date age logic misreads rebased history;
   (c) this git-town has no `abort` (undo/continue/skip only). Carries the agents-size budget
   twin in the same change (TestAgentsDocSizeGuard). — High / S
2. <!-- fresh:skip --> Align `scripts/archive-evidence.sh:214` (and its smoke pins) to
   author-date sweep detection or annotate the deliberate committer-date choice — closes the
   one split brain found. — Medium / S
3. <!-- fresh:skip --> Guard improvement per g3 ruling: unknown remote-side SHA → friendly
   refusal ("remote moved: git fetch") + self-test case, or bypass semantics if the owner rules
   never-block. — Medium / S
4. <!-- fresh:skip --> Run `check-script-syntax.sh` (shellcheck) + `bash -n` over
   `scripts/check-push-timing.sh` and `scripts/install-pre-commit.sh` at HEAD — my edits are
   `bash -n` clean but never shellchecked. — High / XS
5. <!-- fresh:skip --> Run the ci-local preflight battery once at HEAD to prove the changed
   gate's CI wiring (the battery invokes the push-timing self-test leg). — High / M
6. <!-- fresh:skip --> Scratch-clone end-to-end run of `install-pre-commit.sh` proving the
   edited installer still emits a valid pre-push hook. — Medium / S
7. <!-- fresh:skip --> Post-push audit: `git show --stat` over the 10 rebased daemon commits
   pushed this session — record what they touched. — Medium / S
8. <!-- fresh:skip --> Eyeball the two pulled fuzz commits (`f180d36f`, `10494967`, identical
   subjects) — intended rotation increments or an accidental double-push from the remote side?
   — Low / XS
9. <!-- fresh:skip --> Bump the commit-theft TODO row with the 3rd live occurrence receipt
   (2026-12-11: three footer-less sweeps of one session's edits, recovered by reset --soft
   squash). — Medium / XS
10. <!-- fresh:skip --> Triage the three dependabot branch updates seen at fetch (1
    force-updated sqlitev4, 2 new). — Low / S
11. <!-- fresh:skip --> Harvest this report's §f into TODO_LIST after owner review of g1–g3
    (docs-gates annotate cadence). — Medium / S
12. <!-- fresh:skip --> One doctrine line in AGENTS.md §Conventions once %ct consumers
    converge: "daemon sweep age = author date; committer date is rebase-reset and never a
    creation signal." — Low / XS
13. <!-- fresh:skip --> Cure the live `check-script-syntax` red at HEAD: shellcheck SC2034
    `newtip_sweep` at `scripts/heal-daemon-sweep.sh:542` (pre-existing, witnessed in this
    session's commit-hook output). — High / XS
14. <!-- fresh:skip --> `docs/status/README.md` INDEX BLOAT 436/400 — the ratified monthly
    digest ritual is due (witnessed in this session's hook output). — Medium / M
15. <!-- fresh:skip --> Guard ci-local's GOTOOLCHAIN derivation against minor-only floors
    (`GOTOOLCHAIN=go1.27` invalid; live 2026-11-29 receipt). — Medium / S
16. <!-- fresh:skip --> Cut release wave v0.4.3 (cmd/tq at-pins build drifts at HEAD). — High / L
17. <!-- fresh:skip --> `amend-mine.sh` atomic wrapper (stat-proves-mine + amend in ONE
    invocation) — adjacent to today's reset --soft surgery; both are stateless-across-calls
    hazards. — Medium / S
18. <!-- fresh:skip --> Chromium-cache receipt upgrade: run the real ci-local browser-gate step
    at HEAD + self-test the TQ_BROWSER_BIN resolution block. — Medium / S
19. <!-- fresh:skip --> DLQ window: "newest" definition ruling (created_at vs death time) + the
    newer-than-X hint. — Low / S
20. <!-- fresh:skip --> Rewrite the docs/status README O7 contradiction (closeout-index
    exemption clause vs the indexed-on-creation convention) to the ratified side. — Medium / S
21. <!-- fresh:skip --> Gate the agents-size reset lineage (const comment ↔
    docs/agents-size-resets.md ledger, with self-test fixtures). — Low / S
22. <!-- fresh:skip --> tq-edit-advice per-path note for `agentsDocMaxBytes` edits (comment
    line + ledger in the same commit). — Low / S
23. <!-- fresh:skip --> Re-run the dead-sha census: 11 dangling cites in foreign 2026-11-19/20
    status reports. — Medium / M
24. <!-- fresh:skip --> Wire `check-proxy-surface.sh` into `release.sh --push` post-push gates. — Medium / S
25. <!-- fresh:skip --> Pin the ci-local Store-implementability leg hermetic (GOPROXY=off). — Medium / S
26. <!-- fresh:skip --> Backfill dedup receipts onto the live receipt-less batch headers (row
    1921: 76 headers). — Low / M
27. <!-- fresh:skip --> Triage DEDUP-CLAIM-NO-RECEIPT false positives on DONE rows with honest
    prose receipts (row 1922). — Low / S
28. <!-- fresh:skip --> (from g2 once ruled) Document the interactive-session closeout contract
    or record the deliberate convention-free choice. — Low / XS
29. <!-- fresh:skip --> Consider healing semantics doc: `heal-daemon-sweep.sh` works on rebased
    sweeps fine (no date gate) — confirm and note in its header that post-rebase healing is
    supported, so nobody assumes the guard's age semantics bind it. — Low / XS
30. <!-- fresh:skip --> During the §f harvest, route items 13–30 by their existing TODO rows
    (most are already rowed — tick or extend, do not re-mint). — Low / XS

## g) Owner questions (cannot self-answer)

1. **`flake.lock` sweep `08b545b6`** (author age 7991s at push): was that ~2.2h-old flake.lock
   change an intentional re-pin by you or another agent session — and is any concurrent task
   still expecting to heal/fold it? I pushed it because the guard's author-age semantics
   (correctly) allow a sweep twice the heal window old, but intent is unknowable from the repo.
2. **Interactive-session closeout**: should non-TQ sessions (like this one) get a documented
   contract — `tq session begin/close`, an explicit no-verdict note, or stay convention-free?
   The "record `tq verdict` before session end" rule is task-scoped and I could only leave this
   report as a half-closeout by the letter of the convention.
3. **Unknown remote-side SHA in the pre-push guard**: when the advertised remote SHA is not in
   the local object store, should the guard (a) refuse with a friendly "remote moved — git
   fetch first" (safe; keeps the age check; blocks pushes during fetch→push races until a
   fetch lands), or (b) bypass the age check and let the push proceed (never blocks; but a
   fresh daemon sweep could slip through unguarded in exactly that race)? It's a pinned gate,
   so I want the semantics ruling before touching it.
