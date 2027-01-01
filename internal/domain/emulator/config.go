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
	RecentROMs []string `json:"recent_roms,omitempty"`
	// ROMDir は ROM を置いているフォルダ。ROM を選ぶ画面に一覧を出す。空なら決めていない。
	ROMDir string `json:"rom_dir,omitempty"`
	// WindowScale はウィンドウの大きさを、ハードの画面の何倍にするか（1〜MaxWindowScale）。0 なら決めていない（DefaultWindowScale）。
	WindowScale int `json:"window_scale,omitempty"`
	// Fullscreen はフルスクリーンで表示するか。
	Fullscreen bool `json:"fullscreen,omitempty"`
	// ShowFPS は FPS（1 秒あたりの描画回数）を出すか。
	ShowFPS bool `json:"show_fps,omitempty"`
	// InfoPanel は画面の下に情報パネルを出すか。
	InfoPanel bool `json:"info_panel,omitempty"`
	// AlwaysRecord は常時録画をするか。
	AlwaysRecord bool `json:"always_record,omitempty"`
	// AlwaysRecordMinutes は常時録画の 1 つの区切りの長さ（分）。0 なら決めていない（DefaultAlwaysRecordMinutes）。
	AlwaysRecordMinutes int `json:"always_record_minutes,omitempty"`
	// AlwaysRecordKeep は常時録画で残す区切りの数。0 なら決めていない（DefaultAlwaysRecordKeep）。
	AlwaysRecordKeep int `json:"always_record_keep,omitempty"`
	// KeyBindings はキーボードの割り当て。論理ボタンの名前（A・START など）ごとの、キーの名前のリスト。
	// 書いていない論理ボタンは既定の割り当てを使う（bindings.go の resolveBindings）。
	KeyBindings map[string][]string `json:"key_bindings,omitempty"`
	// GamepadBindings はゲームパッドの割り当て。論理ボタンの名前ごとの、ゲームパッドのボタンの名前のリスト。
	GamepadBindings map[string][]string `json:"gamepad_bindings,omitempty"`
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

// UpdateConfig は configPath の設定を読み、update で書き換えて保存する。
// 設定が壊れていて読めないときは上書きせずにエラーを返す（手で直せば、ほかの設定も残る）。
// 設定が読み書きできなくても遊べるように、呼ぶ側はエラーをログに出して続けてよい。
func UpdateConfig(st Storage, configPath string, update func(c *Config)) error {
	c, err := LoadConfig(st, configPath)
	if err != nil {
		return fmt.Errorf("failed to update config, config is not overwritten: %w", err)
	}
	update(c)
	if err := SaveConfig(st, configPath, c); err != nil {
		return fmt.Errorf("failed to update config: %w", err)
	}
	return nil
}
