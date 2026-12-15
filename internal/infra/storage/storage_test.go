package storage

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
)

func TestOSWriteFile(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		before     string      // 空でなければ、先に置いておく中身
		beforeMode os.FileMode // 先に置いておくファイルのパーミッション
		path       string      // 一時フォルダからの相対パス
		wantMode   os.FileMode
	}{
		{
			name:     "when file does not exist, create it with parent dirs",
			path:     "a/b/config.json",
			wantMode: newFileMode,
		},
		{
			name:       "when file exists, replace it",
			before:     "old content that is longer",
			beforeMode: 0o600,
			path:       "config.json",
			wantMode:   0o600,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			path := filepath.Join(dir, tt.path)
			if tt.before != "" {
				if err := os.WriteFile(path, []byte(tt.before), tt.beforeMode); err != nil {
					t.Fatalf("failed to prepare file: %v", err)
				}
			}
			if err := (OS{}).WriteFile(path, []byte("new")); err != nil {
				t.Fatalf("failed to write file: %v", err)
			}
			got, err := (OS{}).ReadFile(path)
			if err != nil {
				t.Fatalf("failed to read file: %v", err)
			}
			if string(got) != "new" {
				t.Errorf("wrong content\nwant:%q\ngot :%q", "new", got)
			}
			info, err := os.Stat(path)
			if err != nil {
				t.Fatalf("failed to stat file: %v", err)
			}
			if info.Mode().Perm() != tt.wantMode {
				t.Errorf("wrong mode\nwant:%v\ngot :%v", tt.wantMode, info.Mode().Perm())
			}
			// 一時ファイルが残っていない
			des, err := os.ReadDir(filepath.Dir(path))
			if err != nil {
				t.Fatalf("failed to read dir: %v", err)
			}
			if len(des) != 1 {
				t.Errorf("wrong files in dir\nwant:%d\ngot :%d", 1, len(des))
			}
		})
	}
}

func TestOSReadFile(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		content      string // 空でなければ、先に置いておく中身
		want         string
		wantNotExist bool
	}{
		{
			name:    "when file exists, return content",
			content: "rom",
			want:    "rom",
		},
		{
			name:         "when file does not exist, return error wrapping fs.ErrNotExist",
			wantNotExist: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "file")
			if tt.content != "" {
				if err := os.WriteFile(path, []byte(tt.content), 0o600); err != nil {
					t.Fatalf("failed to prepare file: %v", err)
				}
			}
			got, err := (OS{}).ReadFile(path)
			if errors.Is(err, fs.ErrNotExist) != tt.wantNotExist {
				t.Fatalf("wrong error\nwant not exist:%v\ngot :%v", tt.wantNotExist, err)
			}
			if string(got) != tt.want {
				t.Errorf("wrong content\nwant:%q\ngot :%q", tt.want, got)
			}
		})
	}
}

func TestOSWriteFileFails(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		path string // 一時フォルダからの相対パス。一時フォルダには file というファイルがある
	}{
		{
			name: "when parent is a file, return error and keep the file",
			path: "file/config.json",
		},
		{
			name: "when path is a dir, return error and leave no temp file",
			path: "dir",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "file"), []byte("keep"), 0o600); err != nil {
				t.Fatalf("failed to prepare file: %v", err)
			}
			if err := os.Mkdir(filepath.Join(dir, "dir"), 0o755); err != nil {
				t.Fatalf("failed to prepare dir: %v", err)
			}
			if err := (OS{}).WriteFile(filepath.Join(dir, tt.path), []byte("new")); err == nil {
				t.Fatalf("wrong error\nwant:error\ngot :<nil>")
			}
			got, err := os.ReadFile(filepath.Join(dir, "file"))
			if err != nil || string(got) != "keep" {
				t.Errorf("wrong file\nwant:%q\ngot :%q, %v", "keep", got, err)
			}
			des, err := os.ReadDir(dir)
			if err != nil {
				t.Fatalf("failed to read dir: %v", err)
			}
			if len(des) != 2 {
				t.Errorf("wrong files in dir (temp file is left)\nwant:%d\ngot :%d", 2, len(des))
			}
		})
	}
}

func TestOSReadDir(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		files        []string // 一時フォルダに作るファイル（/ で終わればフォルダ）
		dir          string   // 読むフォルダ（一時フォルダからの相対パス）
		want         []emulator.DirEntry
		wantNotExist bool
	}{
		{
			name:         "when dir does not exist, return error wrapping fs.ErrNotExist",
			dir:          "missing",
			want:         nil,
			wantNotExist: true,
		},
		{
			name:  "when dir has files and dirs, return them in name order",
			files: []string{"b.nes", "a.gb", "sub/"},
			want:  []emulator.DirEntry{{Name: "a.gb"}, {Name: "b.nes"}, {Name: "sub", IsDir: true}},
		},
		{
			name:  "when dir is empty, return no entry",
			files: nil,
			want:  []emulator.DirEntry{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			for _, f := range tt.files {
				p := filepath.Join(dir, f)
				var err error
				if f[len(f)-1] == '/' {
					err = os.Mkdir(p, 0o755)
				} else {
					err = os.WriteFile(p, nil, 0o600)
				}
				if err != nil {
					t.Fatalf("failed to prepare %v: %v", f, err)
				}
			}
			got, err := (OS{}).ReadDir(filepath.Join(dir, tt.dir))
			if errors.Is(err, fs.ErrNotExist) != tt.wantNotExist {
				t.Fatalf("wrong error\nwant not exist:%v\ngot :%v", tt.wantNotExist, err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong entries\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}

func TestOSIsDir(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.nes"), nil, 0o600); err != nil {
		t.Fatalf("failed to write file: %v", err)
	}
	tests := []struct {
		name         string
		path         string
		want         bool
		wantNotExist bool
	}{
		{name: "when path is a dir, return true", path: dir, want: true},
		{name: "when path is a file, return false", path: filepath.Join(dir, "a.nes"), want: false},
		{name: "when path does not exist, return error wrapping fs.ErrNotExist", path: filepath.Join(dir, "missing"), wantNotExist: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := OS{}.IsDir(tt.path)
			if tt.wantNotExist {
				if !errors.Is(err, fs.ErrNotExist) {
					t.Fatalf("wrong error\nwant:%v\ngot :%v", fs.ErrNotExist, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("failed to check dir: %v", err)
			}
			if got != tt.want {
				t.Errorf("wrong is dir\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

func TestOSRemove(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		exists       bool
		wantNotExist bool
	}{
		{name: "when file exists, remove it", exists: true},
		{name: "when file does not exist, return error wrapping fs.ErrNotExist", wantNotExist: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "a.mp4")
			if tt.exists {
				if err := os.WriteFile(path, nil, 0o600); err != nil {
					t.Fatalf("failed to write file: %v", err)
				}
			}
			err := OS{}.Remove(path)
			if tt.wantNotExist {
				if !errors.Is(err, fs.ErrNotExist) {
					t.Fatalf("wrong error\nwant:%v\ngot :%v", fs.ErrNotExist, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("failed to remove: %v", err)
			}
			if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("file is not removed: %v", err)
			}
		})
	}
}

func TestOSMkdirAll(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		exists bool
	}{
		{name: "when dir and parents do not exist, make them"},
		{name: "when dir exists, do nothing", exists: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir := filepath.Join(t.TempDir(), "a", "b")
			if tt.exists {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatalf("failed to make dir: %v", err)
				}
			}
			if err := (OS{}).MkdirAll(dir); err != nil {
				t.Fatalf("failed to make dir: %v", err)
			}
			if info, err := os.Stat(dir); err != nil || !info.IsDir() {
				t.Errorf("dir is not made: %v", err)
			}
		})
	}
}

// t.Setenv を使うので t.Parallel にしない。
func TestAlwaysRecordDir(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("XDG_CACHE_HOME で場所を決めるのは Linux だけ")
	}
	t.Setenv("XDG_CACHE_HOME", "/tmp/cache")
	got, err := AlwaysRecordDir()
	if err != nil {
		t.Fatalf("failed to get dir: %v", err)
	}
	if want := filepath.Join("/tmp/cache", "game-emulator", "always-record"); got != want {
		t.Errorf("wrong dir\nwant:%q\ngot :%q", want, got)
	}
}
