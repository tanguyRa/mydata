# mydata

A personal, self-hosted Drive: one user's files, notes and emails, deduplicated, tagged instead of foldered, and replicated across the user's own devices.

## Language

### Devices

**Device**:
One installation of mydata, with its own keypair and a single role (main storage or access point).
_Avoid_: node, host, client, peer

**Main storage**:
A device that holds a full replica of every item and takes part in replication.
_Avoid_: server, primary, NAS, backend

**Access point**:
A device that browses the replica of a main storage, keeps a cache, and may hold pinned items offline.
_Avoid_: client, frontend, satellite

**Trusted replica**:
A main storage that holds the master key and can decrypt, index, search and run connectors.
_Avoid_: full node

**Untrusted replica**:
A main storage that stores and serves ciphertext only, with no key and no index.
_Avoid_: dumb node, backup node

**Pairing**:
The act of joining a new device by redeeming a one-time pairing code issued by an already-trusted device.
_Avoid_: registration, signup, enrolment

**Locked / Unlocked**:
Whether a trusted replica currently holds its master key in memory. A locked one only syncs ciphertext.

### Content

**Item**:
The unit of user data: a file, note or email, with a stable ID, a version history, metadata, tags and links.
_Avoid_: file, document, object, entry

**Version**:
One immutable state of an item's content, expressed as an ordered list of chunks.
_Avoid_: revision, snapshot

**Chunk**:
An immutable, content-defined piece of content, identified by a keyed hash of its plaintext and stored compressed and encrypted.
_Avoid_: block, blob, piece

**Event date**:
The date the item is *about* (email `Date`, EXIF time, front-matter `date:`, import mtime, or user override). Drives date search and archive bucketing.
_Avoid_: created date, timestamp

**Tag**:
A label on an item, either hierarchical (`work/clientA`, which also matches `work`) or `key:value` (`from:alice@x.com`). Tags replace folders.
_Avoid_: folder, label (except "Gmail label"), category

**System tag**:
A tag mydata derives automatically (`type:`, `ext:`, `source:`, `from:`, `gmail:<label>`, `import/<path>`).

**Derived tag**:
A tag an item's current content declares (a Markdown note's front matter `tags:` and `#hashtags`); recomputed with each version, never added or removed by the user (edit the content instead).

**Saved filter**:
A named tag/search query, presented like a virtual folder.
_Avoid_: view, smart folder

**Link**:
A typed, directed relation between two items (`reply-to`, `attachment-of`, `references`, user-defined).
_Avoid_: relation, reference, edge

**Conflict**:
State of an item whose content was edited concurrently on two devices; both versions are kept and the item is flagged.

### Lifecycle

**Live**:
Indexed and searchable: every item not in an archive.

**Trash**:
Live items deleted by the user, kept 14 days before going into a trash archive.

**Superseded version**:
A non-current version, kept live 14 days before going into a trash archive.

**Trash archive**:
A monthly, compressed, sealed artifact of trashed items and superseded versions, with a listable manifest, kept 12 months then destroyed.
_Avoid_: backup

**User archive**:
The user's own "no longer needed" store: compressed, never searchable, kept forever, bucketed by the item's event date year.
_Avoid_: cold storage, backup

**Archive segment**:
One sealed, append-only artifact inside a year of the user archive (`2019-001`, `2019-002`, …).

**Restore**:
Bringing an archived item (or a whole archive period) back to live.

**Purge**:
Permanent removal of a chunk once nothing (live, trash, archive) on any main storage references it.

### Sync

**Operation log**:
The replicated, append-only log of metadata operations, ordered by hybrid logical clock, from which every replica's state is derived.
_Avoid_: event stream, journal, changelog

**Index**:
A trusted replica's local, derived full-text and metadata search index; never replicated, always rebuildable.

**Pin**:
An access-point rule (a filter) whose matching items are kept fully available offline.

### Integrations

**Connector**:
A component that ingests items from an external source on a designated trusted replica (first: Gmail).
_Avoid_: plugin, importer, integration

**Ingestion**:
Idempotent creation/update of items by a connector, keyed by the source's own ID.

**Secret command**:
A user-configured shell command that prints a secret (for example `op read op://…`), used instead of prompting.

**Alert**:
A condition that needs the user (revoked token, lagging replica, full disk), written to the alert log, shown in the web UI and emailed.
