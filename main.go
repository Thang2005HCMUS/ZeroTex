package main

import (
	"os"

	"zerotex/internal/cli"
)
//// ddddd
func main() {
	os.Exit(cli.Run(os.Args[1:]))
}
