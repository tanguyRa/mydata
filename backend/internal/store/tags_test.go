package store_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tanguy/mydata/backend/internal/index"
	"github.com/tanguy/mydata/backend/internal/item"
	"github.com/tanguy/mydata/backend/internal/store"
	"github.com/tanguy/mydata/backend/internal/tag"
)

func put(t *testing.T, s *store.Store, file, data string) item.Item {
	t.Helper()
	it, err := s.Put(strings.NewReader(data), store.PutInput{Name: file, Source: tag.SourceCLI})
	if err != nil {
		t.Fatalf("Put(%s): %v", file, err)
	}
	return it
}

func ids(items []item.Item) []string {
	out := []string{}
	for _, it := range items {
		out = append(out, it.ID)
	}
	return out
}

func findIDs(t *testing.T, s *store.Store, terms ...string) []string {
	t.Helper()
	items, err := s.Find(terms)
	if err != nil {
		t.Fatalf("Find(%q): %v", terms, err)
	}
	return ids(items)
}

func sorted(a ...string) []string {
	out := append([]string{}, a...)
	slices.Sort(out)
	return out
}

func TestPutDerivesSystemTags(t *testing.T) {
	_, s := newStore(t)
	md := put(t, s, "a.md", "# A\n")
	if want := []string{"ext:md", "source:cli", "type:markdown"}; !slices.Equal(md.SystemTags, want) {
		t.Errorf("a.md SystemTags = %q, want %q", md.SystemTags, want)
	}
	if len(md.Tags) != 0 {
		t.Errorf("a.md Tags = %q, want none", md.Tags)
	}
	pdf := put(t, s, "b.PDF", "%PDF-1.4\n")
	if want := []string{"ext:pdf", "source:cli", "type:pdf"}; !slices.Equal(pdf.SystemTags, want) {
		t.Errorf("b.PDF SystemTags = %q, want %q", pdf.SystemTags, want)
	}
}

func TestPutDerivesTypeAndExtFromTheFileNameNotTheDisplayName(t *testing.T) {
	_, s := newStore(t)
	it, err := s.Put(strings.NewReader("# A\n"), store.PutInput{Name: "Plain name", FileName: "a.md"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"ext:md", "type:markdown"}; !slices.Equal(it.SystemTags, want) {
		t.Errorf("SystemTags = %q, want %q", it.SystemTags, want)
	}
	if it.Name != "Plain name" || !strings.HasPrefix(it.ContentType, "text/markdown") {
		t.Errorf("Name = %q, ContentType = %q", it.Name, it.ContentType)
	}
}

func TestTagNormalisesAndPersists(t *testing.T) {
	dir, s := newStore(t)
	a := put(t, s, "a.md", "# A\n")
	got, err := s.Tag(a.ID, []string{" /work//clientA/ ", "client:acme", "client:acme"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"client:acme", "work/clientA"}
	if !slices.Equal(got.Tags, want) {
		t.Errorf("Tag returned Tags = %q, want %q", got.Tags, want)
	}
	reopened, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if it, _ := reopened.Item(a.ID); !slices.Equal(it.Tags, want) {
		t.Errorf("after reopen Tags = %q, want %q", it.Tags, want)
	}
}

func TestTagRejectsInvalidAndSystemTagsAndAddsNone(t *testing.T) {
	_, s := newStore(t)
	a := put(t, s, "a.md", "# A\n")
	if _, err := s.Tag(a.ID, []string{"home", "bad tag"}); !errors.Is(err, tag.ErrInvalid) {
		t.Errorf("Tag(bad tag) err = %v, want ErrInvalid", err)
	}
	if _, err := s.Tag(a.ID, []string{"home", "type:pdf"}); !errors.Is(err, tag.ErrSystem) {
		t.Errorf("Tag(type:pdf) err = %v, want ErrSystem", err)
	}
	if it, _ := s.Item(a.ID); len(it.Tags) != 0 || !slices.Contains(it.SystemTags, "type:markdown") ||
		slices.Contains(it.SystemTags, "type:pdf") {
		t.Errorf("a rejected Tag changed the item: %q / %q", it.Tags, it.SystemTags)
	}
	if _, err := s.Tag("nope", []string{"work"}); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("Tag(unknown) err = %v, want ErrNotFound", err)
	}
}

func TestUntag(t *testing.T) {
	_, s := newStore(t)
	a := put(t, s, "a.md", "# A\n")
	if _, err := s.Tag(a.ID, []string{"work", "home"}); err != nil {
		t.Fatal(err)
	}
	got, err := s.Untag(a.ID, []string{"work/", "absent"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Tags, []string{"home"}) {
		t.Errorf("Untag returned Tags = %q, want [home]", got.Tags)
	}
	if _, err := s.Untag(a.ID, []string{"home", "ext:md"}); !errors.Is(err, tag.ErrSystem) {
		t.Errorf("Untag(ext:md) err = %v, want ErrSystem", err)
	}
	it, _ := s.Item(a.ID)
	if !slices.Equal(it.Tags, []string{"home"}) || !slices.Contains(it.SystemTags, "ext:md") {
		t.Errorf("a rejected Untag changed the item: %q / %q", it.Tags, it.SystemTags)
	}
	if _, err := s.Untag("nope", []string{"work"}); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("Untag(unknown) err = %v, want ErrNotFound", err)
	}
}

func TestFindSeesEveryChange(t *testing.T) {
	_, s := newStore(t)
	a := put(t, s, "a.md", "# A\n")
	b := put(t, s, "b.PDF", "%PDF-1.4\n")
	if got := findIDs(t, s, "type:markdown"); !slices.Equal(got, []string{a.ID}) {
		t.Errorf("Find(type:markdown) = %q, want [a]", got)
	}
	if got := findIDs(t, s, "source:cli"); !slices.Equal(got, sorted(a.ID, b.ID)) {
		t.Errorf("Find(source:cli) = %q, want both, by ID", got)
	}
	if _, err := s.Tag(a.ID, []string{"work/clientA"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Tag(b.ID, []string{"work"}); err != nil {
		t.Fatal(err)
	}
	if got := findIDs(t, s, "tag:work", "ext:md"); !slices.Equal(got, []string{a.ID}) {
		t.Errorf("Find(tag:work ext:md) = %q, want [a]", got)
	}
	if _, err := s.Untag(a.ID, []string{"work/clientA"}); err != nil {
		t.Fatal(err)
	}
	if got := findIDs(t, s, "tag:work"); !slices.Equal(got, []string{b.ID}) {
		t.Errorf("after untag Find(tag:work) = %q, want [b]", got)
	}
	if _, err := s.Rename(b.ID, "Invoice"); err != nil {
		t.Fatal(err)
	}
	items, err := s.Find([]string{"tag:work"})
	if err != nil || len(items) != 1 || items[0].Name != "Invoice" || !slices.Equal(items[0].Tags, []string{"work"}) {
		t.Errorf("Find returned %+v, %v; want the renamed item with its tags", items, err)
	}
	// A bare word is a full-text term (M1-07): no item's text says "work".
	if got, err := s.Find([]string{"work"}); err != nil || len(got) != 0 {
		t.Errorf("Find(work) = %+v, %v; want no item and no error", got, err)
	}
	if _, err := s.Find([]string{"tag:"}); !errors.Is(err, index.ErrInvalidTerm) {
		t.Errorf("Find(tag:) err = %v, want ErrInvalidTerm", err)
	}
}

func TestTheIndexIsRebuiltWhenMissing(t *testing.T) {
	dir, s := newStore(t)
	a := put(t, s, "a.md", "# A\n")
	if _, err := s.Tag(a.ID, []string{"work"}); err != nil {
		t.Fatal(err)
	}
	if got := findIDs(t, s, "tag:work"); !slices.Equal(got, []string{a.ID}) {
		t.Fatalf("Find(tag:work) = %q, want [a]", got)
	}
	if err := os.RemoveAll(filepath.Join(dir, "index")); err != nil {
		t.Fatal(err)
	}
	reopened, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := findIDs(t, reopened, "tag:work"); !slices.Equal(got, []string{a.ID}) {
		t.Errorf("after deleting the index, Find(tag:work) = %q, want [a]", got)
	}
}

func TestACorruptIndexIsRebuilt(t *testing.T) {
	dir, s := newStore(t)
	a := put(t, s, "a.md", "# A\n")
	if _, err := s.Tag(a.ID, []string{"work"}); err != nil {
		t.Fatal(err)
	}
	findIDs(t, s, "tag:work")
	ixDir := filepath.Join(dir, "index")
	entries, err := os.ReadDir(ixDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if err := os.WriteFile(filepath.Join(ixDir, e.Name()), []byte("not a database"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got := findIDs(t, s, "tag:work"); !slices.Equal(got, []string{a.ID}) {
		t.Errorf("after corrupting the index, Find(tag:work) = %q, want [a]", got)
	}
}

func TestTagsListsUserAndSystemTagsWithCounts(t *testing.T) {
	_, s := newStore(t)
	a := put(t, s, "a.md", "# A\n")
	c := put(t, s, "c.md", "# C\n")
	if _, err := s.Tag(a.ID, []string{"work/clientA", "home"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Tag(c.ID, []string{"home"}); err != nil {
		t.Fatal(err)
	}
	got, err := s.Tags()
	if err != nil {
		t.Fatal(err)
	}
	want := []index.TagCount{
		{Tag: "ext:md", Count: 2, System: true},
		{Tag: "home", Count: 2},
		{Tag: "source:cli", Count: 2, System: true},
		{Tag: "type:markdown", Count: 2, System: true},
		{Tag: "work/clientA", Count: 1},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Tags =\n%+v\nwant\n%+v", got, want)
	}
}
