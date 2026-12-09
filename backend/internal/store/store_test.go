package store_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/tanguy/mydata/backend/internal/store"
)

func TestInitThenOpenReportsEmptyStore(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new", "dir")
	if _, err := store.Init(dir); err != nil {
		t.Fatalf("Init: %v", err)
	}
	s, err := store.Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	st, err := s.Status()
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.Path != dir || st.Items != 0 || st.BytesUsed <= 0 || st.Role != store.RoleMainStorage {
		t.Errorf("unexpected status %+v", st)
	}
}

func TestInitTwiceFails(t *testing.T) {
	dir := t.TempDir()
	if _, err := store.Init(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Init(dir); !errors.Is(err, store.ErrAlreadyInitialised) {
		t.Errorf("want ErrAlreadyInitialised, got %v", err)
	}
}

func TestOpenUninitialisedFails(t *testing.T) {
	if _, err := store.Open(t.TempDir()); !errors.Is(err, store.ErrNotInitialised) {
		t.Errorf("want ErrNotInitialised, got %v", err)
	}
}
