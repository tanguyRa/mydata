# 11 — Wikilinks and relative links from Markdown

- **Type:** HITL
- **Blocked by:** 08, 10
- **User stories:** 20

## What to build

The Markdown extractor turns `[[wikilinks]]` and relative links (`[x](../notes/y.md)`) into derived links of type `wikilink`, so the notes graph is captured.

**Decision needed before building (why this is HITL):** there are no folders, so how does a link target resolve?

- Proposal: `[[Name]]` resolves to the item whose display name (without `.md`) matches, case-insensitive; `[[id:<ULID>]]` targets an ID directly. A relative link resolves through the `import/<path>` tags (ticket 15) of the linking note. Ambiguous matches link to none and are reported in `show`.
- Unresolved links are kept as "dangling" and resolved later when a matching item appears (on put/rename).

Like derived tags (08), derived links are recomputed per version.

## Acceptance criteria

- [ ] Resolution rules agreed and written into `docs/filter-language.md` (or a links doc).
- [ ] Scenario: note A with `[[Note B]]` and an item named `Note B.md`: `find links-to:<B>` returns A.
- [ ] Scenario: `[[Missing]]` is shown as dangling in `show A`; after putting `Missing.md` it resolves.
- [ ] Scenario: two items named `Dup.md`: the link is reported ambiguous and not created.
- [ ] Scenario: imported tree with `notes/a.md` linking `[b](../other/b.md)` resolves to the item imported from `other/b.md`.
