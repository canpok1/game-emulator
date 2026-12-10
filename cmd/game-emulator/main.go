// Command game-emulator はゲーム機のエミュレータ。
//
//	game-emulator [-version]        ウィンドウを開く
//	game-emulator headless [フラグ]  画面を出さずに動かす
//
// cmd/game-emulator は組み立てだけを受け持つ（docs/development/architecture.md）。
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
)

// version はリリースのときに GoReleaser が -ldflags "-X main.version=..." で埋め込む。
var version = "dev"

// helloMessage は骨組みの段階で、ウィンドウと headless の両方に出す文言。
const helloMessage = "Hello, World!"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run は引数を見てウィンドウか headless に振り分け、終了コードを返す。
// main から切り出しているのは、テスト（main_test.go）から通しで動かすため。
func run(args []string, stdout, stderr io.Writer) int {
	logger := slog.New(slog.NewTextHandler(stderr, nil))

	if len(args) > 0 && args[0] == "headless" {
		if err := runHeadless(args[1:], stdout, stderr); err != nil {
			return exitCode(logger, err)
		}
		return 0
	}

	fs := flag.NewFlagSet("game-emulator", flag.ContinueOnError)
	fs.SetOutput(stderr)
	showVersion := fs.Bool("version", false, "版を表示して終わる")
	if err := fs.Parse(args); err != nil {
		return exitCode(logger, fmt.Errorf("failed to parse flags: %w", err))
	}
	if *showVersion {
		if _, err := fmt.Fprintln(stdout, version); err != nil {
			return exitCode(logger, fmt.Errorf("failed to write version: %w", err))
		}
		return 0
	}
	if fs.NArg() > 0 {
		return exitCode(logger, fmt.Errorf("failed to parse args, unknown subcommand; arg: %q", fs.Arg(0)))
	}

	if err := runWindow(); err != nil {
		return exitCode(logger, err)
	}
	return 0
}

// exitCode はエラーをログに出して終了コードを返す。-h で使い方を出したときは成功とする。
func exitCode(logger *slog.Logger, err error) int {
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	logger.Error("failed to run", slog.Any("error", err))
	return 1
}
