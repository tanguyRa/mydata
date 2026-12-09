# Today's single-user design replaces the earlier "DataBlock (Federated Edition)" design

The first commit described a multi-user, federated system: `user@instance` handles, sharing across public instances, live collaboration, a folder tree, whole-file SHA-256 blobs, all in a PostgreSQL server. It was replaced by the design in [PRD.md](../PRD.md): one user, tags instead of folders, chunked and encrypted content, an embedded store per device, WireGuard only, Gmail as the first feature. The Postgres schema, sqlc setup and old PRD/roadmap were removed (they remain in git history). The Go backend and SvelteKit frontend skeleton were kept: the backend entry point became the single `mydata` binary and the frontend became a static single-page app (ADR-0007).

## Considered Options

Keeping both designs side by side, or merging federation and sharing into the new design. Rejected because single-user ownership and no sharing are deliberate scope decisions; the data model stays ready for more users later.
