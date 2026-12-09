# 10 — Typed links and `linked:`

- **Type:** AFK
- **Blocked by:** 04
- **User stories:** 19, 21

## What to build

- `mydata link <from> <to> [--type <type>]` (default type `references`) and `mydata unlink <from> <to> [--type]`. Links are directed and typed; types are free-form strings with reserved system types (`reply-to`, `attachment-of`, `references`, `wikilink`).
- Links are operations in the log.
- `show` lists outgoing and incoming links with the other item's name.
- Filter terms: `linked:<id>` (either direction), `links-to:<id>`, `linked-from:<id>`, optionally with a type (`linked:<id>/attachment-of`; pick a syntax and add it to the grammar doc).
- Linking to an unknown ID fails.

## Acceptance criteria

- [ ] Scenario: link A → B as `references`; `show A` lists B outgoing, `show B` lists A incoming.
- [ ] Scenario: `find linked:<B>` returns A; `find links-to:<B>` returns A; `find linked-from:<B>` returns nothing.
- [ ] Scenario: typed filter returns only links of that type.
- [ ] Scenario: `unlink` removes it; `find linked:<B>` is then empty.
- [ ] Scenario: linking to `does-not-exist` exits non-zero with `not_found`.
