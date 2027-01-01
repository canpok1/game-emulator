package emulator

import (
	"bytes"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
)

// fakeStorage はテスト用の、メモリに置くファイル。パスは / 区切りで、/ で終わらない。
type fakeStorage struct {
	files          map[string][]byte
	readErr        error           // あれば ReadFile で返す
	readDirErr     error           // あれば ReadDir で返す
	isDirErr       error           // あれば IsDir で返す
	writeErr       error           // あれば WriteFile で返す
	removeErr      error           // あれば Remove で返す
	mkdirErr       error           // あれば MkdirAll で返す
	lockErr        error           // あれば LockFile で返す
	locked         map[string]bool // LockFile でロックしているパス
	unlockedWrites []string        // ロックせずに WriteFile で書いた .sav
	madeDirs       []string        // MkdirAll で作ったフォルダ（フォルダはファイルのパスから決まるので、覚えるだけ）
}

func newFakeStorage(files map[string]string) *fakeStorage {
	st := &fakeStorage{files: map[string][]byte{}, locked: map[string]bool{}}
	for p, s := range files {
		st.files[p] = []byte(s)
	}
	return st
}

func (st *fakeStorage) ReadFile(p string) ([]byte, error) {
	if st.readErr != nil {
		return nil, st.readErr
	}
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
	if strings.HasSuffix(p, batteryExt) && !st.locked[p] {
		st.unlockedWrites = append(st.unlockedWrites, p)
	}
	return nil
}

func (st *fakeStorage) ReadDir(dir string) ([]DirEntry, error) {
	if st.readDirErr != nil {
		return nil, st.readDirErr
	}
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
	// フォルダは持たないので、空のフォルダも無いフォルダも空の一覧を返す
	entries = append([]DirEntry{}, entries...)
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name < entries[j].Name })
	return entries, nil
}

func (st *fakeStorage) IsDir(p string) (bool, error) {
	if st.isDirErr != nil {
		return false, st.isDirErr
	}
	if _, ok := st.files[p]; ok {
		return false, nil
	}
	for f := range st.files {
		if strings.HasPrefix(f, p+"/") {
			return true, nil
		}
	}
	return false, fmt.Errorf("fake path not found; path: %v: %w", p, fs.ErrNotExist)
}

func (st *fakeStorage) Remove(p string) error {
	if st.removeErr != nil {
		return st.removeErr
	}
	if _, ok := st.files[p]; !ok {
		return fmt.Errorf("fake file not found; path: %v: %w", p, fs.ErrNotExist)
	}
	delete(st.files, p)
	return nil
}

func (st *fakeStorage) MkdirAll(dir string) error {
	if st.mkdirErr != nil {
		return st.mkdirErr
	}
	st.madeDirs = append(st.madeDirs, dir)
	return nil
}

func (st *fakeStorage) LockFile(p string) (FileLock, error) {
	if st.lockErr != nil {
		return nil, st.lockErr
	}
	if st.locked[p] {
		return nil, fmt.Errorf("fake file is locked; path: %v: %w", p, ErrFileLocked)
	}
	st.locked[p] = true
	return &fakeLock{st: st, path: p}, nil
}

// fakeLock は fakeStorage のロック。
type fakeLock struct {
	st   *fakeStorage
	path string
}

func (l *fakeLock) Holds(p string) bool { return p == l.path }

func (l *fakeLock) Unlock() error {
	delete(l.st.locked, l.path)
	return nil
}
