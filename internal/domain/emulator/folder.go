package emulator

// FolderOpener は OS のファイルマネージャ（macOS の Finder など）でフォルダを開く（ポート）。インフラ層が実装する
// （desktop.FileManager）。常時録画の保存先を開いて、動画を別の場所へコピーしやすくするのに使う。
type FolderOpener interface {
	// OpenFolder は dir をファイルマネージャで開く。開き終わるのは待たない。
	OpenFolder(dir string) error
}
