# 17 — M1 demo scenario

- **Type:** HITL
- **Blocked by:** 01–16
- **User stories:** all of M1 (1–31)

## What to build

One e2e scenario that plays the M1 demo from the ROADMAP from start to finish, plus the docs to run it by hand.

Demo: *import a folder on one main storage via the CLI; find, tag, edit, version, trash and restore items; search inside text files.*

- `e2e/scenarios/m1-demo.yaml`: init → import a realistic fixture folder (md notes with front matter, hashtags and wikilinks, csv, txt, a pdf, duplicates) → `find` with tags, dates and full text → tag and rename a tag → save a filter → edit a note → diff → trash and restore → `status`.
- A "Getting started (M1)" section in the README with the same steps for a human.
- Every command in the demo is also checked with `--json` (story 31).
- Update ROADMAP: M1 status → Done.

**Why HITL:** the user runs the demo by hand and signs off the milestone.

## Acceptance criteria

- [ ] `make e2e` passes, including `m1-demo`.
- [ ] README walkthrough works on a clean machine.
- [ ] User sign-off on the demo.
