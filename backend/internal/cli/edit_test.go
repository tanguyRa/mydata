package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// editEnv is an environment for edit: a store with one item put from
// name/content, a private TMPDIR, and EDITOR running a shell script whose
// body gets the temp file as "$1".
type editEnv struct {
	env    map[string]string
	id     string
	tmpdir string
}

func newEditEnv(t *testing.T, name string, content []byte, script string) *editEnv {
	t.Helper()
	home, files := initStore(t)
	id := putID(t, home, writeFile(t, files, name, content))
	tmpdir := t.TempDir()
	return &editEnv{
		env: map[string]string{
			"MYDATA_HOME": home,
			"TMPDIR":      tmpdir,
			"EDITOR":      "sh " + writeFile(t, t.TempDir(), "editor.sh", []byte(script)),
		},
		id:     id,
		tmpdir: tmpdir,
	}
}

func (ee *editEnv) edit(t *testing.T, args ...string) result {
	t.Helper()
	return runEnv(t, ee.env, append([]string{"--json", "edit", ee.id}, args...)...)
}

// versions returns the item's version count.
func (ee *editEnv) versions(t *testing.T) float64 {
	t.Helper()
	r := runEnv(t, ee.env, "--json", "show", ee.id)
	if r.code != 0 {
		t.Fatalf("show: exit %d, stderr %q", r.code, r.stderr)
	}
	n, _ := decode(t, r)["versions"].(float64)
	return n
}

func (ee *editEnv) current(t *testing.T) string {
	t.Helper()
	r := runEnv(t, ee.env, "get", ee.id)
	if r.code != 0 {
		t.Fatalf("get: exit %d, stderr %q", r.code, r.stderr)
	}
	return r.stdout
}

// tmpEntries lists what is left in the edit's TMPDIR.
func (ee *editEnv) tmpEntries(t *testing.T) []string {
	t.Helper()
	des, err := os.ReadDir(ee.tmpdir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, d := range des {
		names = append(names, d.Name())
	}
	return names
}

const appendLine = `printf 'added\n' >> "$1"` + "\n"

func TestEditStoresTheChangedFileAsANewVersion(t *testing.T) {
	ee := newEditEnv(t, "note.md", []byte("# Note\n"), appendLine)
	r := ee.edit(t)
	if r.code != 0 {
		t.Fatalf("edit: exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
	doc := decode(t, r)
	if doc["id"] != ee.id || doc["versions"] != float64(2) || doc["unchanged"] != false {
		t.Errorf("edit result = %v, want id %s, versions 2, unchanged false", doc, ee.id)
	}
	if got, want := ee.current(t), "# Note\nadded\n"; got != want {
		t.Errorf("current version = %q, want %q", got, want)
	}
	if left := ee.tmpEntries(t); len(left) != 0 {
		t.Errorf("temp files left behind: %v", left)
	}
}

func TestEditGivesTheEditorAFileWithTheItemsExtension(t *testing.T) {
	seen := filepath.Join(t.TempDir(), "seen")
	ee := newEditEnv(t, "data.csv", []byte("a,b\n"), `printf '%s' "$1" > '`+seen+`'`+"\n")
	if r := ee.edit(t); r.code != 0 {
		t.Fatalf("edit: exit %d, stderr %q", r.code, r.stderr)
	}
	b, err := os.ReadFile(seen)
	if err != nil {
		t.Fatalf("the editor was not run: %v", err)
	}
	path := string(b)
	if !strings.HasSuffix(path, ".csv") {
		t.Errorf("temp file %q does not end in .csv", path)
	}
	if !strings.HasPrefix(path, ee.tmpdir+string(filepath.Separator)) {
		t.Errorf("temp file %q is not under TMPDIR %q", path, ee.tmpdir)
	}
}

func TestEditUnchangedFileAddsNoVersion(t *testing.T) {
	ee := newEditEnv(t, "notes.txt", []byte("same\n"), ":\n")
	r := ee.edit(t)
	if r.code != 0 {
		t.Fatalf("edit: exit %d, stderr %q", r.code, r.stderr)
	}
	if doc := decode(t, r); doc["unchanged"] != true || doc["versions"] != float64(1) {
		t.Errorf("edit result = %v, want unchanged true, versions 1", doc)
	}
	if n := ee.versions(t); n != 1 {
		t.Errorf("versions = %v, want 1", n)
	}
	if left := ee.tmpEntries(t); len(left) != 0 {
		t.Errorf("temp files left behind: %v", left)
	}
}

func TestEditorFailureStoresNothing(t *testing.T) {
	ee := newEditEnv(t, "notes.txt", []byte("v1\n"), appendLine+"exit 1\n")
	r := ee.edit(t)
	if r.code == 0 {
		t.Fatalf("edit: want a non-zero exit, got 0 (stdout %q)", r.stdout)
	}
	if code := errorCode(t, r); code != "editor_failed" {
		t.Errorf("error code = %q, want editor_failed", code)
	}
	if n := ee.versions(t); n != 1 {
		t.Errorf("versions = %v, want 1", n)
	}
	if left := ee.tmpEntries(t); len(left) != 0 {
		t.Errorf("temp files left behind: %v", left)
	}
}

func TestEditRefusesNonTextItemsUnlessForced(t *testing.T) {
	ee := newEditEnv(t, "blob.bin", []byte("\x00\x01\xff binary"), appendLine)
	r := ee.edit(t)
	if r.code == 0 {
		t.Fatalf("edit of a binary item: want a non-zero exit, got 0")
	}
	if code := errorCode(t, r); code != "not_text" {
		t.Errorf("error code = %q, want not_text", code)
	}
	if n := ee.versions(t); n != 1 {
		t.Errorf("versions after refusal = %v, want 1", n)
	}
	if r := ee.edit(t, "--force"); r.code != 0 {
		t.Fatalf("edit --force: exit %d, stderr %q", r.code, r.stderr)
	}
	if n := ee.versions(t); n != 2 {
		t.Errorf("versions after edit --force = %v, want 2", n)
	}
}

func TestEditPrefersVisualToEditor(t *testing.T) {
	ee := newEditEnv(t, "notes.txt", []byte("v1\n"), "exit 1\n")
	ee.env["VISUAL"] = "sh " + writeFile(t, t.TempDir(), "visual.sh", []byte(appendLine))
	if r := ee.edit(t); r.code != 0 {
		t.Fatalf("edit: exit %d, stderr %q", r.code, r.stderr)
	}
	if got := ee.current(t); got != "v1\nadded\n" {
		t.Errorf("current version = %q, want VISUAL's edit", got)
	}
}

func TestEditWithoutAnEditorFails(t *testing.T) {
	ee := newEditEnv(t, "notes.txt", []byte("v1\n"), appendLine)
	delete(ee.env, "EDITOR")
	r := ee.edit(t)
	if r.code == 0 {
		t.Fatalf("edit without an editor: want a non-zero exit")
	}
	if code := errorCode(t, r); code != "no_editor" {
		t.Errorf("error code = %q, want no_editor", code)
	}
}

func TestEditKeepsTheTempFileWhenStoringFails(t *testing.T) {
	// The editor replaces the file with a directory holding the edit, so
	// mydata cannot read it back.
	ee := newEditEnv(t, "note.md", []byte("v1\n"), `rm "$1" && mkdir "$1" && printf 'edit\n' > "$1/kept"`+"\n")
	r := ee.edit(t)
	if r.code == 0 {
		t.Fatalf("edit: want a non-zero exit when the edit cannot be stored")
	}
	var kept string // the temp file, now a directory holding "kept"
	err := filepath.WalkDir(ee.tmpdir, func(p string, d os.DirEntry, err error) error {
		if err == nil && d.Name() == "kept" {
			kept = filepath.Dir(p)
		}
		return err
	})
	if err != nil || kept == "" {
		t.Fatalf("the edit was not kept under TMPDIR (%v): %v", err, ee.tmpEntries(t))
	}
	if !strings.Contains(r.stdout, kept) {
		t.Errorf("the error does not name the kept temp file %q: %q", kept, r.stdout)
	}
	if n := ee.versions(t); n != 1 {
		t.Errorf("versions = %v, want 1", n)
	}
}

func TestEditorOutputDoesNotCorruptJSON(t *testing.T) {
	ee := newEditEnv(t, "notes.txt", []byte("v1\n"), "echo editor noise\n"+appendLine)
	r := ee.edit(t)
	if r.code != 0 {
		t.Fatalf("edit: exit %d, stderr %q", r.code, r.stderr)
	}
	if doc := decode(t, r); doc["versions"] != float64(2) {
		t.Errorf("edit result = %v, want versions 2", doc)
	}
}
