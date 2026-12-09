package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// DefaultStepTimeout bounds a single CLI invocation when a step sets none.
const DefaultStepTimeout = 30 * time.Second

// Config says how to run scenarios.
type Config struct {
	// Binary is the absolute path of the mydata binary under test.
	Binary string
	// Root is an empty scratch directory for this scenario run; device data
	// directories and the working directory are created under it.
	Root string
}

// Run executes every step of sc in order and stops at the first failing step.
func Run(ctx context.Context, sc *Scenario, cfg Config) error {
	if cfg.Binary == "" {
		return errors.New("harness: no binary configured")
	}
	r := &runner{sc: sc, cfg: cfg, vars: map[string]string{}, homes: map[string]string{}}
	if err := r.setup(); err != nil {
		return fmt.Errorf("setup: %w", err)
	}
	for i, st := range sc.Steps {
		if err := r.step(ctx, st); err != nil {
			label := st.Name
			if label == "" {
				label = strings.Join(st.Args, " ")
			}
			if label == "" && len(st.Remove) > 0 {
				label = "remove " + strings.Join(st.Remove, " ")
			}
			return fmt.Errorf("step %d (%s) on device %q:\n%w", i+1, label, st.Device, err)
		}
	}
	return nil
}

type runner struct {
	sc      *Scenario
	cfg     Config
	workdir string
	homes   map[string]string // device -> data directory
	users   map[string]string // device -> HOME for the process
	vars    map[string]string
}

func (r *runner) setup() error {
	r.workdir = filepath.Join(r.cfg.Root, "work")
	if err := os.MkdirAll(r.workdir, 0o755); err != nil {
		return err
	}
	r.vars["workdir"] = r.workdir
	r.users = map[string]string{}
	for _, d := range r.sc.Devices {
		home := filepath.Join(r.cfg.Root, "devices", d, "data")
		user := filepath.Join(r.cfg.Root, "devices", d, "user")
		for _, p := range []string{home, user} {
			if err := os.MkdirAll(p, 0o755); err != nil {
				return err
			}
		}
		r.homes[d] = home
		r.users[d] = user
		r.vars["home."+d] = home
	}
	if r.sc.Fixtures != "" {
		src := r.sc.Fixtures
		if !filepath.IsAbs(src) && r.sc.File != "" {
			src = filepath.Join(filepath.Dir(r.sc.File), src)
		}
		if err := copyTree(src, r.workdir); err != nil {
			return fmt.Errorf("copy fixtures: %w", err)
		}
	}
	if err := r.generate(); err != nil {
		return fmt.Errorf("generate files: %w", err)
	}
	return nil
}

var varRef = regexp.MustCompile(`\$\{([A-Za-z0-9_.\-]+)\}`)

// expand substitutes ${name} references; unknown names are an error.
func (r *runner) expand(s string) (string, error) {
	var missing []string
	out := varRef.ReplaceAllStringFunc(s, func(m string) string {
		name := varRef.FindStringSubmatch(m)[1]
		v, ok := r.vars[name]
		if !ok {
			missing = append(missing, name)
			return m
		}
		return v
	})
	if len(missing) > 0 {
		return "", fmt.Errorf("unknown variable(s) %s in %q", strings.Join(missing, ", "), s)
	}
	return out, nil
}

func (r *runner) expandAll(ss []string) ([]string, error) {
	out := make([]string, len(ss))
	for i, s := range ss {
		v, err := r.expand(s)
		if err != nil {
			return nil, err
		}
		out[i] = v
	}
	return out, nil
}

func (r *runner) env(st Step) ([]string, error) {
	var env []string
	for _, kv := range os.Environ() {
		// The binary under test must only see the configuration the scenario gives it.
		if strings.HasPrefix(kv, "MYDATA_") || strings.HasPrefix(kv, "HOME=") || strings.HasPrefix(kv, "EDITOR=") || strings.HasPrefix(kv, "VISUAL=") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, "HOME="+r.users[st.Device], "MYDATA_HOME="+r.homes[st.Device])
	// Later entries win: scenario env, then the step's own.
	for _, vars := range []map[string]string{r.sc.Env, st.Env} {
		for _, k := range sortedKeys(vars) {
			ev, err := r.expand(vars[k])
			if err != nil {
				return nil, err
			}
			env = append(env, k+"="+ev)
		}
	}
	return env, nil
}

type outcome struct {
	exit           int
	stdout, stderr string
}

func (r *runner) step(ctx context.Context, st Step) error {
	if len(st.Remove) > 0 {
		return r.remove(st.Remove)
	}
	args, err := r.expandAll(st.Args)
	if err != nil {
		return err
	}
	stdin, err := r.expand(st.Stdin)
	if err != nil {
		return err
	}
	env, err := r.env(st)
	if err != nil {
		return err
	}
	timeout := DefaultStepTimeout
	if st.Timeout != "" {
		timeout, _ = parseDuration(st.Timeout)
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(cctx, r.cfg.Binary, args...)
	cmd.Dir = r.workdir
	cmd.Env = env
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	cmd.WaitDelay = time.Second
	runErr := cmd.Run()
	o := outcome{stdout: stdout.String(), stderr: stderr.String()}
	if cctx.Err() == context.DeadlineExceeded {
		return fmt.Errorf("timed out after %s\n%s", timeout, o.dump())
	}
	var exitErr *exec.ExitError
	switch {
	case runErr == nil:
		o.exit = 0
	case errors.As(runErr, &exitErr):
		o.exit = exitErr.ExitCode()
	default:
		return fmt.Errorf("could not run %s: %w", r.cfg.Binary, runErr)
	}

	if errs := r.check(st, o); len(errs) > 0 {
		return fmt.Errorf("%s\n%s", strings.Join(errs, "\n"), o.dump())
	}
	for name, path := range st.Capture {
		doc, err := parseJSON(o.stdout)
		if err != nil {
			return fmt.Errorf("capture %s: %w\n%s", name, err, o.dump())
		}
		v, ok := lookup(doc, path)
		if !ok {
			return fmt.Errorf("capture %s: no value at JSON path %q\n%s", name, path, o.dump())
		}
		r.vars[name] = scalarString(v)
	}
	return nil
}

// remove runs a file step: it deletes each path, failing on one that does
// not exist.
func (r *runner) remove(paths []string) error {
	for _, rel := range paths {
		p, err := r.resolvePath(rel)
		if err != nil {
			return err
		}
		if _, err := os.Lstat(p); err != nil {
			return fmt.Errorf("remove %s: %w", rel, err)
		}
		if err := os.RemoveAll(p); err != nil {
			return fmt.Errorf("remove %s: %w", rel, err)
		}
	}
	return nil
}

func (o outcome) dump() string {
	return fmt.Sprintf("  exit: %d\n  stdout: %q\n  stderr: %q", o.exit, o.stdout, o.stderr)
}

func (r *runner) check(st Step, o outcome) []string {
	var errs []string
	fail := func(format string, a ...any) { errs = append(errs, "  - "+fmt.Sprintf(format, a...)) }
	exp := st.Expect

	want := ExitCode{Code: 0}
	if exp.Exit != nil {
		want = *exp.Exit
	}
	if !want.matches(o.exit) {
		fail("exit code: want %s, got %d", want, o.exit)
	}

	r.checkText("stdout", o.stdout, exp.Stdout, exp.StdoutContains, exp.StdoutRegex, fail)
	r.checkText("stderr", o.stderr, exp.Stderr, exp.StderrContains, exp.StderrRegex, fail)
	if exp.StdoutFile != nil {
		r.checkStdoutFile(*exp.StdoutFile, o.stdout, fail)
	}

	if len(exp.JSON) > 0 || len(exp.JSONPresent) > 0 || len(exp.JSONRegex) > 0 || len(exp.JSONNum) > 0 ||
		len(exp.JSONLen) > 0 || len(exp.JSONContains) > 0 || len(exp.JSONExcludes) > 0 {
		doc, err := parseJSON(o.stdout)
		if err != nil {
			fail("stdout: %v", err)
		} else {
			for _, path := range sortedKeys(exp.JSON) {
				wantV, err := r.expandValue(exp.JSON[path])
				if err != nil {
					fail("json %s: %v", path, err)
					continue
				}
				got, ok := lookup(doc, path)
				if !ok {
					fail("json %s: missing (want %s)", path, show(wantV))
					continue
				}
				if !jsonEqual(wantV, got) {
					fail("json %s: want %s, got %s", path, show(wantV), show(got))
				}
			}
			for _, path := range exp.JSONPresent {
				if _, ok := lookup(doc, path); !ok {
					fail("json %s: missing", path)
				}
			}
			for _, path := range sortedKeys(exp.JSONRegex) {
				r.checkJSONRegex(doc, path, exp.JSONRegex[path], fail)
			}
			for _, path := range sortedKeys(exp.JSONLen) {
				checkJSONLen(doc, path, exp.JSONLen[path], fail)
			}
			for _, path := range sortedKeys(exp.JSONContains) {
				r.checkJSONElements(doc, path, exp.JSONContains[path], true, fail)
			}
			for _, path := range sortedKeys(exp.JSONExcludes) {
				r.checkJSONElements(doc, path, exp.JSONExcludes[path], false, fail)
			}
			for _, path := range sortedKeys(exp.JSONNum) {
				r.checkJSONNum(doc, path, exp.JSONNum[path], fail)
			}
		}
	}

	for _, f := range exp.Files {
		r.checkFile(f, fail)
	}
	return errs
}

func (r *runner) checkText(stream, got string, exact *string, contains, regexes []string, fail func(string, ...any)) {
	if exact != nil {
		want, err := r.expand(*exact)
		if err != nil {
			fail("%s: %v", stream, err)
		} else if got != want {
			fail("%s: want exactly %q, got %q", stream, want, got)
		}
	}
	for _, c := range contains {
		want, err := r.expand(c)
		if err != nil {
			fail("%s: %v", stream, err)
			continue
		}
		if !strings.Contains(got, want) {
			fail("%s: want it to contain %q", stream, want)
		}
	}
	for _, re := range regexes {
		pat, err := r.expand(re)
		if err != nil {
			fail("%s: %v", stream, err)
			continue
		}
		rx, err := regexp.Compile(pat)
		if err != nil {
			fail("%s: bad regex %q: %v", stream, pat, err)
			continue
		}
		if !rx.MatchString(got) {
			fail("%s: want it to match /%s/", stream, pat)
		}
	}
}

func (r *runner) checkJSONRegex(doc any, path, pattern string, fail func(string, ...any)) {
	pat, err := r.expand(pattern)
	if err != nil {
		fail("json %s: %v", path, err)
		return
	}
	rx, err := regexp.Compile(pat)
	if err != nil {
		fail("json %s: bad regex %q: %v", path, pat, err)
		return
	}
	got, ok := lookup(doc, path)
	if !ok {
		fail("json %s: missing (want a match for /%s/)", path, pat)
		return
	}
	if s := scalarString(got); !rx.MatchString(s) {
		fail("json %s: want it to match /%s/, got %s", path, pat, show(got))
	}
}

func checkJSONLen(doc any, path string, want int, fail func(string, ...any)) {
	got, ok := lookup(doc, path)
	if !ok {
		fail("json %s: missing (want length %d)", path, want)
		return
	}
	var n int
	switch x := got.(type) {
	case []any:
		n = len(x)
	case map[string]any:
		n = len(x)
	default:
		fail("json %s: want an array or object of length %d, got %s", path, want, show(got))
		return
	}
	if n != want {
		fail("json %s: want length %d, got %d: %s", path, want, n, show(got))
	}
}

// checkJSONElements checks that the array at path has an element matching
// each wanted value (contains) or none matching any of them (excludes).
func (r *runner) checkJSONElements(doc any, path string, wants []any, contains bool, fail func(string, ...any)) {
	got, ok := lookup(doc, path)
	if !ok {
		fail("json %s: missing (want an array)", path)
		return
	}
	arr, ok := got.([]any)
	if !ok {
		fail("json %s: want an array, got %s", path, show(got))
		return
	}
	for _, w := range wants {
		want, err := r.expandValue(w)
		if err != nil {
			fail("json %s: %v", path, err)
			continue
		}
		found := false
		for _, e := range arr {
			if partialMatch(want, e) {
				found = true
				break
			}
		}
		switch {
		case contains && !found:
			fail("json %s: want an element matching %s, got %s", path, show(want), show(got))
		case !contains && found:
			fail("json %s: want no element matching %s, got %s", path, show(want), show(got))
		}
	}
}

// resolvePath expands variables in p and makes it absolute, relative to
// the working directory.
func (r *runner) resolvePath(p string) (string, error) {
	p, err := r.expand(p)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(r.workdir, p)
	}
	return p, nil
}

func (r *runner) checkStdoutFile(path, got string, fail func(string, ...any)) {
	p, err := r.resolvePath(path)
	if err != nil {
		fail("stdout_file %s: %v", path, err)
		return
	}
	want, err := os.ReadFile(p)
	if err != nil {
		fail("stdout_file %s: %v", path, err)
		return
	}
	if diff := bytesDiff(want, []byte(got)); diff != "" {
		fail("stdout: not the bytes of %s: %s", path, diff)
	}
}

// bytesDiff describes how got differs from want, or returns "" if equal.
// It reports sizes and the first differing offset rather than dumping
// possibly binary content.
func bytesDiff(want, got []byte) string {
	if bytes.Equal(want, got) {
		return ""
	}
	i := 0
	for i < len(want) && i < len(got) && want[i] == got[i] {
		i++
	}
	return fmt.Sprintf("want %d bytes, got %d bytes, first difference at offset %d", len(want), len(got), i)
}

func (r *runner) checkFile(f FileExpect, fail func(string, ...any)) {
	p, err := r.resolvePath(f.Path)
	if err != nil {
		fail("file %s: %v", f.Path, err)
		return
	}
	data, err := os.ReadFile(p)
	exists := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		// A directory, for instance: it exists, but has no content to compare.
		if info, serr := os.Stat(p); serr == nil {
			exists = true
			if info.IsDir() && (f.Content != nil || len(f.Contains) > 0) {
				fail("file %s: is a directory", f.Path)
				return
			}
		}
	}
	wantExists := f.Exists == nil || *f.Exists
	if exists != wantExists {
		fail("file %s: want exists=%t, got exists=%t", f.Path, wantExists, exists)
		return
	}
	if !exists {
		return
	}
	if f.SameAs != nil {
		other, err := r.resolvePath(*f.SameAs)
		if err != nil {
			fail("file %s: same_as: %v", f.Path, err)
		} else if want, err := os.ReadFile(other); err != nil {
			fail("file %s: same_as: %v", f.Path, err)
		} else if diff := bytesDiff(want, data); diff != "" {
			fail("file %s: not the bytes of %s: %s", f.Path, *f.SameAs, diff)
		}
	}
	if f.Content != nil {
		want, err := r.expand(*f.Content)
		if err != nil {
			fail("file %s: %v", f.Path, err)
		} else if string(data) != want {
			fail("file %s: want content %q, got %q", f.Path, want, string(data))
		}
	}
	for _, c := range f.Contains {
		want, err := r.expand(c)
		if err != nil {
			fail("file %s: %v", f.Path, err)
			continue
		}
		if !strings.Contains(string(data), want) {
			fail("file %s: want it to contain %q", f.Path, want)
		}
	}
}

// expandValue substitutes variables in string values of an expected JSON value.
func (r *runner) expandValue(v any) (any, error) {
	switch x := v.(type) {
	case string:
		return r.expand(x)
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			ev, err := r.expandValue(e)
			if err != nil {
				return nil, err
			}
			out[i] = ev
		}
		return out, nil
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			ev, err := r.expandValue(e)
			if err != nil {
				return nil, err
			}
			out[k] = ev
		}
		return out, nil
	default:
		return v, nil
	}
}

func parseJSON(s string) (any, error) {
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	var doc any
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("not a JSON document: %v", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("more than one JSON document")
	}
	return doc, nil
}

func parseDuration(s string) (time.Duration, error) {
	d, err := time.ParseDuration(s)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("invalid timeout %q", s)
	}
	return d, nil
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if err := os.WriteFile(target, data, info.Mode().Perm()); err != nil {
			return err
		}
		// Keep mtimes: import uses them as a fallback event date.
		return os.Chtimes(target, info.ModTime(), info.ModTime())
	})
}
