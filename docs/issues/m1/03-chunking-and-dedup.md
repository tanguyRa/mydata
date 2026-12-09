# 03 — Content-defined chunking and dedup

- **Type:** AFK
- **Blocked by:** 02
- **User stories:** 4, 5, 30 (storage use)

## What to build

Replace single-chunk storage with FastCDC (~1 MB target; content below the minimum is one chunk) and compression in the chunk container, and make dedup observable.

- Chunks are stored once by ID; a second item or version with the same content adds no chunks.
- `status` reports `logical_bytes` (sum of current version sizes), `stored_bytes` (on disk, after dedup and compression) and `chunks`.
- `show <id> --json` lists the version's chunk count.

## Acceptance criteria

- [ ] Scenario: put the same 5 MB file twice (two items); `chunks` and `stored_bytes` don't grow on the second put; `logical_bytes` doubles.
- [ ] Scenario: put a 20 MB file, then a copy with 1 KB changed in the middle as another item; `stored_bytes` grows by at most ~3 chunks' worth, not 20 MB.
- [ ] Scenario: a highly compressible 10 MB file has `stored_bytes` well under 10 MB.
- [ ] Scenario: all files above round-trip byte-identical with `get`.
- [ ] Dev tests pin chunk boundaries for a fixed input (the boundaries are part of the on-disk format; see ticket 16).

## Notes

Fixture files for these scenarios should be generated deterministically by the harness (seeded random bytes), not committed.
