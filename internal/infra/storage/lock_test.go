package storage

import (
	"bufio"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
)

// lockHelperEnv は、テストのバイナリを「ファイルをロックして待つだけのプロセス」として動かすときに、ロックするパスを渡す環境変数。
const lockHelperEnv = "GAME_EMULATOR_TEST_LOCK_PATH"

// TestMain は lockHelperEnv があれば、そのパスをロックして "locked" と出し、標準入力が閉じるか殺されるまで待つ。
func TestMain(m *testing.M) {
	path := os.Getenv(lockHelperEnv)
	if path == "" {
		os.Exit(m.Run())
	}
	if _, err := (OS{}).LockFile(path); err != nil {
		_, _ = io.WriteString(os.Stdout, err.Error()+"\n")
		os.Exit(1)
	}
	_, _ = io.WriteString(os.Stdout, "locked\n")
	_, _ = io.Copy(io.Discard, os.Stdin)
}

// startLocker は path をロックしたままの別のプロセスを動かす。返す関数で、後片付けをさせずに終わらせる（異常終了と同じ）。
func startLocker(t *testing.T, path string) (kill func()) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("failed to get test binary: %v", err)
	}
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), lockHelperEnv+"="+path)
	if _, err := cmd.StdinPipe(); err != nil {
		t.Fatalf("failed to make stdin: %v", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("failed to make stdout: %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("failed to start locker: %v", err)
	}
	kill = func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}
	t.Cleanup(kill)
	if line, err := bufio.NewReader(stdout).ReadString('\n'); line != "locked\n" {
		t.Fatalf("wrong output of locker\nwant:%q\ngot :%q (%v)", "locked\n", line, err)
	}
	return kill
}

func TestOSLockFileBetweenProcesses(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "game.sav")
	kill := startLocker(t, path)
	if _, err := (OS{}).LockFile(path); !errors.Is(err, emulator.ErrFileLocked) {
		t.Fatalf("wrong error while another process locks\nwant:%v\ngot :%v", emulator.ErrFileLocked, err)
	}
	kill()
	lock, err := (OS{}).LockFile(path)
	if err != nil {
		t.Fatalf("failed to lock after another process was killed: %v", err)
	}
	if err := lock.Unlock(); err != nil {
		t.Errorf("failed to unlock: %v", err)
	}
}

func TestOSLockFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "game.sav")
	for range 2 { // 外したあと、もう一度ロックできる
		lock, err := (OS{}).LockFile(path)
		if err != nil {
			t.Fatalf("failed to lock: %v", err)
		}
		// .sav を置き換えても、ロックはかかったまま
		if err := (OS{}).WriteFile(path, []byte("save")); err != nil {
			t.Fatalf("failed to write file: %v", err)
		}
		if _, err := (OS{}).LockFile(path); !errors.Is(err, emulator.ErrFileLocked) {
			t.Errorf("wrong error of second lock\nwant:%v\ngot :%v", emulator.ErrFileLocked, err)
		}
		if err := lock.Unlock(); err != nil {
			t.Fatalf("failed to unlock: %v", err)
		}
		if _, err := os.Stat(path + lockExt); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("wrong lock file after unlock\nwant:%v\ngot :%v", os.ErrNotExist, err)
		}
	}
}

func TestOSLockFileMissingDir(t *testing.T) {
	t.Parallel()

	_, err := (OS{}).LockFile(filepath.Join(t.TempDir(), "missing", "game.sav"))
	if err == nil || errors.Is(err, emulator.ErrFileLocked) {
		t.Errorf("wrong error\nwant:error other than %v\ngot :%v", emulator.ErrFileLocked, err)
	}
}

func TestFileLockHolds(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	real := filepath.Join(dir, "real")
	if err := os.Mkdir(real, 0o755); err != nil {
		t.Fatalf("failed to make dir: %v", err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("symlink is not available: %v", err)
	}
	lock, err := (OS{}).LockFile(filepath.Join(real, "game.sav"))
	if err != nil {
		t.Fatalf("failed to lock: %v", err)
	}
	t.Cleanup(func() { _ = lock.Unlock() })

	tests := []struct {
		name string
		path string
		want bool
	}{
		{name: "when path is same, hold it", path: filepath.Join(real, "game.sav"), want: true},
		{name: "when path goes through symlink, hold it", path: filepath.Join(link, "game.sav"), want: true},
		{name: "when path is another file, do not hold it", path: filepath.Join(real, "other.sav"), want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := lock.Holds(tt.path); got != tt.want {
				t.Errorf("wrong result\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}
