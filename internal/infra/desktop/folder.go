package desktop

import (
	"fmt"
	"os/exec"
	"runtime"
)

// FileManager は OS のファイルマネージャでフォルダを開く（emulator.FolderOpener の実装）。
// macOS は open（Finder）、Windows は explorer、そのほかは xdg-open を使う。
type FileManager struct{}

// OpenFolder は dir をファイルマネージャで開く。開いたプロセスの終わりは待たない（裏で片付ける）。
func (FileManager) OpenFolder(dir string) error {
	cmd := exec.Command(fileManagerCommand(runtime.GOOS), dir) //nolint:gosec // dir はアプリが決めたフォルダで、シェルを通さない
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to open folder; dir: %v: %w", dir, err)
	}
	// explorer は開けても終了コード 1 を返すことがあるので、結果は見ずに片付けだけする
	go func() { _ = cmd.Wait() }()
	return nil
}

// fileManagerCommand は goos でフォルダを開くコマンドを返す。
func fileManagerCommand(goos string) string {
	switch goos {
	case "darwin":
		return "open"
	case "windows":
		return "explorer"
	default:
		return "xdg-open"
	}
}
