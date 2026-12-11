package emulator

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
)

// MaxRecentROMs は最近使った ROM として覚えておく数。
const MaxRecentROMs = 10

// Config は起動をまたいで覚えておく設定（config.json）。OS の設定フォルダに置く。
// 知らないキーは読むときに捨て、保存し直すと消える（新しい版で足したキーは、古い版で保存すると消える）。
type Config struct {
	// RecentROMs は最近使った ROM の絶対パス。新しい順。
	RecentROMs []string `json:"recent_roms"`
	// ROMDir は ROM を置いているフォルダ。ROM を選ぶ画面に一覧を出す。空なら決めていない。
	ROMDir string `json:"rom_dir,omitempty"`
}

// LoadConfig は path の設定を読む。ファイルが無ければ空の設定を返す。
// 壊れていて読めないときは、空の設定とエラーを返す（設定が読めなくても遊べるように、呼ぶ側はエラーをログに出して続けてよい）。
func LoadConfig(st Storage, path string) (*Config, error) {
	data, err := st.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return &Config{}, nil
	}
	if err != nil {
		return &Config{}, fmt.Errorf("failed to read config; path: %v: %w", path, err)
	}
	c := &Config{}
	if err := json.Unmarshal(data, c); err != nil {
		return &Config{}, fmt.Errorf("failed to decode config; path: %v: %w", path, err)
	}
	return c, nil
}

// SaveConfig は c を path に書く。人が読めるように字下げした JSON にする。
func SaveConfig(st Storage, path string, c *Config) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to encode config: %w", err)
	}
	if err := st.WriteFile(path, append(data, '\n')); err != nil {
		return fmt.Errorf("failed to write config; path: %v: %w", path, err)
	}
	return nil
}

// AddRecentROM は最近使った ROM の先頭に path を足す。すでにあれば先頭へ移す。MaxRecentROMs を超えたら古いものを消す。
func (c *Config) AddRecentROM(path string) {
	recent := []string{path}
	for _, p := range c.RecentROMs {
		if p != path {
			recent = append(recent, p)
		}
	}
	if len(recent) > MaxRecentROMs {
		recent = recent[:MaxRecentROMs]
	}
	c.RecentROMs = slices.Clip(recent)
}

// RememberROM は configPath の設定を読み、最近使った ROM の先頭に romPath（絶対パス）を足して保存する。
// 設定が壊れていて読めないときは上書きせずにエラーを返す（手で直せば、ほかの設定も残る）。
// 設定が読み書きできなくても遊べるように、呼ぶ側はエラーをログに出して続けてよい。
func RememberROM(st Storage, configPath, romPath string) error {
	c, err := LoadConfig(st, configPath)
	if err != nil {
		return fmt.Errorf("failed to remember ROM, config is not overwritten: %w", err)
	}
	c.AddRecentROM(romPath)
	if err := SaveConfig(st, configPath, c); err != nil {
		return fmt.Errorf("failed to remember ROM: %w", err)
	}
	return nil
}
