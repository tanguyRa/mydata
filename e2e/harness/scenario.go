// Package harness runs language-agnostic e2e acceptance scenarios (ADR-0001)
// against a mydata binary chosen by configuration.
//
// Scenarios are YAML data files; see e2e/README.md for the format.
package harness

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Scenario is one acceptance scenario loaded from a data file.
type Scenario struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
	// Pending, when set, says why the scenario cannot pass yet (typically
	// the ticket it waits for); the suite skips it with that reason.
	Pending string   `yaml:"pending"`
	Devices []string `yaml:"devices"`
	// Fixtures is a directory, relative to the scenario file, whose contents
	// are copied into the scenario's working directory before the first step.
	Fixtures string `yaml:"fixtures"`
	// Env is extra environment for every step (MYDATA_FAKE_NOW, EDITOR, ...);
	// a step's own env overrides it.
	Env map[string]string `yaml:"env"`
	// Generate lists files written into the working directory (after the
	// fixtures are copied) with deterministic content.
	Generate []Generate `yaml:"generate"`
	Steps    []Step     `yaml:"steps"`

	// File is the path the scenario was loaded from (set by Load).
	File string `yaml:"-"`
}

// Step runs one CLI command on one device and checks its outcome.
type Step struct {
	Name    string            `yaml:"name"`
	Device  string            `yaml:"device"`
	Args    []string          `yaml:"args"`
	Stdin   string            `yaml:"stdin"`
	Env     map[string]string `yaml:"env"`
	Timeout string            `yaml:"timeout"`
	Expect  Expect            `yaml:"expect"`
	// Capture maps a variable name to a JSON path in stdout. Captured values
	// are available to later steps as ${name}.
	Capture map[string]string `yaml:"capture"`
	// Remove makes this a file step: instead of running a command, the
	// harness deletes these files or directories (recursively). Paths follow
	// the files rules (relative to the working dir, or absolute via
	// ${home.<d>}); a path that does not exist fails the step. A file step
	// takes no args, stdin, env, expect or capture.
	Remove []string `yaml:"remove"`
}

// Expect lists the assertions for a step. Unset fields are not checked,
// except Exit, which defaults to 0.
type Expect struct {
	Exit           *ExitCode `yaml:"exit"`
	Stdout         *string   `yaml:"stdout"`
	StdoutContains []string  `yaml:"stdout_contains"`
	StdoutRegex    []string  `yaml:"stdout_regex"`
	// StdoutFile is a file (relative to the working dir, or absolute) whose
	// bytes stdout must equal exactly; for binary output such as `get`.
	StdoutFile     *string        `yaml:"stdout_file"`
	Stderr         *string        `yaml:"stderr"`
	StderrContains []string       `yaml:"stderr_contains"`
	StderrRegex    []string       `yaml:"stderr_regex"`
	JSON           map[string]any `yaml:"json"`
	JSONPresent    []string       `yaml:"json_present"`
	// JSONRegex maps a JSON path to a regular expression its value must
	// match; non-string values are matched in their compact JSON form.
	JSONRegex map[string]string `yaml:"json_regex"`
	// JSONLen maps a JSON path to the length its array (or object, in keys)
	// must have.
	JSONLen map[string]int `yaml:"json_len"`
	// JSONContains maps a JSON path to values its array must contain, in any
	// order. A wanted object matches an element holding at least its keys
	// with equal values; any other wanted value must equal an element.
	JSONContains map[string][]any `yaml:"json_contains"`
	// JSONExcludes maps a JSON path to values (matched as for JSONContains)
	// that no element of its array may match. A missing path fails.
	JSONExcludes map[string][]any `yaml:"json_excludes"`
	// JSONNum maps a JSON path to an integer comparison such as
	// "<= ${before} + 3MiB"; see README.md.
	JSONNum map[string]string `yaml:"json_num"`
	Files   []FileExpect      `yaml:"files"`
}

// FileExpect checks a file after a step. Path is relative to the scenario's
// working directory unless absolute (for example ${home.a}/...).
type FileExpect struct {
	Path     string   `yaml:"path"`
	Exists   *bool    `yaml:"exists"`
	Content  *string  `yaml:"content"`
	Contains []string `yaml:"contains"`
	// SameAs is another file (same path rules) whose bytes this file must
	// equal exactly; for binary round trips.
	SameAs *string `yaml:"same_as"`
}

// ExitCode is either an exact exit code or "nonzero".
type ExitCode struct {
	Code    int
	NonZero bool
}

// UnmarshalYAML accepts an integer or the string "nonzero".
func (e *ExitCode) UnmarshalYAML(n *yaml.Node) error {
	if n.Value == "nonzero" {
		e.NonZero = true
		return nil
	}
	c, err := strconv.Atoi(n.Value)
	if err != nil {
		return fmt.Errorf("line %d: exit must be an integer or \"nonzero\", got %q", n.Line, n.Value)
	}
	e.Code = c
	return nil
}

func (e ExitCode) matches(code int) bool {
	if e.NonZero {
		return code != 0
	}
	return code == e.Code
}

func (e ExitCode) String() string {
	if e.NonZero {
		return "nonzero"
	}
	return strconv.Itoa(e.Code)
}

// varName is the syntax of a ${name} variable.
var varName = regexp.MustCompile(`^[A-Za-z0-9_.\-]+$`)

// Load reads and validates one scenario file.
func Load(path string) (*Scenario, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var sc Scenario
	dec := yaml.NewDecoder(strings.NewReader(string(data)))
	dec.KnownFields(true)
	if err := dec.Decode(&sc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	sc.File = path
	if err := sc.validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &sc, nil
}

// LoadDir loads every *.yaml / *.yml file under dir, recursively, sorted by path.
func LoadDir(dir string) ([]*Scenario, error) {
	var files []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			// Fixture directories hold input data, not scenarios.
			if d.Name() == "fixtures" {
				return filepath.SkipDir
			}
			return nil
		}
		if ext := filepath.Ext(p); ext == ".yaml" || ext == ".yml" {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	out := make([]*Scenario, 0, len(files))
	for _, f := range files {
		sc, err := Load(f)
		if err != nil {
			return nil, err
		}
		out = append(out, sc)
	}
	return out, nil
}

func (sc *Scenario) validate() error {
	if sc.Name == "" {
		return fmt.Errorf("scenario has no name")
	}
	if len(sc.Devices) == 0 {
		return fmt.Errorf("scenario declares no devices")
	}
	seen := map[string]bool{}
	for _, d := range sc.Devices {
		if d == "" || strings.ContainsAny(d, "/\\ .") {
			return fmt.Errorf("invalid device name %q", d)
		}
		if seen[d] {
			return fmt.Errorf("device %q declared twice", d)
		}
		seen[d] = true
	}
	if len(sc.Steps) == 0 {
		return fmt.Errorf("scenario has no steps")
	}
	generated := map[string]bool{}
	for _, g := range sc.Generate {
		if err := g.validate(generated); err != nil {
			return err
		}
		generated[g.Path] = true
	}
	for i, st := range sc.Steps {
		if st.Device == "" && len(sc.Devices) == 1 {
			sc.Steps[i].Device = sc.Devices[0]
		} else if !seen[st.Device] {
			return fmt.Errorf("step %d (%s): unknown device %q", i+1, st.Name, st.Device)
		}
		if len(st.Remove) > 0 && (len(st.Args) > 0 || st.Stdin != "" || len(st.Env) > 0 ||
			len(st.Capture) > 0 || !reflect.ValueOf(st.Expect).IsZero()) {
			return fmt.Errorf("step %d (%s): a remove step takes no args, stdin, env, expect or capture", i+1, st.Name)
		}
		for name := range st.Capture {
			if name == "workdir" || strings.HasPrefix(name, "home.") || !varName.MatchString(name) {
				return fmt.Errorf("step %d (%s): invalid capture name %q", i+1, st.Name, name)
			}
		}
		for path, spec := range st.Expect.JSONNum {
			if _, err := parseNumComparison(spec); err != nil {
				return fmt.Errorf("step %d (%s): json_num %s: %w", i+1, st.Name, path, err)
			}
		}
		if st.Timeout != "" {
			if _, err := parseDuration(st.Timeout); err != nil {
				return fmt.Errorf("step %d (%s): %w", i+1, st.Name, err)
			}
		}
	}
	return nil
}
