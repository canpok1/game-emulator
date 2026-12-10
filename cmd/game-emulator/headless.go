package main

import (
	"flag"
	"fmt"
	"io"
)

// runHeadless は画面を出さずに動かす。
func runHeadless(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("game-emulator headless", flag.ContinueOnError)
	fs.SetOutput(stderr)
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("failed to parse headless flags: %w", err)
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("failed to parse headless args, unexpected arg; arg: %q", fs.Arg(0))
	}

	if _, err := fmt.Fprintln(stdout, helloMessage); err != nil {
		return fmt.Errorf("failed to write message: %w", err)
	}
	return nil
}
