package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/mad01/box/internal/cli"
)

func main() {
	if err := cli.Execute(); err != nil {
		if errors.Is(err, cli.ErrCanceled) {
			os.Exit(cli.ExitCanceled)
		}
		fmt.Fprintln(os.Stderr, "box:", err)
		if errors.Is(err, cli.ErrUsage) {
			os.Exit(2)
		}
		os.Exit(1)
	}
}
