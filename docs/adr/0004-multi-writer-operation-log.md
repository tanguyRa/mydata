# Multi-writer operation log with hybrid logical clocks

Every device may write, including access points while offline. Metadata changes are replicated as an append-only operation log ordered by hybrid logical clock. Chunks never conflict (content-addressed). Tags merge as sets (add/remove), other scalar metadata is last-writer-wins per field, and concurrent content edits keep both versions and flag the item as a conflict. We rejected a single-primary design because it can't support offline writes or the planned move to P2P transport.
