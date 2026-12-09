# 04 — Tags and the first `find`

- **Type:** AFK
- **Blocked by:** 02
- **User stories:** 8, 9, 10, 11

## What to build

Tags replace folders (ADR-0003). This slice adds tags end to end and the simplest query to see them.

- `mydata tag <id> <tag>...` and `mydata untag <id> <tag>...`. Tags are add/remove-set operations in the log (ADR-0004).
- Tag forms: hierarchical (`work/clientA`) and `key:value` (`client:acme`). Normalisation rules (case, trailing slashes, allowed characters) are decided and documented here.
- System tags are derived on put, not stored as user tags: `type:` (text, markdown, csv, pdf, image, binary…), `ext:` (lowercased extension), `source:cli`. They can't be removed with `untag`.
- `show` lists user tags and system tags separately.
- `mydata find <terms>` with only tag terms ANDed together: `tag:work` matches `work` and `work/clientA`; `client:acme` matches that key:value; `type:markdown`, `ext:pdf` match system tags. Output: ID, name, tags; `--json` returns an array.
- `mydata tags` lists every tag with its item count (system tags included, marked).
- This introduces the **index** (SQLite) as a derived projection of the item model; it's rebuildable (ticket 07 adds the explicit `reindex` command).

## Acceptance criteria

- [ ] Scenario: tag an item `work/clientA`; `find tag:work` and `find tag:work/clientA` return it; `find tag:work/clientB` doesn't.
- [ ] Scenario: `find tag:wor` does not match `work` (hierarchy is by whole segments).
- [ ] Scenario: `client:acme` tag; `find client:acme` returns it, `find client:other` doesn't.
- [ ] Scenario: put `a.md` and `b.PDF`; `find type:markdown` returns a.md; `find ext:pdf` returns b.PDF.
- [ ] Scenario: two terms AND: `find tag:work ext:md`.
- [ ] Scenario: `untag` removes a tag; untagging a system tag exits non-zero.
- [ ] Scenario: `tags --json` lists `work/clientA` with count 1.
