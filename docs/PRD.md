# mydata: Product Requirements (PRD)

Vocabulary follows [CONTEXT.md](../CONTEXT.md). Decisions are recorded in [docs/adr](adr/).

## Problem Statement

My data is scattered across Google Drive, Gmail, laptops and disks. I don't own the copies that matter, I can't search across documents and emails together, folders force me to put each thing in exactly one place, and I lose track of what is backed up where. I want a Drive-like system that I run myself, on my own devices, that keeps everything in one searchable space, survives a device dying, and doesn't keep growing forever with things I no longer need.

## Solution

mydata is installed on several devices. **Main storages** (a home box, an offsite VPS) each hold a full, deduplicated, encrypted replica. **Access points** (CLI first, web UI next) browse that data, keep a cache, pin things offline and can write while offline. Everything is an **item**, grouped by **tags** instead of folders and connected by **links**. Text files (txt, csv, md) and emails are searchable by full content and metadata. A **Gmail connector** archives my whole mailbox automatically and keeps up with new mail. Deleted things and old versions stay searchable for 14 days, then go to monthly trash archives that expire after a year; things I no longer need go to a user archive that is kept forever, compressed and out of the way. All traffic goes over my WireGuard network.

## Milestones

Each milestone is cut into tickets with `/to-tickets`, in this order. The first M1 ticket builds the e2e harness.

| | Milestone | Demo |
|---|---|---|
| M1 | Single-node core | Import a folder on one main storage via the CLI; find, tag, edit, version, trash and restore items; search inside text files. |
| M2 | Gmail connector | Connect Gmail; the whole mailbox lands as items with threads, attachments and labels; new mail appears within minutes. |
| M3 | Multi-device | Pair a second main storage and a CLI access point; writes on any of them, including offline ones, converge everywhere. |
| M4 | Encryption | Set a passphrase; an untrusted replica holds only ciphertext; trusted replicas unlock automatically or manually. |
| M5 | Lifecycle | Trash and old versions age into monthly trash archives and expire; user archive by event-date year; restore; global purge. |
| M6 | Web UI | Log in from anywhere on WireGuard with a passkey; search, view rendered md/csv, edit, diff, see status and alerts. |

## User Stories

### M1: Single-node core

1. As the user, I want to initialise a main storage with one command, so that I can start storing data.
2. As the user, I want to add a file with `mydata put`, so that it becomes an item.
3. As the user, I want to get an item's content back byte-identical, so that I can trust the store.
4. As the user, I want identical content stored once, so that duplicates cost no space.
5. As the user, I want a large file that changes slightly to store only the changed chunks, so that versions of big files are cheap.
6. As the user, I want each item to have a stable ID, so that I can refer to it even when it's renamed or retagged.
7. As the user, I want to give an item a display name, so that it reads well in listings.
8. As the user, I want to add and remove tags on items, so that I can group them without folders.
9. As the user, I want hierarchical tags where `work` matches `work/clientA`, so that I can organise at several levels.
10. As the user, I want `key:value` tags, so that I can store structured metadata.
11. As the user, I want system tags (`type:`, `ext:`, `source:`) added automatically, so that I can filter without tagging by hand.
12. As the user, I want to rename or merge a tag across all items, so that I can reorganise cheaply.
13. As the user, I want to find items with a filter language (`tag:x type:pdf -tag:paid date:>2024-03`), so that I can narrow results precisely.
14. As the user, I want to save a filter under a name, so that it works like a virtual folder.
15. As the user, I want full-text search inside txt, csv and md items, so that I can find things by what they say.
16. As the user, I want Markdown front matter and `#hashtags` turned into tags, so that my notes organise themselves.
17. As the user, I want CSV headers and row counts recorded as metadata, so that I can find tables by their columns.
18. As the user, I want each item to have an event date (front-matter `date:`, import mtime) that I can override, so that date filters reflect what the item is about.
19. As the user, I want to link two items with a typed link, so that related things are connected.
20. As the user, I want `[[wikilinks]]` and relative links in Markdown turned into links, so that my notes graph is captured.
21. As the user, I want to find items linked to a given item, so that I can navigate relations.
22. As the user, I want to edit a text item in `$EDITOR` from the CLI, so that every save becomes a new version.
23. As the user, I want to list an item's versions and get any of them, so that I can go back in time.
24. As the user, I want a line diff between two versions of a text item, so that I can see what changed.
25. As the user, I want deleting an item to move it to trash, so that mistakes are recoverable.
26. As the user, I want to restore an item from trash, so that I can undo a delete.
27. As the user, I want trashed items and old versions still searchable (and clearly marked), so that I can find what I deleted.
28. As the user, I want `mydata import <dir>` to import a folder tree with each path as an `import/<path>` tag, so that I lose no existing structure.
29. As the user, I want re-running an import to skip what's already there, so that imports are safe to repeat.
30. As the user, I want `mydata status` to show storage use and item counts, so that I know the state of my store.
31. As the user, I want machine-readable output (`--json`) on every command, so that I can script mydata.

### M2: Gmail connector

32. As the user, I want to connect my Gmail account with OAuth from the CLI, so that mydata can read my mail.
33. As the user, I want to choose which trusted main storage runs the connector, so that ingestion happens in one place.
34. As the user, I want my whole mailbox history backfilled, so that my archive is complete.
35. As the user, I want backfill to be resumable after interruption, so that a crash doesn't restart a 100k-message import.
36. As the user, I want new mail ingested within a few minutes, so that mydata stays current.
37. As the user, I want each email stored as its own item with the raw `.eml`, so that I keep an exact copy.
38. As the user, I want the email's headers and body text searchable, so that I can find mail by content, sender or subject.
39. As the user, I want `from:`, `to:`, `subject:` and `type:email` system tags, so that I can filter mail.
40. As the user, I want the email's event date taken from its `Date` header (falling back to Gmail's internal date), so that dates are right.
41. As the user, I want each attachment stored as its own item linked to its email, so that documents I received are findable like any file.
42. As the user, I want an attachment I already have stored only once, so that mail doesn't duplicate my files.
43. As the user, I want emails in a thread linked to each other, so that I can follow conversations.
44. As the user, I want Gmail labels mirrored as `gmail:<label>` tags, updated when they change, so that my Gmail organisation carries over.
45. As the user, I want an email deleted in Gmail kept in mydata and tagged `gmail:deleted`, so that mydata is a true archive.
46. As the user, I want ingestion to never create duplicates, even when a message is fetched twice, so that I can rerun it safely.
47. As the user, I want mydata to never modify my Gmail account, so that the integration is safe.
48. As the user, I want to see the connector's last sync and errors in `mydata status`, so that I know it's working.
49. As the user, I want an alert when the Gmail token is revoked or expires, so that I can reconnect.
50. As the user, I want to search across emails and files together, so that a project's mail and documents show up in one query.

### M3: Multi-device

51. As the user, I want to issue a one-time pairing code from a trusted device, so that I can add a new device safely.
52. As the user, I want to choose the new device's role (main storage or access point) when pairing, so that each device has a clear job.
53. As the user, I want to remove a device (for example a lost laptop), so that it can no longer sync.
54. As the user, I want a second main storage to receive a full replica, so that I'm protected if one dies.
55. As the user, I want writes on any device to reach every main storage, so that all replicas converge.
56. As the user, I want concurrent tag edits on two devices to merge, so that no tag is lost.
57. As the user, I want concurrent content edits to keep both versions and flag a conflict, so that I never lose an edit.
58. As the user, I want to list and resolve conflicts, so that I can clean them up.
59. As the user, I want a CLI access point to browse and search through a main storage, so that I can use mydata from my laptop.
60. As the user, I want the access point to cache what I've fetched, so that repeated reads are fast.
61. As the user, I want `mydata pin <filter>` to keep matching items available offline, so that I can work without network.
62. As the user, I want to create and edit items while offline and have them sync later, so that being offline doesn't block me.
63. As the user, I want the access point to fall back to the next main storage when the preferred one is down, so that I'm not blocked by one box.
64. As the user, I want to know when my write has reached another device, so that I know it's safe.
65. As the user, I want `mydata status` to show every device, its role, reachability and replication lag, so that I can see the system's health.
66. As the user, I want an alert when a replica lags more than 24 hours, so that silent sync failures don't go unnoticed.
67. As the user, I want transfers to resume after a dropped connection, so that big files sync over flaky links.

### M4: Encryption

68. As the user, I want to set a passphrase and receive a printed recovery key at setup, so that my data is encrypted and recoverable.
69. As the user, I want chunks and metadata encrypted at rest, so that a stolen disk reveals nothing.
70. As the user, I want to mark a main storage as untrusted, so that it stores only ciphertext and never sees the key.
71. As the user, I want dedup to keep working with encryption, so that encryption doesn't cost space.
72. As the user, I want each trusted replica configured for auto-unlock or manual unlock, so that I trade convenience for safety per device.
73. As the user, I want `mydata unlock` to unlock a locked replica, so that I can use it after a reboot.
74. As the user, I want a locked replica to keep syncing ciphertext, so that replication continues while it's locked.
75. As the user, I want to change my passphrase without re-encrypting data, so that rotation is cheap.
76. As the user, I want to recover access with the recovery key, so that a forgotten passphrase isn't fatal.
77. As the user, I want to provide secrets through a secret command (such as `op read …`), so that my passphrase can live in 1Password.
78. As the user, I want the Gmail refresh token stored encrypted and kept off untrusted replicas, so that it can't leak.

### M5: Lifecycle

79. As the user, I want trashed items and superseded versions moved out of live after 14 days, so that my live space stays clean.
80. As the user, I want those grouped into a compressed monthly trash archive, so that they take little space.
81. As the user, I want to list a trash archive's contents by name, tags and dates, so that I can find something without restoring everything.
82. As the user, I want to restore a single item from a trash archive, so that I can recover something I deleted months ago.
83. As the user, I want trash archives destroyed after 12 months, so that space is reclaimed automatically.
84. As the user, I want to archive items with `mydata archive <filter>`, so that things I no longer need leave my live space.
85. As the user, I want user-archived items bucketed by event-date year in append-only segments, so that each year's archive is stable.
86. As the user, I want user archives kept forever, so that archiving is never data loss.
87. As the user, I want to restore a whole archive year, tagged `restored:<year>`, so that I can bring a period back.
88. As the user, I want to restore a single archived item by ID, so that a link to an archived email can be followed.
89. As the user, I want links to archived items shown as "archived", so that I understand why they're not live.
90. As the user, I want archived emails frozen (Gmail changes ignored, not re-ingested), so that archiving sticks.
91. As the user, I want a chunk purged only when nothing anywhere references it and every main storage has acknowledged, so that GC never destroys live or archived data.
92. As the user, I want archives replicated to all main storages like any other data, so that they're as safe as live data.
93. As the user, I want `mydata status` to show the next lifecycle run and archive sizes, so that I know what's happening.

### M6: Web UI

94. As the user, I want to open the web UI from any device on my WireGuard network, so that I can use mydata from a browser.
95. As the user, I want the UI served by the VPS and by each main storage, so that it's available even if the VPS is down.
96. As the user, I want to log in with a passkey (1Password works), so that login is strong and easy.
97. As the user, I want password + TOTP as a fallback and recovery codes, so that I'm never locked out.
98. As the user, I want sessions to last 7 days idle, with re-authentication for sensitive actions (restore, purge, pair device, key changes), so that sessions are convenient and safe.
99. As the user, I want to unlock a locked trusted replica from the UI, so that I don't need a terminal after a reboot.
100. As the user, I want the UI to connect to the first reachable, unlocked trusted replica, so that it works when one is down.
101. As the user, I want to search with the same filter language and see results with tags, dates and snippets, so that the UI is as powerful as the CLI.
102. As the user, I want to browse by tag tree and saved filters, so that I can navigate without searching.
103. As the user, I want Markdown rendered and CSV shown as a sortable table, so that text items are pleasant to read.
104. As the user, I want to edit text items in the browser, with each save creating a version, so that I can work from anywhere.
105. As the user, I want to see diffs between versions, so that I can review changes.
106. As the user, I want to read emails with their thread and attachments, so that mail is usable in the UI.
107. As the user, I want to upload and download files, so that the UI replaces Drive day to day.
108. As the user, I want the system status and alert log in the UI, so that I can see problems at a glance.
109. As the user, I want alerts also sent by email, so that I hear about problems without opening the UI.

## Implementation Decisions

- **Language**: Go for the first implementation (one static binary per platform, plus a Docker image for main storages). Nothing in the protocol or the e2e suite is Go-specific.
- **Binary**: one `mydata` binary acts as the main storage daemon, the CLI access point, and the CLI client for a local daemon.
- **Modules** (deep modules, narrow interfaces):
  - *Chunk store*: put a byte stream and get an ordered chunk list back; get a byte stream from a chunk list; has/missing queries; reference-safe delete. Hides FastCDC, compression, encryption and the on-disk layout.
  - *Item model*: items, versions, tags, links, event dates, trash, conflicts, as a projection of the operation log.
  - *Operation log*: append, order by HLC, exchange missing operations with a peer, apply. Merge rules: tags are add/remove sets, scalar fields are last-writer-wins per field, concurrent content versions both kept and the item flagged as a conflict.
  - *Indexer*: derives the index (SQLite with FTS5) from the item model plus text extraction (txt, csv, md, email); rebuildable from scratch.
  - *Query*: parses and runs the filter language (hierarchical tags, `key:value`, `-negation`, `date:` ranges, `linked:`, full-text terms, `or`).
  - *Extractors*: per-type metadata and text (md front matter, `#hashtags`, wikilinks; csv headers and row counts; email headers, body, attachments, thread IDs).
  - *Connector interface*: `sync(cursor) → items + new cursor`, idempotent by source ID. Gmail is the first implementation.
  - *Replication*: device-to-device sync of log operations and missing chunks, resumable.
  - *Keyring*: master key derivation, wrapping, lock/unlock, secret command.
  - *Lifecycle*: trash/version aging, trash archive packing and expiry, user archive segments, restore, global purge with acknowledgement from every main storage.
  - *Alerts*: alert log, email delivery, status aggregation.
- **Chunking**: FastCDC with a ~1 MB target; content below the minimum is one chunk. A chunk ID is a keyed hash (HMAC, BLAKE3-based) of the plaintext. This format is fixed in M1 with a placeholder key so that M4 needs no migration.
- **Event date precedence**: user override, then source-specific (email `Date` header, Gmail internal date, EXIF later, md front-matter `date:`), then import mtime, then ingestion time.
- **Protocols**: gRPC with protobuf between devices (log sync, chunk streaming, pairing). JSON HTTP API for the web UI, generated from the same definitions. Both are versioned and contract-tested.
- **Device identity**: each device has its own keypair. Pairing redeems a one-time code issued by a trusted device and grants a role, plus the master key if the new device is trusted. Devices can be revoked.
- **Transport**: WireGuard only (ADR-0006). The app authenticates devices itself.
- **Client targeting**: CLI and UI have an ordered list of main storages and use the first one that's reachable (and unlocked, for search). Writes go there and spread through the log.
- **Gmail**: Gmail API, OAuth client in production status, `gmail.readonly`, full backfill, then polling `history.list`. Each message is an item holding the raw `.eml`; attachments are separate items with `attachment-of` links; thread messages are linked; labels sync into `gmail:<label>` tags; deletions become the tag `gmail:deleted`; archived emails are skipped.
- **Retention**: trash and superseded versions stay live 14 days, then go into a monthly trash archive (with a listable manifest) destroyed after 12 months. The user archive holds yearly append-only segments by event-date year, has no index, keeps an internal list of chunk IDs, and is kept forever. Archives store only chunks no longer used live and reference shared ones.
- **Text files**: every version of a text item is kept. For binary files, all versions go through the same 14-day aging.
- **Web auth**: one set of credentials for the deployment. WebAuthn passkeys as the main method, password + TOTP as fallback, recovery codes; 7-day idle sessions; re-authentication for sensitive actions.
- **Alerts**: Gmail token revoked or expired, a replica lagging more than 24 h, disk over 90 %, lifecycle or connector failures. Written to the alert log, shown in the UI, emailed (SMTP settings configured, credentials from the secret command).

## Testing Decisions

- A good test checks behaviour you can observe from outside, not how the code does it. That's strictly true for e2e tests and the default for dev tests.
- **Dev tests** (Go): unit and integration tests written red-green while building each module, mainly at module interfaces (chunk store, operation log merge, query parser, extractors, lifecycle).
- **E2E acceptance tests**: scenario files that don't depend on the implementation language, run by a harness that:
  - builds or locates the `mydata` binary from config, so another implementation can be swapped in;
  - starts N devices as separate processes with their own data directories on localhost;
  - runs CLI commands on a chosen device and checks stdout/`--json`, exit codes and files;
  - can cut and restore links between devices to simulate offline;
  - controls time (an injectable clock) so the 14-day, 12-month and 24-hour rules can be tested;
  - provides a fake Gmail API server loaded with mailbox fixtures and change histories.
- Every ticket's acceptance criteria are e2e scenarios that fail before the ticket starts.
- **Contract tests** cover the gRPC and HTTP APIs, for a future P2P peer or reimplementation.
- There's no existing code to build on; the first M1 ticket builds the harness and its first scenario.

## Out of Scope

- More than one user, sharing between users, public share links.
- Mobile apps (iOS, Android) and desktop sync clients with a synced folder or FUSE mount.
- Photo and video backup and EXIF-based features (beyond the event-date hook).
- Editing in the browser for anything other than txt, csv and md.
- Writing to Gmail (labels, deletes); IMAP and other email providers (the connector interface allows them later).
- A Google Drive importer.
- NAT traversal, relays and the P2P transport (planned later).
- Automatic archiving rules (archiving is designed as an operation that rules can call later).
- Push alerts other than email (ntfy and similar later).
- Zero-knowledge browser decryption.

## Further Notes

- Fix the on-disk formats before M2 ingests a real mailbox: chunk ID scheme, chunk container with compression and the encryption envelope, operation encoding.
- The Gmail OAuth facts (production status to avoid 7-day refresh token expiry, restricted scope allowed unverified for personal use) are from memory; check them against current Google docs before starting M2.
- The fake Gmail server's fidelity matters: fixtures need threads, labels, attachments shared between messages, label changes, deletions and a history ID that runs out (forcing a full resync).
