# 09 — CSV extraction: headers and row counts

- **Type:** AFK
- **Blocked by:** 07
- **User stories:** 17

## What to build

- A CSV extractor: detect the delimiter (`,` `;` tab), header row, column names and row count.
- Recorded as metadata on the version and shown by `show`: `columns`, `rows`.
- Searchable: `column:<name>` matches CSVs with that header (case-insensitive); `rows:>1000` numeric comparison. Cell contents are full-text indexed up to the size cap from 07.
- Malformed CSV is still stored and full-text indexed as text; `show` reports the parse problem.

## Acceptance criteria

- [ ] Scenario: `people.csv` with headers `name,email,city` and 3 rows; `show --json` has `columns` and `rows: 3`.
- [ ] Scenario: `find column:email` returns it; `find column:phone` doesn't.
- [ ] Scenario: a semicolon-delimited file is parsed the same way.
- [ ] Scenario: `find rows:>2` and `rows:<2`.
- [ ] Scenario: a value from a cell is found by full-text search.
- [ ] Scenario: a malformed CSV is stored, retrievable byte-identical, and flagged in `show`.
