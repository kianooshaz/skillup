package main

import (
	"os"

	"github.com/kianooshaz/skillup/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:]))
}
