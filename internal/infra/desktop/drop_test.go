package desktop

import (
	"io/fs"
	"reflect"
	"testing"
	"testing/fstest"
)

// absFS は fstest.MapFS のうち、abs に載せた名前のファイルを ebiten.AbsPather として開く fs.FS（ドロップされたファイルの偽物）。
type absFS struct {
	fstest.MapFS
	abs map[string]string
}

func (f absFS) Open(name string) (fs.File, error) {
	file, err := f.MapFS.Open(name)
	if err != nil {
		return nil, err //nolint:wrapcheck // テスト用の偽物なのでそのまま返す
	}
	if p, ok := f.abs[name]; ok {
		return absFile{File: file, path: p}, nil
	}
	return file, nil
}

type absFile struct {
	fs.File
	path string
}

func (f absFile) AbsPath() string { return f.path }

func TestDroppedPaths(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		dropped fs.FS
		want    []string
	}{
		{name: "when nothing is dropped, return nil", dropped: nil, want: nil},
		{
			name: "when files and dirs are dropped, return their absolute paths in name order",
			dropped: absFS{
				MapFS: fstest.MapFS{"a.nes": {}, "games/b.nes": {}},
				abs:   map[string]string{"a.nes": "/r/a.nes", "games": "/r/games"},
			},
			want: []string{"/r/a.nes", "/r/games"},
		},
		{
			name: "when absolute path is unknown, skip it",
			dropped: absFS{
				MapFS: fstest.MapFS{"a.nes": {}, "b.nes": {}},
				abs:   map[string]string{"b.nes": "/r/b.nes"},
			},
			want: []string{"/r/b.nes"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := droppedPaths(tt.dropped); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong paths\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}
