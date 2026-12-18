package main

import (
	"os"

	"zerotex/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:]))
}
