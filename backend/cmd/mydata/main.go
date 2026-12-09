// Command mydata is the single mydata binary: main storage daemon and CLI.
package main

import (
	"os"

	"github.com/tanguy/mydata/backend/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Getenv, os.Stdin, os.Stdout, os.Stderr))
}
