package desktop

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// ShowErrorIfHidden は、エラーを標準エラー stderr に出しても人に見えないときだけ、macOS の警告の画面に title と message を出し、
// 人が閉じるまで待つ。見えないのは、macOS のアプリ（.app）を Finder などから開いたとき（errorHidden）。ほかでは何もしない。
// ウィンドウを開けなかったときにも出せるよう、ebiten を使わず、macOS に付いてくる osascript に頼む。
func ShowErrorIfHidden(stderr io.Writer, title, message string) error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("failed to get executable path for error dialog: %w", err)
	}
	if !errorHidden(runtime.GOOS, exe, stderr) {
		return nil
	}
	cmd := exec.Command("/usr/bin/osascript", showErrorArgs(title, message)...) //nolint:gosec // 文言は引数で渡し、スクリプトやシェルの文として解釈させない
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("failed to show error dialog; osascript: %s: %w", out, err)
	}
	return nil
}

// errorHidden は、標準エラーに出したエラーが人に見えないかを返す。
// macOS のアプリ（.app の中の実行ファイル）を Finder などから開いたときだけ true。そのとき標準エラーは /dev/null につながっている。
// ターミナルやスクリプトから動かしたときは false（警告の画面を出すと、閉じるまで止まってしまうため）。
func errorHidden(goos, exe string, stderr io.Writer) bool {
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

// showErrorArgs は osascript の引数を返す。文言はスクリプトに埋め込まず、run の引数で渡す（" などがあっても壊れないように）。
func showErrorArgs(title, message string) []string {
	return []string{
		"-e", "on run argv",
		"-e", "activate", // ほかのウィンドウの後ろに隠れないよう、前に出す
		"-e", "display alert (item 1 of argv) message (item 2 of argv) as critical",
		"-e", "end run",
		title, message,
	}
}
