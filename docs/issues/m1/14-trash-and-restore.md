# 14 — Trash and restore

- **Type:** AFK
- **Blocked by:** 07, 12
- **User stories:** 25, 26, 27

## What to build

- `mydata rm <id>...` moves items to trash (an operation, recording when); nothing is deleted from the chunk store.
- `mydata restore <id>` brings a trashed item back with its tags, links and versions.
- `find` excludes trash by default; `in:trash` finds only trashed items, `in:all` finds both. Trashed results are clearly marked in text and JSON (`"state": "trash"`).
- Superseded versions stay searchable (story 27): a full-text hit only in an old version is returned when asked with `in:versions` (or `--versions`), marked with the version number. Pick the syntax and add it to the grammar doc.
- `show` and `get` still work on trashed items, with a warning.
- The 14-day aging into trash archives is M5; record the trash time now so M5 can use it.

## Acceptance criteria

- [ ] Scenario: `rm` an item; `find` doesn't return it; `find in:trash` does, marked as trash; `status` counts it separately.
- [ ] Scenario: `restore`; `find` returns it again with its tags and links intact.
- [ ] Scenario: full-text `find` for a word that only exists in a trashed item returns it with `in:trash`.
- [ ] Scenario: v1 contains "alpha", v2 doesn't; `find alpha` returns nothing; `find alpha in:versions` returns the item marked as version 1.
- [ ] Scenario: `rm` with `MYDATA_FAKE_NOW` set records that time in `show --json` (`trashed_at`).
- [ ] Scenario: `restore` on a non-trashed item exits non-zero.
