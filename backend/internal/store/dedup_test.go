package store_test

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
	"testing"

	"github.com/tanguy/mydata/backend/internal/store"
)

// splitmix is the e2e harness's "random" pattern: SplitMix64 from seed,
// little-endian words.
func splitmix(n int, seed uint64) []byte {
	out := make([]byte, n+8)
	x := seed
	for i := 0; i < n; i += 8 {
		x += 0x9e3779b97f4a7c15
		z := x
		z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
		z = (z ^ (z >> 27)) * 0x94d049bb133111eb
		z ^= z >> 31
		binary.LittleEndian.PutUint64(out[i:], z)
	}
	return out[:n]
}

func status(t *testing.T, s *store.Store) store.Status {
	t.Helper()
	st, err := s.Status()
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	return st
}

func TestStatusOfAnEmptyStoreHasNoBytesOrChunks(t *testing.T) {
	_, s := newStore(t)
	st := status(t, s)
	if st.LogicalBytes != 0 || st.StoredBytes != 0 || st.Chunks != 0 {
		t.Fatalf("Status = %+v, want zero logical/stored bytes and chunks", st)
	}
}

func TestTwoItemsWithTheSameContentShareTheirChunks(t *testing.T) {
	_, s := newStore(t)
	data := splitmix(5<<20, 1)
	a, err := s.Put(bytes.NewReader(data), store.PutInput{Name: "a.bin"})
	if err != nil {
		t.Fatal(err)
	}
	first := status(t, s)
	if first.LogicalBytes != int64(len(data)) {
		t.Errorf("LogicalBytes = %d, want %d", first.LogicalBytes, len(data))
	}
	if first.Chunks < 2 || first.Chunks != len(a.Current().Chunks) {
		t.Errorf("Chunks = %d, want the item's %d chunks (several for 5 MiB)", first.Chunks, len(a.Current().Chunks))
	}
	if first.StoredBytes < int64(len(data)) {
		t.Errorf("StoredBytes = %d, want at least the %d incompressible bytes", first.StoredBytes, len(data))
	}

	b, err := s.Put(bytes.NewReader(data), store.PutInput{Name: "b.bin"})
	if err != nil {
		t.Fatal(err)
	}
	second := status(t, s)
	if second.Chunks != first.Chunks || second.StoredBytes != first.StoredBytes {
		t.Errorf("second put grew the chunk store: %d chunks / %d bytes, was %d / %d",
			second.Chunks, second.StoredBytes, first.Chunks, first.StoredBytes)
	}
	if second.LogicalBytes != 2*int64(len(data)) {
		t.Errorf("LogicalBytes = %d, want %d", second.LogicalBytes, 2*len(data))
	}
	if fmt.Sprint(a.Current().Chunks) != fmt.Sprint(b.Current().Chunks) {
		t.Error("the two items' versions have different chunk lists")
	}
	for _, it := range []string{a.ID, b.ID} {
		if !bytes.Equal(content(t, s, it), data) {
			t.Errorf("%s does not round-trip", it)
		}
	}
}

func TestStoredBytesReflectCompression(t *testing.T) {
	_, s := newStore(t)
	var b strings.Builder
	for i := 0; b.Len() < 10<<20; i++ {
		fmt.Fprintf(&b, "%08d the quick brown fox jumps over the lazy dog\n", i)
	}
	data := []byte(b.String())
	it, err := s.Put(bytes.NewReader(data), store.PutInput{Name: "log.txt"})
	if err != nil {
		t.Fatal(err)
	}
	st := status(t, s)
	if st.LogicalBytes != int64(len(data)) || st.StoredBytes == 0 || st.StoredBytes > st.LogicalBytes/4 {
		t.Errorf("Status = %+v; want logical %d and stored under a quarter of it", st, len(data))
	}
	if !bytes.Equal(content(t, s, it.ID), data) {
		t.Error("text does not round-trip")
	}
}
