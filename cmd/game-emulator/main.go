// Command game-emulator はゲーム機のエミュレータ。
//
//	game-emulator [-version]        ウィンドウを開く
//	game-emulator headless [フラグ] <ROM>  画面を出さずに動かす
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

// helloMessage は骨組みの段階で、ウィンドウに出す文言。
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
		return parseErrorCode(err)
	}
	if fs.NArg() > 0 {
		return exitCode(logger, fmt.Errorf("failed to parse args, unknown subcommand; arg: %q", fs.Arg(0)))
	}
	if *showVersion {
		if _, err := fmt.Fprintln(stdout, version); err != nil {
			return exitCode(logger, fmt.Errorf("failed to write version: %w", err))
		}
		return 0
	}

	if err := runWindow(); err != nil {
		return exitCode(logger, err)
	}
	return 0
}

// errParseFlags はフラグの解析に失敗したことを表す。flag パッケージがエラーと使い方を出しているので、ログには出さない。
var errParseFlags = errors.New("failed to parse flags")

// exitCode はエラーをログに出して終了コードを返す。
func exitCode(logger *slog.Logger, err error) int {
	if errors.Is(err, errParseFlags) {
		return parseErrorCode(err)
	}
	if errors.Is(err, errHeadlessArgs) {
		// 引数の誤りは flag パッケージに合わせて 2
		logger.Error("failed to run", slog.Any("error", err))
		return 2
	}
	logger.Error("failed to run", slog.Any("error", err))
	return 1
}

// parseErrorCode はフラグの解析のエラーの終了コードを返す。-h で使い方を出したときは成功、それ以外は flag パッケージに合わせて 2。
func parseErrorCode(err error) int {
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	return 2
}
