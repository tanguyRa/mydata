# The web UI is a standalone static client of a trusted replica

The web UI holds no data: it is a static app, served by the VPS and by every main storage, that talks over WireGuard to the first reachable, unlocked trusted replica in an ordered list. Search and rich features use that replica's index. When the replica is locked, the browser can unlock it (passphrase sent once, key held in memory until restart). We rejected a zero-knowledge browser client because client-side full-text search is a project on its own.
