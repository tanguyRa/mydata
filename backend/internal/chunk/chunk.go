// Package chunk is the chunk store: it turns a byte stream into an ordered
// list of chunks and back, and hides chunking, hashing, the chunk container
// and the on-disk layout from its callers (PRD module boundaries, ADR-0002).
//
// Decisions fixed here (frozen with the on-disk formats in #16):
//   - A chunk ID is the keyed BLAKE3 hash (32 bytes) of the chunk's
//     plaintext, keyed with PlaceholderKey until M4 brings real keys.
//   - Every chunk is written in a versioned container whose header records
//     the container version, the compression and an encryption envelope
//     slot (EnvelopeNone until M4). See Seal for the byte layout.
//   - On disk, chunk <id> lives in <dir>/<first 2 hex chars>/<64 hex chars>.
//   - Content is split into chunks by FastCDC (see Chunker); the chunk
//     size bounds, gear table and masks are part of the format.
package chunk

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"lukechampine.com/blake3"
)

// ID identifies a chunk: the keyed BLAKE3 hash of its plaintext.
type ID [32]byte

// String is the ID in lowercase hex (64 characters).
func (id ID) String() string { return hex.EncodeToString(id[:]) }

// MarshalText encodes the ID as String does (used in operation bodies).
func (id ID) MarshalText() ([]byte, error) { return []byte(id.String()), nil }

// UnmarshalText decodes the form produced by MarshalText.
func (id *ID) UnmarshalText(b []byte) error {
	got, err := ParseID(string(b))
	if err != nil {
		return err
	}
	*id = got
	return nil
}

// ParseID parses the form produced by String.
func ParseID(s string) (ID, error) {
	var id ID
	if len(s) != 2*len(id) {
		return ID{}, fmt.Errorf("chunk: invalid ID %q", s)
	}
	if _, err := hex.Decode(id[:], []byte(s)); err != nil {
		return ID{}, fmt.Errorf("chunk: invalid ID %q", s)
	}
	if id.String() != s { // reject uppercase hex: one canonical form
		return ID{}, fmt.Errorf("chunk: invalid ID %q", s)
	}
	return id, nil
}

// PlaceholderKey keys chunk IDs until M4 replaces it with a key derived
// from the master key. It is part of the chunk ID format.
var PlaceholderKey = [32]byte([]byte("mydata placeholder chunk key, M1"))

// Sum returns the ID of a chunk with the given plaintext.
func Sum(plain []byte) ID {
	h := blake3.New(32, PlaceholderKey[:])
	h.Write(plain)
	var id ID
	h.Sum(id[:0])
	return id
}

// ContainerVersion is the chunk container format written by Seal.
const ContainerVersion = 1

// Compression is the compression of a container's payload.
type Compression uint8

const (
	// CompressionNone stores the payload as is (used when compressing
	// would not make it smaller).
	CompressionNone Compression = 0
	// CompressionDeflate is raw DEFLATE (RFC 1951).
	CompressionDeflate Compression = 1
)

// Envelope is the encryption envelope of a container's payload.
type Envelope uint8

// EnvelopeNone means the payload is not encrypted (until M4).
const EnvelopeNone Envelope = 0

// Header is the fixed header at the start of a chunk container.
type Header struct {
	Version     uint8
	Compression Compression
	Envelope    Envelope
}

var (
	// ErrCorrupt is returned for a container that cannot be read.
	ErrCorrupt = errors.New("chunk: corrupt container")
	// ErrMissing is returned by Get for a chunk the store does not hold.
	ErrMissing = errors.New("chunk: missing chunk")
	// ErrUnsupported is returned for a container using a version,
	// compression or envelope this binary does not know.
	ErrUnsupported = errors.New("chunk: unsupported container")
)

// Container layout (version 1), all integers big-endian:
//
//	offset size
//	0      4    magic "MDCK"
//	4      1    container version (1)
//	5      1    compression (CompressionNone, CompressionDeflate)
//	6      1    envelope (EnvelopeNone; M4 adds encrypted envelopes whose
//	            parameters, such as nonce and wrapped data key, start the
//	            payload)
//	7      1    reserved, 0
//	8      8    plaintext length
//	16     ...  payload: the plaintext, compressed then (from M4) enveloped
var magic = [4]byte{'M', 'D', 'C', 'K'}

const headerSize = 16

// Seal wraps a chunk's plaintext in a container.
func Seal(plain []byte) ([]byte, error) {
	var z bytes.Buffer
	w, err := flate.NewWriter(&z, flate.DefaultCompression)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(plain); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	comp, payload := CompressionDeflate, z.Bytes()
	if len(payload) >= len(plain) {
		comp, payload = CompressionNone, plain
	}
	out := make([]byte, headerSize, headerSize+len(payload))
	copy(out, magic[:])
	out[4] = ContainerVersion
	out[5] = byte(comp)
	out[6] = byte(EnvelopeNone)
	binary.BigEndian.PutUint64(out[8:], uint64(len(plain)))
	return append(out, payload...), nil
}

// ReadHeader reads the header of a container.
func ReadHeader(container []byte) (Header, error) {
	if len(container) < headerSize || !bytes.Equal(container[:4], magic[:]) {
		return Header{}, ErrCorrupt
	}
	return Header{Version: container[4], Compression: Compression(container[5]), Envelope: Envelope(container[6])}, nil
}

// Unseal returns the plaintext of a container written by Seal.
func Unseal(container []byte) ([]byte, error) {
	h, err := ReadHeader(container)
	if err != nil {
		return nil, err
	}
	if h.Version != ContainerVersion {
		return nil, fmt.Errorf("%w: version %d", ErrUnsupported, h.Version)
	}
	if h.Envelope != EnvelopeNone {
		return nil, fmt.Errorf("%w: envelope %d", ErrUnsupported, h.Envelope)
	}
	size := binary.BigEndian.Uint64(container[8:headerSize])
	payload := container[headerSize:]
	var plain []byte
	switch h.Compression {
	case CompressionNone:
		plain = payload
	case CompressionDeflate:
		r := flate.NewReader(bytes.NewReader(payload))
		// Read at most one byte more than announced to detect a mismatch.
		plain, err = io.ReadAll(io.LimitReader(r, int64(size)+1))
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrCorrupt, err)
		}
	default:
		return nil, fmt.Errorf("%w: compression %d", ErrUnsupported, h.Compression)
	}
	if uint64(len(plain)) != size {
		return nil, fmt.Errorf("%w: length %d, header says %d", ErrCorrupt, len(plain), size)
	}
	return plain, nil
}

// Store is a chunk store rooted in a directory.
type Store struct {
	dir string
}

// Open opens (creating it if needed) the chunk store in dir.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("chunk: create store: %w", err)
	}
	return &Store{dir: dir}, nil
}

func (s *Store) path(id ID) string {
	h := id.String()
	return filepath.Join(s.dir, h[:2], h)
}

// Put stores the stream's content and returns its ordered chunk list.
// Storing content that is already present stores nothing new.
//
// The stream is split by the Chunker and each chunk is stored as soon as
// it is cut, so Put holds at most MaxSize bytes of the stream. An empty
// stream is one empty chunk, so every version has chunks.
func (s *Store) Put(r io.Reader) ([]ID, error) {
	buf := chunkerBufs.Get().(*[]byte)
	defer chunkerBufs.Put(buf)
	c := &Chunker{r: r, buf: (*buf)[:0]}
	var ids []ID
	for {
		plain, err := c.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		id, err := s.putChunk(plain)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		id, err := s.putChunk(nil)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// chunkerBufs recycles the chunker's MaxSize buffer across Puts (a
// folder import puts thousands of files).
var chunkerBufs = sync.Pool{New: func() any {
	b := make([]byte, 0, MaxSize)
	return &b
}}

func (s *Store) putChunk(plain []byte) (ID, error) {
	id := Sum(plain)
	if ok, err := s.Has(id); err != nil || ok {
		return id, err
	}
	c, err := Seal(plain)
	if err != nil {
		return ID{}, err
	}
	p := s.path(id)
	if err := s.mkShard(filepath.Dir(p)); err != nil {
		return ID{}, fmt.Errorf("chunk: %w", err)
	}
	if err := writeFileAtomic(p, c); err != nil {
		return ID{}, fmt.Errorf("chunk: write %s: %w", id, err)
	}
	return id, nil
}

// mkShard creates a shard directory, syncing the store directory when it
// is new so the shard survives a crash.
func (s *Store) mkShard(dir string) error {
	if _, err := os.Stat(dir); err == nil {
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return syncDir(s.dir)
}

// writeFileAtomic writes data to a temporary file next to path, syncs it,
// renames it into place and syncs the directory, so path is either absent
// or complete, and durable once this returns.
func writeFileAtomic(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp) // no-op once renamed
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	return syncDir(filepath.Dir(path))
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

// Get writes the content of the chunk list to w, in order. It returns an
// error wrapping ErrMissing if a chunk is not in the store.
func (s *Store) Get(ids []ID, w io.Writer) error {
	for _, id := range ids {
		c, err := os.ReadFile(s.path(id))
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%w: %s", ErrMissing, id)
		}
		if err != nil {
			return fmt.Errorf("chunk: read %s: %w", id, err)
		}
		plain, err := Unseal(c)
		if err != nil {
			return fmt.Errorf("chunk %s: %w", id, err)
		}
		if Sum(plain) != id {
			return fmt.Errorf("chunk %s: %w: content does not match its ID", id, ErrCorrupt)
		}
		if _, err := w.Write(plain); err != nil {
			return err
		}
	}
	return nil
}

// Has reports whether the store holds the chunk.
func (s *Store) Has(id ID) (bool, error) {
	_, err := os.Stat(s.path(id))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}
