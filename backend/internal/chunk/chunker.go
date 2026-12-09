package chunk

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"strings"
)

// Chunk size bounds of the content-defined chunker (ADR-0002). Content
// shorter than MinSize is one chunk; no chunk is longer than MaxSize.
// These, the chunker's algorithm and its tables are part of the on-disk
// format: changing them changes chunk boundaries, hence chunk IDs (#16).
const (
	MinSize = 256 << 10
	AvgSize = 1 << 20
	MaxSize = 4 << 20
)

// The chunker is FastCDC (Xia et al., USENIX ATC 2016) with normalized
// chunking at level 2, as fixed here (part of the on-disk format):
//
//   - The gear hash is h = h<<1 + gear[b] over uint64, so h depends on the
//     last 64 bytes only. It restarts at 0 at each chunk start and is only
//     computed from MinSize bytes into the chunk on (cut-point skipping).
//   - A cut is made after byte i (chunk length i+1) when the top bits of h
//     are all zero: the top 22 bits (maskSmall) while the chunk is shorter
//     than AvgSize, the top 18 bits (maskLarge) from AvgSize on. A chunk
//     reaching MaxSize is cut there; the stream's end ends the last chunk.
//   - gear[i] is the i-th output (i = 0..255) of SplitMix64 started at
//     gearSeed.
const (
	maskSmall = uint64(1<<22-1) << (64 - 22)
	maskLarge = uint64(1<<18-1) << (64 - 18)
	gearSeed  = 0x6d79646174612d31 // "mydata-1"
)

var gear = func() (t [256]uint64) {
	x := uint64(gearSeed)
	for i := range t {
		x += 0x9e3779b97f4a7c15
		z := x
		z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
		z = (z ^ (z >> 27)) * 0x94d049bb133111eb
		t[i] = z ^ (z >> 31)
	}
	return t
}()

// cut returns the length of the chunk starting at data[0]. data holds at
// least MaxSize bytes unless it is the rest of the stream.
func cut(data []byte) int {
	n := len(data)
	if n <= MinSize {
		return n
	}
	if n > MaxSize {
		n = MaxSize
	}
	normal := min(n, AvgSize)
	var h uint64
	i := MinSize
	for ; i < normal; i++ {
		h = h<<1 + gear[data[i]]
		if h&maskSmall == 0 {
			return i + 1
		}
	}
	for ; i < n; i++ {
		h = h<<1 + gear[data[i]]
		if h&maskLarge == 0 {
			return i + 1
		}
	}
	return n
}

// Chunker splits a stream into content-defined chunks (FastCDC), reading
// it incrementally: it holds at most MaxSize bytes of the stream.
type Chunker struct {
	r     io.Reader
	buf   []byte // buffered stream bytes; buf[start:] not yet returned
	start int
	eof   bool
}

// NewChunker returns a chunker reading r.
func NewChunker(r io.Reader) *Chunker {
	return &Chunker{r: r, buf: make([]byte, 0, MaxSize)}
}

// Next returns the next chunk's plaintext, or io.EOF after the last one.
// An empty stream has no chunks. The returned slice is only valid until
// the next call.
func (c *Chunker) Next() ([]byte, error) {
	if err := c.fill(); err != nil {
		return nil, err
	}
	rest := c.buf[c.start:]
	if len(rest) == 0 {
		return nil, io.EOF
	}
	n := cut(rest)
	c.start += n
	return rest[:n], nil
}

// fill moves the unreturned bytes to the front of the buffer and reads
// until it holds MaxSize bytes or the stream ends, so boundaries do not
// depend on how the reader splits its reads.
func (c *Chunker) fill() error {
	if c.start > 0 {
		c.buf = c.buf[:copy(c.buf, c.buf[c.start:])]
		c.start = 0
	}
	for !c.eof && len(c.buf) < MaxSize {
		n, err := c.r.Read(c.buf[len(c.buf):MaxSize])
		c.buf = c.buf[:len(c.buf)+n]
		if errors.Is(err, io.EOF) {
			c.eof = true
		} else if err != nil {
			return err
		}
	}
	return nil
}

// Stats summarises what a chunk store holds.
type Stats struct {
	// Chunks is the number of distinct chunks stored.
	Chunks int
	// StoredBytes is the total size of their containers on disk (after
	// dedup and compression).
	StoredBytes int64
}

// Stats reports the number of chunks the store holds and their size on
// disk. Temporary files of interrupted writes are not counted.
func (s *Store) Stats() (Stats, error) {
	var st Stats
	err := filepath.WalkDir(s.dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() || strings.HasPrefix(d.Name(), ".tmp-") {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		st.Chunks++
		st.StoredBytes += info.Size()
		return nil
	})
	if err != nil {
		return Stats{}, fmt.Errorf("chunk: measure store: %w", err)
	}
	return st, nil
}
