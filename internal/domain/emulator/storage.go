package emulator

import "errors"

// Storage はファイルの読み書き（ポート）。インフラ層が実装する（internal/infra/storage）。テストではメモリの偽物を使う。
// ROM・設定・ステート・自動操作スクリプトを読むのと、設定を書くのと、常時録画の古い動画を消すのと、.sav をロックするのに使う。電池付き RAM・ステートの書き込みも、作るときにこれを通す
// （headless が書く PNG とステートは、いまは internal/infra/headless が直接書いている）。
type Storage interface {
	// ReadFile はファイルの中身を返す。ファイルが無いときのエラーは fs.ErrNotExist を包む。
	ReadFile(path string) ([]byte, error)
	// WriteFile はファイルを data で置き換える。途中で失敗しても前の中身が壊れないように書く。親のフォルダが無ければ作る。
	WriteFile(path string, data []byte) error
	// ReadDir はフォルダの中身を名前の順に返す。
	ReadDir(dir string) ([]DirEntry, error)
	// IsDir は path がフォルダかを返す。無いときのエラーは fs.ErrNotExist を包む。
	IsDir(path string) (bool, error)
	// Remove はファイルを消す。無いときのエラーは fs.ErrNotExist を包む。常時録画の古い動画を消すのに使う。
	Remove(path string) error
	// MkdirAll はフォルダを、無ければ親のフォルダも含めて作る。あれば何もしない。常時録画のフォルダを作るのに使う。
	MkdirAll(dir string) error
	// LockFile は、ほかの game-emulator が同じ path を使わないようにロックする。電池付き RAM の .sav に使う。path のファイルは無くてもよい。
	// もうロックされていれば ErrFileLocked を包んだエラーを返す（同じプロセスがロックしているときも）。
	// ロックは FileLock.Unlock で外す。外さずにプロセスが終わっても（異常終了でも）、OS が外す。
	LockFile(path string) (FileLock, error)
}

// ErrFileLocked は、ほかの game-emulator がファイルをロックしているときのエラー。
var ErrFileLocked = errors.New("file is used by another game-emulator")

// FileLock は Storage.LockFile でかけたロック。
type FileLock interface {
	// Holds は、path をこのロックが守っているかを返す。同じファイルを別の書き方のパス（シンボリックリンクなど）で指していても true。
	Holds(path string) bool
	// Unlock はロックを外す。1 度だけ呼ぶ。
	Unlock() error
}

// DirEntry はフォルダの中のファイル 1 つ。
type DirEntry struct {
	// Name はファイル名（フォルダのパスを含まない）。
	Name string
	// IsDir はフォルダかどうか。
	IsDir bool
}
