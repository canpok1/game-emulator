package emulator

import (
	"reflect"
	"testing"
)

// 開いていないときの最初のページ（設定なし）で、「設定...」へ動かすキー。
var keysToSettings = []MenuKey{MenuKeyDown, MenuKeyEnter}

func TestAppDisplay(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		config     string
		maxScale   int // 0 なら SetMaxWindowScale を呼ばない
		keys       []MenuKey
		want       Display
		wantItems  []string
		wantConfig string // 操作したあとの設定のファイル。空なら確かめない
	}{
		{
			name:      "when no config, default scale and others off",
			want:      Display{Scale: DefaultWindowScale},
			wantItems: []string{"ウィンドウの大きさ: 2 倍", "フルスクリーン: オフ（F11 でも切り替え）", "FPS を表示: オフ", "戻る"},
		},
		{
			name:   "when config has settings, use them",
			config: `{"window_scale":3,"fullscreen":true,"show_fps":true}`,
			want:   Display{Scale: 3, Fullscreen: true, ShowFPS: true},
		},
		{
			name:   "when config scale is negative, use default",
			config: `{"window_scale":-1}`,
			want:   Display{Scale: DefaultWindowScale},
		},
		{
			name:   "when config scale is out of range, use default",
			config: `{"window_scale":9}`,
			want:   Display{Scale: DefaultWindowScale},
		},
		{
			name:     "when monitor is small, scale is limited",
			config:   `{"window_scale":4}`,
			maxScale: 2,
			want:     Display{Scale: 2},
		},
		{
			name:       "when scale is chosen, next scale is used and saved",
			keys:       []MenuKey{MenuKeyEnter},
			want:       Display{Scale: 3},
			wantConfig: "{\n  \"window_scale\": 3\n}\n",
		},
		{
			name:     "when scale is chosen at max, go back to 1",
			config:   `{"window_scale":2}`,
			maxScale: 2,
			keys:     []MenuKey{MenuKeyEnter},
			want:     Display{Scale: 1},
		},
		{
			name:       "when fullscreen and FPS are chosen, turn them on and save",
			keys:       []MenuKey{MenuKeyDown, MenuKeyEnter, MenuKeyDown, MenuKeyEnter},
			want:       Display{Scale: DefaultWindowScale, Fullscreen: true, ShowFPS: true},
			wantItems:  []string{"ウィンドウの大きさ: 2 倍", "フルスクリーン: オン（F11 でも切り替え）", "FPS を表示: オン", "戻る"},
			wantConfig: "{\n  \"window_scale\": 2,\n  \"fullscreen\": true,\n  \"show_fps\": true\n}\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			files := map[string]string{}
			if tt.config != "" {
				files[testConfigPath] = tt.config
			}
			a, st := newROMApp(t, files)
			if tt.maxScale > 0 {
				a.SetMaxWindowScale(tt.maxScale)
			}
			a.MenuView(20)
			press(a, keysToSettings...)
			press(a, tt.keys...)
			if got := a.Display(); got != tt.want {
				t.Errorf("wrong display\nwant:%+v\ngot :%+v", tt.want, got)
			}
			if tt.wantItems != nil {
				if got := a.MenuView(20).Items; !reflect.DeepEqual(got, tt.wantItems) {
					t.Errorf("wrong items\nwant:%#v\ngot :%#v", tt.wantItems, got)
				}
			}
			if tt.wantConfig != "" {
				if got := string(st.files[testConfigPath]); got != tt.wantConfig {
					t.Errorf("wrong config\nwant:%q\ngot :%q", tt.wantConfig, got)
				}
			}
		})
	}
}

func TestAppToggleFullscreen(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		toggles    int
		onSettings bool // 設定のページを開いてから切り替える
		want       bool
		wantItem   string // 設定のページを開いていれば、フルスクリーンの項目
		wantConfig string
	}{
		{
			name:       "when toggled once, turn on and save",
			toggles:    1,
			want:       true,
			wantConfig: "{\n  \"window_scale\": 2,\n  \"fullscreen\": true\n}\n",
		},
		{
			name:       "when toggled twice, turn off and save",
			toggles:    2,
			want:       false,
			wantConfig: "{\n  \"window_scale\": 2\n}\n",
		},
		{
			name:       "when toggled on settings page, item shows new value",
			toggles:    1,
			onSettings: true,
			want:       true,
			wantItem:   "フルスクリーン: オン（F11 でも切り替え）",
			wantConfig: "{\n  \"window_scale\": 2,\n  \"fullscreen\": true\n}\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a, st := newROMApp(t, nil)
			if tt.onSettings {
				a.MenuView(20)
				press(a, keysToSettings...)
			}
			for range tt.toggles {
				a.ToggleFullscreen()
			}
			if got := a.Display().Fullscreen; got != tt.want {
				t.Errorf("wrong fullscreen\nwant:%v\ngot :%v", tt.want, got)
			}
			if tt.wantItem != "" {
				if got := a.MenuView(20).Items[1]; got != tt.wantItem {
					t.Errorf("wrong item\nwant:%q\ngot :%q", tt.wantItem, got)
				}
			}
			if got := string(st.files[testConfigPath]); got != tt.wantConfig {
				t.Errorf("wrong config\nwant:%q\ngot :%q", tt.wantConfig, got)
			}
		})
	}
}
