package chunk

import "io"

// Chunk size bounds of the content-defined chunker (ADR-0002). Content
// shorter than MinSize is one chunk; no chunk is longer than MaxSize.
// These, the chunker's algorithm and its tables are part of the on-disk
// format: changing them changes chunk boundaries, hence chunk IDs (#16).
const (
	MinSize = 256 << 10
	AvgSize = 1 << 20
	MaxSize = 4 << 20
)

// Chunker splits a stream into content-defined chunks (FastCDC), reading
// it incrementally.
type Chunker struct {
	r    io.Reader
	done bool
}

// NewChunker returns a chunker reading r.
func NewChunker(r io.Reader) *Chunker { return &Chunker{r: r} }

// Next returns the next chunk's plaintext, or io.EOF after the last one.
// An empty stream has no chunks. The returned slice is only valid until
// the next call.
//
// TODO(M1-03): stub, returns the whole stream as one chunk.
func (c *Chunker) Next() ([]byte, error) {
	if c.done {
		return nil, io.EOF
	}
	c.done = true
	b, err := io.ReadAll(c.r)
	if err != nil {
		return nil, err
	}
	if len(b) == 0 {
		return nil, io.EOF
	}
	return b, nil
}

// Stats summarises what a chunk store holds.
type Stats struct {
	// Chunks is the number of distinct chunks stored.
	Chunks int
	// StoredBytes is the total size of their containers on disk (after
	// dedup and compression).
	StoredBytes int64
}

// Stats reports the number of chunks the store holds and their size on disk.
//
// TODO(M1-03): stub.
func (s *Store) Stats() (Stats, error) { return Stats{}, nil }
