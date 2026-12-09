package harness

import (
	"bytes"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRandomBytesIsSplitMix64LittleEndian(t *testing.T) {
	// SplitMix64 seeded with 0 starts 0xe220a8397b1dcdaf, 0x6e789e6aa1b965f4.
	got := hex.EncodeToString(RandomBytes(12, 0))
	if want := "afcd1d7b39a820e2f465b9a1"; got != want {
		t.Fatalf("RandomBytes(12, 0) = %s, want %s", got, want)
	}
	if bytes.Equal(RandomBytes(64, 1), RandomBytes(64, 2)) {
		t.Fatal("different seeds gave the same bytes")
	}
}

func TestTextBytesIsNumberedLines(t *testing.T) {
	got := string(TextBytes(70))
	want := "00000000 the quick brown fox jumps over the lazy dog\n00000001 the quic"
	if got != want {
		t.Fatalf("TextBytes(70) = %q, want %q", got, want)
	}
}

func TestParseSize(t *testing.T) {
	for in, want := range map[string]int64{"0": 0, "17": 17, "3KiB": 3072, "5MiB": 5 << 20, " 2 GiB ": 2 << 30, "9B": 9} {
		if got, err := ParseSize(in); err != nil || got != want {
			t.Errorf("ParseSize(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", "-1", "5MB", "1.5MiB", "x"} {
		if _, err := ParseSize(in); err == nil {
			t.Errorf("ParseSize(%q) accepted", in)
		}
	}
}

func TestGeneratedFilesAreWrittenBeforeTheFirstStep(t *testing.T) {
	root := t.TempDir()
	src := `
name: generated files
devices: [a]
generate:
  - {path: r.bin, size: 2KiB, seed: 7}
  - {path: sub/t.txt, size: 100, pattern: text}
  - path: r2.bin
    copy_of: r.bin
    patch: {offset: 1KiB, size: 16, seed: 9}
steps:
  - args: [size, r.bin]
    expect:
      json: {size: 2048}
  - args: [catfile, sub/t.txt]
    expect:
      stdout_regex: ['^00000000 the quick']
`
	sc, err := loadYAML(t, src)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := Run(t.Context(), sc, Config{Binary: fakeBin(t), Root: root}); err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(root, "work")
	r, _ := os.ReadFile(filepath.Join(work, "r.bin"))
	r2, _ := os.ReadFile(filepath.Join(work, "r2.bin"))
	if !bytes.Equal(r, RandomBytes(2048, 7)) {
		t.Fatal("r.bin is not RandomBytes(2048, 7)")
	}
	want := append([]byte(nil), r...)
	copy(want[1024:], RandomBytes(16, 9))
	if !bytes.Equal(r2, want) {
		t.Fatal("r2.bin is not r.bin with 16 bytes at 1KiB patched")
	}
}

func TestGenerateValidation(t *testing.T) {
	head := "name: x\ndevices: [a]\nsteps:\n  - args: [a]\ngenerate:\n"
	cases := map[string]string{
		"  - {path: a, size: 5MB}\n":                                   "invalid size",
		"  - {path: a, size: 5, pattern: zeros}\n":                     "unknown pattern",
		"  - {path: ../a, size: 5}\n":                                  "invalid path",
		"  - {path: a, copy_of: b}\n":                                  "not an earlier generated file",
		"  - {path: a, size: 5}\n  - {path: b, copy_of: a, size: 5}\n": "copy_of excludes",
		"  - {path: a, size: 5, patch: {offset: x, size: 1}}\n":        "patch offset",
		"  - {path: a, content: hi, size: 5}\n":                        "content excludes",
		"  - {path: a, content: hi, mtime: 2019-05-01}\n":              "invalid mtime",
	}
	for yaml, want := range cases {
		if _, err := loadYAML(t, head+yaml); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: want error containing %q, got %v", yaml, want, err)
		}
	}
}

func TestPatchPastTheEndFailsTheScenario(t *testing.T) {
	err := runYAML(t, "name: x\ndevices: [a]\ngenerate:\n  - {path: a, size: 10, patch: {offset: 8, size: 4}}\nsteps:\n  - args: [echo]\n")
	if err == nil || !strings.Contains(err.Error(), "past the end") {
		t.Fatalf("want a past-the-end error, got %v", err)
	}
}

func TestJSONNumComparisons(t *testing.T) {
	// fakebin json prints {"id":"item-42","n":3,...}; size prints a file's size.
	src := `
name: numbers
devices: [a]
generate:
  - {path: f, size: 3KiB}
steps:
  - args: [json]
    capture: {three: n}
  - args: [size, f]
    expect:
      json_num:
        size: "== 3KiB"
    capture: {s: size}
  - args: [json]
    expect:
      json_num:
        n: "== ${three}"
  - args: [size, f]
    expect:
      json_num:
        size: "<= ${s} + 1"
  - args: [size, f]
    expect:
      json_num:
        size: ">= 3 * 1KiB - 0"
  - args: [size, f]
    expect:
      json_num:
        size: "< 2 * ${s}"
  - args: [size, f]
    expect:
      json_num:
        size: "!= 0"
  - args: [size, f]
    expect:
      json_num:
        size: "> 1 + 1 - 2"
`
	if err := runYAML(t, src); err != nil {
		t.Fatal(err)
	}
}

func TestJSONNumFailuresAreReported(t *testing.T) {
	src := `
name: failing numbers
devices: [a]
steps:
  - args: [json]
    expect:
      json_num:
        n: "> 3"
        id: "== 1"
        missing: "== 1"
        nested.list.0: "< 1KiB - 1024"
`
	err := runYAML(t, src)
	if err == nil {
		t.Fatal("want failures")
	}
	for _, want := range []string{
		"json_num n: want > 3 (3), got 3",
		"json_num id: want an integer",
		"json_num missing: missing",
		"json_num nested.list.0: want < 0 (1KiB - 1024), got 1",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("want %q in:\n%v", want, err)
		}
	}
	if _, err := loadYAML(t, "name: x\ndevices: [a]\nsteps:\n  - args: [a]\n    expect: {json_num: {n: \"about 3\"}}\n"); err == nil || !strings.Contains(err.Error(), "must start with one of") {
		t.Errorf("want a load error for a bad comparison, got %v", err)
	}
}

func TestGeneratedContentAndMtime(t *testing.T) {
	root := t.TempDir()
	src := `
name: content and mtime
devices: [a]
generate:
  - {path: n.txt, content: "hello\n", mtime: "2019-05-01T12:00:00Z"}
  - {path: e.txt, content: ""}
steps:
  - args: [catfile, n.txt]
    expect:
      stdout: "hello\n"
`
	sc, err := loadYAML(t, src)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := Run(t.Context(), sc, Config{Binary: fakeBin(t), Root: root}); err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(root, "work")
	info, err := os.Stat(filepath.Join(work, "n.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2019, 5, 1, 12, 0, 0, 0, time.UTC); !info.ModTime().Equal(want) {
		t.Errorf("n.txt mtime = %v, want %v", info.ModTime(), want)
	}
	if e, err := os.ReadFile(filepath.Join(work, "e.txt")); err != nil || len(e) != 0 {
		t.Errorf("e.txt = %q, %v; want empty", e, err)
	}
}
