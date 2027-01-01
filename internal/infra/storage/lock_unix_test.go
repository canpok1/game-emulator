//go:build !windows

package storage

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
)

// Windows では、ロックしているファイルを人が消せないので確かめない。
func TestFileLockUnlockKeepsRecreatedFile(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "game.sav")
	first, err := (OS{}).LockFile(path)
	if err != nil {
		t.Fatalf("failed to lock: %v", err)
	}
	if err := os.Remove(path + lockExt); err != nil {
		t.Fatalf("failed to remove lock file: %v", err)
	}
	second, err := (OS{}).LockFile(path)
	if err != nil {
		t.Fatalf("failed to lock after lock file was removed: %v", err)
	}
	t.Cleanup(func() { _ = second.Unlock() })
	if err := first.Unlock(); err != nil {
		t.Fatalf("failed to unlock: %v", err)
	}
	if _, err := (OS{}).LockFile(path); !errors.Is(err, emulator.ErrFileLocked) {
		t.Errorf("wrong error\nwant:%v\ngot :%v", emulator.ErrFileLocked, err)
	}
}

func TestOSLockFileReadOnlyLeftover(t *testing.T) {
	t.Parallel()

	// ほかのユーザーが作って残したファイルの代わりに、書けないファイルを置く（root で動かすと書けてしまうが、失敗はしない）
	path := filepath.Join(t.TempDir(), "game.sav")
	if err := os.WriteFile(path+lockExt, nil, 0o444); err != nil {
		t.Fatalf("failed to prepare lock file: %v", err)
	}
	lock, err := (OS{}).LockFile(path)
	if err != nil {
		t.Fatalf("failed to lock: %v", err)
	}
	if err := lock.Unlock(); err != nil {
		t.Errorf("failed to unlock: %v", err)
	}
}
