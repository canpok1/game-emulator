package emulator

import (
	"errors"
	"reflect"
	"testing"
)

// 開いていないときの最初のページ（設定なし）で、「設定...」へ動かすキー。
var keysToSettings = []MenuKey{MenuKeyDown, MenuKeyEnter}

func TestAppDisplay(t *testing.T) {
	t.Parallel()

	three, on, off := 3, true, false
	// 設定のページの「保存する」へ動かして選ぶキー（カーソルは「ウィンドウの大きさ」から始まり、「情報パネルを表示」の次は「ボタンの割り当て...」）
	keysSave := []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyEnter}

	tests := []struct {
		name       string
		config     string
		override   DisplayOverride
		always     bool // true なら情報パネルを設定に関わらず出す（InfoPanelAlways）
		maxScale   int  // 0 なら SetMaxWindowScale を呼ばない
		keys       []MenuKey
		want       Display
		wantItems  []string
		wantKeys   []string // 項目の右端の表記。nil なら確かめない
		wantCursor int      // 0 なら確かめない
		wantConfig string   // 操作したあとの設定のファイル。空なら設定のファイルが無いこと（書いていないこと）を確かめる
		keepConfig bool     // true なら、設定のファイルが元の config のまま（書いていない）ことを確かめる
		noConfig   bool     // true なら設定のファイルのパスを渡さない（設定のフォルダが分からない）
		writeErr   error    // あれば、設定のファイルに書けない
		wantMsg    string
		wantErr    bool // TakeError にエラーが残るか
	}{
		{
			name:      "when no config, default scale and others off",
			want:      Display{Scale: DefaultWindowScale},
			wantItems: []string{"ウィンドウの大きさ: 2 倍", "フルスクリーン: オフ", "FPS を表示: オフ", "情報パネルを表示: オフ", "ボタンの割り当て...", "保存する", "戻る"},
			wantKeys:  []string{"", "F11", "", "", "", "", ""},
		},
		{
			name:       "when config has settings, use them",
			config:     `{"window_scale":3,"fullscreen":true,"show_fps":true,"info_panel":true}`,
			want:       Display{Scale: 3, Fullscreen: true, ShowFPS: true, InfoPanel: true},
			keepConfig: true,
		},
		{
			name:       "when config scale is negative, use default",
			config:     `{"window_scale":-1}`,
			want:       Display{Scale: DefaultWindowScale},
			keepConfig: true,
		},
		{
			name:       "when config scale is out of range, use default",
			config:     `{"window_scale":9}`,
			want:       Display{Scale: DefaultWindowScale},
			keepConfig: true,
		},
		{
			name:       "when monitor is small, scale is limited and not unsaved",
			config:     `{"window_scale":4}`,
			maxScale:   2,
			want:       Display{Scale: 2},
			wantKeys:   []string{"", "F11", "", "", "", "", ""},
			keepConfig: true,
		},
		{
			name:      "when scale is chosen, next scale is used but not saved",
			keys:      []MenuKey{MenuKeyEnter},
			want:      Display{Scale: 3},
			wantItems: []string{"ウィンドウの大きさ: 3 倍", "フルスクリーン: オフ", "FPS を表示: オフ", "情報パネルを表示: オフ", "ボタンの割り当て...", "保存する", "戻る"},
			wantKeys:  []string{"", "F11", "", "", "", "未保存", ""},
		},
		{
			name:       "when scale is chosen at max, go back to 1",
			config:     `{"window_scale":2}`,
			maxScale:   2,
			keys:       []MenuKey{MenuKeyEnter},
			want:       Display{Scale: 1},
			keepConfig: true,
		},
		{
			name:       "when fullscreen and FPS are chosen, turn them on but not saved",
			config:     `{"window_scale":2}`,
			keys:       []MenuKey{MenuKeyDown, MenuKeyEnter, MenuKeyDown, MenuKeyEnter},
			want:       Display{Scale: DefaultWindowScale, Fullscreen: true, ShowFPS: true},
			wantItems:  []string{"ウィンドウの大きさ: 2 倍", "フルスクリーン: オン", "FPS を表示: オン", "情報パネルを表示: オフ", "ボタンの割り当て...", "保存する", "戻る"},
			keepConfig: true,
		},
		{
			name:       "when info panel is chosen, turn it on but not saved",
			config:     `{"window_scale":2}`,
			keys:       []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyEnter},
			want:       Display{Scale: DefaultWindowScale, InfoPanel: true},
			wantItems:  []string{"ウィンドウの大きさ: 2 倍", "フルスクリーン: オフ", "FPS を表示: オフ", "情報パネルを表示: オン", "ボタンの割り当て...", "保存する", "戻る"},
			wantKeys:   []string{"", "F11", "", "", "", "未保存", ""},
			keepConfig: true,
		},
		{
			name:       "when info panel is turned on and saved, write it",
			keys:       []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyEnter, MenuKeyDown, MenuKeyDown, MenuKeyEnter},
			want:       Display{Scale: DefaultWindowScale, InfoPanel: true},
			wantConfig: "{\n  \"window_scale\": 2,\n  \"info_panel\": true,\n  \"always_record_minutes\": 5,\n  \"always_record_keep\": 3\n}\n",
			wantMsg:    "設定を保存しました",
		},
		{
			name:       "when info panel is always shown, item cannot be chosen",
			config:     `{"window_scale":2}`,
			always:     true,
			keys:       []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyDown},
			want:       Display{Scale: DefaultWindowScale},
			wantItems:  []string{"ウィンドウの大きさ: 2 倍", "フルスクリーン: オフ", "FPS を表示: オフ", "情報パネルを表示: 常にオン", "ボタンの割り当て...", "保存する", "戻る"},
			wantCursor: 4, // 「情報パネルを表示」を飛ばして「ボタンの割り当て...」
			keepConfig: true,
		},
		{
			name:       "when info panel is always shown and saved, setting is kept",
			config:     `{"window_scale":2,"info_panel":true}`,
			always:     true,
			keys:       []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyEnter},
			want:       Display{Scale: DefaultWindowScale, InfoPanel: true},
			wantConfig: "{\n  \"window_scale\": 2,\n  \"info_panel\": true,\n  \"always_record_minutes\": 5,\n  \"always_record_keep\": 3\n}\n",
			wantMsg:    "設定を保存しました",
		},
		{
			name:       "when changed and saved, write shown values",
			keys:       append([]MenuKey{MenuKeyDown, MenuKeyEnter, MenuKeyDown, MenuKeyEnter, MenuKeyUp, MenuKeyUp}, keysSave...),
			want:       Display{Scale: DefaultWindowScale, Fullscreen: true, ShowFPS: true},
			wantKeys:   []string{"", "F11", "", "", "", "", ""},
			wantConfig: "{\n  \"window_scale\": 2,\n  \"fullscreen\": true,\n  \"show_fps\": true,\n  \"always_record_minutes\": 5,\n  \"always_record_keep\": 3\n}\n",
			wantMsg:    "設定を保存しました",
		},
		{
			name:       "when monitor is small and saved, write limited scale",
			config:     `{"window_scale":4}`,
			maxScale:   2,
			keys:       keysSave,
			want:       Display{Scale: 2},
			wantConfig: "{\n  \"window_scale\": 2,\n  \"always_record_minutes\": 5,\n  \"always_record_keep\": 3\n}\n",
			wantMsg:    "設定を保存しました",
		},
		{
			name:       "when overridden, use override values but not save",
			config:     `{"window_scale":2,"show_fps":true}`,
			override:   DisplayOverride{Scale: &three, Fullscreen: &on, ShowFPS: &off, InfoPanel: &on},
			want:       Display{Scale: 3, Fullscreen: true, InfoPanel: true},
			wantItems:  []string{"ウィンドウの大きさ: 3 倍", "フルスクリーン: オン", "FPS を表示: オフ", "情報パネルを表示: オン", "ボタンの割り当て...", "保存する", "戻る"},
			wantKeys:   []string{"", "F11", "", "", "", "未保存", ""},
			keepConfig: true,
		},
		{
			name:       "when only some are overridden, others come from config",
			config:     `{"window_scale":4,"show_fps":true}`,
			override:   DisplayOverride{Fullscreen: &on},
			want:       Display{Scale: 4, Fullscreen: true, ShowFPS: true},
			keepConfig: true,
		},
		{
			name:       "when overridden and saved, write override values",
			override:   DisplayOverride{Scale: &three},
			keys:       keysSave,
			want:       Display{Scale: 3},
			wantKeys:   []string{"", "F11", "", "", "", "", ""},
			wantConfig: "{\n  \"window_scale\": 3,\n  \"always_record_minutes\": 5,\n  \"always_record_keep\": 3\n}\n",
			wantMsg:    "設定を保存しました",
		},
		{
			name:     "when config folder is unknown, tell it cannot be saved",
			noConfig: true,
			keys:     append([]MenuKey{MenuKeyEnter}, keysSave...),
			want:     Display{Scale: 3},
			wantKeys: []string{"", "F11", "", "", "", "未保存", ""},
			wantMsg:  "設定のフォルダが分からないので保存できません",
		},
		{
			name:     "when config cannot be written, tell it and keep unsaved",
			writeErr: errors.New("disk full"),
			keys:     append([]MenuKey{MenuKeyEnter}, keysSave...),
			want:     Display{Scale: 3},
			wantKeys: []string{"", "F11", "", "", "", "未保存", ""},
			wantMsg:  "設定を保存できませんでした",
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			files := map[string]string{}
			if tt.config != "" {
				files[testConfigPath] = tt.config
			}
			st := newFakeStorage(files)
			st.writeErr = tt.writeErr
			configPath := testConfigPath
			if tt.noConfig {
				configPath = ""
			}
			a := NewApp(NewCatalog(badROMFactory{}), st, AppOptions{
				Controls: testControls, ROMChooser: &fakeChooser{}, ConfigPath: configPath, HomeDir: "/home", Clock: testClock(),
				Keys: ShortcutKeys{Fullscreen: "F11"}, Display: tt.override, InfoPanelAlways: tt.always,
			})
			if tt.maxScale > 0 {
				a.SetMaxWindowScale(tt.maxScale)
			}
			a.MenuView(20)
			press(a, keysToSettings...)
			press(a, tt.keys...)
			if got := a.Display(); got != tt.want {
				t.Errorf("wrong display\nwant:%+v\ngot :%+v", tt.want, got)
			}
			v := a.MenuView(20)
			if tt.wantItems != nil && !reflect.DeepEqual(itemTexts(v), tt.wantItems) {
				t.Errorf("wrong items\nwant:%#v\ngot :%#v", tt.wantItems, itemTexts(v))
			}
			if tt.wantKeys != nil && !reflect.DeepEqual(v.Keys, tt.wantKeys) {
				t.Errorf("wrong keys\nwant:%#v\ngot :%#v", tt.wantKeys, v.Keys)
			}
			if tt.wantCursor != 0 && v.Cursor != tt.wantCursor {
				t.Errorf("wrong cursor\nwant:%d\ngot :%d", tt.wantCursor, v.Cursor)
			}
			if v.Message != tt.wantMsg {
				t.Errorf("wrong message\nwant:%q\ngot :%q", tt.wantMsg, v.Message)
			}
			if err := a.TakeError(); (err != nil) != tt.wantErr {
				t.Errorf("wrong error\nwant error:%v\ngot :%v", tt.wantErr, err)
			}
			got, ok := st.files[testConfigPath]
			switch {
			case tt.wantConfig != "":
				if string(got) != tt.wantConfig {
					t.Errorf("wrong config\nwant:%q\ngot :%q", tt.wantConfig, got)
				}
			case tt.keepConfig:
				if string(got) != tt.config {
					t.Errorf("config is rewritten\nwant:%q\ngot :%q", tt.config, got)
				}
			case ok:
				t.Errorf("config is written: %q", got)
			}
		})
	}
}

func TestAppSetMaxWindowScaleUpdatesSettingsPage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		maxScale int
		want     string
	}{
		{name: "when limit gets smaller than scale, page shows limited scale", maxScale: 1, want: "ウィンドウの大きさ: 1 倍"},
		{name: "when limit is still enough, page keeps scale", maxScale: 3, want: "ウィンドウの大きさ: 2 倍"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a, _ := newROMApp(t, nil)
			a.SetMaxWindowScale(4)
			a.MenuView(20)
			press(a, keysToSettings...)
			a.SetMaxWindowScale(tt.maxScale)
			if got := itemTexts(a.MenuView(20))[0]; got != tt.want {
				t.Errorf("wrong item\nwant:%q\ngot :%q", tt.want, got)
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
		wantKey    string // 設定のページを開いていれば、「保存する」の右端
	}{
		{
			name:    "when toggled once, turn on",
			toggles: 1,
			want:    true,
		},
		{
			name:    "when toggled twice, turn off",
			toggles: 2,
			want:    false,
		},
		{
			name:       "when toggled on settings page, item shows new value and unsaved",
			toggles:    1,
			onSettings: true,
			want:       true,
			wantItem:   "フルスクリーン: オン",
			wantKey:    "未保存",
		},
		{
			name:       "when toggled back on settings page, not unsaved",
			toggles:    2,
			onSettings: true,
			want:       false,
			wantItem:   "フルスクリーン: オフ",
			wantKey:    "",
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
			if tt.onSettings {
				v := a.MenuView(20)
				if got := itemTexts(v)[1]; got != tt.wantItem {
					t.Errorf("wrong item\nwant:%q\ngot :%q", tt.wantItem, got)
				}
				if got := v.Keys[5]; got != tt.wantKey {
					t.Errorf("wrong save key\nwant:%q\ngot :%q", tt.wantKey, got)
				}
			}
			if got, ok := st.files[testConfigPath]; ok {
				t.Errorf("config is written: %q", got)
			}
		})
	}
}
