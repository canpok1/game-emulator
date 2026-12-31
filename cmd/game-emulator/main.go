// Command game-emulator はゲーム機のエミュレータ。
//
//	game-emulator [ROM かフォルダ]         ウィンドウで動かす（無ければ ROM を選ぶ画面から）
//	game-emulator -mcp-listen-addr localhost:8765 ...  ウィンドウで動かし、AI が MCP で人と同じ操作をできるようにする
//	game-emulator headless [フラグ] <ROM>  画面を出さずに動かす
//	game-emulator -version                 版を表示する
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
	"path/filepath"
	"strings"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
	"github.com/canpok1/game-emulator/internal/domain/gb"
	"github.com/canpok1/game-emulator/internal/domain/gba"
	"github.com/canpok1/game-emulator/internal/domain/machine"
	"github.com/canpok1/game-emulator/internal/domain/nes"
	"github.com/canpok1/game-emulator/internal/infra/dialog"
	"github.com/canpok1/game-emulator/internal/infra/storage"
)

// version はリリースのときに GoReleaser が -ldflags "-X main.version=..." で埋め込む。
var version = "dev"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run は引数を見てウィンドウか headless に振り分け、終了コードを返す。
// main から切り出しているのは、テスト（main_test.go）から通しで動かすため。
func run(args []string, stdout, stderr io.Writer) int {
	logger := slog.New(slog.NewTextHandler(stderr, nil))

	if len(args) > 0 && args[0] == "headless" {
		if err := runHeadless(storage.OS{}, args[1:], stdout, stderr); err != nil {
			return exitCode(logger, err)
		}
		return 0
	}

	// fail はウィンドウで動かすときのエラーを知らせて、終了コードを返す
	fail := func(err error) int {
		showWindowError(logger, stderr, err)
		return exitCode(logger, err)
	}
	fs := flag.NewFlagSet("game-emulator", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		_, _ = fmt.Fprintln(fs.Output(), "使い方: game-emulator [フラグ] [ROM かフォルダ]\n       game-emulator headless [フラグ] <ROM>")
		fs.PrintDefaults()
	}
	showVersion := fs.Bool("version", false, "版を表示して終わる")
	var wo windowOptions
	fs.BoolVar(&wo.disableSound, "disable-sound", false, "音を鳴らさない（オーディオデバイスを開かない。オーディオデバイスが無くて起動できないときに使う）")
	fs.StringVar(&wo.mcpAddr, "mcp-listen-addr", "", "AI（Claude など）が MCP でウィンドウを操作できるように、このアドレス（localhost:8765 など。自分の PC の中だけ）で待ち受ける")
	fs.BoolVar(&wo.plugCable, "plug-link-cable", false, "起動したらすぐ通信ケーブルを差す（ROM の指定が要る。GB・GBC だけ。相手のウィンドウでも差すとつながる）")
	fs.StringVar(&wo.cableAddr, "link-cable-addr", defaultCableAddr, "通信ケーブルでつなぐときに使うアドレス（自分の PC の中だけ。つなぐ 2 つのウィンドウで同じにする。3 つ以上起動するときに、組ごとに変える）")
	sf := addSettingsFlags(fs)
	if err := fs.Parse(args); err != nil {
		if !errors.Is(err, flag.ErrHelp) {
			showWindowError(logger, stderr, err)
		}
		return parseErrorCode(err)
	}
	if *showVersion {
		if fs.NArg() > 0 {
			return fail(fmt.Errorf("failed to parse args, -version takes no args; args: %q: %w", fs.Args(), errWindowArgs))
		}
		if _, err := fmt.Fprintln(stdout, version); err != nil {
			return fail(fmt.Errorf("failed to write version: %w", err))
		}
		return 0
	}
	if fs.NArg() > 1 {
		fs.Usage()
		if strings.HasPrefix(fs.Arg(1), "-") {
			return fail(fmt.Errorf("failed to parse args, flags must come before rom or folder; args: %q: %w", fs.Args(), errWindowArgs))
		}
		return fail(fmt.Errorf("failed to parse args, want one rom or folder at most; args: %q: %w", fs.Args(), errWindowArgs))
	}
	settings, err := sf.override(fs)
	if err != nil {
		// 引数の誤りなので、ほかの引数の誤りと同じく使い方も出す
		fs.Usage()
		return fail(err)
	}
	wo.settings = settings
	if wo.mcpAddr != "" {
		if err := checkLocalAddr(wo.mcpAddr); err != nil {
			return fail(err)
		}
	}
	if err := checkLocalAddr(wo.cableAddr); err != nil {
		return fail(err)
	}

	if err := runWindow(storage.OS{}, fs.Arg(0), wo, logger); err != nil {
		return fail(err)
	}
	return 0
}

// showWindowError は、macOS のアプリとして開いていて標準エラーが見えないときに、エラーで終わる理由を画面に出す。
func showWindowError(logger *slog.Logger, stderr io.Writer, err error) {
	message := "くわしい理由:\n" + err.Error()
	if derr := dialog.ShowErrorIfHidden(stderr, "game-emulator はエラーで終了しました", message); derr != nil {
		logger.Warn("failed to show error dialog", slog.Any("error", derr))
	}
}

// errParseFlags はフラグの解析に失敗したことを表す。flag パッケージがエラーと使い方を出しているので、ログには出さない。
var errParseFlags = errors.New("failed to parse flags")

// exitCode はエラーをログに出して終了コードを返す。
func exitCode(logger *slog.Logger, err error) int {
	if errors.Is(err, errParseFlags) {
		return parseErrorCode(err)
	}
	if errors.Is(err, errHeadlessArgs) || errors.Is(err, errWindowArgs) {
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

// newCatalog は対応するハードを登録した Catalog を作る。ハードを足すときはここに 1 行足す。
func newCatalog() *emulator.Catalog {
	return emulator.NewCatalog(nes.Factory{}, gb.Factory{}, gba.Factory{})
}

// openSession は ROM のファイルを読み、ハードを判定して電源を入れた Session を作る。
func openSession(st emulator.Storage, romPath string, opts machine.Options) (*emulator.Session, error) {
	rom, err := st.ReadFile(romPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read ROM: %w", err)
	}
	m, _, err := newCatalog().Open(filepath.Base(romPath), rom, opts)
	if err != nil {
		return nil, fmt.Errorf("failed to open ROM; path: %v: %w", romPath, err)
	}
	return emulator.NewSession(m, rom), nil
}
