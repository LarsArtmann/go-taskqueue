> [!NOTE]
> This filing was drafted by GLM-5.3-flash via Crush from an AI-run investigation (surfaced by go-taskqueue's cqrs-lint runs over its subdirectory packages during the F004 waiver re-litigation, 2026-12-12), not at my request.
>
> - [ ] MANUALLY REVIEWED by `@Lars Artmann` at `[<date-time>]`

(All `file:line` cites against go-cqrs-lite `6115f036a`; repro outputs captured 2026-12-12.)

## Problem

`cqrs-lint <subdir>` fails the owner-policy gate with one `cqrs_lint.policy_waiver_duplicate` violation PER `policy.owner-waivers` entry whenever the repo-root `.cqrs-lint.json` holds the waivers and the lint target is a subdirectory of it. The root target `.` is clean, and the `policy` subcommand shows the same false duplicates for `--path <subdir>`.

Repro (scratch tree, one waiver):

```
/tmp/lint-repro/
  .cqrs-lint.json                 # rules.disable ["F004"] + disable-reasons + policy.owner-waivers [{F004, reason, until 2027-06-01}]
  internal/journal/cqrs/doc.go    # minimal stdlib-only package
```

`cqrs-lint internal/journal/cqrs` (installed build 669fd8d007, built 2026-12-07):

```
[Orchestration:cqrs_lint.policy_check_violations] owner policy violations:
[rejection:cqrs_lint.policy_waiver_duplicate] duplicate owner-waiver for F004:
```

With two waivers (F004 + F032) the same run reports both, one per entry. In the identical tree: `cqrs-lint .` → no policy violations; `cqrs-lint policy --path internal/journal/cqrs` → `owner policy: 2 violation(s)`; `cqrs-lint policy --path .` → `no violations`.

Not in the latest release: built from tag `cmd/cqrs-lint/v4/v4.22.2` (3c5ae95e0) and re-ran the same repro — clean on both targets. This is a regression on master since that tag.

## Root cause (source)

`policyViolations` merges the target's own waivers twice (`cmd/cqrs-lint/v4/policy_check.go:113-146`):

1. The ancestor sweep collects every clean ancestor config's `Policy.OwnerWaivers` (`policy_check.go:128-130`). For a subdirectory lint target the repo-root config IS an ancestor — `forEachAncestorConfig` starts at the lint directory's parent (`policy_check.go:153-181`).
2. The effective config's policy already carries those same root waivers, because the nearest config for a subdirectory target IS the root config — and the ancestor set is appended into it AGAIN (`policy_check.go:138-139`).
3. `liveWaivers` sees the second entry per rule ID and reports `waiverDuplicate` → `cqrs_lint.policy_waiver_duplicate` (`cmd/cqrs-lint/v4/pkg/policy/violations.go:110-112,167-179`).

The ancestor-scope judgment itself is correct; only the merge into the effective set duplicates. Introduced in a6165f42c (the ancestor sweep landed with `policy_check.go` and kept its shape through f8708f2c5's `pkg/policy` extraction); at v4.22.2 the check judged the single config, so nothing duplicated.

## Fix

Skip ancestor waivers for rules the effective config already waives — dedupe by rule ID when merging, first occurrence wins (the same shape `liveWaivers` applies). Either a helper-level dedupe or a `hasWaiver`-style check at the append site lands it. A root-config waiver set should satisfy the policy gate for subdirectory targets exactly as it does for the root target.

Consumer impact: every subdirectory lint run in a repo with locked-rule waivers fails the policy check with this noise today — go-taskqueue's cqrs-lint step is advisory, so it eats the noise, but the check is unusable as a hard gate for subdirectory targets until the merge dedupes.

💘 Generated with Crush
