# 15 — `mydata import <dir>`

- **Type:** AFK
- **Blocked by:** 05
- **User stories:** 28, 29

## What to build

- `mydata import <dir>` walks a folder tree and puts every regular file as an item, tagged `import/<relative dir path>` (ADR-0003), with `source:import` and its mtime as event date.
- Re-running is safe (story 29). Proposal for the idempotence key: the source path relative to the import root plus the root's identity.
  - Same path, same content: skipped.
  - Same path, changed content: new version of the same item.
  - File gone from disk: nothing happens (import never deletes).
- Skips symlinks and special files; hidden files and folders are skipped unless `--hidden`. Reports counts: added, updated, skipped, errors. `--json` gives the counts and the per-file errors.
- Works on a few thousand files in reasonable time (one transaction per batch, not per file).

## Acceptance criteria

- [ ] Scenario: import a fixture tree `docs/a.txt`, `docs/work/b.md`, `top.csv`; `find tag:import/docs` returns a and b; `find tag:import/docs/work` returns b.
- [ ] Scenario: re-run the import unchanged: `added: 0, skipped: 3`; `status` item count unchanged.
- [ ] Scenario: modify `docs/a.txt` and re-run: `updated: 1`; `versions` of that item shows 2.
- [ ] Scenario: identical file at two paths: two items, chunks stored once.
- [ ] Scenario: event dates come from fixture mtimes (harness sets them).
- [ ] Scenario: `.hidden/x.txt` skipped by default, imported with `--hidden`.
