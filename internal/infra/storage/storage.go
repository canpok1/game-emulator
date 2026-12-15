// Package storage は OS のファイルを読み書きする（emulator.Storage の実装、docs/development/architecture.md）。
package storage

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
)

// appDirName は OS の設定フォルダの下に作る、このアプリのフォルダの名前。
const appDirName = "game-emulator"

// configFileName は設定のファイル名。
const configFileName = "config.json"

// alwaysRecordDirName は常時録画の動画を置く、キャッシュフォルダの中のフォルダの名前。
const alwaysRecordDirName = "always-record"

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

// newFileMode は WriteFile で新しく作るファイルのパーミッション。
const newFileMode = 0o644

// WriteFile は同じフォルダの一時ファイルに書いてディスクへ書き出し（Sync）、名前を変えて置き換える。
// 途中で失敗しても、書き込みの直後に電源が落ちても、前の中身か新しい中身のどちらかが残る。
// パーミッションは、置き換えるファイルがあればそれに合わせ、無ければ newFileMode にする。
func (OS) WriteFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	mode := os.FileMode(newFileMode)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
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
	if err := f.Chmod(mode); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return fmt.Errorf("failed to chmod temp file; path: %v: %w", tmp, err)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return fmt.Errorf("failed to sync temp file; path: %v: %w", tmp, err)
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

// IsDir は path がフォルダかを返す。
func (OS) IsDir(path string) (bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		return false, fmt.Errorf("failed to stat; path: %v: %w", path, err)
	}
	return info.IsDir(), nil
}

// Remove はファイルを消す。
func (OS) Remove(path string) error {
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("failed to remove file; path: %v: %w", path, err)
	}
	return nil
}

// MkdirAll はフォルダを、無ければ親のフォルダも含めて作る。
func (OS) MkdirAll(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("failed to make dir; dir: %v: %w", dir, err)
	}
	return nil
}

// AlwaysRecordDir は常時録画の動画を置くフォルダを返す（OS のキャッシュフォルダ/game-emulator/always-record）。
// OS のキャッシュフォルダは os.UserCacheDir（Linux は $XDG_CACHE_HOME か ~/.cache、macOS は ~/Library/Caches、
// Windows は %LocalAppData%）。
func AlwaysRecordDir() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("failed to get cache dir: %w", err)
	}
	return filepath.Join(dir, appDirName, alwaysRecordDirName), nil
}

// ConfigPath は設定のファイルのパスを返す（OS の設定フォルダ/game-emulator/config.json）。
// OS の設定フォルダは os.UserConfigDir（Linux は $XDG_CONFIG_HOME か ~/.config、macOS は ~/Library/Application Support、
// Windows は %AppData%）。
func ConfigPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("failed to get config dir: %w", err)
	}
	return filepath.Join(dir, appDirName, configFileName), nil
}
