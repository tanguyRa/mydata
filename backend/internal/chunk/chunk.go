// Package chunk is the chunk store: it turns a byte stream into an ordered
// list of chunks and back, and hides chunking, hashing, the chunk container
// and the on-disk layout from its callers (PRD module boundaries, ADR-0002).
//
// Decisions fixed here (frozen with the on-disk formats in #16):
//   - A chunk ID is the keyed BLAKE3 hash (32 bytes) of the chunk's
//     plaintext, keyed with PlaceholderKey until M4 brings real keys.
//   - Every chunk is written in a versioned container whose header records
//     the container version, the compression and an encryption envelope
//     slot (EnvelopeNone until M4).
//   - M1-02 stores one chunk per item; M1-03 brings FastCDC.
package chunk

import (
	"errors"
	"io"
)

// errNotImplemented marks the RED-phase stubs of M1-02.
var errNotImplemented = errors.New("chunk: not implemented")

// ID identifies a chunk: the keyed BLAKE3 hash of its plaintext.
type ID [32]byte

// String is the ID in lowercase hex (64 characters).
func (id ID) String() string { return "" }

// ParseID parses the form produced by String.
func ParseID(s string) (ID, error) { return ID{}, errNotImplemented }

// PlaceholderKey keys chunk IDs until M4 replaces it with a key derived
// from the master key. It is part of the chunk ID format.
var PlaceholderKey = [32]byte([]byte("mydata placeholder chunk key, M1"))

// Sum returns the ID of a chunk with the given plaintext.
func Sum(plain []byte) ID { return ID{} }

// ContainerVersion is the chunk container format written by Seal.
const ContainerVersion = 1

// Compression is the compression of a container's payload.
type Compression uint8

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
)

// Seal wraps a chunk's plaintext in a container.
func Seal(plain []byte) ([]byte, error) { return nil, errNotImplemented }

// Unseal returns the plaintext of a container written by Seal.
func Unseal(container []byte) ([]byte, error) { return nil, errNotImplemented }

// ReadHeader reads the header of a container.
func ReadHeader(container []byte) (Header, error) { return Header{}, errNotImplemented }

// Store is a chunk store rooted in a directory.
type Store struct {
	dir string
}

// Open opens (creating it if needed) the chunk store in dir.
func Open(dir string) (*Store, error) { return &Store{dir: dir}, nil }

// Put stores the stream's content and returns its ordered chunk list.
// Storing content that is already present stores nothing new.
func (s *Store) Put(r io.Reader) ([]ID, error) { return nil, errNotImplemented }

// Get writes the content of the chunk list to w, in order. It returns an
// error wrapping ErrMissing if a chunk is not in the store.
func (s *Store) Get(ids []ID, w io.Writer) error { return errNotImplemented }

// Has reports whether the store holds the chunk.
func (s *Store) Has(id ID) (bool, error) { return false, errNotImplemented }
