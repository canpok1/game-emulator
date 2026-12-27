package main

import (
	"io"
	"log/slog"
	"os"
	"runtime"
	"strings"

	"github.com/canpok1/game-emulator/internal/infra/desktop"
)

// showWindowError は、ウィンドウ版がエラーで終わる理由を、必要なら画面に出す（needsErrorDialog）。人が閉じるまで戻らない。
func showWindowError(logger *slog.Logger, stderr io.Writer, err error) {
	exe, exeErr := os.Executable()
	if exeErr != nil {
		logger.Warn("failed to get executable path, error dialog is not shown", slog.Any("error", exeErr))
		return
	}
	if !needsErrorDialog(runtime.GOOS, exe, stderr) {
		return
	}
	if err := desktop.ShowError("game-emulator はエラーで終了しました", err.Error()); err != nil {
		logger.Warn("failed to show error dialog", slog.Any("error", err))
	}
}

// needsErrorDialog は、エラーを標準エラーに出しても人に見えないので、画面に出すべきかを返す。
// macOS のアプリ（.app の中の実行ファイル）を Finder などから開いたときだけ true。そのとき標準エラーは /dev/null につながっている。
// ターミナルやスクリプトから動かしたときは、これまでどおり標準エラーだけに出す（画面に出すと、閉じるまで止まってしまうため）。
func needsErrorDialog(goos, exe string, stderr io.Writer) bool {
	if goos != "darwin" || !strings.Contains(exe, ".app/Contents/MacOS/") {
		return false
	}
	f, ok := stderr.(*os.File)
	return ok && isDevNull(f)
}

// isDevNull は f が捨てる先（/dev/null）につながっているかを返す。調べられなければ false。
func isDevNull(f *os.File) bool {
	got, err := f.Stat()
	if err != nil {
		return false
	}
	null, err := os.Stat(os.DevNull)
	return err == nil && os.SameFile(got, null)
}
