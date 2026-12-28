package main

import (
	"os"

	"github.com/wlimbok/sillo_cli/cli"
)

func main() {
	os.Exit(cli.Main(os.Args[1:], os.Stdout, os.Stderr))
}
