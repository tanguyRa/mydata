package cli_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/tanguy/mydata/backend/internal/cli"
)

type result struct {
	code           int
	stdout, stderr string
}

// run invokes the CLI with MYDATA_HOME=home (empty: unset).
func run(t *testing.T, home string, args ...string) result {
	t.Helper()
	env := map[string]string{"MYDATA_HOME": home}
	var stdout, stderr bytes.Buffer
	code := cli.Run(args, func(k string) string { return env[k] }, strings.NewReader(""), &stdout, &stderr)
	return result{code, stdout.String(), stderr.String()}
}

// decode parses stdout as exactly one JSON object.
func decode(t *testing.T, r result) map[string]any {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(r.stdout))
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		t.Fatalf("stdout is not a JSON object: %v\nstdout: %q\nstderr: %q", err, r.stdout, r.stderr)
	}
	if dec.More() {
		t.Fatalf("stdout holds more than one JSON document: %q", r.stdout)
	}
	return doc
}

func errorCode(t *testing.T, r result) string {
	t.Helper()
	doc := decode(t, r)
	e, ok := doc["error"].(map[string]any)
	if !ok {
		t.Fatalf("want an error object, got %v", doc)
	}
	if msg, _ := e["message"].(string); msg == "" {
		t.Errorf("want a non-empty error.message, got %v", e)
	}
	code, _ := e["code"].(string)
	return code
}

func TestInitThenStatusReportsEmptyStore(t *testing.T) {
	home := t.TempDir()
	if r := run(t, home, "init"); r.code != 0 {
		t.Fatalf("init: exit %d, stderr %q", r.code, r.stderr)
	}
	r := run(t, home, "status", "--json")
	if r.code != 0 {
		t.Fatalf("status: exit %d, stderr %q", r.code, r.stderr)
	}
	doc := decode(t, r)
	if doc["items"] != float64(0) {
		t.Errorf("items: want 0, got %v", doc["items"])
	}
	if doc["path"] != home {
		t.Errorf("path: want %q, got %v", home, doc["path"])
	}
	if _, ok := doc["bytes_used"].(float64); !ok {
		t.Errorf("bytes_used: want a number, got %v", doc["bytes_used"])
	}
}

func TestStatusHumanOutputShowsPathAndItemCount(t *testing.T) {
	home := t.TempDir()
	run(t, home, "init")
	r := run(t, home, "status")
	if r.code != 0 {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	if !strings.Contains(r.stdout, home) {
		t.Errorf("want the storage path in %q", r.stdout)
	}
	if !strings.Contains(r.stdout, "0") {
		t.Errorf("want the item count in %q", r.stdout)
	}
}

func TestInitTwiceFails(t *testing.T) {
	home := t.TempDir()
	run(t, home, "init")
	r := run(t, home, "init", "--json")
	if r.code == 0 {
		t.Fatal("second init: want a non-zero exit code")
	}
	if got := errorCode(t, r); got != "already_initialised" {
		t.Errorf("error.code: want already_initialised, got %q", got)
	}
}

func TestStatusOnUninitialisedDirFails(t *testing.T) {
	r := run(t, t.TempDir(), "status", "--json")
	if r.code == 0 {
		t.Fatal("want a non-zero exit code")
	}
	if got := errorCode(t, r); got != "not_initialised" {
		t.Errorf("error.code: want not_initialised, got %q", got)
	}
}

func TestHumanErrorsGoToStderr(t *testing.T) {
	r := run(t, t.TempDir(), "status")
	if r.code == 0 {
		t.Fatal("want a non-zero exit code")
	}
	if strings.TrimSpace(r.stderr) == "" {
		t.Error("want an error message on stderr")
	}
}

func TestJSONIsAGlobalFlag(t *testing.T) {
	home := t.TempDir()
	run(t, home, "init")
	for _, args := range [][]string{{"--json", "status"}, {"status", "--json"}} {
		r := run(t, home, args...)
		if r.code != 0 {
			t.Fatalf("%v: exit %d, stderr %q", args, r.code, r.stderr)
		}
		if doc := decode(t, r); doc["items"] != float64(0) {
			t.Errorf("%v: items: want 0, got %v", args, doc["items"])
		}
	}
}

func TestDataDirFlagOverridesMydataHome(t *testing.T) {
	home, other := t.TempDir(), t.TempDir()
	if r := run(t, home, "init", "--data-dir", other); r.code != 0 {
		t.Fatalf("init --data-dir: exit %d, stderr %q", r.code, r.stderr)
	}
	r := run(t, home, "--data-dir", other, "status", "--json")
	if r.code != 0 {
		t.Fatalf("status --data-dir: exit %d, stderr %q", r.code, r.stderr)
	}
	if doc := decode(t, r); doc["path"] != other {
		t.Errorf("path: want %q, got %v", other, doc["path"])
	}
	if got := errorCode(t, run(t, home, "status", "--json")); got != "not_initialised" {
		t.Errorf("MYDATA_HOME dir: want not_initialised, got %q", got)
	}
}

func TestUnknownCommandIsAJSONError(t *testing.T) {
	r := run(t, t.TempDir(), "--json", "no-such-command")
	if r.code == 0 {
		t.Fatal("want a non-zero exit code")
	}
	if got := errorCode(t, r); got == "" {
		t.Error("want a non-empty error.code")
	}
}

func TestEmptyDataDirIsAUsageError(t *testing.T) {
	home := t.TempDir()
	for _, args := range [][]string{{"--json", "--data-dir=", "init"}, {"--json", "--data-dir", "", "init"}} {
		r := run(t, home, args...)
		if r.code == 0 {
			t.Fatalf("%q: want a non-zero exit code", args)
		}
		if got := errorCode(t, r); got != "usage" {
			t.Errorf("%q: error.code: want usage, got %q", args, got)
		}
	}
	if got := errorCode(t, run(t, home, "--json", "status")); got != "not_initialised" {
		t.Errorf("MYDATA_HOME must not have been initialised, got %q", got)
	}
}
