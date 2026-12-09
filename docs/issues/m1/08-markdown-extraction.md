# 08 — Markdown extraction: front matter and hashtags

- **Type:** AFK
- **Blocked by:** 05, 07
- **User stories:** 16, 18 (front-matter date)

## What to build

A Markdown extractor so notes organise themselves.

- Markdown body is full-text indexed (07).
- YAML front matter: `tags:` (list or string) become tags; `date:` becomes the event date (above mtime, below a user override); other scalar keys become `key:value` tags or searchable metadata (decide which, and document it).
- `#hashtags` in the body become tags (`#work/clientA` included); ignore headings, code blocks, inline code and URL fragments.
- Derived tags are recorded as their own kind (`derived`), recomputed when the content changes, so removing a hashtag from the text removes the tag. The user can't `untag` a derived tag; `show` lists them separately.

## Acceptance criteria

- [ ] Scenario: a note with front matter `tags: [project/alpha]`, `date: 2023-04-05` and body `#idea`: `find tag:project` and `find tag:idea` match; `find date:2023-04` matches.
- [ ] Scenario: `# Heading`, `` `#notatag` `` and a code block with `#notatag` produce no tags.
- [ ] Scenario: `set-date` overrides the front-matter date.
- [ ] Scenario: the body text is searchable; front matter keys are not matched as body text.

## Notes

Recomputing derived tags when a new version drops a hashtag is tested in ticket 13, once versions exist.
