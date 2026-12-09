// Package cli is the mydata command line: it parses arguments and global
// flags (--json, --data-dir), runs a command, and renders its result as
// human text or as one JSON document.
//
// Adding a command: write a func(*env, []string) (result, error) and register
// it in commands(). A command returns either a result (rendered by Run as
// JSON or human text) or an error; errors that are not already *Error are
// reported as code "internal".
package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/tanguy/mydata/backend/internal/store"
)

// Exit codes.
const (
	exitOK    = 0
	exitError = 1 // the command failed
	exitUsage = 2 // the command line was wrong
)

// Error codes: the stable "error.code" values of --json output. Scenarios
// assert on them, so they are part of the CLI contract; add new ones here.
const (
	codeUsage              = "usage"
	codeUnknownCommand     = "unknown_command"
	codeInternal           = "internal"
	codeNotInitialised     = "not_initialised"
	codeAlreadyInitialised = "already_initialised"
	codeListenFailed       = "listen_failed"
	codeNotFound           = "not_found"
	codeFileError          = "file_error"
	codeInvalidTag         = "invalid_tag"
	codeSystemTag          = "system_tag"
	codeDerivedTag         = "derived_tag"
	codeInvalidTerm        = "invalid_term"
	codeBadFilter          = "bad_filter"
	codeInvalidDate        = "invalid_date"
	codeInvalidLinkType    = "invalid_link_type"
	codeInvalidFilterName  = "invalid_filter_name"
	codeFilterCycle        = "filter_cycle"
)

// Error is a failure reported to the user, with a stable machine-readable
// code (the "error.code" of --json output).
type Error struct {
	Code    string
	Message string
	// Position, when set, is the 0-based byte offset of the error in the
	// command's input ("error.position" of --json output; bad_filter).
	Position *int
	exit     int
}

func (e *Error) Error() string { return e.Message }

func newError(code, format string, a ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, a...), exit: exitError}
}

func usageError(format string, a ...any) *Error {
	return &Error{Code: codeUsage, Message: fmt.Sprintf(format, a...), exit: exitUsage}
}

// result is what a successful command returns. It is marshalled as is for
// --json, and printed with human otherwise.
type result interface {
	human(w io.Writer)
}

// command is one entry of the command registry.
type command struct {
	name    string
	args    string // usage synopsis after the name
	summary string
	run     func(e *env, args []string) (result, error)
}

func commands() []command {
	return []command{
		{name: "init", summary: "create a main storage in the data directory", run: runInit},
		{name: "status", summary: "show the storage path, item count and bytes used", run: runStatus},
		{name: "put", args: "<file> [--name <name> | --item <id>]", summary: "store a file as a new item (or a new version of an item) and print its ID", run: runPut},
		{name: "get", args: "<id> [--version <n>] [-o <path>]", summary: "write an item's content (current or given version) to stdout or a file", run: runGet},
		{name: "show", args: "<id>", summary: "show an item's metadata", run: runShow},
		{name: "rename", args: "<id> <name>", summary: "change an item's display name", run: runRename},
		{name: "edit", args: "<id> [--force]", summary: "edit an item's current version in $VISUAL / $EDITOR and store the result as a new version", run: runEdit},
		{name: "versions", args: "<id>", summary: "list an item's versions", run: runVersions},
		{name: "diff", args: "<id> [<v1> [<v2>]]", summary: "line diff of two versions (default: previous vs current)", run: runDiff},
		{name: "tag", args: "<id> <tag>...", summary: "add tags to an item (work/clientA, client:acme)", run: runTag},
		{name: "untag", args: "<id> <tag>...", summary: "remove tags from an item", run: runUntag},
		{name: "link", args: "<from> <to> [--type <type>]", summary: "link an item to another (type default: references)", run: runLink},
		{name: "unlink", args: "<from> <to> [--type <type>]", summary: "remove a link between two items", run: runUnlink},
		{name: "import", args: "<dir> [--hidden]", summary: "import every file under a folder, tagged import/<folder> (re-running is safe)", run: runImport},
		{name: "find", args: "<filter>...", summary: "list items matching a filter (invoice \"quarterly report\" tag:x type:pdf -tag:paid date:>2024-03)", run: runFind},
		{name: "set-date", args: "<id> <date>|--clear", summary: "override an item's event date, or drop the override", run: runSetDate},
		{name: "reindex", summary: "drop the index and rebuild it from the items and their content", run: runReindex},
		{name: "tags", summary: "list every tag with its item count", run: runTags},
		{name: "tag-rename", args: "<old> <new>", summary: "rename a tag and the tags below it on every item (merges into an existing tag)", run: runTagRename},
		{name: "filter", args: "save <name> <filter>... | list | rm <name>", summary: "manage saved filters (run one with find @<name>)", run: runFilter},
		{name: "serve", args: "[--addr host:port]", summary: "run the HTTP server", run: runServe},
		{name: "help", summary: "show this help", run: runHelp},
	}
}

func lookup(name string) (command, bool) {
	for _, c := range commands() {
		if c.name == name {
			return c, true
		}
	}
	return command{}, false
}

// env is what a command runs with: the process's streams and environment
// and the parsed global flags.
type env struct {
	getenv  func(string) string
	stdin   io.Reader
	stdout  io.Writer
	stderr  io.Writer
	json    bool
	dataDir string // from --data-dir; see dataDirPath
}

// dataDirPath resolves the data directory: --data-dir, else MYDATA_HOME,
// else ~/.mydata.
func (e *env) dataDirPath() (string, error) {
	switch {
	case e.dataDir != "":
		return e.dataDir, nil
	case e.getenv("MYDATA_HOME") != "":
		return e.getenv("MYDATA_HOME"), nil
	case e.getenv("HOME") != "":
		return filepath.Join(e.getenv("HOME"), ".mydata"), nil
	}
	return "", usageError("no data directory: pass --data-dir or set MYDATA_HOME")
}

// openStore opens the store in the data directory.
func (e *env) openStore() (*store.Store, error) {
	dir, err := e.dataDirPath()
	if err != nil {
		return nil, err
	}
	now, err := e.clock()
	if err != nil {
		return nil, err
	}
	s, err := store.Open(dir, store.WithClock(now))
	if errors.Is(err, store.ErrNotInitialised) {
		return nil, newError(codeNotInitialised, "%s is not a mydata store (run `mydata init` first)", dir)
	}
	return s, err
}

// clock is the wall clock: time.Now, or the fixed instant in
// MYDATA_FAKE_NOW (RFC 3339) so scenarios get reproducible timestamps.
func (e *env) clock() (func() time.Time, error) {
	v := e.getenv("MYDATA_FAKE_NOW")
	if v == "" {
		return time.Now, nil
	}
	t, err := time.Parse(time.RFC3339Nano, v)
	if err != nil {
		return nil, usageError("MYDATA_FAKE_NOW: %v", err)
	}
	return func() time.Time { return t }, nil
}

// Run executes the mydata command line with args (without the program name)
// and returns the process exit code. getenv supplies the environment
// (MYDATA_HOME, ...), so tests need not touch the real one.
func Run(args []string, getenv func(string) string, stdin io.Reader, stdout, stderr io.Writer) int {
	e := &env{getenv: getenv, stdin: stdin, stdout: stdout, stderr: stderr}
	rest, err := parseGlobal(e, args)
	if err == nil {
		var res result
		res, err = dispatch(e, rest)
		if err == nil {
			render(e, res)
			return exitOK
		}
	}
	return renderError(e, err)
}

// parseGlobal pulls the global flags out of args, wherever they appear
// before a "--", and returns the remaining arguments.
func parseGlobal(e *env, args []string) ([]string, error) {
	var rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			return append(rest, args[i:]...), nil
		case a == "--json":
			e.json = true
		case a == "--data-dir":
			if i+1 >= len(args) {
				return nil, usageError("--data-dir needs a value")
			}
			i++
			e.dataDir = args[i]
			if e.dataDir == "" {
				return nil, usageError("--data-dir needs a value")
			}
		case strings.HasPrefix(a, "--data-dir="):
			e.dataDir = strings.TrimPrefix(a, "--data-dir=")
			if e.dataDir == "" {
				return nil, usageError("--data-dir needs a value")
			}
		default:
			rest = append(rest, a)
		}
	}
	return rest, nil
}

func dispatch(e *env, args []string) (result, error) {
	if len(args) == 0 {
		return nil, usageError("no command given (see `mydata help`)")
	}
	name := args[0]
	if name == "-h" || name == "--help" {
		name = "help"
	}
	c, ok := lookup(name)
	if !ok {
		return nil, &Error{Code: codeUnknownCommand, Message: fmt.Sprintf("unknown command %q (see `mydata help`)", name), exit: exitUsage}
	}
	return c.run(e, args[1:])
}

// flags returns a flag set for a command's own flags; errors are reported
// by parseFlags, not printed.
func flags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

// parseFlags parses a command's flags, which may come before, between or
// after its positional arguments (everything after "--" is positional), and
// returns the positional arguments, of which there must be between min and
// max.
func parseFlags(fs *flag.FlagSet, args []string, min, max int) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, usageError("%s: %v", fs.Name(), err)
		}
		rest := fs.Args()
		if len(rest) == 0 {
			break
		}
		if consumed := len(args) - len(rest); consumed > 0 && args[consumed-1] == "--" {
			pos = append(pos, rest...)
			break
		}
		pos = append(pos, rest[0])
		args = rest[1:]
	}
	if len(pos) > max {
		return nil, usageError("%s: unexpected argument %q", fs.Name(), pos[max])
	}
	if len(pos) < min {
		return nil, usageError("%s: missing arguments (see `mydata help`)", fs.Name())
	}
	return pos, nil
}

func render(e *env, res result) {
	if res == nil {
		return
	}
	if e.json {
		writeJSON(e.stdout, res)
		return
	}
	res.human(e.stdout)
}

func renderError(e *env, err error) int {
	var ue *Error
	if !errors.As(err, &ue) {
		ue = &Error{Code: codeInternal, Message: err.Error(), exit: exitError}
	}
	if e.json {
		body := map[string]any{"code": ue.Code, "message": ue.Message}
		if ue.Position != nil {
			body["position"] = *ue.Position
		}
		writeJSON(e.stdout, map[string]any{"error": body})
	} else {
		fmt.Fprintf(e.stderr, "mydata: %s\n", ue.Message)
	}
	return ue.exit
}

func writeJSON(w io.Writer, v any) {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}
