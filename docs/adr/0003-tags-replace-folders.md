# Tags replace folders

There is no folder hierarchy. Items carry hierarchical tags (`work/clientA` matches `work`) and `key:value` tags; system tags are derived automatically; saved filters play the role of virtual folders. Imported folder paths become `import/<path>` tags so no structure is lost. A filesystem projection (tags as directories, FUSE) is deliberately out of scope for now because an item with several tags has no single place.
