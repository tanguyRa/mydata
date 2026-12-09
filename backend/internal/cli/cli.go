// Package cli is the mydata command line: it parses arguments and global
// flags (--json, --data-dir), runs a command, and renders its result as
// human text or as one JSON document.
package cli

import (
	"fmt"
	"io"
)

// Run executes the mydata command line with args (without the program name)
// and returns the process exit code. getenv supplies the environment
// (MYDATA_HOME, ...), so tests need not touch the real one.
//
// RED scaffolding for M1-01: not implemented yet.
func Run(args []string, getenv func(string) string, stdin io.Reader, stdout, stderr io.Writer) int {
	fmt.Fprintln(stderr, "mydata: not implemented")
	return 1
}
