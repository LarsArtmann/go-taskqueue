# Research notes

Point-in-time investigations kept for their citations and reasoning. Each
note names its source, pins what was verified, and separates "adopt" from
"rejected" so nobody re-litigates blind. Match the shape in
`docs/references/research-note-template.md`.

| Date       | Note                                                                                                                   | Source                                  | Why it matters                                                                                                                                                                |
| ---------- | ---------------------------------------------------------------------------------------------------------------------- | --------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 2026-10-03 | [`2026-10-03_paperclip-competitive-analysis.md`](2026-10-03_paperclip-competitive-analysis.md)                         | paperclip (competitor)                  | Feature/positioning comparison; the format precedent for the lesson notes below.                                                                                              |
| 2026-10-05 | [`2026-10-05_paperclip-lessons.md`](2026-10-05_paperclip-lessons.md)                                                   | paperclip                               | Engineering lessons that became the M-series TODO rows (budget cache, halt seam, wake).                                                                                       |
| 2026-10-05 | [`2026-10-05_go-cqrs-lite-metaengine-system-deep-dive.html`](2026-10-05_go-cqrs-lite-metaengine-system-deep-dive.html) | go-cqrs-lite (platform)                 | ~~Deep-dive of the platform tq builds on (ADR-0019).~~ SUPERSEDED 2026-11-08 by the fleet review's [`go-cqrs-lite.md`](../review/libs/go-cqrs-lite.md).                       |
| 2026-09-14 | [`2026-09-14_templ-components-deep-dive.html`](2026-09-14_templ-components-deep-dive.html)                             | templ-components (dependency)           | ~~Web UI component-library adoption review.~~ SUPERSEDED 2026-11-08 by the fleet review's [`templ-components.md`](../review/libs/templ-components.md).                        |
| 2026-10-09 | [`2026-10-09_turnstone-lessons.md`](2026-10-09_turnstone-lessons.md)                                                   | turnstone (harness, the layer below tq) | 15 harness invariants checked against tq; produced the crash-reclaim effect-disposition fix + the narrowing rule.                                                             |
| 2026-11-01 | [`2026-11-01_okf-lessons.md`](2026-11-01_okf-lessons.md)                                                               | Google OKF (open spec)                  | tq answers OKF's five trust questions in prose; OKF shows the typed form + the missing receipt/attester.                                                                      |
| 2026-11-08 | [`../review/libs/index.html`](../review/libs/index.html) + 22 `.md` siblings                                           | LarsArtmann library fleet (utilization) | Fleet-wide audit: 9 adopted libs scored for leverage, 13 evaluated for adoption; supersedes the two deep-dives above.                                                         |
| 2026-12-13 | [`2026-12-13_09-53_crush-sessions-and-resume.md`](2026-12-13_09-53_crush-sessions-and-resume.md)                       | crush (harness, the layer below tq)     | How crush sessions are stored, identified and resumed headless (v0.105.0 + v1.0.0, source + live); every resume failure wording and exit code; production 429 recovery counts |

## Conventions

- **One source per note.** A note names exactly one external source; a
  sibling note covers a comparison.
- **Cite what you read.** The citations table names the exact files/paths
  read at source, not a summary — see the note template.
- **Adopt / reject explicitly.** Every lesson is DONE, a tracked TODO, or a
  recorded rejection. "Not applicable" is a valid, recorded outcome.
