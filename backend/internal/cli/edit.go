package cli

// edit
//
// `edit <id> [--force]` writes the current version of a text item to a
// temp file (in $TMPDIR, with the item's extension), runs $VISUAL, else
// $EDITOR, on it as a shell command with the file appended, and stores the
// file as a new version if it changed. Error codes: editor_failed (the
// editor exited non-zero; nothing stored), not_text (type: is not text,
// markdown or csv, and no --force), no_editor (neither variable set).
// The temp file is removed afterwards, unless storing fails: then the
// error message carries its path so the edit isn't lost.

const (
	codeEditorFailed = "editor_failed"
	codeNotText      = "not_text"
	codeNoEditor     = "no_editor"
)

// runEdit is a stub (M1-13 RED phase).
func runEdit(e *env, args []string) (result, error) {
	return nil, newError(codeInternal, "edit: not implemented")
}
