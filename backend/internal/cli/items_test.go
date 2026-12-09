package cli_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tanguy/mydata/backend/internal/cli"
)

// runEnv invokes the CLI with the given environment.
func runEnv(t *testing.T, env map[string]string, args ...string) result {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cli.Run(args, func(k string) string { return env[k] }, strings.NewReader(""), &stdout, &stderr)
	return result{code, stdout.String(), stderr.String()}
}

// initStore returns an initialised data dir and a dir for input files.
func initStore(t *testing.T) (home, files string) {
	t.Helper()
	home, files = t.TempDir(), t.TempDir()
	if r := run(t, home, "init"); r.code != 0 {
		t.Fatalf("init: exit %d, stderr %q", r.code, r.stderr)
	}
	return home, files
}

func writeFile(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func putID(t *testing.T, home string, args ...string) string {
	t.Helper()
	r := run(t, home, append([]string{"--json", "put"}, args...)...)
	if r.code != 0 {
		t.Fatalf("put: exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
	id, _ := decode(t, r)["id"].(string)
	if id == "" {
		t.Fatalf("put --json returned no id: %q", r.stdout)
	}
	return id
}

func TestPutThenShowAndGet(t *testing.T) {
	home, files := initStore(t)
	data := []byte("hello\x00\xffworld")
	path := writeFile(t, files, "blob.bin", data)
	env := map[string]string{"MYDATA_HOME": home, "MYDATA_FAKE_NOW": "2026-03-01T10:00:00Z"}

	r := runEnv(t, env, "put", path, "--json")
	if r.code != 0 {
		t.Fatalf("put: exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
	id, _ := decode(t, r)["id"].(string)

	r = run(t, home, "show", id, "--json")
	if r.code != 0 {
		t.Fatalf("show: exit %d, stderr %q", r.code, r.stderr)
	}
	doc := decode(t, r)
	want := map[string]any{"id": id, "name": "blob.bin", "size": float64(len(data)), "versions": float64(1), "created_at": "2026-03-01T10:00:00Z"}
	for k, v := range want {
		if doc[k] != v {
			t.Errorf("show %s: want %v, got %v", k, v, doc[k])
		}
	}
	for _, k := range []string{"content_type", "event_date"} {
		if s, _ := doc[k].(string); s == "" {
			t.Errorf("show %s: want a non-empty string, got %v", k, doc[k])
		}
	}

	r = run(t, home, "get", id)
	if r.code != 0 || r.stdout != string(data) {
		t.Errorf("get to stdout: exit %d, %q; want %q", r.code, r.stdout, data)
	}
	out := filepath.Join(files, "out.bin")
	r = run(t, home, "get", id, "-o", out)
	if r.code != 0 || r.stdout != "" {
		t.Fatalf("get -o: exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
	if got, err := os.ReadFile(out); err != nil || !bytes.Equal(got, data) {
		t.Errorf("get -o wrote %q, %v; want %q", got, err, data)
	}
}

func TestPutNameFlagAndRename(t *testing.T) {
	home, files := initStore(t)
	id := putID(t, home, writeFile(t, files, "a.txt", []byte("a")), "--name", "My notes")
	if doc := decode(t, run(t, home, "--json", "show", id)); doc["name"] != "My notes" {
		t.Errorf("name: want %q, got %v", "My notes", doc["name"])
	}
	r := run(t, home, "--json", "rename", id, "Renamed")
	if r.code != 0 {
		t.Fatalf("rename: exit %d, stdout %q", r.code, r.stdout)
	}
	doc := decode(t, run(t, home, "--json", "show", id))
	if doc["id"] != id || doc["name"] != "Renamed" {
		t.Errorf("after rename: %v", doc)
	}
	if doc := decode(t, run(t, home, "--json", "status")); doc["items"] != float64(1) {
		t.Errorf("items: want 1, got %v", doc["items"])
	}
}

func TestUnknownIDIsNotFound(t *testing.T) {
	home, _ := initStore(t)
	for _, args := range [][]string{
		{"--json", "get", "01ARZ3NDEKTSV4RRFFQ69G5FAV"},
		{"--json", "show", "01ARZ3NDEKTSV4RRFFQ69G5FAV"},
		{"--json", "rename", "01ARZ3NDEKTSV4RRFFQ69G5FAV", "x"},
	} {
		r := run(t, home, args...)
		if r.code != 1 {
			t.Errorf("%v: exit %d, want 1", args, r.code)
		}
		if code := errorCode(t, r); code != "not_found" {
			t.Errorf("%v: error.code %q, want not_found", args, code)
		}
	}
}

func TestItemCommandsNeedTheirArguments(t *testing.T) {
	home, _ := initStore(t)
	for _, args := range [][]string{{"put"}, {"get"}, {"show"}, {"rename", "id-only"}, {"show", "a", "b"}} {
		r := run(t, home, append([]string{"--json"}, args...)...)
		if r.code != 2 {
			t.Errorf("%v: exit %d, want 2", args, r.code)
		}
		if code := errorCode(t, r); code != "usage" {
			t.Errorf("%v: error.code %q, want usage", args, code)
		}
	}
}
