# 13 — Edit in `$EDITOR`

- **Type:** AFK
- **Blocked by:** 12
- **User stories:** 22

## What to build

- `mydata edit <id>` writes the current version to a temp file with the right extension, runs `$VISUAL` / `$EDITOR`, and on exit stores the file as a new version if it changed.
- Unchanged file or non-zero editor exit: no version; say so.
- Refuse non-text items (`type:` not text, markdown or csv) unless `--force`.
- The temp file is removed afterwards; if storing fails, the temp file path is printed so the edit isn't lost.

## Acceptance criteria

- [ ] Scenario: `EDITOR` set to a fixture script that appends a line; `edit` creates version 2 containing the line.
- [ ] Scenario: `EDITOR` = a script that changes nothing: no new version, exit 0.
- [ ] Scenario: `EDITOR` = a script that exits 1: no new version, non-zero exit.
- [ ] Scenario: `edit` on a binary item exits non-zero without `--force`.
- [ ] Scenario: after editing a markdown note, derived tags reflect the new content (ties 08 to versions).
