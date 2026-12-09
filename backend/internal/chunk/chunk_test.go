package chunk_test

import (
	"bytes"
	"errors"
	"math/rand"
	"path/filepath"
	"regexp"
	"testing"

	"lukechampine.com/blake3"

	"github.com/tanguy/mydata/backend/internal/chunk"
)

func randomBytes(n int, seed int64) []byte {
	b := make([]byte, n)
	rand.New(rand.NewSource(seed)).Read(b)
	return b
}

func TestSumIsKeyedBLAKE3WithThePlaceholderKey(t *testing.T) {
	for _, data := range [][]byte{nil, []byte("hello"), randomBytes(100_000, 1)} {
		h := blake3.New(32, chunk.PlaceholderKey[:])
		h.Write(data)
		var want chunk.ID
		copy(want[:], h.Sum(nil))
		if got := chunk.Sum(data); got != want {
			t.Errorf("Sum(%d bytes) = %s, want keyed BLAKE3 %x", len(data), got, want[:])
		}
		if unkeyed := blake3.Sum256(data); chunk.Sum(data) == chunk.ID(unkeyed) {
			t.Errorf("Sum(%d bytes) is the unkeyed hash", len(data))
		}
	}
}

func TestIDStringRoundTrips(t *testing.T) {
	id := chunk.Sum([]byte("x"))
	s := id.String()
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(s) {
		t.Fatalf("String() = %q, want 64 lowercase hex characters", s)
	}
	got, err := chunk.ParseID(s)
	if err != nil || got != id {
		t.Fatalf("ParseID(%q) = %v, %v; want %v", s, got, err, id)
	}
	if _, err := chunk.ParseID("zz"); err == nil {
		t.Error("ParseID accepted an invalid ID")
	}
}

func TestContainerRoundTripsAndHasAVersionedHeader(t *testing.T) {
	payloads := map[string][]byte{
		"empty":        {},
		"text":         []byte("Shopping list\n- milk\n"),
		"random":       randomBytes(200_000, 2),
		"compressible": bytes.Repeat([]byte("abcdef"), 50_000),
	}
	for name, plain := range payloads {
		t.Run(name, func(t *testing.T) {
			c, err := chunk.Seal(plain)
			if err != nil {
				t.Fatalf("Seal: %v", err)
			}
			h, err := chunk.ReadHeader(c)
			if err != nil {
				t.Fatalf("ReadHeader: %v", err)
			}
			if h.Version != chunk.ContainerVersion || h.Envelope != chunk.EnvelopeNone {
				t.Errorf("header %+v: want version %d and no envelope", h, chunk.ContainerVersion)
			}
			got, err := chunk.Unseal(c)
			if err != nil {
				t.Fatalf("Unseal: %v", err)
			}
			if !bytes.Equal(got, plain) {
				t.Errorf("Unseal returned %d bytes, want the %d sealed", len(got), len(plain))
			}
		})
	}
}

func TestUnsealRejectsDamagedContainers(t *testing.T) {
	c, err := chunk.Seal([]byte("some content that will be cut short"))
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	for name, bad := range map[string][]byte{"empty": {}, "header only": c[:2], "garbage": []byte("not a container at all")} {
		if _, err := chunk.Unseal(bad); !errors.Is(err, chunk.ErrCorrupt) {
			t.Errorf("%s: want ErrCorrupt, got %v", name, err)
		}
	}
}

func TestStoreRoundTripsContent(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "chunks")
	s, err := chunk.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{
		"empty":  {},
		"small":  []byte("hello\x00world"),
		"3 MiB":  randomBytes(3<<20, 3),
		"binary": randomBytes(4261, 4),
	} {
		t.Run(name, func(t *testing.T) {
			ids, err := s.Put(bytes.NewReader(data))
			if err != nil {
				t.Fatalf("Put: %v", err)
			}
			var out bytes.Buffer
			if err := s.Get(ids, &out); err != nil {
				t.Fatalf("Get: %v", err)
			}
			if !bytes.Equal(out.Bytes(), data) {
				t.Errorf("Get returned %d bytes, want the %d put", out.Len(), len(data))
			}
		})
	}
}

func TestSmallContentIsOneChunkIdentifiedBySum(t *testing.T) {
	s, err := chunk.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("a small file")
	ids, err := s.Put(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	if len(ids) != 1 || ids[0] != chunk.Sum(data) {
		t.Fatalf("Put = %v, want [%v]", ids, chunk.Sum(data))
	}
	if ok, err := s.Has(ids[0]); err != nil || !ok {
		t.Errorf("Has(put chunk) = %t, %v; want true", ok, err)
	}
	if ok, err := s.Has(chunk.Sum([]byte("never stored"))); err != nil || ok {
		t.Errorf("Has(unknown chunk) = %t, %v; want false", ok, err)
	}
}

func TestPuttingTheSameContentTwiceGivesTheSameChunks(t *testing.T) {
	s, err := chunk.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	data := randomBytes(10_000, 5)
	a, err := s.Put(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Put(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(a) == 0 || !equalIDs(a, b) {
		t.Errorf("want the same non-empty chunk list, got %v and %v", a, b)
	}
}

func TestContentSurvivesReopening(t *testing.T) {
	dir := t.TempDir()
	s, err := chunk.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	data := randomBytes(50_000, 6)
	ids, err := s.Put(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	s2, err := chunk.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := s2.Get(ids, &out); err != nil || !bytes.Equal(out.Bytes(), data) {
		t.Fatalf("Get after reopen: %v, %d bytes (want %d)", err, out.Len(), len(data))
	}
}

func TestGetOfAMissingChunkFails(t *testing.T) {
	s, err := chunk.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	err = s.Get([]chunk.ID{chunk.Sum([]byte("never stored"))}, &bytes.Buffer{})
	if !errors.Is(err, chunk.ErrMissing) {
		t.Fatalf("want ErrMissing, got %v", err)
	}
}

func equalIDs(a, b []chunk.ID) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
