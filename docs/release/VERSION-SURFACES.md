# Version-Surface Inventory

All the places a release version lives, and who must move when. The flake's
`checks.version-sync` covers only attr ↔ binary; everything else is verified
by `scripts/release.sh` gates or by hand (the flow itself is documented in
`RELEASE.md`). Status report 23:47 f27 asked for
this inventory (2026-09-10).

## The surfaces

| # | Surface            | Where                                                                                                                                                                                                                          | Current value (refreshed 2026-09-28, post-v0.3.0)                                                                                                                                                     | Verified by                                                                                                                               |
| - | ------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------- |
| 1 | Flake version attr | `flake.nix` `go-standard.version`                                                                                                                                                                                              | `"0.3.1"` (bumped ahead of tags — v0.3.1 not yet cut; latest root tag v0.3.0)                                                                                                                         | `nix flake check` `checks.version-sync` + `check-version-agreement.sh` (attr ↔ binary)                                                    |
| 2 | ldflags version    | `flake.nix` `ldflags` (`-X main.version=... -X main.vcsRev=<flake rev>`; the module attr is `ldflags` — a `buildFlagsArray` attr is silently dropped)                                                                          | #1 derived (single source — no second literal); vcsRev threads `self.dirtyShortRev or self.shortRev` so the nix-built binary prints its rev (`tq version` → `tq X.Y.Z (abc1234), go…`)                | same check: binary `tq version` must equal attr; rev makes deployed-binary identification one command (no store-path archaeology)         |
| 3 | Root tag           | git `vX.Y.Z`, annotated, on HEAD                                                                                                                                                                                               | `v0.3.0` (latest; `v0.1.0`, `v0.2.0` historical)                                                                                                                                                      | `scripts/release.sh` preconditions (forward-only, not pre-existing, clean tree, points at HEAD)                                           |
| 4 | Per-module tags    | every module dir (`internal/<mod>`, `internal/journal/cqrs`, `internal/queue/{sqlite,postgres}` + the five ADR-0016 facades; the `queue/{sqlite,postgres}` driver facades were retired 2026-11-23), `vX.Y.Z` derived from disk | 15 sub-tags at v0.3.0 (8 internal + 7 facades — the driver-facade enumeration shrank to 5 at the 2026-11-23 retirement); `cmd/tq` joins the NEXT release (module born after the v0.3.0 cut, ADR-0017) | release gate `gate_gomod`: every internal `require` version must have its subdirectory tag BEFORE the root tag is cut                     |
| 5 | Internal requires  | each module's `go.mod` requires sibling modules at real tagged versions + relative `replace`; `cmd/tq` (ADR-0017) additionally requires the ROOT module replace-free                                                           | `v0.3.0`                                                                                                                                                                                              | `scripts/check-go-mods.sh` (real versions, never `v0.0.0`, no pseudo-version `00010101`, aligned `go` directives, `go mod verify`)        |
| 6 | CHANGELOG          | `CHANGELOG.md` `[Unreleased]` → `## [vX.Y.Z]` section                                                                                                                                                                          | `[v0.3.1]` section exists (2026-09-18) — CHANGELOG ahead of git, tag NOT cut                                                                                                                          | manual; `--tag` derives release notes from it (reused as tag message + GitHub notes)                                                      |
| 7 | Toolchain          | `go` directive in root + every module `go.mod`                                                                                                                                                                                 | `1.27.1`, aligned across all modules                                                                                                                                                                  | `check-go-mods.sh` (per-module `go` must match root)                                                                                      |
| 8 | Facade module tags | `task/`, `journal/`, `queue/`, `executor/`, `worker/` sub-tags (the `queue/{sqlite,postgres}` driver facades retired 2026-11-23; historical tags stay proxy-frozen)                                                            | shipped at v0.3.0 (first facade cut, 2026-09-13; proxy-verified by the clean-room sweep)                                                                                                              | release.sh disk-derived enumeration (same gate_gomod pass; surface 4 generalizes: every module dir, internal or facade, gets its sub-tag) |

## Who must move when (bump order)

Cutting release `vX.Y.Z` — `scripts/release.sh vX.Y.Z --tag` automates 3–5;
1, 2, and 6 are manual prerequisites:

1. **CHANGELOG** (#6): fold `[Unreleased]` into a `## [vX.Y.Z]` section.
   The release notes/tag message come from this — do it first.
2. **flake.nix** (#1, #2 follows): bump `go-standard.version` to `X.Y.Z` —
   the `-ldflags=-X main.version=` line derives from that attr (single
   source). Bump BEFORE the nix build that the tag points at — `tq version`
   on the released binary must report the release. Note: `release.sh` does
   NOT bump these; it only gates.
3. **Root tag** (#3): `vX.Y.Z` on HEAD after 1–2 land. Forward-only.
4. **Per-module tags** (#4): the script derives `internal/<mod>/vX.Y.Z`
   from disk after the root tag. Idempotent (existing tags skipped);
   `--push` pushes them all. Order matters: sub-tags must exist before any
   consumer's `go install` of the root tag resolves internal requires
   through the proxy (#5), which is why `gate_gomod` runs pre-tag.
5. **Publish** (`--push`): master + root tag + all sub-tags, then proxy
   wait, `go mod verify`, and `go install .../cmd/tq@vX.Y.Z` smoke
   (ADR-0017: installs the cmd/tq MODULE at sub-tag `cmd/tq/vX.Y.Z` — the
   sweep must bump cmd/tq's root-module require to `vX.Y.Z` or the
   clean-room install fails proxy resolution).

## What is NOT version-bearing

- `vendorHash` in `flake.nix`: changes with any go.mod/go.sum edit, carries
  no version semantics (see AGENTS.md vendorHash-drift note).
- `go-standard.version`'s `pname`: immutable identifier.
- Retired `tasks.db` and runtime data: never versioned.

## Coverage gaps (deliberate)

Nothing automated checks CHANGELOG ↔ tag ↔ flake attr agreement as a set;
only attr↔binary is gated. `release.sh`'s forward-only precondition plus
the proxy `go install` smoke catch the worst mismatches after the fact.
