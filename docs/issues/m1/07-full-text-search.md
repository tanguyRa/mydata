# 07 — Full-text search over txt, rebuildable index

- **Type:** AFK
- **Blocked by:** 04
- **User stories:** 15

## What to build

- The *Extractors* module with its first extractor: plain text (UTF-8, with a sane fallback for other encodings).
- Bare words and `"quoted phrases"` in a filter are full-text terms (SQLite FTS5), combinable with tag and date terms.
- `find` results include a short snippet around the match.
- `mydata reindex` drops and rebuilds the index from the item model and chunk store; results must be identical before and after. The index is never the source of truth.
- Large and binary items aren't text-indexed; decide and document a size cap.

## Acceptance criteria

- [ ] Scenario: put two txt files; `find invoice` returns only the one containing "invoice"; `--json` includes a snippet.
- [ ] Scenario: phrase search `find "quarterly report"` vs. the words apart.
- [ ] Scenario: combined `find invoice tag:work -tag:paid`.
- [ ] Scenario: delete the index file from the data dir (harness file step), run `reindex`, and the same `find` returns the same results.
- [ ] Scenario: a binary file containing the word isn't returned.
