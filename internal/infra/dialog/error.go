// Package dialog は OS 標準の画面（ファイルを選ぶ・エラーを知らせる）を出す（docs/development/architecture.md）。
// OS ごとの違いは zenity（github.com/ncruces/zenity）に任せる。cgo は使わない。
package dialog

import (
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"

	hd "github.com/hajimehoshi/dialog"
	"github.com/ncruces/zenity"
)

// ShowErrorIfHidden は、エラーを標準エラー stderr に出しても人に見えないときだけ、macOS の警告の画面に title と message を出し、
// 人が閉じるまで待つ。見えないのは、macOS のアプリ（.app）を Finder などから開いたとき（errorHidden）。ほかでは何もしない。
// ウィンドウを開けなかったときにも出せるよう、ebiten には頼らない。
func ShowErrorIfHidden(stderr io.Writer, title, message string) error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("failed to get executable path for error dialog: %w", err)
	}
	if !errorHidden(runtime.GOOS, exe, stderr) {
		return nil
	}
	if spike() {
		hd.Message("%s", title+"\n"+message).Title(title).Error()
		return nil
	}
	if err := zenity.Error(message, zenity.Title(title)); err != nil && !errors.Is(err, zenity.ErrCanceled) {
		return fmt.Errorf("failed to show error dialog: %w", err)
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
