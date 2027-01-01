//go:build !windows

package storage

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
)

// openTries は、ロックしたファイルが path のファイルと違ったときに、開き直す回数の上限。同じファイルでも違うと答える
// ファイルシステムで、いつまでも繰り返さないようにする。
const openTries = 10

// errLockFileReplaced は、何度開き直しても、ロックしたファイルが path のファイルと違うときのエラー。
var errLockFileReplaced = errors.New("lock file is replaced repeatedly")

// openLocked は path のファイルを（無ければ作って）開き、flock でロックする。ロックされていれば emulator.ErrFileLocked を返す。
func openLocked(path string) (*os.File, error) {
	for range openTries {
		// NFS では、書けるように開かないと排他ロックがかからない。ほかのユーザーが作ったファイルは書けないので、読むだけで開く
		f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, newFileMode)
		if errors.Is(err, fs.ErrPermission) {
			f, err = os.Open(path)
		}
		if err != nil {
			return nil, fmt.Errorf("failed to open lock file: %w", err)
		}
		if err := flock(f); err != nil {
			_ = f.Close()
			if errors.Is(err, syscall.EWOULDBLOCK) {
				return nil, fmt.Errorf("failed to lock, lock file is locked: %w", emulator.ErrFileLocked)
			}
			return nil, fmt.Errorf("failed to lock: %w", err)
		}
		// 開いてからロックするまでのあいだに、前にロックしていた側が Unlock でファイルを消していたら、消えたファイルをロックしても
		// 意味が無いので、作り直す
		if isSameFile(f, path) {
			return f, nil
		}
		_ = f.Close()
	}
	return nil, fmt.Errorf("failed to lock; path: %v: %w", path, errLockFileReplaced)
}

// flock は f を待たずにロックする。シグナルで途切れたらやり直す。
func flock(f *os.File) error {
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if !errors.Is(err, syscall.EINTR) {
			return err //nolint:wrapcheck // 呼び出し元の openLocked が包む
		}
	}
}

// Unlock はロック用のファイルを消してから閉じる（閉じるとロックが外れる）。先に閉じると、消すまでのあいだにほかの
// game-emulator がかけたロックのファイルを消してしまう。
func (l *fileLock) Unlock() error {
	var removeErr error
	// 人が消して、別の game-emulator が作り直したファイルは消さない
	if isSameFile(l.f, l.lockPath) {
		removeErr = os.Remove(l.lockPath)
	}
	if err := errors.Join(removeErr, l.f.Close()); err != nil {
		return fmt.Errorf("failed to unlock file; path: %v: %w", l.lockPath, err)
	}
	return nil
}
