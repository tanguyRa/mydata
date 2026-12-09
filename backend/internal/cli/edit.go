package cli

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/tanguy/mydata/backend/internal/item"
	"github.com/tanguy/mydata/backend/internal/store"
	"github.com/tanguy/mydata/backend/internal/tag"
)

// edit
//
// `edit <id> [--force]` writes the current version of a text item to a
// temp file (in $TMPDIR, with the item's extension), runs $VISUAL, else
// $EDITOR, on it as a shell command with the file appended, and stores the
// file as a new version if it changed (as `put --item` does, with the same
// result). Error codes: editor_failed (the editor exited non-zero; nothing
// stored), not_text (type: is not text, markdown or csv, and no --force),
// no_editor (neither variable set).
//
// The editor gets mydata's stdin and stderr. Its stdout is mydata's stdout
// when that is a terminal (terminal editors such as vim need one), else
// mydata's stderr, so its output never mixes with piped (JSON) output.
//
// The temp file is removed afterwards, unless storing fails: then the
// error message carries its path so the edit isn't lost.

const (
	codeEditorFailed = "editor_failed"
	codeNotText      = "not_text"
	codeNoEditor     = "no_editor"
)

// textKinds are the type: values edit accepts without --force.
var textKinds = []string{"text", "markdown", "csv"}

func runEdit(e *env, args []string) (result, error) {
	fs := flags("edit")
	force := fs.Bool("force", false, "edit a non-text item anyway")
	pos, err := parseFlags(fs, args, 1, 1)
	if err != nil {
		return nil, err
	}
	s, err := e.openStore()
	if err != nil {
		return nil, err
	}
	id := pos[0]
	it, err := s.Item(id)
	if err != nil {
		return nil, itemError(err, id)
	}
	if kind := systemTagValue(it, tag.KeyType); !*force && !isTextKind(kind) {
		return nil, newError(codeNotText, "item %s is not text (type:%s); use --force to edit it anyway", id, kind)
	}
	editor := e.getenv("VISUAL")
	if editor == "" {
		editor = e.getenv("EDITOR")
	}
	if editor == "" {
		return nil, newError(codeNoEditor, "no editor: set $VISUAL or $EDITOR")
	}

	path, err := e.writeTemp(s, it)
	if err != nil {
		return nil, err
	}
	if err := e.runEditor(editor, path); err != nil {
		os.Remove(path)
		return nil, err
	}
	res, err := e.storeEdit(s, id, path)
	if err != nil {
		return nil, newError(codeFileError, "could not store the edit, it is kept in %s: %v", path, err)
	}
	os.Remove(path)
	return res, nil
}

// systemTagValue returns the value of the item's system tag key ("" if
// it has none).
func systemTagValue(it item.Item, key string) string {
	for _, t := range it.SystemTags {
		if v, ok := strings.CutPrefix(t, key+":"); ok {
			return v
		}
	}
	return ""
}

func isTextKind(kind string) bool {
	for _, k := range textKinds {
		if kind == k {
			return true
		}
	}
	return false
}

// writeTemp writes the item's current version to a new temp file in
// $TMPDIR named after its extension (the ext: system tag, else its name's)
// and returns its path.
func (e *env) writeTemp(s *store.Store, it item.Item) (string, error) {
	ext := systemTagValue(it, tag.KeyExt)
	if ext == "" {
		ext = tag.Ext(it.Name)
	}
	pattern := "mydata-edit-*"
	if ext != "" {
		pattern += "." + ext
	}
	dir := e.getenv("TMPDIR")
	if dir == "" {
		dir = os.TempDir()
	}
	f, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return "", newError(codeFileError, "create temp file: %v", err)
	}
	err = s.GetVersion(it.ID, len(it.Versions), f)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// runEditor runs the editor command line through the shell with path
// appended as its last argument.
func (e *env) runEditor(editor, path string) error {
	cmd := exec.Command("sh", "-c", editor+` "$@"`, "sh", path)
	cmd.Stdin = e.stdin
	cmd.Stdout = e.stderr
	if isTerminal(e.stdout) {
		cmd.Stdout = e.stdout
	}
	cmd.Stderr = e.stderr
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return newError(codeEditorFailed, "editor %q failed (%v); the edit was discarded", editor, err)
		}
		return newError(codeEditorFailed, "run editor %q: %v", editor, err)
	}
	return nil
}

// isTerminal reports whether w is a character device such as a terminal.
func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// storeEdit stores the edited file at path as a new version of item id.
func (e *env) storeEdit(s *store.Store, id, path string) (result, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return putVersion(e, s, id, f)
}
