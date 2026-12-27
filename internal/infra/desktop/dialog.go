package desktop

import (
	"fmt"
	"os/exec"
)

// ShowError は macOS の警告の画面に title と message を出し、人が閉じるまで待つ。macOS だけで使える。
// ウィンドウを開けなかったときにも出せるよう、ebiten を使わず、macOS に付いてくる osascript に頼む。
func ShowError(title, message string) error {
	cmd := exec.Command("/usr/bin/osascript", showErrorArgs(title, message)...) //nolint:gosec // 文言は引数で渡し、スクリプトやシェルの文として解釈させない
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("failed to show error dialog; osascript: %s: %w", out, err)
	}
	return nil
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
