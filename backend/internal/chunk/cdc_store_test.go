package chunk_test

import (
	"bytes"
	"io"
	"testing"

	"github.com/tanguy/mydata/backend/internal/chunk"
)

func openStore(t *testing.T) *chunk.Store {
	t.Helper()
	s, err := chunk.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func put(t *testing.T, s *chunk.Store, data []byte) []chunk.ID {
	t.Helper()
	ids, err := s.Put(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	return ids
}

func stats(t *testing.T, s *chunk.Store) chunk.Stats {
	t.Helper()
	st, err := s.Stats()
	if err != nil {
		t.Fatalf("Stats: %v", err)
	}
	return st
}

// overhead bounds the container header bytes per chunk.
const overhead = 64

func TestPutStoresTheChunkersChunks(t *testing.T) {
	s := openStore(t)
	data := splitmix(5<<20, 10)
	ids := put(t, s, data)
	want := split(t, bytes.NewReader(data))
	if len(want) < 2 {
		t.Fatalf("chunker gave %d chunks for 5 MiB, want several", len(want))
	}
	if len(ids) != len(want) {
		t.Fatalf("Put returned %d chunk IDs, the chunker gives %d chunks", len(ids), len(want))
	}
	for i, c := range want {
		if ids[i] != chunk.Sum(c) {
			t.Errorf("chunk %d: Put gave %s, want Sum of the chunker's chunk %s", i, ids[i], chunk.Sum(c))
		}
	}
}

func TestStatsOfAnEmptyStoreAreZero(t *testing.T) {
	if st := stats(t, openStore(t)); st != (chunk.Stats{}) {
		t.Fatalf("Stats = %+v, want zero", st)
	}
}

func TestPuttingTheSameContentAgainAddsNothing(t *testing.T) {
	s := openStore(t)
	data := splitmix(5<<20, 11)
	ids := put(t, s, data)
	first := stats(t, s)
	distinct := map[chunk.ID]bool{}
	for _, id := range ids {
		distinct[id] = true
	}
	if first.Chunks != len(distinct) {
		t.Errorf("Stats.Chunks = %d, want the %d distinct chunks put", first.Chunks, len(distinct))
	}
	if first.StoredBytes < int64(len(data)) || first.StoredBytes > int64(len(data)+overhead*len(ids)) {
		t.Errorf("Stats.StoredBytes = %d for %d incompressible bytes in %d chunks", first.StoredBytes, len(data), len(ids))
	}
	put(t, s, data)
	if again := stats(t, s); again != first {
		t.Errorf("after putting the same content again Stats = %+v, want unchanged %+v", again, first)
	}
}

func TestAnEditInTheMiddleStoresOnlyAFewChunks(t *testing.T) {
	s := openStore(t)
	data := splitmix(20<<20, 12)
	put(t, s, data)
	before := stats(t, s)
	edited := append([]byte(nil), data...)
	copy(edited[10<<20:], splitmix(1<<10, 13))
	var out bytes.Buffer
	ids := put(t, s, edited)
	if err := s.Get(ids, &out); err != nil || !bytes.Equal(out.Bytes(), edited) {
		t.Fatalf("edited content does not round-trip: %v", err)
	}
	after := stats(t, s)
	if d := after.Chunks - before.Chunks; d < 1 || d > 3 {
		t.Errorf("the edit added %d chunks, want 1 to 3", d)
	}
	if d := after.StoredBytes - before.StoredBytes; d > 3*chunk.AvgSize+3*overhead {
		t.Errorf("the edit added %d stored bytes, want at most ~3 chunks' worth (%d)", d, 3*chunk.AvgSize)
	}
}

func TestCompressibleContentIsStoredCompressed(t *testing.T) {
	s := openStore(t)
	data := text(10 << 20)
	ids := put(t, s, data)
	if st := stats(t, s); st.StoredBytes == 0 || st.StoredBytes > int64(len(data)/4) {
		t.Errorf("Stats.StoredBytes = %d for %d bytes of text; want under a quarter", st.StoredBytes, len(data))
	}
	var out bytes.Buffer
	if err := s.Get(ids, &out); err != nil || !bytes.Equal(out.Bytes(), data) {
		t.Fatalf("text does not round-trip: %v", err)
	}
}

// probeReader serves data and, once more than probeAt bytes have been read,
// records the store's chunk count.
type probeReader struct {
	t       *testing.T
	s       *chunk.Store
	data    []byte
	read    int
	probeAt int
	probed  bool
	chunks  int
}

func (r *probeReader) Read(p []byte) (int, error) {
	if r.read > r.probeAt && !r.probed {
		r.probed = true
		r.chunks = stats(r.t, r.s).Chunks
	}
	if r.read == len(r.data) {
		return 0, io.EOF
	}
	n := copy(p, r.data[r.read:])
	r.read += n
	return n, nil
}

// Put must stream: with 16 MiB to store, chunks are written while the
// input is still being read, rather than after reading it all.
func TestPutWritesChunksWhileReading(t *testing.T) {
	s := openStore(t)
	r := &probeReader{t: t, s: s, data: splitmix(16<<20, 14), probeAt: 3 * chunk.MaxSize}
	if _, err := s.Put(r); err != nil {
		t.Fatalf("Put: %v", err)
	}
	if !r.probed {
		t.Fatal("Put never read past the probe point")
	}
	if r.chunks == 0 {
		t.Errorf("no chunk was stored after reading %d bytes; Put must not buffer the whole stream", r.probeAt)
	}
}
