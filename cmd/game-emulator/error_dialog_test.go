//go:build unix

package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// Windows では /dev/null（NUL）を同じファイルと見分けられないので確かめない（画面に出すのは macOS だけ）。
func TestNeedsErrorDialog(t *testing.T) {
	t.Parallel()

	null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatalf("failed to open null device: %v", err)
	}
	t.Cleanup(func() { _ = null.Close() })
	file, err := os.Create(filepath.Join(t.TempDir(), "stderr.log"))
	if err != nil {
		t.Fatalf("failed to create file: %v", err)
	}
	t.Cleanup(func() { _ = file.Close() })

	const appExe = "/Applications/game-emulator.app/Contents/MacOS/game-emulator"
	tests := []struct {
		name   string
		goos   string
		exe    string
		stderr io.Writer
		want   bool
	}{
		{name: "when macOS app is opened from Finder, show dialog", goos: "darwin", exe: appExe, stderr: null, want: true},
		{name: "when stderr of macOS app is file, do not show dialog", goos: "darwin", exe: appExe, stderr: file},
		{name: "when stderr of macOS app is not file, do not show dialog", goos: "darwin", exe: appExe, stderr: &bytes.Buffer{}},
		{name: "when macOS binary is not in app, do not show dialog", goos: "darwin", exe: "/usr/local/bin/game-emulator", stderr: null},
		{name: "when not macOS, do not show dialog", goos: "linux", exe: appExe, stderr: null},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := needsErrorDialog(tt.goos, tt.exe, tt.stderr); got != tt.want {
				t.Errorf("wrong result\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}
