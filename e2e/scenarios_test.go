// Package e2e runs the acceptance scenarios under scenarios/ against the
// mydata binary chosen by $MYDATA_BIN (default: a fresh build of
// ../backend/cmd/mydata). See README.md.
package e2e

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tanguy/mydata/e2e/harness"
)

const scenarioDir = "scenarios"

var binary string

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	tmp, err := os.MkdirTemp("", "mydata-e2e-bin-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(tmp)
	binary, err = harness.ResolveBinary(filepath.Join("..", "backend"), tmp)
	if err != nil {
		os.Stderr.WriteString("e2e: " + err.Error() + "\n")
		return 2
	}
	return m.Run()
}

func TestScenarios(t *testing.T) {
	scenarios, err := harness.LoadDir(scenarioDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(scenarios) == 0 {
		t.Fatalf("no scenarios found under %s", scenarioDir)
	}
	for _, sc := range scenarios {
		name := strings.TrimSuffix(strings.TrimPrefix(filepath.ToSlash(sc.File), scenarioDir+"/"), filepath.Ext(sc.File))
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if sc.Pending != "" {
				t.Skipf("pending: %s", sc.Pending)
			}
			t.Logf("%s", sc.Name)
			if err := harness.Run(context.Background(), sc, harness.Config{Binary: binary, Root: t.TempDir()}); err != nil {
				t.Fatal(err)
			}
		})
	}
}
