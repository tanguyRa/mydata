package store_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
	"time"

	"github.com/tanguy/mydata/backend/internal/item"
	"github.com/tanguy/mydata/backend/internal/store"
	"github.com/tanguy/mydata/backend/internal/tag"
)

// writeTree writes files (relative path -> content) under root, each with
// mtime.
func writeTree(t *testing.T, root string, files map[string]string, mtime time.Time) {
	t.Helper()
	for rel, c := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, mtime, mtime); err != nil {
			t.Fatal(err)
		}
	}
}

func doImport(t *testing.T, s *store.Store, root string, opts store.ImportOptions) store.ImportReport {
	t.Helper()
	r, err := s.Import(root, opts)
	if err != nil {
		t.Fatalf("Import(%s): %v", root, err)
	}
	return r
}

func wantReport(t *testing.T, got store.ImportReport, added, updated, skipped int) {
	t.Helper()
	if got.Added != added || got.Updated != updated || got.Skipped != skipped || len(got.Errors) != 0 {
		t.Errorf("report = %+v, want added %d, updated %d, skipped %d, no errors", got, added, updated, skipped)
	}
}

func find(t *testing.T, s *store.Store, filter string) []item.Item {
	t.Helper()
	its, err := s.Query(filter)
	if err != nil {
		t.Fatalf("Query(%q): %v", filter, err)
	}
	return its
}

func names(its []item.Item) []string {
	var ns []string
	for _, it := range its {
		ns = append(ns, it.Name)
	}
	slices.Sort(ns)
	return ns
}

var fixtureMtime = time.Date(2019, 5, 1, 12, 0, 0, 0, time.UTC)

func fixtureTree(t *testing.T) string {
	root := filepath.Join(t.TempDir(), "tree")
	writeTree(t, root, map[string]string{
		"docs/a.txt":     "alpha\n",
		"docs/work/b.md": "# beta\n",
		"top.csv":        "x,y\n1,2\n",
	}, fixtureMtime)
	return root
}

func TestImportTagsFilesWithTheirRelativeDirectory(t *testing.T) {
	_, s := newStore(t)
	root := fixtureTree(t)
	wantReport(t, doImport(t, s, root, store.ImportOptions{}), 3, 0, 0)

	if got := names(find(t, s, "tag:import/docs")); !slices.Equal(got, []string{"a.txt", "b.md"}) {
		t.Errorf("tag:import/docs = %q, want a.txt and b.md", got)
	}
	if got := names(find(t, s, "tag:import/docs/work")); !slices.Equal(got, []string{"b.md"}) {
		t.Errorf("tag:import/docs/work = %q, want b.md", got)
	}
	if got := names(find(t, s, "source:import")); len(got) != 3 {
		t.Errorf("source:import = %q, want the 3 files", got)
	}
	b := find(t, s, "tag:import/docs/work")
	if len(b) != 1 {
		t.Fatalf("tag:import/docs/work = %d items, want 1", len(b))
	}
	it := b[0]
	if len(it.Tags) != 0 {
		t.Errorf("user tags = %q, want none: import tags are system tags", it.Tags)
	}
	for _, want := range []string{"import/docs/work", "source:import", "type:markdown", "ext:md"} {
		if !slices.Contains(it.SystemTags, want) {
			t.Errorf("system tags %q lack %q", it.SystemTags, want)
		}
	}
	if !it.EventDate.Equal(fixtureMtime) || it.EventDateSource != item.DateSourceMtime {
		t.Errorf("event date = %v (%s), want the file's mtime %v (mtime)", it.EventDate, it.EventDateSource, fixtureMtime)
	}
}

func TestImportTagsCannotBeAddedOrRemovedByTheUser(t *testing.T) {
	_, s := newStore(t)
	root := fixtureTree(t)
	doImport(t, s, root, store.ImportOptions{})
	its := find(t, s, "tag:import/docs/work")
	if len(its) != 1 {
		t.Fatalf("tag:import/docs/work = %d items, want 1", len(its))
	}
	id := its[0].ID
	if _, err := s.Untag(id, []string{"import/docs/work"}); !errors.Is(err, tag.ErrSystem) {
		t.Errorf("Untag(import/docs/work) err = %v, want tag.ErrSystem", err)
	}
	if _, err := s.Tag(id, []string{"import/elsewhere"}); !errors.Is(err, tag.ErrSystem) {
		t.Errorf("Tag(import/elsewhere) err = %v, want tag.ErrSystem", err)
	}
}

func TestReimportingAnUnchangedTreeSkipsEveryFile(t *testing.T) {
	_, s := newStore(t)
	root := fixtureTree(t)
	doImport(t, s, root, store.ImportOptions{})
	before := status(t, s)
	wantReport(t, doImport(t, s, root, store.ImportOptions{}), 0, 0, 3)
	if after := status(t, s); after.Items != before.Items || after.Items != 3 {
		t.Errorf("items = %d before and %d after re-import, want 3 both times", before.Items, after.Items)
	}
}

func TestTheRootIsIdentifiedWhateverPathNamesIt(t *testing.T) {
	_, s := newStore(t)
	root := fixtureTree(t)
	doImport(t, s, root, store.ImportOptions{})
	// The same root, named with a trailing slash and a detour.
	other := filepath.Join(root, "docs", "..") + string(filepath.Separator)
	wantReport(t, doImport(t, s, other, store.ImportOptions{}), 0, 0, 3)
}

func TestAChangedFileBecomesANewVersionOfTheSameItem(t *testing.T) {
	_, s := newStore(t)
	root := fixtureTree(t)
	doImport(t, s, root, store.ImportOptions{})
	a := find(t, s, "tag:import/docs ext:txt")
	if len(a) != 1 {
		t.Fatalf("a.txt: %d items", len(a))
	}
	writeTree(t, root, map[string]string{"docs/a.txt": "alpha, edited\n"}, fixtureMtime.Add(time.Hour))

	wantReport(t, doImport(t, s, root, store.ImportOptions{}), 0, 1, 2)
	it, err := s.Item(a[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(it.Versions) != 2 {
		t.Errorf("versions = %d, want 2", len(it.Versions))
	}
	if got := content(t, s, it.ID); string(got) != "alpha, edited\n" {
		t.Errorf("content = %q, want the edited file", got)
	}
	if st := status(t, s); st.Items != 3 {
		t.Errorf("items = %d, want 3 (no new item)", st.Items)
	}
}

func TestAFileGoneFromDiskIsKept(t *testing.T) {
	_, s := newStore(t)
	root := fixtureTree(t)
	doImport(t, s, root, store.ImportOptions{})
	if err := os.Remove(filepath.Join(root, "top.csv")); err != nil {
		t.Fatal(err)
	}
	wantReport(t, doImport(t, s, root, store.ImportOptions{}), 0, 0, 2)
	if st := status(t, s); st.Items != 3 {
		t.Errorf("items = %d, want 3: import never deletes", st.Items)
	}
}

func TestIdenticalFilesAtTwoPathsAreTwoItemsSharingChunks(t *testing.T) {
	_, s := newStore(t)
	root := filepath.Join(t.TempDir(), "tree")
	data := string(splitmix(3<<20, 7))
	writeTree(t, root, map[string]string{"one/same.bin": data, "two/same.bin": data}, fixtureMtime)
	wantReport(t, doImport(t, s, root, store.ImportOptions{}), 2, 0, 0)

	one, two := find(t, s, "tag:import/one"), find(t, s, "tag:import/two")
	if len(one) != 1 || len(two) != 1 || one[0].ID == two[0].ID {
		t.Fatalf("want two distinct items, got %d and %d", len(one), len(two))
	}
	st := status(t, s)
	if st.Items != 2 || st.LogicalBytes != int64(2*len(data)) {
		t.Errorf("status = %+v, want 2 items of %d logical bytes", st, 2*len(data))
	}
	if st.Chunks != len(one[0].Current().Chunks) {
		t.Errorf("chunks = %d, want %d: the content is stored once", st.Chunks, len(one[0].Current().Chunks))
	}
}

func TestHiddenFilesAndFoldersAreSkippedUnlessAsked(t *testing.T) {
	_, s := newStore(t)
	root := filepath.Join(t.TempDir(), "tree")
	writeTree(t, root, map[string]string{
		"seen.txt":      "seen\n",
		".hidden/x.txt": "x\n",
		"docs/.dotfile": "dot\n",
	}, fixtureMtime)

	r := doImport(t, s, root, store.ImportOptions{})
	if r.Added != 1 || len(r.Errors) != 0 {
		t.Errorf("report = %+v, want only seen.txt added", r)
	}
	if got := names(find(t, s, "source:import")); !slices.Equal(got, []string{"seen.txt"}) {
		t.Errorf("imported = %q, want seen.txt only", got)
	}

	r = doImport(t, s, root, store.ImportOptions{Hidden: true})
	if r.Added != 2 || r.Updated != 0 || len(r.Errors) != 0 {
		t.Errorf("report with Hidden = %+v, want the 2 hidden files added", r)
	}
	if got := names(find(t, s, "tag:import/.hidden")); !slices.Equal(got, []string{"x.txt"}) {
		t.Errorf("tag:import/.hidden = %q, want x.txt", got)
	}
}

func TestSymlinksAndSpecialFilesAreSkipped(t *testing.T) {
	_, s := newStore(t)
	dir := t.TempDir()
	root := filepath.Join(dir, "tree")
	writeTree(t, root, map[string]string{"real.txt": "real\n"}, fixtureMtime)
	writeTree(t, dir, map[string]string{"outside/o.txt": "outside\n"}, fixtureMtime)
	if err := os.Symlink(filepath.Join(root, "real.txt"), filepath.Join(root, "link.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "outside"), filepath.Join(root, "linkdir")); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(root, "fifo"), 0o644); err != nil {
		t.Fatal(err)
	}

	r := doImport(t, s, root, store.ImportOptions{})
	if r.Added != 1 || len(r.Errors) != 0 {
		t.Errorf("report = %+v, want only real.txt added, no errors", r)
	}
	if got := names(find(t, s, "source:import")); !slices.Equal(got, []string{"real.txt"}) {
		t.Errorf("imported = %q, want real.txt only", got)
	}
}

func TestImportingAMissingOrNonDirectoryRootFails(t *testing.T) {
	_, s := newStore(t)
	dir := t.TempDir()
	if _, err := s.Import(filepath.Join(dir, "missing"), store.ImportOptions{}); err == nil {
		t.Error("Import(missing) succeeded, want an error")
	}
	writeTree(t, dir, map[string]string{"f.txt": "f\n"}, fixtureMtime)
	if _, err := s.Import(filepath.Join(dir, "f.txt"), store.ImportOptions{}); err == nil {
		t.Error("Import(a file) succeeded, want an error")
	}
	if st := status(t, s); st.Items != 0 {
		t.Errorf("items = %d, want 0", st.Items)
	}
}

func TestImportOfAFewThousandFilesIsFast(t *testing.T) {
	if testing.Short() {
		t.Skip("slow")
	}
	_, s := newStore(t)
	root := filepath.Join(t.TempDir(), "tree")
	const n = 3000
	files := make(map[string]string, n)
	for i := range n {
		files[fmt.Sprintf("d%02d/f%04d.txt", i%30, i)] = fmt.Sprintf("file %d\n", i)
	}
	writeTree(t, root, files, fixtureMtime)

	start := time.Now()
	r := doImport(t, s, root, store.ImportOptions{})
	if r.Added != n {
		t.Fatalf("added = %d, want %d", r.Added, n)
	}
	if again := doImport(t, s, root, store.ImportOptions{}); again.Skipped != n {
		t.Errorf("re-import skipped = %d, want %d", again.Skipped, n)
	}
	// One log transaction per batch, not per file: a per-file append that
	// re-reads the log is quadratic and takes minutes here.
	if d := time.Since(start); d > 20*time.Second {
		t.Errorf("import and re-import of %d files took %v, want < 20s", n, d)
	}
	if got := len(find(t, s, "tag:import/d07")); got != n/30 {
		t.Errorf("tag:import/d07 = %d items, want %d", got, n/30)
	}
}

func TestImportedCSVsAndTheirNewVersionsGetTheirTable(t *testing.T) {
	_, s := newStore(t)
	root := fixtureTree(t) // top.csv: header x,y and one row
	doImport(t, s, root, store.ImportOptions{})
	if got := names(find(t, s, "column:x")); !slices.Equal(got, []string{"top.csv"}) {
		t.Fatalf("column:x = %v, want [top.csv]", got)
	}
	if got := names(find(t, s, "rows:1")); !slices.Equal(got, []string{"top.csv"}) {
		t.Errorf("rows:1 = %v, want [top.csv]", got)
	}

	writeTree(t, root, map[string]string{"top.csv": "x,z\n1,2\n3,4\n"}, fixtureMtime.Add(time.Hour))
	wantReport(t, doImport(t, s, root, store.ImportOptions{}), 0, 1, 2)
	if got := names(find(t, s, "column:z rows:2")); !slices.Equal(got, []string{"top.csv"}) {
		t.Errorf("column:z rows:2 after re-import = %v, want [top.csv]", got)
	}
	if got := names(find(t, s, "column:y")); len(got) != 0 {
		t.Errorf("column:y after re-import = %v, want none (the current version's header)", got)
	}
}
