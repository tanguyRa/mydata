# 16 — Freeze on-disk formats (ADR + golden files)

- **Type:** HITL
- **Blocked by:** 03, 12, 14
- **User stories:** none directly (ROADMAP and PRD *Further notes*: formats are fixed during M1, before M2 ingests a real mailbox)

## What to build

By now chunks, the chunk container and operations are written for real. Before a 100k-message mailbox lands on them, write them down and lock them.

- A new ADR describing:
  - chunk ID: keyed BLAKE3 construction, the placeholder key and how M4 swaps in the real one without rewriting chunks (ADR-0005);
  - FastCDC parameters (min / target / max);
  - chunk container: header, format version, compression algorithm, the encryption envelope slot;
  - operation encoding: fields, HLC layout, device ID field (ready for M3), versioning rule for new operation kinds;
  - on-disk directory layout of a data dir.
- Golden-file dev tests: fixed inputs → exact chunk IDs, boundaries, container bytes and encoded operations. A change to any of them fails the build.
- A format version recorded in the data dir; opening a store with an unknown newer version refuses clearly.

**Why HITL:** these choices are expensive to change later; the user reviews the ADR before it's merged.

## Acceptance criteria

- [ ] ADR merged after the user's review.
- [ ] Golden tests in place for chunking, chunk IDs, container and operation encoding.
- [ ] Scenario: a data dir whose format version is bumped by the harness is refused with `error.code` = `unsupported_format`.
