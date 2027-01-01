package storage

import (
	"errors"
	"fmt"
	"os"
	"syscall"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
)

const (
	// fileFlagDeleteOnClose は閉じたとき（プロセスが終わったときも）にファイルを消す、CreateFile の FILE_FLAG_DELETE_ON_CLOSE。
	fileFlagDeleteOnClose = 0x04000000
	// errorSharingViolation はほかのプロセスが共有を許さずに開いているときの ERROR_SHARING_VIOLATION。
	errorSharingViolation = syscall.Errno(32)
)

// openLocked は path のファイルを（無ければ作って）、ほかから開けないように（共有モード 0 で）開く。
// もう開かれていれば emulator.ErrFileLocked を返す。
func openLocked(path string) (*os.File, error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, fmt.Errorf("failed to convert lock file path: %w", err)
	}
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil,
		syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL|fileFlagDeleteOnClose, 0)
	if errors.Is(err, errorSharingViolation) {
		return nil, fmt.Errorf("failed to lock, lock file is opened: %w", emulator.ErrFileLocked)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to open lock file: %w", err)
	}
	return os.NewFile(uintptr(h), path), nil
}

// Unlock はロック用のファイルを閉じる。閉じるとロックが外れ、ファイルも消える（fileFlagDeleteOnClose）。
func (l *fileLock) Unlock() error {
	if err := l.f.Close(); err != nil {
		return fmt.Errorf("failed to unlock file; path: %v: %w", l.path, err)
	}
	return nil
}
