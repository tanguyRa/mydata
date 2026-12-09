package harness

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Generate describes a file the harness writes into the working directory
// before the first step, so large fixtures need not be committed. Content
// is deterministic: the same entry always gives the same bytes.
type Generate struct {
	// Path is relative to the working directory.
	Path string `yaml:"path"`
	// Size is the file size: an integer number of bytes, optionally with a
	// KiB, MiB or GiB suffix ("5MiB").
	Size string `yaml:"size"`
	// Pattern is "random" (default: seeded pseudo-random bytes) or "text"
	// (numbered, highly compressible lines).
	Pattern string `yaml:"pattern"`
	// Seed seeds the "random" pattern.
	Seed uint64 `yaml:"seed"`
	// CopyOf starts the file as a copy of an earlier generated file (Size
	// and Pattern must then be unset).
	CopyOf string `yaml:"copy_of"`
	// Content is the file's exact text (Size, Pattern and CopyOf must then
	// be unset).
	Content *string `yaml:"content"`
	// Patch overwrites a range of the file with seeded random bytes.
	Patch *Patch `yaml:"patch"`
	// Mtime, an RFC 3339 time, sets the file's modification (and access)
	// time after it is written; default: when it was written.
	Mtime string `yaml:"mtime"`
}

// Patch overwrites Size bytes at Offset with the "random" pattern for Seed.
type Patch struct {
	Offset string `yaml:"offset"`
	Size   string `yaml:"size"`
	Seed   uint64 `yaml:"seed"`
}

// textLine is the "text" pattern's line; %08d is the line number from 0.
const textLine = "%08d the quick brown fox jumps over the lazy dog\n"

// RandomBytes returns n bytes of the "random" pattern: the outputs of
// SplitMix64 started at seed, each written as 8 little-endian bytes, the
// last one truncated. Any language can reproduce it.
func RandomBytes(n int, seed uint64) []byte {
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

// TextBytes returns n bytes of the "text" pattern.
func TextBytes(n int) []byte {
	var b strings.Builder
	b.Grow(n + len(textLine))
	for i := 0; b.Len() < n; i++ {
		fmt.Fprintf(&b, textLine, i)
	}
	return []byte(b.String()[:n])
}

var sizeRx = regexp.MustCompile(`^\s*(\d+)\s*(B|KiB|MiB|GiB)?\s*$`)

// ParseSize parses an integer byte count with an optional KiB/MiB/GiB suffix.
func ParseSize(s string) (int64, error) {
	m := sizeRx.FindStringSubmatch(s)
	if m == nil {
		return 0, fmt.Errorf("invalid size %q", s)
	}
	n, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid size %q", s)
	}
	switch m[2] {
	case "KiB":
		n <<= 10
	case "MiB":
		n <<= 20
	case "GiB":
		n <<= 30
	}
	return n, nil
}

func (g Generate) validate(earlier map[string]bool) error {
	if g.Path == "" || filepath.IsAbs(g.Path) || strings.HasPrefix(filepath.Clean(g.Path), "..") {
		return fmt.Errorf("generate: invalid path %q", g.Path)
	}
	if g.Mtime != "" {
		if _, err := time.Parse(time.RFC3339, g.Mtime); err != nil {
			return fmt.Errorf("generate %s: invalid mtime %q (want RFC 3339)", g.Path, g.Mtime)
		}
	}
	if g.Content != nil {
		if g.Size != "" || g.Pattern != "" || g.CopyOf != "" {
			return fmt.Errorf("generate %s: content excludes size, pattern and copy_of", g.Path)
		}
	} else if g.CopyOf != "" {
		if g.Size != "" || g.Pattern != "" {
			return fmt.Errorf("generate %s: copy_of excludes size and pattern", g.Path)
		}
		if !earlier[g.CopyOf] {
			return fmt.Errorf("generate %s: copy_of %q is not an earlier generated file", g.Path, g.CopyOf)
		}
	} else {
		if _, err := ParseSize(g.Size); err != nil {
			return fmt.Errorf("generate %s: %w", g.Path, err)
		}
		if g.Pattern != "" && g.Pattern != "random" && g.Pattern != "text" {
			return fmt.Errorf("generate %s: unknown pattern %q", g.Path, g.Pattern)
		}
	}
	if p := g.Patch; p != nil {
		if _, err := ParseSize(p.Offset); err != nil {
			return fmt.Errorf("generate %s: patch offset: %w", g.Path, err)
		}
		if _, err := ParseSize(p.Size); err != nil {
			return fmt.Errorf("generate %s: patch size: %w", g.Path, err)
		}
	}
	return nil
}

// generate writes every generated file into the working directory.
func (r *runner) generate() error {
	made := map[string][]byte{}
	for _, g := range r.sc.Generate {
		var data []byte
		if g.Content != nil {
			data = []byte(*g.Content)
		} else if g.CopyOf != "" {
			data = append([]byte(nil), made[g.CopyOf]...)
		} else {
			n, _ := ParseSize(g.Size)
			if g.Pattern == "text" {
				data = TextBytes(int(n))
			} else {
				data = RandomBytes(int(n), g.Seed)
			}
		}
		if p := g.Patch; p != nil {
			off, _ := ParseSize(p.Offset)
			n, _ := ParseSize(p.Size)
			if off+n > int64(len(data)) {
				return fmt.Errorf("generate %s: patch [%d, %d) is past the end (%d bytes)", g.Path, off, off+n, len(data))
			}
			copy(data[off:], RandomBytes(int(n), p.Seed))
		}
		made[g.Path] = data
		dst := filepath.Join(r.workdir, g.Path)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			return err
		}
		if g.Mtime != "" {
			mt, _ := time.Parse(time.RFC3339, g.Mtime)
			if err := os.Chtimes(dst, mt, mt); err != nil {
				return err
			}
		}
	}
	return nil
}
