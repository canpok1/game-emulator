//go:build unix

package ffmpeg

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// 実行できるかをファイルの権限で見分けるので、Windows では確かめない。PATH を書き換えるので、ほかのテストと並べて動かさない。
func TestLookPath(t *testing.T) { //nolint:paralleltest // t.Setenv を使う
	const name = "ffmpeg"
	pathDir, dir1, dir2, noExecDir, emptyDir := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	for _, f := range []struct {
		dir  string
		mode os.FileMode
	}{{pathDir, 0o755}, {dir1, 0o755}, {dir2, 0o755}, {noExecDir, 0o644}} {
		if err := os.WriteFile(filepath.Join(f.dir, name), []byte("#!/bin/sh\n"), f.mode); err != nil {
			t.Fatalf("failed to write command: %v", err)
		}
	}

	tests := []struct {
		name    string
		path    string
		dirs    []string
		want    string
		wantErr error
	}{
		{name: "when command is in PATH, use it", path: pathDir, dirs: []string{dir1}, want: filepath.Join(pathDir, name)},
		{name: "when command is not in PATH, use first found in dirs", path: emptyDir, dirs: []string{emptyDir, noExecDir, dir1, dir2}, want: filepath.Join(dir1, name)},
		{name: "when command is nowhere, fail", path: emptyDir, dirs: []string{emptyDir, noExecDir}, wantErr: exec.ErrNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("PATH", tt.path)

			got, err := lookPath(name, tt.dirs)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
			if got != tt.want {
				t.Errorf("wrong path\nwant:%q\ngot :%q", tt.want, got)
			}
		})
	}
}
