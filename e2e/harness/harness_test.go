package harness

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeBin returns the absolute path of the shell stand-in for mydata.
func fakeBin(t *testing.T) string {
	t.Helper()
	p, err := filepath.Abs(filepath.Join("testdata", "fakebin.sh"))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// loadYAML writes src as a scenario file next to the testdata fixtures and loads it.
func loadYAML(t *testing.T, src string) (*Scenario, error) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "s.yaml")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return Load(path)
}

func runYAML(t *testing.T, src string) error {
	t.Helper()
	sc, err := loadYAML(t, src)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	return Run(context.Background(), sc, Config{Binary: fakeBin(t), Root: t.TempDir()})
}

func fixturesDir(t *testing.T) string {
	t.Helper()
	p, err := filepath.Abs(filepath.Join("testdata", "fixtures"))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPassingScenarioExercisesEveryAssertion(t *testing.T) {
	src := `
name: everything passes
devices: [a, b]
fixtures: ` + fixturesDir(t) + `
steps:
  - name: exact stdout and default exit 0
    device: a
    args: [echo, hello, world]
    expect:
      stdout: "hello world"
      stdout_contains: [hello]
      stdout_regex: ['^hel+o']
  - name: stdin is passed
    device: a
    args: [stdin]
    stdin: "from stdin"
    expect:
      stdout: "from stdin"
  - name: step env is passed and expanded
    device: a
    args: [getenv, MYDATA_FAKE_NOW]
    env:
      MYDATA_FAKE_NOW: "2026-01-02T03:04:05Z"
    expect:
      stdout: "2026-01-02T03:04:05Z\n"
  - name: MYDATA_HOME is the device's data dir
    device: b
    args: [getenv, MYDATA_HOME]
    expect:
      stdout: "${home.b}\n"
  - name: commands run in the working directory
    device: a
    args: [pwd]
    expect:
      stdout: "${workdir}\n"
  - name: fixtures are copied into the working directory
    device: a
    args: [catfile, sub/n.txt]
    expect:
      stdout: "nested\n"
      files:
        - path: hello.txt
          content: "hello fixture\n"
  - name: json fields by path, and capture
    device: a
    args: [json]
    expect:
      json:
        id: item-42
        n: 3
        nested.list.0: 1
        nested.list.1: two
        nested.list.2: true
        none: null
      json_present: [nested.list]
    capture:
      item: id
  - name: captured values are reused
    device: a
    args: [echo, "got", "${item}"]
    expect:
      stdout: "got item-42"
  - name: files written by the command
    device: a
    args: [write, out.txt, "written ${item}"]
    expect:
      files:
        - path: out.txt
          content: "written item-42"
          contains: [written]
        - path: never.txt
          exists: false
  - name: nonzero exit and stderr
    device: a
    args: [status]
    expect:
      exit: nonzero
      stderr_contains: ["not initialised"]
  - name: exact exit code
    device: a
    args: [exit, "7"]
    expect:
      exit: 7
  - name: devices are separate
    device: a
    args: [init]
  - device: b
    args: [status]
    expect:
      exit: 1
  - device: a
    args: [status]
    expect:
      json: {items: 0}
      files:
        - path: "${home.a}/store"
`
	if err := runYAML(t, src); err != nil {
		t.Fatal(err)
	}
}

func TestFailuresAreReported(t *testing.T) {
	cases := []struct {
		name, steps, want string
	}{
		{"exit code", `
  - args: [exit, "3"]`, "exit code: want 0, got 3"},
		{"nonzero expected", `
  - args: [echo, ok]
    expect: {exit: nonzero}`, "exit code: want nonzero, got 0"},
		{"exact stdout", `
  - args: [echo, a]
    expect: {stdout: b}`, `stdout: want exactly "b", got "a"`},
		{"contains", `
  - args: [echo, a]
    expect: {stdout_contains: [zzz]}`, `want it to contain "zzz"`},
		{"regex", `
  - args: [echo, a]
    expect: {stdout_regex: ['^b$']}`, "want it to match /^b$/"},
		{"stderr", `
  - args: [status]
    expect: {exit: 1, stderr_contains: [zzz]}`, `stderr: want it to contain "zzz"`},
		{"json value", `
  - args: [json]
    expect: {json: {n: 4}}`, "json n: want 4, got 3"},
		{"json type", `
  - args: [json]
    expect: {json: {n: "3"}}`, `json n: want "3", got 3`},
		{"json missing", `
  - args: [json]
    expect: {json: {nope.x: 1}}`, "json nope.x: missing"},
		{"json present", `
  - args: [json]
    expect: {json_present: [nested.list.9]}`, "json nested.list.9: missing"},
		{"not json", `
  - args: [echo, hi]
    expect: {json: {a: 1}}`, "not a JSON document"},
		{"two json docs", `
  - args: [twodocs]
    expect: {json_present: ["."]}`, "more than one JSON document"},
		{"file missing", `
  - args: [echo]
    expect: {files: [{path: nope.txt}]}`, "file nope.txt: want exists=true, got exists=false"},
		{"file content", `
  - args: [write, f.txt, abc]
    expect: {files: [{path: f.txt, content: abd}]}`, `want content "abd", got "abc"`},
		{"unknown variable", `
  - args: [echo, "${nope}"]`, "unknown variable(s) nope"},
		{"capture missing", `
  - args: [json]
    capture: {x: missing.path}`, `no value at JSON path "missing.path"`},
		{"timeout", `
  - args: [sleep, "5"]
    timeout: 200ms`, "timed out after 200ms"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := runYAML(t, "name: fails\ndevices: [a]\nsteps:"+tc.steps+"\n")
			if err == nil {
				t.Fatalf("want an error containing %q, got none", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want an error containing %q, got:\n%v", tc.want, err)
			}
		})
	}
}

func TestBinaryOutputAndJSONRegex(t *testing.T) {
	src := `
name: binary comparisons
devices: [a]
fixtures: ` + fixturesDir(t) + `
steps:
  - name: stdout equals a binary file byte for byte
    args: [catfile, bin.dat]
    expect:
      stdout_file: bin.dat
  - name: empty stdout equals an empty file
    args: [write, empty, ""]
  - args: [echo]
    expect:
      stdout_file: "${workdir}/empty"
  - name: a written file equals another byte for byte
    args: [copy, bin.dat, copy.dat]
    expect:
      files:
        - path: copy.dat
          same_as: "${workdir}/bin.dat"
  - name: json values matched by regex, strings and numbers
    args: [json]
    expect:
      json_regex:
        id: '^item-\d+$'
        n: '^3$'
        nested.list: '^\[1,'
`
	if err := runYAML(t, src); err != nil {
		t.Fatal(err)
	}
}

func TestBinaryAndRegexFailuresAreReported(t *testing.T) {
	fx := fixturesDir(t)
	cases := []struct {
		name, steps, want string
	}{
		{"stdout_file differs", `
  - args: [echo, abc]
    expect: {stdout_file: ` + fx + `/hello.txt}`, "stdout: not the bytes of " + fx + "/hello.txt: want 14 bytes, got 3 bytes, first difference at offset 0"},
		{"stdout_file missing", `
  - args: [echo, abc]
    expect: {stdout_file: nope.bin}`, "stdout_file nope.bin:"},
		{"same_as differs", `
  - args: [write, f.bin, "hello fixturX"]
    expect: {files: [{path: f.bin, same_as: ` + fx + `/hello.txt}]}`, "file f.bin: not the bytes of " + fx + "/hello.txt: want 14 bytes, got 13 bytes, first difference at offset 12"},
		{"same_as missing other", `
  - args: [write, f.bin, x]
    expect: {files: [{path: f.bin, same_as: nope}]}`, "file f.bin: same_as:"},
		{"json_regex mismatch", `
  - args: [json]
    expect: {json_regex: {id: '^x'}}`, `json id: want it to match /^x/, got "item-42"`},
		{"json_regex missing", `
  - args: [json]
    expect: {json_regex: {nope: '.'}}`, "json nope: missing"},
		{"json_regex bad pattern", `
  - args: [json]
    expect: {json_regex: {id: '('}}`, "bad regex"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := runYAML(t, "name: fails\ndevices: [a]\nsteps:"+tc.steps+"\n")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want an error containing %q, got:\n%v", tc.want, err)
			}
		})
	}
}

func TestRunStopsAtFirstFailingStep(t *testing.T) {
	err := runYAML(t, `
name: stops
devices: [a]
steps:
  - name: first
    args: [exit, "1"]
  - name: second
    args: [write, marker, x]
    expect:
      files: [{path: marker}]
`)
	if err == nil || !strings.Contains(err.Error(), "step 1 (first)") {
		t.Fatalf("want failure at step 1, got %v", err)
	}
}

func TestScenarioEnvAppliesToEveryStepAndStepEnvOverridesIt(t *testing.T) {
	err := runYAML(t, `
name: scenario env
devices: [a]
env:
  MYDATA_FAKE_NOW: "2026-01-01T00:00:00Z"
  EDITOR: "${workdir}/editor.sh"
steps:
  - args: [getenv, MYDATA_FAKE_NOW]
    expect: {stdout: "2026-01-01T00:00:00Z\n"}
  - args: [getenv, EDITOR]
    expect: {stdout: "${workdir}/editor.sh\n"}
  - args: [getenv, MYDATA_FAKE_NOW]
    env: {MYDATA_FAKE_NOW: "2026-02-02T00:00:00Z"}
    expect: {stdout: "2026-02-02T00:00:00Z\n"}
`)
	if err != nil {
		t.Fatal(err)
	}
}

func TestHarnessHidesInheritedMydataEnv(t *testing.T) {
	t.Setenv("MYDATA_FAKE_NOW", "leaked")
	err := runYAML(t, `
name: clean env
devices: [a]
steps:
  - args: [getenv, MYDATA_FAKE_NOW]
    expect: {exit: 1, stdout: ""}
`)
	if err != nil {
		t.Fatal(err)
	}
}

func TestHarnessHidesInheritedEditorEnv(t *testing.T) {
	t.Setenv("EDITOR", "leaked")
	t.Setenv("VISUAL", "leaked")
	err := runYAML(t, `
name: clean editor env
devices: [a]
steps:
  - args: [getenv, EDITOR]
    expect: {exit: 1, stdout: ""}
  - args: [getenv, VISUAL]
    expect: {exit: 1, stdout: ""}
  - args: [getenv, VISUAL]
    env: {VISUAL: given}
    expect: {stdout: "given\n"}
`)
	if err != nil {
		t.Fatal(err)
	}
}

func TestPendingIsLoaded(t *testing.T) {
	sc, err := loadYAML(t, `
name: waits for another ticket
pending: needs M1-08
devices: [a]
steps:
  - args: [x]
`)
	if err != nil {
		t.Fatal(err)
	}
	if sc.Pending != "needs M1-08" {
		t.Fatalf("Pending = %q, want %q", sc.Pending, "needs M1-08")
	}
}

func TestLoadValidation(t *testing.T) {
	cases := []struct {
		name, src, want string
	}{
		{"unknown key", "name: x\ndevices: [a]\nsteps:\n  - args: [a]\n    expcet: {}\n", "expcet"},
		{"unknown device", "name: x\ndevices: [a, b]\nsteps:\n  - device: c\n    args: [a]\n", `unknown device "c"`},
		{"device required with several", "name: x\ndevices: [a, b]\nsteps:\n  - args: [a]\n", `unknown device ""`},
		{"no devices", "name: x\nsteps:\n  - args: [a]\n", "no devices"},
		{"no steps", "name: x\ndevices: [a]\n", "no steps"},
		{"no name", "devices: [a]\nsteps:\n  - args: [a]\n", "no name"},
		{"bad exit", "name: x\ndevices: [a]\nsteps:\n  - args: [a]\n    expect: {exit: maybe}\n", "nonzero"},
		{"bad timeout", "name: x\ndevices: [a]\nsteps:\n  - args: [a]\n    timeout: soon\n", "invalid timeout"},
		{"duplicate device", "name: x\ndevices: [a, a]\nsteps:\n  - args: [a]\n", "declared twice"},
		{"reserved capture", "name: x\ndevices: [a]\nsteps:\n  - args: [a]\n    capture: {workdir: id}\n", `invalid capture name "workdir"`},
		{"device capture", "name: x\ndevices: [a]\nsteps:\n  - args: [a]\n    capture: {home.a: id}\n", `invalid capture name "home.a"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := loadYAML(t, tc.src)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestSingleDeviceStepsDefaultToThatDevice(t *testing.T) {
	sc, err := loadYAML(t, "name: x\ndevices: [only]\nsteps:\n  - args: [a]\n")
	if err != nil {
		t.Fatal(err)
	}
	if sc.Steps[0].Device != "only" {
		t.Fatalf("want device %q, got %q", "only", sc.Steps[0].Device)
	}
}

func TestLoadDirSkipsFixtures(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, s string) {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ok := "name: x\ndevices: [a]\nsteps:\n  - args: [a]\n"
	write("b/two.yaml", ok)
	write("a/one.yml", ok)
	write("a/fixtures/data.yaml", "not: [a scenario")
	write("a/notes.txt", "ignored")
	scs, err := LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(scs) != 2 || filepath.Base(scs[0].File) != "one.yml" || filepath.Base(scs[1].File) != "two.yaml" {
		t.Fatalf("unexpected scenarios: %+v", scs)
	}
}

func TestResolveBinaryFromEnv(t *testing.T) {
	t.Setenv(BinaryEnv, filepath.Join("testdata", "fakebin.sh"))
	got, err := ResolveBinary("unused", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if got != fakeBin(t) {
		t.Fatalf("want %s, got %s", fakeBin(t), got)
	}

	t.Setenv(BinaryEnv, filepath.Join("testdata", "fixtures", "hello.txt"))
	if _, err := ResolveBinary("unused", t.TempDir()); err == nil {
		t.Fatal("want an error for a non-executable MYDATA_BIN")
	}
	t.Setenv(BinaryEnv, filepath.Join("testdata", "missing"))
	if _, err := ResolveBinary("unused", t.TempDir()); err == nil {
		t.Fatal("want an error for a missing MYDATA_BIN")
	}
}

func TestJSONArrayAssertions(t *testing.T) {
	err := runYAML(t, `
name: array assertions
devices: [a]
steps:
  - name: capture a value for later matching
    args: [json]
    capture: {myid: id}
  - name: length, contains and excludes, in any order
    args: [jsonarr]
    expect:
      json_len:
        .: 2
        0.tags: 2
        1.tags: 0
        0: 3
      json_contains:
        .:
          - {id: b}
          - {id: a, tags: [x, y]}
        0.tags: [y, x]
      json_excludes:
        .:
          - {id: c}
          - {id: a, name: B}
          - "${myid}"
        0.tags: [z]
`)
	if err != nil {
		t.Fatal(err)
	}
}

func TestJSONArrayAssertionFailuresAreReported(t *testing.T) {
	cases := []struct {
		name, expect, want string
	}{
		{"len mismatch", `{json_len: {.: 3}}`, "json .: want length 3, got 2"},
		{"len missing", `{json_len: {nope: 1}}`, "json nope: missing (want length 1)"},
		{"len of a scalar", `{json_len: {0.id: 1}}`, `json 0.id: want an array or object of length 1, got "a"`},
		{"contains absent", `{json_contains: {.: [{id: c}]}}`, `json .: want an element matching {"id":"c"}`},
		{"contains partial mismatch", `{json_contains: {.: [{id: a, name: B}]}}`, `want an element matching {"id":"a","name":"B"}`},
		{"contains nested arrays compare exactly", `{json_contains: {.: [{tags: [x]}]}}`, `want an element matching {"tags":["x"]}`},
		{"contains on a non-array", `{json_contains: {0.id: [a]}}`, `json 0.id: want an array, got "a"`},
		{"contains missing path", `{json_contains: {nope: [a]}}`, "json nope: missing (want an array)"},
		{"excludes present", `{json_excludes: {0.tags: [x]}}`, `json 0.tags: want no element matching "x"`},
		{"excludes missing path", `{json_excludes: {nope: [a]}}`, "json nope: missing (want an array)"},
		{"unknown variable", `{json_contains: {.: ["${nope}"]}}`, "nope"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := runYAML(t, "name: fails\ndevices: [a]\nsteps:\n  - args: [jsonarr]\n    expect: "+tc.expect+"\n")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want an error containing %q, got:\n%v", tc.want, err)
			}
		})
	}
}

func TestRemoveStepDeletesFilesAndDirectories(t *testing.T) {
	src := `
name: remove
devices: [a]
steps:
  - args: [write, keep.txt, k]
  - args: [write, gone.txt, g]
  - args: [init]
  - remove: [gone.txt, "${home.a}/store"]
  - name: removed paths are gone, others stay
    args: [echo, ok]
    expect:
      files:
        - {path: gone.txt, exists: false}
        - {path: "${home.a}/store", exists: false}
        - {path: keep.txt, content: k}
  - name: init works again once its marker is removed
    args: [init]
`
	if err := runYAML(t, src); err != nil {
		t.Fatal(err)
	}
}

func TestRemoveStepFailsOnAMissingPath(t *testing.T) {
	err := runYAML(t, "name: x\ndevices: [a]\nsteps:\n  - remove: [nothere]\n")
	if err == nil || !strings.Contains(err.Error(), "remove nothere") {
		t.Fatalf("want a remove failure naming the path, got %v", err)
	}
}

func TestRemoveStepTakesNoCommand(t *testing.T) {
	for _, step := range []string{
		"  - remove: [x]\n    args: [echo]\n",
		"  - remove: [x]\n    expect: {exit: 0}\n",
		"  - remove: [x]\n    capture: {v: id}\n",
	} {
		if _, err := loadYAML(t, "name: x\ndevices: [a]\nsteps:\n"+step); err == nil {
			t.Errorf("want a validation error for %q", step)
		}
	}
}
