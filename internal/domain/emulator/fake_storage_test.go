package emulator

import (
	"bytes"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
)

// fakeStorage はテスト用の、メモリに置くファイル。パスは / 区切り。
type fakeStorage struct {
	files    map[string][]byte
	writeErr error // あれば WriteFile で返す
}

func newFakeStorage(files map[string]string) *fakeStorage {
	st := &fakeStorage{files: map[string][]byte{}}
	for p, s := range files {
		st.files[p] = []byte(s)
	}
	return st
}

func (st *fakeStorage) ReadFile(p string) ([]byte, error) {
	data, ok := st.files[p]
	if !ok {
		return nil, fmt.Errorf("fake file not found; path: %v: %w", p, fs.ErrNotExist)
	}
	return bytes.Clone(data), nil
}

func (st *fakeStorage) WriteFile(p string, data []byte) error {
	if st.writeErr != nil {
		return st.writeErr
	}
	st.files[p] = bytes.Clone(data)
	return nil
}

func (st *fakeStorage) ReadDir(dir string) ([]DirEntry, error) {
	seen := map[string]bool{}
	var entries []DirEntry
	for p := range st.files {
		rest, ok := strings.CutPrefix(p, dir+"/")
		if !ok {
			continue
		}
		name, _, isDir := strings.Cut(rest, "/")
		if seen[name] {
			continue
		}
		seen[name] = true
		entries = append(entries, DirEntry{Name: path.Base(name), IsDir: isDir})
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("fake dir not found; dir: %v: %w", dir, fs.ErrNotExist)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name < entries[j].Name })
	return entries, nil
}
