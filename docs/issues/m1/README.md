# M1: Single-node core — tickets

**Demo:** import a folder on one main storage via the CLI; find, tag, edit, version, trash and restore items; search inside text files.

Source: [PRD](../../PRD.md) stories 1–31, [ADRs](../../adr/), vocabulary in [CONTEXT.md](../../../CONTEXT.md).

Each ticket is a tracer-bullet vertical slice: CLI → item model / operation log → chunk store → index, thin but end to end. Its acceptance criteria are e2e scenarios (ADR-0001) that are written first and fail before work starts. Dev tests (Go, red-green) are expected inside every ticket and are not listed as criteria.

- **AFK**: can be built without a decision from the user.
- **HITL**: needs the user to review or decide before it is closed.

## Tickets

Tracked as GitHub issues in the [M1: Single-node core](https://github.com/tanguyRa/mydata/milestone/1) milestone; these files are the source text.

| # | Issue | Ticket | Type | Blocked by | Stories |
|---|---|---|---|---|---|
| 01 | [#1](https://github.com/tanguyRa/mydata/issues/1) | [E2E harness, `init` and `status`](01-e2e-harness-init-status.md) | AFK | — | 1, 30, 31 |
| 02 | [#2](https://github.com/tanguyRa/mydata/issues/2) | [`put`, `get`, `show`: first item round-trip](02-put-get-show.md) | AFK | 01 | 2, 3, 6, 7 |
| 03 | [#3](https://github.com/tanguyRa/mydata/issues/3) | [Content-defined chunking and dedup](03-chunking-and-dedup.md) | AFK | 02 | 4, 5, 30 |
| 04 | [#4](https://github.com/tanguyRa/mydata/issues/4) | [Tags and the first `find`](04-tags-and-find.md) | AFK | 02 | 8, 9, 10, 11 |
| 05 | [#5](https://github.com/tanguyRa/mydata/issues/5) | [Filter language and event dates](05-filter-language-event-date.md) | AFK | 04 | 13, 18 |
| 06 | [#6](https://github.com/tanguyRa/mydata/issues/6) | [Saved filters, tag rename and merge](06-saved-filters-tag-rename.md) | AFK | 05 | 12, 14 |
| 07 | [#7](https://github.com/tanguyRa/mydata/issues/7) | [Full-text search over txt, rebuildable index](07-full-text-search.md) | AFK | 04 | 15 |
| 08 | [#8](https://github.com/tanguyRa/mydata/issues/8) | [Markdown extraction: front matter and hashtags](08-markdown-extraction.md) | AFK | 05, 07 | 16, 18 |
| 09 | [#9](https://github.com/tanguyRa/mydata/issues/9) | [CSV extraction: headers and row counts](09-csv-extraction.md) | AFK | 07 | 17 |
| 10 | [#10](https://github.com/tanguyRa/mydata/issues/10) | [Typed links and `linked:`](10-typed-links.md) | AFK | 04 | 19, 21 |
| 11 | [#11](https://github.com/tanguyRa/mydata/issues/11) | [Wikilinks and relative links from Markdown](11-markdown-links.md) | HITL | 08, 10 | 20 |
| 12 | [#12](https://github.com/tanguyRa/mydata/issues/12) | [Versions and line diffs](12-versions-and-diff.md) | AFK | 03 | 23, 24 |
| 13 | [#13](https://github.com/tanguyRa/mydata/issues/13) | [Edit in `$EDITOR`](13-edit-in-editor.md) | AFK | 12 | 22 |
| 14 | [#14](https://github.com/tanguyRa/mydata/issues/14) | [Trash and restore](14-trash-and-restore.md) | AFK | 07, 12 | 25, 26, 27 |
| 15 | [#15](https://github.com/tanguyRa/mydata/issues/15) | [`mydata import <dir>`](15-import-folder.md) | AFK | 05 | 28, 29 |
| 16 | [#16](https://github.com/tanguyRa/mydata/issues/16) | [Freeze on-disk formats (ADR + golden files)](16-freeze-on-disk-formats.md) | HITL | 03, 12, 14 | — |
| 17 | [#17](https://github.com/tanguyRa/mydata/issues/17) | [M1 demo scenario](17-m1-demo-scenario.md) | HITL | all others | all M1 |

## Dependency graph

```
01 ─ 02 ─┬─ 03 ─ 12 ─┬─ 13
         │           └─ 14 ─ 16 ─ 17
         └─ 04 ─┬─ 05 ─┬─ 06
                │      ├─ 15
                │      └─ 08 ─ 11
                ├─ 07 ─┬─ 08
                │      ├─ 09
                │      └─ 14
                └─ 10 ─ 11
```

After 02, three tracks run in parallel: storage (03, 12, 13), tags and query (04, 05, 06, 15), and text and index (07, 08, 09).

## Working assumptions for M1

These were not settled in the design session; each ticket that depends on one says so. Change them here if they're wrong.

1. **No daemon yet.** In M1 the CLI opens the store in its data directory directly (with a file lock). The long-running main storage daemon arrives when something needs it: connector polling (M2) or replication (M3).
2. **Data directory** is chosen with `--data-dir` or `MYDATA_HOME`, so the harness can give each device its own.
3. **Every write is an operation** in the operation log (with an HLC timestamp) from ticket 02 on, and the item model is a projection of it, even with one device. This keeps M3 from being a rewrite.
4. **Test clock.** The binary honours `MYDATA_FAKE_NOW` (RFC 3339) for "now", so scenarios are deterministic. It's a documented test hook, not a user feature.
5. **JSON output** (`--json`) is a convention set in ticket 01 and required by every later ticket's criteria, rather than its own ticket.
6. **The Docker/compose dev stack** is left as is; M1 is CLI-only and its scenarios run the binary directly.
