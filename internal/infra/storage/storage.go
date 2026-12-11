// Package storage は OS のファイルを読み書きする（emulator.Storage の実装、docs/development/architecture.md）。
package storage

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
)

// appDirName は OS の設定フォルダの下に作る、このアプリのフォルダの名前。
const appDirName = "game-emulator"

// configFileName は設定のファイル名。
const configFileName = "config.json"

// errNoConfigDir は OS の設定フォルダが分からないときのエラー。
var errNoConfigDir = errors.New("config dir is unknown")

// OS は OS のファイルを読み書きする。
type OS struct{}

var _ emulator.Storage = OS{}

// ReadFile はファイルの中身を返す。
func (OS) ReadFile(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read file; path: %v: %w", path, err)
	}
	return data, nil
}

// WriteFile は同じフォルダの一時ファイルに書いてから名前を変えて置き換える。途中で失敗しても前の中身は残る。
func (OS) WriteFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("failed to make dir; dir: %v: %w", dir, err)
	}
	f, err := os.CreateTemp(dir, filepath.Base(path)+".*.tmp")
	if err != nil {
		return fmt.Errorf("failed to create temp file; dir: %v: %w", dir, err)
	}
	tmp := f.Name()
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return fmt.Errorf("failed to write temp file; path: %v: %w", tmp, err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("failed to close temp file; path: %v: %w", tmp, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("failed to rename temp file; from: %v, to: %v: %w", tmp, path, err)
	}
	return nil
}

// ReadDir はフォルダの中身を名前の順に返す。
func (OS) ReadDir(dir string) ([]emulator.DirEntry, error) {
	des, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("failed to read dir; dir: %v: %w", dir, err)
	}
	entries := make([]emulator.DirEntry, 0, len(des))
	for _, de := range des {
		entries = append(entries, emulator.DirEntry{Name: de.Name(), IsDir: de.IsDir()})
	}
	return entries, nil
}

// ConfigPath は設定のファイルのパスを返す（OS の設定フォルダ/game-emulator/config.json）。
// OS の設定フォルダは os.UserConfigDir（Linux は $XDG_CONFIG_HOME か ~/.config、macOS は ~/Library/Application Support、
// Windows は %AppData%）。
func ConfigPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("failed to get config path: %w: %w", errNoConfigDir, err)
	}
	return filepath.Join(dir, appDirName, configFileName), nil
}
