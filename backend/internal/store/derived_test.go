package store_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tanguy/mydata/backend/internal/item"
	"github.com/tanguy/mydata/backend/internal/store"
	"github.com/tanguy/mydata/backend/internal/tag"
)

const alphaNote = "---\ntags: [project/alpha]\ndate: 2023-04-05\n---\n# Plan\n\nA thought #idea\n"

var april2023 = time.Date(2023, 4, 5, 0, 0, 0, 0, time.UTC)

func putMD(t *testing.T, s *store.Store, name, md string, mtime time.Time) item.Item {
	t.Helper()
	it, err := s.Put(strings.NewReader(md), store.PutInput{Name: name, ModTime: mtime})
	if err != nil {
		t.Fatalf("Put(%s): %v", name, err)
	}
	return it
}

func TestPutMarkdownDerivesTagsApartFromUserTags(t *testing.T) {
	_, s := newStore(t)
	it := putMD(t, s, "alpha.md", alphaNote, may2019)
	if want := []string{"idea", "project/alpha"}; !slices.Equal(it.DerivedTags, want) {
		t.Errorf("DerivedTags = %q, want %q", it.DerivedTags, want)
	}
	if len(it.Tags) != 0 {
		t.Errorf("Tags = %q, want no user tags", it.Tags)
	}
	got, err := s.Item(it.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.DerivedTags, it.DerivedTags) {
		t.Errorf("Item().DerivedTags = %q, want %q", got.DerivedTags, it.DerivedTags)
	}
}

func TestDerivedTagsAndFrontMatterDateAreFound(t *testing.T) {
	_, s := newStore(t)
	it := putMD(t, s, "alpha.md", alphaNote, may2019)
	putAt(t, s, "other.txt", may2019)
	for _, f := range []string{"tag:project", "tag:project/alpha", "tag:idea", "idea", "date:2023-04", "thought"} {
		if got := queryIDs(t, s, f); !slices.Equal(got, []string{it.ID}) {
			t.Errorf("Query(%q) = %q, want [%s]", f, got, it.ID)
		}
	}
}

func TestFrontMatterDateIsAboveMtimeBelowOverride(t *testing.T) {
	_, s := newStore(t)
	it := putMD(t, s, "alpha.md", alphaNote, may2019)
	checkEventDate(t, it, april2023, item.DateSourceContent)

	feb := time.Date(2021, 2, 3, 0, 0, 0, 0, time.UTC)
	it, err := s.SetDate(it.ID, feb)
	if err != nil {
		t.Fatal(err)
	}
	checkEventDate(t, it, feb, item.DateSourceOverride)
	if got := queryIDs(t, s, "date:2023-04"); len(got) != 0 {
		t.Errorf("after set-date Query(date:2023-04) = %q, want none", got)
	}
	it, err = s.ClearDate(it.ID)
	if err != nil {
		t.Fatal(err)
	}
	checkEventDate(t, it, april2023, item.DateSourceContent)

	plain := putMD(t, s, "plain.md", "no front matter\n", may2019)
	checkEventDate(t, plain, may2019, item.DateSourceMtime)
}

func TestANewVersionRecomputesDerivedTagsAndDate(t *testing.T) {
	_, s := newStore(t)
	it := putMD(t, s, "alpha.md", alphaNote, may2019)
	it, added, err := s.PutVersion(it.ID, strings.NewReader("---\ndate: 2024-01-02\n---\nNow #done\n"))
	if err != nil || !added {
		t.Fatalf("PutVersion = %v, %v", added, err)
	}
	if want := []string{"done"}; !slices.Equal(it.DerivedTags, want) {
		t.Errorf("DerivedTags = %q, want %q", it.DerivedTags, want)
	}
	checkEventDate(t, it, time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC), item.DateSourceContent)
	for f, want := range map[string]int{"tag:idea": 0, "tag:project": 0, "tag:done": 1, "date:2023": 0, "date:2024-01": 1} {
		if got := queryIDs(t, s, f); len(got) != want {
			t.Errorf("Query(%q) = %q, want %d item(s)", f, got, want)
		}
	}

	// Dropping the front matter date falls back to the mtime.
	it, _, err = s.PutVersion(it.ID, strings.NewReader("Now #done, no date\n"))
	if err != nil {
		t.Fatal(err)
	}
	checkEventDate(t, it, may2019, item.DateSourceMtime)
}

func TestDerivedTagsCannotBeUntagged(t *testing.T) {
	_, s := newStore(t)
	it := putMD(t, s, "alpha.md", alphaNote, may2019)
	if _, err := s.Untag(it.ID, []string{"idea"}); !errors.Is(err, tag.ErrDerived) {
		t.Errorf("Untag(derived idea) = %v, want tag.ErrDerived", err)
	}
	if got := queryIDs(t, s, "tag:idea"); !slices.Equal(got, []string{it.ID}) {
		t.Errorf("after the refused untag Query(tag:idea) = %q, want [%s]", got, it.ID)
	}
}

func TestAUserTagEqualToADerivedOneIsKeptApart(t *testing.T) {
	_, s := newStore(t)
	it := putMD(t, s, "alpha.md", alphaNote, may2019)
	it, err := s.Tag(it.ID, []string{"idea"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(it.Tags, []string{"idea"}) || !slices.Contains(it.DerivedTags, "idea") {
		t.Errorf("Tags = %q, DerivedTags = %q; want idea in both", it.Tags, it.DerivedTags)
	}
	// Untagging removes the user tag; the derived one stays.
	it, err = s.Untag(it.ID, []string{"idea"})
	if err != nil {
		t.Fatalf("Untag(idea, also a user tag) = %v", err)
	}
	if len(it.Tags) != 0 || !slices.Contains(it.DerivedTags, "idea") {
		t.Errorf("Tags = %q, DerivedTags = %q; want no user tag, idea derived", it.Tags, it.DerivedTags)
	}
	if got := queryIDs(t, s, "tag:idea"); !slices.Equal(got, []string{it.ID}) {
		t.Errorf("Query(tag:idea) = %q, want [%s]", got, it.ID)
	}
}

func TestDerivedTagsSurviveReindex(t *testing.T) {
	_, s := newStore(t)
	it := putMD(t, s, "alpha.md", alphaNote, may2019)
	if _, err := s.Reindex(); err != nil {
		t.Fatal(err)
	}
	if got := queryIDs(t, s, "tag:idea"); !slices.Equal(got, []string{it.ID}) {
		t.Errorf("after Reindex Query(tag:idea) = %q, want [%s]", got, it.ID)
	}
}

func TestFrontMatterKeysAreNotBodyText(t *testing.T) {
	_, s := newStore(t)
	it := putMD(t, s, "alpha.md", "---\nauthor: alice\ntags: [x]\n---\nThe body mentions zeppelins.\n", may2019)
	if got := queryIDs(t, s, "zeppelins"); !slices.Equal(got, []string{it.ID}) {
		t.Errorf("Query(zeppelins) = %q, want [%s]", got, it.ID)
	}
	for _, f := range []string{"author", "tags"} {
		if got := queryIDs(t, s, f); len(got) != 0 {
			t.Errorf("Query(%q) = %q, want none (a front matter key)", f, got)
		}
	}
}
