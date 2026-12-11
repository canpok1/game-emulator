package storage

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
)

func TestOSWriteFile(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		before string // 空でなければ、先に置いておく中身
		path   string // 一時フォルダからの相対パス
	}{
		{
			name: "when file does not exist, create it with parent dirs",
			path: "a/b/config.json",
		},
		{
			name:   "when file exists, replace it",
			before: "old content that is longer",
			path:   "config.json",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			path := filepath.Join(dir, tt.path)
			if tt.before != "" {
				if err := os.WriteFile(path, []byte(tt.before), 0o600); err != nil {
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

	_, err := (OS{}).ReadFile(filepath.Join(t.TempDir(), "missing.json"))
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("wrong error\nwant:%v\ngot :%v", fs.ErrNotExist, err)
	}
}

func TestOSReadDir(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		files []string // 一時フォルダに作るファイル（/ で終わればフォルダ）
		want  []emulator.DirEntry
	}{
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
			got, err := (OS{}).ReadDir(dir)
			if err != nil {
				t.Fatalf("failed to read dir: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong entries\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}

func TestOSReadDirMissing(t *testing.T) {
	t.Parallel()

	_, err := (OS{}).ReadDir(filepath.Join(t.TempDir(), "missing"))
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("wrong error\nwant:%v\ngot :%v", fs.ErrNotExist, err)
	}
}
