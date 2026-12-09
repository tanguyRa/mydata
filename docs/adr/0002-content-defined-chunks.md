# Deduplicated, content-defined chunk store instead of plain files on disk

Item content is split with content-defined chunking (FastCDC, ~1 MB target; small files are one chunk) and stored as compressed chunks addressed by a keyed hash. We chose this over mirroring a plain file tree because it gives dedup across versions, emails and attachments, cheap versions of large files and resumable transfers. The cost is that data is opaque without mydata, which recovery tooling and the recovery key must mitigate.

## Consequences

Chunk addressing and the encryption format are fixed in M1 even though encryption ships in M4, because changing the hashing scheme later means rewriting every chunk.
