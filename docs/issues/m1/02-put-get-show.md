# 02 — `put`, `get`, `show`: first item round-trip

- **Type:** AFK
- **Blocked by:** 01
- **User stories:** 2, 3, 6, 7

## What to build

The first end-to-end path through every layer: a file goes in as an item and comes back byte-identical.

- `mydata put <file> [--name <name>]` stores the content and creates an item with a stable ID (proposal: ULID), printing it. The display name defaults to the file's base name.
- `mydata get <id> [-o <path>]` writes the current content to stdout or a file.
- `mydata show <id>` prints the item's metadata: ID, name, size, content type, event date, created time, version count.
- `mydata rename <id> <name>` changes the display name; the ID never changes.
- Under the hood, through the PRD's module boundaries:
  - **Chunk store**: `put(stream) → chunk list`, `get(chunk list) → stream`. In this ticket chunking can be a single chunk per item; ticket 03 brings FastCDC. Chunk IDs already use the keyed BLAKE3 hash with a placeholder key (PRD, ADR-0002), and chunks are written in a versioned container (header with format version, compression, and an envelope slot for M4 encryption).
  - **Operation log**: `put` and `rename` append operations stamped with an HLC; the item model is rebuilt from the log (working assumption 3).
  - **Item model**: item, current version (an ordered chunk list), name.

## Acceptance criteria

- [ ] Scenario: put a text file, a binary file and an empty file; `get` each returns identical bytes (harness compares files).
- [ ] Scenario: `put --json` returns an `id`; `show <id> --json` returns that ID, the name, the size in bytes.
- [ ] Scenario: `rename` changes the name in `show`; the ID is unchanged; `get` still works.
- [ ] Scenario: `get` or `show` of an unknown ID exits non-zero with `error.code` = `not_found`.
- [ ] Scenario: `status --json` reports `items: 3` after three puts.
- [ ] Data survives across process runs (every command is a new process, so this is covered by the scenarios above).
