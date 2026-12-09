# 12 — Versions and line diffs

- **Type:** AFK
- **Blocked by:** 03
- **User stories:** 23, 24

## What to build

- `mydata put <file> --item <id>` stores new content as a new version of an existing item (same ID, new current version).
- `mydata versions <id>` lists versions: number, time, size, which one is current.
- `mydata get <id> --version <n>` returns any version.
- `mydata diff <id> [<v1> [<v2>]]` prints a unified line diff for text items (default: previous vs. current); binary items report "binary, sizes differ".
- Putting identical content as a new version is a no-op (reported, no new version).
- Every version of a text item is kept (PRD); aging of superseded versions is M5.

## Acceptance criteria

- [ ] Scenario: put v1, put v2 with `--item`; `versions --json` has 2 entries; `get --version 1` returns v1 bytes; `get` returns v2.
- [ ] Scenario: `diff <id>` shows the changed line as `-old` / `+new` in unified format.
- [ ] Scenario: `diff <id> 1 3` across three versions.
- [ ] Scenario: putting the same bytes again doesn't create a version.
- [ ] Scenario: a 20 MB binary with a small change as v2 grows `stored_bytes` by only a few chunks (reuses 03).
- [ ] Scenario: `get --version 9` exits non-zero with `not_found`.
