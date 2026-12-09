package chunk_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tanguy/mydata/backend/internal/chunk"
)

var update = flag.Bool("update", false, "rewrite testdata/boundaries.golden from the current chunker")

// splitmix returns n bytes of SplitMix64 output started at seed, each
// 64-bit word little-endian (the e2e harness's "random" pattern), so
// inputs do not depend on a Go library's generator.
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

// text returns n bytes of numbered lines (the e2e harness's "text" pattern):
// highly compressible, without long exact repeats.
func text(n int) []byte {
	var b strings.Builder
	for i := 0; b.Len() < n; i++ {
		fmt.Fprintf(&b, "%08d the quick brown fox jumps over the lazy dog\n", i)
	}
	return []byte(b.String()[:n])
}

// split runs the chunker over r and returns copies of the chunks.
func split(t *testing.T, r io.Reader) [][]byte {
	t.Helper()
	c := chunk.NewChunker(r)
	var out [][]byte
	for {
		b, err := c.Next()
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatalf("Next: %v", err)
		}
		out = append(out, append([]byte(nil), b...))
	}
}

func lengths(chunks [][]byte) []int {
	out := make([]int, len(chunks))
	for i, c := range chunks {
		out[i] = len(c)
	}
	return out
}

func TestChunkerEmptyStreamHasNoChunks(t *testing.T) {
	if got := split(t, bytes.NewReader(nil)); len(got) != 0 {
		t.Fatalf("got %d chunks, want none", len(got))
	}
}

func TestChunkerContentBelowTheMinimumIsOneChunk(t *testing.T) {
	for _, n := range []int{1, 4261, chunk.MinSize - 1} {
		data := splitmix(n, uint64(n))
		got := split(t, bytes.NewReader(data))
		if len(got) != 1 || !bytes.Equal(got[0], data) {
			t.Errorf("%d bytes: got chunks of lengths %v, want one chunk of the whole input", n, lengths(got))
		}
	}
}

func TestChunkerChunksConcatenateToTheInputAndRespectTheSizeBounds(t *testing.T) {
	for name, data := range map[string][]byte{
		"random 32 MiB": splitmix(32<<20, 1),
		"text 16 MiB":   text(16 << 20),
		"zeros 16 MiB":  make([]byte, 16<<20),
	} {
		t.Run(name, func(t *testing.T) {
			got := split(t, bytes.NewReader(data))
			if !bytes.Equal(bytes.Join(got, nil), data) {
				t.Fatal("chunks do not concatenate to the input")
			}
			for i, c := range got {
				if len(c) > chunk.MaxSize {
					t.Errorf("chunk %d: %d bytes, above MaxSize %d", i, len(c), chunk.MaxSize)
				}
				if i < len(got)-1 && len(c) < chunk.MinSize {
					t.Errorf("chunk %d (not the last): %d bytes, below MinSize %d", i, len(c), chunk.MinSize)
				}
			}
		})
	}
}

func TestChunkerAveragesAboutTheTargetSizeOnRandomContent(t *testing.T) {
	data := splitmix(64<<20, 2)
	got := split(t, bytes.NewReader(data))
	avg := len(data) / len(got)
	if avg < chunk.AvgSize/2 || avg > 2*chunk.AvgSize {
		t.Fatalf("%d chunks, average %d bytes; want within [%d, %d] around AvgSize", len(got), avg, chunk.AvgSize/2, 2*chunk.AvgSize)
	}
}

// oddReader returns data in short reads of varying sizes.
type oddReader struct {
	data []byte
	n    int
}

func (r *oddReader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, io.EOF
	}
	r.n++
	k := min(len(p), len(r.data), 1+(r.n*7919)%9000)
	copy(p, r.data[:k])
	r.data = r.data[k:]
	return k, nil
}

func TestChunkerBoundariesDoNotDependOnHowTheStreamIsRead(t *testing.T) {
	data := splitmix(12<<20, 3)
	want := lengths(split(t, bytes.NewReader(data)))
	got := lengths(split(t, &oddReader{data: data}))
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("short reads give chunk lengths %v, want %v", got, want)
	}
}

// newChunks counts the chunks of edited that are not chunks of orig.
func newChunks(orig, edited [][]byte) int {
	have := map[chunk.ID]bool{}
	for _, c := range orig {
		have[chunk.Sum(c)] = true
	}
	n := 0
	for _, c := range edited {
		if !have[chunk.Sum(c)] {
			n++
		}
	}
	return n
}

func TestChunkerBoundariesResynchroniseAfterAnEdit(t *testing.T) {
	data := splitmix(20<<20, 4)
	orig := split(t, bytes.NewReader(data))

	overwritten := append([]byte(nil), data...)
	copy(overwritten[10<<20:], splitmix(1<<10, 5))
	inserted := append(append(append([]byte(nil), data[:3<<20]...), splitmix(100, 6)...), data[3<<20:]...)
	deleted := append(append([]byte(nil), data[:7<<20]...), data[7<<20+100:]...)

	for name, edited := range map[string][]byte{
		"1 KiB overwritten in the middle": overwritten,
		"100 bytes inserted":              inserted,
		"100 bytes deleted":               deleted,
	} {
		t.Run(name, func(t *testing.T) {
			got := split(t, bytes.NewReader(edited))
			if len(got) < 5 {
				t.Fatalf("%d chunks for 20 MiB; want several", len(got))
			}
			if n := newChunks(orig, got); n > 3 {
				t.Errorf("%d of %d chunks are new after a small edit; want at most 3", n, len(got))
			}
		})
	}
}

// TestChunkerBoundariesArePinned fixes the chunk lengths of fixed inputs.
// Chunk boundaries are part of the on-disk format (ADR-0002, #16): if this
// test fails, the chunker changed and existing stores would stop
// deduplicating against new content. Regenerate the golden file only when
// changing the format on purpose: go test ./internal/chunk -run Pinned -update
func TestChunkerBoundariesArePinned(t *testing.T) {
	inputs := []struct {
		name string
		data []byte
	}{
		{"splitmix64 seed 42, 16 MiB", splitmix(16<<20, 42)},
		{"text, 8 MiB", text(8 << 20)},
		{"zeros, 9 MiB", make([]byte, 9<<20)},
	}
	var b strings.Builder
	for _, in := range inputs {
		fmt.Fprintf(&b, "%s:", in.name)
		for _, n := range lengths(split(t, bytes.NewReader(in.data))) {
			fmt.Fprintf(&b, " %d", n)
		}
		b.WriteString("\n")
	}
	golden := filepath.Join("testdata", "boundaries.golden")
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("no pinned boundaries (%v); once the chunker is final, record them with -update. Current:\n%s", err, b.String())
	}
	if b.String() != string(want) {
		t.Fatalf("chunk boundaries changed (they are part of the on-disk format).\nwant:\n%s\ngot:\n%s", want, b.String())
	}
}
