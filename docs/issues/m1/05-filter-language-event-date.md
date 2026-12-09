# 05 — Filter language and event dates

- **Type:** AFK
- **Blocked by:** 04
- **User stories:** 13, 18 (override and fallbacks)

## What to build

The full filter language from the PRD's *Query* module, minus full-text terms (07) and `linked:` (10), plus the event date it filters on.

- Grammar: terms ANDed by default, `-term` negation, `or` between terms, parentheses for grouping, quoted values for spaces. A written grammar goes in `docs/filter-language.md`.
- `date:` on the item's event date: `date:2024`, `date:2024-03`, `date:2024-03-15`, `date:>2024-03`, `date:<=2024`, `date:2024-01..2024-06`.
- Event date: set on put from the file's mtime, falling back to ingestion time; `mydata set-date <id> <date>` overrides it, `mydata set-date <id> --clear` drops the override. Precedence follows the PRD (source-specific rules arrive with md in 08 and email in M2).
- `show` reports the event date and where it came from (`override`, `mtime`, `ingested`).
- Parse errors exit non-zero with the position of the error.

## Acceptance criteria

- [ ] Scenario: the PRD example `tag:x type:pdf -tag:paid date:>2024-03` returns exactly the expected items from a fixture set.
- [ ] Scenario: `tag:a or tag:b`, and `(tag:a or tag:b) -tag:c`.
- [ ] Scenario: a file with mtime 2019-05-01 matches `date:2019` and `date:<2020`; after `set-date <id> 2021-02-03` it matches `date:2021-02` and not `date:2019`; after `--clear` it's back to 2019.
- [ ] Scenario: `date:2024-01..2024-06` inclusive bounds.
- [ ] Scenario: `find "tag:(oops"` exits non-zero with `error.code` = `bad_filter` and a position.
