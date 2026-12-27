package emulator

import (
	"reflect"
	"strings"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

const testConfigPath = "/conf/config.json"

// newROMApp は files を置いた偽のファイルで App を作る。.nes は開ける ROM、.bad.nes は開けない ROM（New が失敗する）。
func newROMApp(t *testing.T, files map[string]string) (*App, *fakeStorage) {
	t.Helper()
	st := newFakeStorage(files)
	catalog := NewCatalog(badROMFactory{})
	return NewApp(catalog, st, AppOptions{Controls: testControls, ConfigPath: testConfigPath, HomeDir: "/home", Clock: testClock()}), st
}

// badROMFactory は .nes を自分のものと判定し、中身が "bad" なら New で失敗する。
type badROMFactory struct{}

func (badROMFactory) System() machine.System { return machine.SystemNES }
func (badROMFactory) Extensions() []string   { return []string{".nes"} }
func (badROMFactory) Detect(name string, _ []byte) bool {
	return strings.HasSuffix(name, ".nes")
}

func (badROMFactory) New(rom []byte, _ machine.Options) (machine.Machine, error) {
	if string(rom) == "bad" {
		return nil, errFakeState
	}
	return &fakeMachine{}, nil
}

func TestAppOpenPath(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		files       map[string]string
		path        string
		wantErr     bool
		wantROM     string
		wantTitle   string // メニューの見出し。閉じていれば空
		wantROMDir  string
		wantRecents []string
	}{
		{
			name:        "when path is a ROM file, open it and remember it",
			files:       map[string]string{"/g/a.nes": "rom"},
			path:        "/g/a.nes",
			wantROM:     "/g/a.nes",
			wantRecents: []string{"/g/a.nes"},
		},
		{
			name:        "when folder has one ROM, open it and remember folder",
			files:       map[string]string{"/g/a.nes": "rom", "/g/a.sav": "", "/g/readme.txt": ""},
			path:        "/g",
			wantROM:     "/g/a.nes",
			wantROMDir:  "/g",
			wantRecents: []string{"/g/a.nes"},
		},
		{
			name:       "when folder has two ROMs, show them in menu",
			files:      map[string]string{"/g/a.nes": "rom", "/g/b.nes": "rom"},
			path:       "/g",
			wantTitle:  "/g",
			wantROMDir: "/g",
		},
		{
			name:      "when folder has no ROM, fail and do not remember folder",
			files:     map[string]string{"/g/readme.txt": ""},
			path:      "/g",
			wantErr:   true,
			wantTitle: "game-emulator",
		},
		{
			name:      "when folder has only one unopenable ROM, fail and do not remember folder",
			files:     map[string]string{"/g/a.nes": "bad"},
			path:      "/g",
			wantErr:   true,
			wantTitle: "game-emulator",
		},
		{
			name:      "when path does not exist, fail",
			files:     map[string]string{"/g/a.nes": "rom"},
			path:      "/missing",
			wantErr:   true,
			wantTitle: "game-emulator",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a, st := newROMApp(t, tt.files)
			err := a.OpenPath(tt.path)
			if (err != nil) != tt.wantErr {
				t.Fatalf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
			if a.ROMPath() != tt.wantROM {
				t.Errorf("wrong ROM\nwant:%q\ngot :%q", tt.wantROM, a.ROMPath())
			}
			if got := a.MenuView(20).Title; got != tt.wantTitle {
				t.Errorf("wrong title\nwant:%q\ngot :%q", tt.wantTitle, got)
			}
			c, err := LoadConfig(st, testConfigPath)
			if err != nil {
				t.Fatalf("failed to load config: %v", err)
			}
			if c.ROMDir != tt.wantROMDir || !reflect.DeepEqual(c.RecentROMs, tt.wantRecents) {
				t.Errorf("wrong config\nwant:%q %#v\ngot :%q %#v", tt.wantROMDir, tt.wantRecents, c.ROMDir, c.RecentROMs)
			}
		})
	}
}

func TestAppStartPage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		config    string
		keys      []MenuKey
		wantItems []string
		wantROM   string
	}{
		{
			name:   "when no config, show guide, browse, controls and quit",
			config: "",
			wantItems: []string{
				"ROM やフォルダをここへドラッグ&ドロップしても開けます",
				"フォルダをたどって選ぶ...", "設定...", "操作方法...", "終了する",
			},
		},
		{
			name:    "when recent ROM exists, enter once opens previous ROM",
			config:  `{"recent_roms":["/g/a.nes","/g/b.nes"],"rom_dir":"/g"}`,
			keys:    []MenuKey{MenuKeyEnter},
			wantROM: "/g/a.nes",
		},
		{
			name:   "when back is pressed on start page, menu stays",
			config: `{"recent_roms":["/g/b.nes"],"rom_dir":"/g"}`,
			keys:   []MenuKey{MenuKeyBack},
			wantItems: []string{
				"ROM やフォルダをここへドラッグ&ドロップしても開けます",
				"前回の ROM: b.nes", "最近使った ROM...", "ROM のフォルダ: /g", "フォルダをたどって選ぶ...", "設定...", "操作方法...", "終了する",
			},
		},
		{
			name:   "when ROM folder is chosen, ROMs are listed with system and unopenable ROM is not selectable",
			config: `{"recent_roms":["/g/b.nes"],"rom_dir":"/g"}`,
			keys:   []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyEnter},
			wantItems: []string{
				"[NES] a.nes", "b.nes（開けません: 対応していない形式です）", "戻る",
			},
		},
		{
			name:      "when recent ROMs is chosen, list them",
			config:    `{"recent_roms":["/g/b.nes","/g/a.nes"]}`,
			keys:      []MenuKey{MenuKeyDown, MenuKeyEnter},
			wantItems: []string{"b.nes（/g）", "a.nes（/g）", "戻る"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			files := map[string]string{"/g/a.nes": "rom", "/g/b.nes": "bad"}
			if tt.config != "" {
				files[testConfigPath] = tt.config
			}
			a, _ := newROMApp(t, files)
			a.MenuView(20)
			for _, k := range tt.keys {
				a.Press(k)
			}
			if a.ROMPath() != tt.wantROM {
				t.Errorf("wrong ROM\nwant:%q\ngot :%q", tt.wantROM, a.ROMPath())
			}
			if got := a.MenuView(20).Items; !reflect.DeepEqual(got, tt.wantItems) {
				t.Errorf("wrong items\nwant:%#v\ngot :%#v", tt.wantItems, got)
			}
		})
	}
}

func TestAppOpenFailureShowsMessage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		action      func(a *App)
		wantMessage string
	}{
		{
			name:        "when previous ROM cannot be opened, show reason",
			action:      func(a *App) { a.MenuView(20); a.Press(MenuKeyEnter) },
			wantMessage: "b.nes を開けません: 対応していない形式です",
		},
		{
			name:        "when dropped folder has no ROM, show it",
			action:      func(a *App) { a.Drop([]string{"/empty"}) },
			wantMessage: "empty に ROM がありません",
		},
		{
			name:        "when dropped file is unknown, show it",
			action:      func(a *App) { a.Drop([]string{"/g/readme.txt"}) },
			wantMessage: "readme.txt を開けません: どのハードの ROM か分かりません",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a, _ := newROMApp(t, map[string]string{
				"/g/b.nes": "bad", "/g/readme.txt": "", "/empty/readme.md": "",
				testConfigPath: `{"recent_roms":["/g/b.nes"]}`,
			})
			tt.action(a)
			if got := a.MenuView(20).Message; got != tt.wantMessage {
				t.Errorf("wrong message\nwant:%q\ngot :%q", tt.wantMessage, got)
			}
			a.Press(MenuKeyDown)
			if got := a.MenuView(20).Message; got != "" {
				t.Errorf("wrong message after key\nwant:%q\ngot :%q", "", got)
			}
		})
	}
}

func TestAppBrowse(t *testing.T) {
	t.Parallel()

	a, st := newROMApp(t, map[string]string{
		"/home/games/a.nes": "rom", "/home/games/sub/b.nes": "rom", "/home/.hidden/x.nes": "rom", "/home/note.txt": "",
	})
	a.MenuView(20)
	// 「フォルダをたどって選ぶ...」（カーソルの最初の位置）はホームから
	a.Press(MenuKeyEnter)
	v := a.MenuView(20)
	wantHome := []string{"↑ 上のフォルダ", "このフォルダを ROM のフォルダにする", "games/", "戻る"}
	if v.Title != "/home" || !reflect.DeepEqual(v.Items, wantHome) {
		t.Fatalf("wrong home page\nwant:%q %#v\ngot :%q %#v", "/home", wantHome, v.Title, v.Items)
	}
	// games/ へ入り、このフォルダを ROM のフォルダにする
	a.Press(MenuKeyDown)
	a.Press(MenuKeyDown)
	a.Press(MenuKeyEnter)
	v = a.MenuView(20)
	wantGames := []string{"↑ 上のフォルダ", "このフォルダを ROM のフォルダにする", "sub/", "[NES] a.nes", "戻る"}
	if v.Title != "/home/games" || !reflect.DeepEqual(v.Items, wantGames) {
		t.Fatalf("wrong games page\nwant:%q %#v\ngot :%q %#v", "/home/games", wantGames, v.Title, v.Items)
	}
	a.Press(MenuKeyDown)
	a.Press(MenuKeyEnter)
	if c, _ := LoadConfig(st, testConfigPath); c.ROMDir != "/home/games" {
		t.Errorf("wrong ROM dir\nwant:%q\ngot :%q", "/home/games", c.ROMDir)
	}
	if got, want := a.MenuView(20).Message, "ROM のフォルダにしました: /home/games"; got != want {
		t.Errorf("wrong message\nwant:%q\ngot :%q", want, got)
	}
	// a.nes を開く
	a.Press(MenuKeyDown)
	a.Press(MenuKeyDown)
	a.Press(MenuKeyEnter)
	if a.ROMPath() != "/home/games/a.nes" || !a.Running() {
		t.Errorf("wrong ROM\nwant:%q running\ngot :%q running:%v", "/home/games/a.nes", a.ROMPath(), a.Running())
	}
}

func TestAppDrop(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		openFirst   bool // 先に /g/a.nes を開いておく（ゲーム中にドロップする）
		paths       []string
		wantROM     string
		wantMenu    bool
		wantMessage string
		wantErr     bool // TakeError でエラーが返る
	}{
		{
			name:     "when nothing is dropped, keep start page",
			paths:    nil,
			wantMenu: true,
		},
		{
			name:    "when ROM file is dropped, open it and close menu",
			paths:   []string{"/g/b.nes"},
			wantROM: "/g/b.nes",
		},
		{
			name:    "when two files are dropped, open only first one",
			paths:   []string{"/g/b.nes", "/g/a.nes"},
			wantROM: "/g/b.nes",
		},
		{
			name:        "when unopenable file is dropped in game, keep game and open menu with reason",
			openFirst:   true,
			paths:       []string{"/g/bad.nes"},
			wantROM:     "/g/a.nes",
			wantMenu:    true,
			wantMessage: "bad.nes を開けません: 対応していない形式です",
			wantErr:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a, _ := newROMApp(t, map[string]string{"/g/a.nes": "rom", "/g/b.nes": "rom", "/g/bad.nes": "bad"})
			if tt.openFirst {
				if err := a.Open("/g/a.nes"); err != nil {
					t.Fatalf("failed to open ROM: %v", err)
				}
			}
			a.Drop(tt.paths)
			if a.ROMPath() != tt.wantROM || a.MenuVisible() != tt.wantMenu {
				t.Errorf("wrong state\nwant:%q menu:%v\ngot :%q menu:%v", tt.wantROM, tt.wantMenu, a.ROMPath(), a.MenuVisible())
			}
			if got := a.MenuView(20).Message; got != tt.wantMessage {
				t.Errorf("wrong message\nwant:%q\ngot :%q", tt.wantMessage, got)
			}
			if err := a.TakeError(); (err != nil) != tt.wantErr {
				t.Errorf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
		})
	}
}

func TestAppMenuClosable(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		open      bool
		keys      []MenuKey // 操作方法のページへ入る、などの前準備
		toggle    bool      // 最後に ToggleMenu を呼ぶ（false なら MenuKeyBack を押す）
		wantMenu  bool
		wantTitle string
	}{
		{
			name:      "when no ROM, toggle keeps start page",
			toggle:    true,
			wantMenu:  true,
			wantTitle: "game-emulator",
		},
		{
			name:      "when no ROM and on sub page, toggle returns to start page",
			keys:      []MenuKey{MenuKeyDown, MenuKeyEnter}, // 操作方法
			toggle:    true,
			wantMenu:  true,
			wantTitle: "game-emulator",
		},
		{
			name:      "when no ROM and on sub page, back returns to start page",
			keys:      []MenuKey{MenuKeyDown, MenuKeyEnter},
			wantMenu:  true,
			wantTitle: "game-emulator",
		},
		{
			name:     "when ROM is open, back on first page closes menu",
			open:     true,
			wantMenu: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a, _ := newROMApp(t, map[string]string{"/g/a.nes": "rom"})
			if tt.open {
				if err := a.Open("/g/a.nes"); err != nil {
					t.Fatalf("failed to open ROM: %v", err)
				}
				a.OpenMenu()
			}
			a.MenuView(20)
			for _, k := range tt.keys {
				a.Press(k)
			}
			if tt.toggle {
				a.ToggleMenu()
			} else {
				a.Press(MenuKeyBack)
			}
			if a.MenuVisible() != tt.wantMenu {
				t.Fatalf("wrong menu visible\nwant:%v\ngot :%v", tt.wantMenu, a.MenuVisible())
			}
			if got := a.MenuView(20).Title; got != tt.wantTitle {
				t.Errorf("wrong title\nwant:%q\ngot :%q", tt.wantTitle, got)
			}
		})
	}
}

func TestAppBrokenConfigErrorOnce(t *testing.T) {
	t.Parallel()

	a, st := newROMApp(t, map[string]string{"/g/a.nes": "rom", testConfigPath: `{"recent_roms":`})
	if err := a.TakeError(); err == nil {
		t.Fatalf("wrong error at start\nwant:error\ngot :<nil>")
	}
	// メニューを作り直しても、同じエラーは繰り返さない
	a.MenuView(20)
	a.Press(MenuKeyDown)
	a.Press(MenuKeyUp)
	if err := a.TakeError(); err != nil {
		t.Errorf("wrong error after rebuild\nwant:<nil>\ngot :%v", err)
	}
	// 壊れた設定は上書きしない
	if got := string(st.files[testConfigPath]); got != `{"recent_roms":` {
		t.Errorf("wrong config file\nwant:%q\ngot :%q", `{"recent_roms":`, got)
	}
}

func TestAppWithoutConfigPath(t *testing.T) {
	t.Parallel()

	st := newFakeStorage(map[string]string{"/g/a.nes": "rom", "/g/b.nes": "rom"})
	a := NewApp(NewCatalog(badROMFactory{}), st, AppOptions{HomeDir: "/home", Clock: testClock()})
	if err := a.OpenPath("/g"); err != nil {
		t.Fatalf("failed to open folder: %v", err)
	}
	a.Press(MenuKeyEnter)
	if a.ROMPath() != "/g/a.nes" {
		t.Errorf("wrong ROM\nwant:%q\ngot :%q", "/g/a.nes", a.ROMPath())
	}
	if len(st.files) != 2 || a.TakeError() != nil {
		t.Errorf("wrong files or error\nwant:no config written, no error\ngot :%d files", len(st.files))
	}
}

func TestAppGameMenuGroups(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		config        string
		before        func(a *App) // メニューを開く前に行うこと
		keys          []MenuKey
		wantROM       string
		wantTitle     string
		wantItems     []string
		wantKeys      []string
		wantSeparated []bool
	}{
		{
			name:      "when game is running, group items and show record key",
			config:    `{"recent_roms":["/g/a.nes"],"rom_dir":"/g"}`,
			wantTitle: "メニュー - a.nes",
			wantItems: []string{
				"ゲームに戻る",
				"ステートを保存する", "ステートを読み込む...",
				"自動操作スクリプトを再生...", "録画を始める",
				"電源を入れ直す", "別の ROM を開く...",
				"設定...", "操作方法...", "終了する",
			},
			wantKeys:      []string{"", "", "", "", "F9", "", "", "", "", ""},
			wantSeparated: []bool{false, true, false, true, false, true, false, true, false, false},
		},
		{
			name:      "when other ROM is chosen, show ways to choose ROM",
			config:    `{"recent_roms":["/g/a.nes"],"rom_dir":"/g"}`,
			keys:      []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyEnter},
			wantTitle: "別の ROM を開く",
			wantItems: []string{"最近使った ROM...", "ROM のフォルダ: /g", "フォルダをたどって選ぶ...", "戻る"},
			wantKeys:  []string{"", "", "", ""}, wantSeparated: []bool{false, false, false, false},
		},
		{
			name:      "when recording, stop item also shows record key",
			before:    (*App).ToggleRecording,
			wantTitle: "メニュー - a.nes",
			wantItems: []string{
				"ゲームに戻る",
				"ステートを保存する", "ステートを読み込む...",
				"自動操作スクリプトを再生...", "録画を止めて保存する",
				"電源を入れ直す", "別の ROM を開く...",
				"設定...", "操作方法...", "終了する",
			},
			wantKeys:      []string{"", "", "", "", "F9", "", "", "", "", ""},
			wantSeparated: []bool{false, true, false, true, false, true, false, true, false, false},
		},
		{
			name:      "when back is pressed on other ROM page, game menu shows again",
			config:    `{"recent_roms":["/g/a.nes"],"rom_dir":"/g"}`,
			keys:      []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyEnter, MenuKeyBack},
			wantTitle: "メニュー - a.nes",
			wantItems: []string{
				"ゲームに戻る",
				"ステートを保存する", "ステートを読み込む...",
				"自動操作スクリプトを再生...", "録画を始める",
				"電源を入れ直す", "別の ROM を開く...",
				"設定...", "操作方法...", "終了する",
			},
			wantKeys:      []string{"", "", "", "", "F9", "", "", "", "", ""},
			wantSeparated: []bool{false, true, false, true, false, true, false, true, false, false},
		},
		{
			name:   "when ROM in folder is chosen from other ROM page, open it and close menu",
			config: `{"recent_roms":["/g/a.nes"],"rom_dir":"/g"}`,
			// 別の ROM を開く... → ROM のフォルダ: /g → [NES] b.nes
			keys:    []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyEnter, MenuKeyDown, MenuKeyEnter, MenuKeyDown, MenuKeyEnter},
			wantROM: "/g/b.nes",
		},
		{
			name:      "when settings is chosen, show fullscreen key",
			keys:      []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyEnter},
			wantTitle: "設定",
			wantItems: []string{"ウィンドウの大きさ: 2 倍", "フルスクリーン: オフ", "FPS を表示: オフ", "ボタンの割り当て...", "保存する", "戻る"},
			wantKeys:  []string{"", "F11", "", "", "", ""}, wantSeparated: []bool{false, false, false, true, true, false},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			files := map[string]string{"/g/a.nes": "rom", "/g/b.nes": "rom2"}
			if tt.config != "" {
				files[testConfigPath] = tt.config
			}
			opts := AppOptions{
				ConfigPath: testConfigPath, Clock: testClock(), Video: &fakeVideo{}, Machine: machine.Options{SampleRate: 48000},
				Keys: ShortcutKeys{Fullscreen: "F11", Record: "F9"},
			}
			a := NewApp(NewCatalog(fakeFactory{system: "nes", ext: ".nes"}), newFakeStorage(files), opts)
			if err := a.Open("/g/a.nes"); err != nil {
				t.Fatalf("failed to open ROM: %v", err)
			}
			if tt.before != nil {
				tt.before(a)
			}
			a.OpenMenu()
			press(a, tt.keys...)
			if tt.wantROM != "" {
				if a.ROMPath() != tt.wantROM || a.MenuVisible() {
					t.Errorf("wrong ROM and menu\nwant:%q, false\ngot :%q, %v", tt.wantROM, a.ROMPath(), a.MenuVisible())
				}
				return
			}
			v := a.MenuView(20)
			if v.Title != tt.wantTitle {
				t.Errorf("wrong title\nwant:%q\ngot :%q", tt.wantTitle, v.Title)
			}
			if !reflect.DeepEqual(itemTexts(v), tt.wantItems) {
				t.Errorf("wrong items\nwant:%#v\ngot :%#v", tt.wantItems, itemTexts(v))
			}
			if !reflect.DeepEqual(v.Keys, tt.wantKeys) {
				t.Errorf("wrong keys\nwant:%#v\ngot :%#v", tt.wantKeys, v.Keys)
			}
			if !reflect.DeepEqual(v.Separated, tt.wantSeparated) {
				t.Errorf("wrong separators\nwant:%#v\ngot :%#v", tt.wantSeparated, v.Separated)
			}
		})
	}
}
