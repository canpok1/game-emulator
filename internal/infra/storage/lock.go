package storage

import (
	"fmt"
	"os"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
)

// lockExt は LockFile が作るロック用のファイル（path のとなりの、中身の無いファイル）の拡張子。
// path そのものをロックしないのは、WriteFile が別のファイルに置き換えるので、ロックが前のファイルに残ってしまうため。
const lockExt = ".lock"

// fileLock は開いているあいだロックがかかるファイル。開き方と外し方は OS ごとに違う（lock_unix.go・lock_windows.go）。
type fileLock struct {
	f        *os.File
	lockPath string // ロック用のファイル（.lock）のパス
}

var _ emulator.FileLock = (*fileLock)(nil)

// LockFile は path のとなりにロック用のファイル（path に .lock を付けた名前）を作り、OS の機能でロックする。Unlock で消す。
// 異常終了でファイルが残っても（Windows では残らない）、ロックは OS が外しているので、次の LockFile はそのファイルを使ってロックできる。
func (OS) LockFile(path string) (emulator.FileLock, error) {
	lockPath := path + lockExt
	f, err := openLocked(lockPath)
	if err != nil {
		return nil, fmt.Errorf("failed to lock file; path: %v: %w", path, err)
	}
	return &fileLock{f: f, lockPath: lockPath}, nil
}

// Holds は path のロック用のファイルが、このロックのファイルと同じかを返す。
func (l *fileLock) Holds(path string) bool {
	return isSameFile(l.f, path+lockExt)
}

// isSameFile は path にあるファイルが f と同じかを返す。確かめられなければ false。
func isSameFile(f *os.File, path string) bool {
	opened, err := f.Stat()
	if err != nil {
		return false
	}
	current, err := os.Stat(path)
	if err != nil {
		return false
	}
	return os.SameFile(opened, current)
}
