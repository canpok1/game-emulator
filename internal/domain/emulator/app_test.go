package emulator

import (
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// testControls は操作方法のページに出す行（テスト用）。
func testControls(Bindings) []string { return []string{"■ キーボード", "十字: 矢印キー"} }

// newTestApp は fake.nes を開ける App を作る。open が true なら開いておく。
func newTestApp(t *testing.T, open bool) *App {
	t.Helper()
	st := newFakeStorage(map[string]string{"/r/fake.nes": "rom"})
	a := NewApp(NewCatalog(fakeFactory{system: machine.SystemNES, ext: ".nes"}), st, AppOptions{Controls: testControls, ROMChooser: &fakeChooser{}, Clock: testClock()})
	if open {
		if err := a.Open("/r/fake.nes"); err != nil {
			t.Fatalf("failed to open ROM: %v", err)
		}
	}
	return a
}

func TestAppOpen(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		path        string
		wantErr     bool
		wantRunning bool
	}{
		{
			name:        "when ROM is known, run it",
			path:        "/r/fake.nes",
			wantRunning: true,
		},
		{
			name:    "when ROM does not exist, fail and do not run",
			path:    "/r/missing.nes",
			wantErr: true,
		},
		{
			name:    "when ROM is unknown, fail and do not run",
			path:    "/r/fake.gb",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newTestApp(t, false)
			a.st.(*fakeStorage).files["/r/fake.gb"] = []byte("rom")
			err := a.Open(tt.path)
			if (err != nil) != tt.wantErr {
				t.Fatalf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
			if a.Running() != tt.wantRunning {
				t.Errorf("wrong running\nwant:%v\ngot :%v", tt.wantRunning, a.Running())
			}
		})
	}
}

func TestAppMenu(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		keys        []MenuKey
		wantVisible bool
		wantRunning bool
		wantQuit    bool
		wantFrames  int    // 操作のあとの Session の Step の回数（電源を入れ直すと 0 になる）
		wantTitle   string // 操作のあとのページの見出し。メニューが閉じていれば空
	}{
		{
			name:        "when menu is opened, game stops",
			keys:        nil,
			wantVisible: true,
			wantFrames:  3,
			wantTitle:   "メニュー - fake.nes",
		},
		{
			name:        "when back game is chosen, menu closes and game runs",
			keys:        []MenuKey{MenuKeyEnter},
			wantRunning: true,
			wantFrames:  3,
		},
		{
			name:        "when back key is pressed on first page, menu closes",
			keys:        []MenuKey{MenuKeyBack},
			wantRunning: true,
			wantFrames:  3,
		},
		{
			name:        "when power cycle is chosen, machine restarts and game runs",
			keys:        keysToPowerCycle,
			wantRunning: true,
			wantFrames:  0,
		},
		{
			name:        "when controls is chosen, controls page opens",
			keys:        []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyEnter},
			wantVisible: true,
			wantFrames:  3,
			wantTitle:   "操作方法",
		},
		{
			name:        "when back key is pressed on controls page, first page shows again",
			keys:        []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyEnter, MenuKeyBack},
			wantVisible: true,
			wantFrames:  3,
			wantTitle:   "メニュー - fake.nes",
		},
		{
			name:        "when quit is chosen, quit is requested",
			keys:        []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyEnter},
			wantVisible: true,
			wantQuit:    true,
			wantFrames:  3,
			wantTitle:   "メニュー - fake.nes",
		},
		{
			name:        "when page down twice then down, cursor stays at last item and quit is requested",
			keys:        []MenuKey{MenuKeyPageDown, MenuKeyPageDown, MenuKeyDown, MenuKeyEnter},
			wantVisible: true,
			wantQuit:    true,
			wantFrames:  3,
			wantTitle:   "メニュー - fake.nes",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newTestApp(t, true)
			for range 3 {
				a.Session().Step(0)
			}
			a.OpenMenu()
			if a.Running() {
				t.Fatalf("wrong running after open menu\nwant:false\ngot :true")
			}
			a.MenuView(10)
			for _, k := range tt.keys {
				a.Press(k)
			}
			if a.MenuVisible() != tt.wantVisible {
				t.Errorf("wrong menu visible\nwant:%v\ngot :%v", tt.wantVisible, a.MenuVisible())
			}
			if a.Running() != tt.wantRunning {
				t.Errorf("wrong running\nwant:%v\ngot :%v", tt.wantRunning, a.Running())
			}
			if a.QuitRequested() != tt.wantQuit {
				t.Errorf("wrong quit\nwant:%v\ngot :%v", tt.wantQuit, a.QuitRequested())
			}
			if a.Session().Frames() != tt.wantFrames {
				t.Errorf("wrong frames\nwant:%v\ngot :%v", tt.wantFrames, a.Session().Frames())
			}
			if got := a.MenuView(10).Title; got != tt.wantTitle {
				t.Errorf("wrong title\nwant:%q\ngot :%q", tt.wantTitle, got)
			}
		})
	}
}

func TestAppMenuMouse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		point       int
		click       int
		wantCursor  int
		wantRunning bool
		wantTitle   string
	}{
		{
			name:       "when mouse points third row, cursor moves there",
			point:      2,
			click:      -1,
			wantCursor: 2,
			wantTitle:  "メニュー - fake.nes",
		},
		{
			name:       "when mouse points outside items, cursor stays",
			point:      10,
			click:      -1,
			wantCursor: 0,
			wantTitle:  "メニュー - fake.nes",
		},
		{
			name:        "when first row is clicked, game runs",
			point:       -1,
			click:       0,
			wantRunning: true,
		},
		{
			name:       "when ninth row is clicked, controls page opens",
			point:      -1,
			click:      8,
			wantCursor: 2,
			wantTitle:  "操作方法",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newTestApp(t, true)
			a.OpenMenu()
			a.MenuView(10)
			a.Point(tt.point)
			a.Click(tt.click)
			v := a.MenuView(10)
			if a.Running() != tt.wantRunning {
				t.Errorf("wrong running\nwant:%v\ngot :%v", tt.wantRunning, a.Running())
			}
			if v.Title != tt.wantTitle {
				t.Errorf("wrong title\nwant:%q\ngot :%q", tt.wantTitle, v.Title)
			}
			if v.Title != "" && v.Cursor != tt.wantCursor {
				t.Errorf("wrong cursor\nwant:%v\ngot :%v", tt.wantCursor, v.Cursor)
			}
		})
	}
}

func TestMenuPageView(t *testing.T) {
	t.Parallel()

	// 0〜5 の 6 項目。2 は選べない
	newPage := func() *menuPage {
		return &menuPage{title: "t", build: func(p *menuPage) {
			for _, l := range []string{"0", "1", "2", "3", "4", "5"} {
				var action func()
				if l != "2" {
					action = func() {}
				}
				p.add(l, action)
			}
		}}
	}
	tests := []struct {
		name string
		keys []MenuKey
		rows int
		want MenuView
	}{
		{
			name: "when all items fit, show all",
			rows: 10,
			want: MenuView{Title: "t", Items: []string{"0", "1", "2", "3", "4", "5"}, Selectable: []bool{true, true, false, true, true, true}},
		},
		{
			name: "when cursor moves down over unselectable item, skip it",
			keys: []MenuKey{MenuKeyDown, MenuKeyDown},
			rows: 10,
			want: MenuView{Title: "t", Items: []string{"0", "1", "2", "3", "4", "5"}, Selectable: []bool{true, true, false, true, true, true}, Cursor: 3},
		},
		{
			name: "when cursor goes below visible rows, scroll down",
			keys: []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyDown},
			rows: 3,
			want: MenuView{Title: "t", Items: []string{"2", "3", "4"}, Selectable: []bool{false, true, true}, Cursor: 2, Less: true, More: true},
		},
		{
			name: "when page down, move by visible rows minus one",
			keys: []MenuKey{MenuKeyPageDown},
			rows: 3,
			want: MenuView{Title: "t", Items: []string{"1", "2", "3"}, Selectable: []bool{true, false, true}, Cursor: 2, Less: true, More: true},
		},
		{
			name: "when cursor moves up at first item, stay",
			keys: []MenuKey{MenuKeyUp},
			rows: 3,
			want: MenuView{Title: "t", Items: []string{"0", "1", "2"}, Selectable: []bool{true, true, false}, Cursor: 0, More: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var m menu
			m.open(newPage())
			m.view(tt.rows)
			for _, k := range tt.keys {
				m.press(k)
			}
			got := m.view(tt.rows)
			// このページには設定の値・補足の説明・キーの表記・区切りが無い
			want := tt.want
			want.Notes = make([]bool, len(want.Items))
			want.Values = make([]string, len(want.Items))
			want.Keys = make([]string, len(want.Items))
			want.Separated = make([]bool, len(want.Items))
			if !reflect.DeepEqual(got, want) {
				t.Errorf("wrong view\nwant:%#v\ngot :%#v", want, got)
			}
		})
	}
}

// keysToPowerCycle はゲーム中のメニュー（時計あり・Video 未設定で録画の項目が無い）で「電源を入れ直す」を選ぶキー。
// ゲームに戻る・ステートを保存する・ステートを読み込む...・自動操作スクリプトを再生... の次にある。
var keysToPowerCycle = []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyEnter}

func TestMenuPageViewSeparators(t *testing.T) {
	t.Parallel()

	// 0 ─ 1 2 ─ 3(F9) 4 の 5 項目。区切りの線は半行の高さを取る。先頭の前の sep は線にならない
	newPage := func() *menuPage {
		return &menuPage{title: "t", build: func(p *menuPage) {
			nop := func() {}
			p.sep()
			p.add("0", nop)
			p.sep()
			p.add("1", nop)
			p.add("2", nop)
			p.sep()
			p.sep()
			p.addKey("3", "F9", nop)
			p.add("4", nop)
		}}
	}
	tests := []struct {
		name       string
		scrollRows int // キーを押す前に描く行数。0 なら rows と同じ
		keys       []MenuKey
		rows       int
		want       MenuView
	}{
		{
			name: "when all items fit, show separators and keys",
			rows: 10,
			want: MenuView{
				Title: "t", Items: []string{"0", "1", "2", "3", "4"}, Selectable: []bool{true, true, true, true, true},
				Keys: []string{"", "", "", "F9", ""}, Separated: []bool{false, true, false, true, false},
			},
		},
		{
			name: "when separators take space, fewer items are shown",
			keys: []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyDown},
			rows: 3,
			want: MenuView{
				Title: "t", Items: []string{"2", "3"}, Selectable: []bool{true, true},
				Keys: []string{"", "F9"}, Separated: []bool{false, true}, Cursor: 1, Less: true, More: true,
			},
		},
		{
			name: "when separated item is at top, do not draw its separator",
			keys: []MenuKey{MenuKeyDown},
			rows: 2,
			want: MenuView{
				Title: "t", Items: []string{"1", "2"}, Selectable: []bool{true, true},
				Keys: []string{"", ""}, Separated: []bool{false, false}, Cursor: 0, Less: true, More: true,
			},
		},
		{
			name: "when page down, move by shown items minus one, not by rows",
			keys: []MenuKey{MenuKeyPageDown},
			rows: 3,
			want: MenuView{
				Title: "t", Items: []string{"0", "1"}, Selectable: []bool{true, true},
				Keys: []string{"", ""}, Separated: []bool{false, true}, Cursor: 1, More: true,
			},
		},
		{
			name:       "when rows grow after scrolling down, show upper items again",
			scrollRows: 2,
			keys:       []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown},
			rows:       10,
			want: MenuView{
				Title: "t", Items: []string{"0", "1", "2", "3", "4"}, Selectable: []bool{true, true, true, true, true},
				Keys: []string{"", "", "", "F9", ""}, Separated: []bool{false, true, false, true, false}, Cursor: 4,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var m menu
			m.open(newPage())
			scrollRows := tt.scrollRows
			if scrollRows == 0 {
				scrollRows = tt.rows
			}
			m.view(scrollRows)
			for _, k := range tt.keys {
				m.press(k)
			}
			// このページには設定の値と補足の説明が無い
			want := tt.want
			want.Notes = make([]bool, len(want.Items))
			want.Values = make([]string, len(want.Items))
			if got := m.view(tt.rows); !reflect.DeepEqual(got, want) {
				t.Errorf("wrong view\nwant:%#v\ngot :%#v", want, got)
			}
		})
	}
}

func TestMenuPages(t *testing.T) {
	t.Parallel()

	down := func(n int) []MenuKey { return slices.Repeat([]MenuKey{MenuKeyDown}, n) }
	settings := append(down(3), MenuKeyEnter)
	bindings := append(append(slices.Clone(settings), down(7)...), MenuKeyEnter)
	tests := []struct {
		name         string
		keys         []MenuKey
		wantTitle    string
		wantParents  []string
		wantItems    []string
		wantValues   []string
		wantNotes    []string // 補足の説明として出す項目の文言
		wantContents []string // 外（MCP）へ渡す文言
	}{
		{
			name:         "when first page, no parents and no notes",
			wantTitle:    "game-emulator",
			wantItems:    []string{"前回の ROM: a.nes", "ROM を選ぶ...", "最近使った ROM...", "設定...", "操作方法...", "終了する"},
			wantValues:   []string{"", "", "", "", "", ""},
			wantContents: []string{"前回の ROM: a.nes", "ROM を選ぶ...", "最近使った ROM...", "設定...", "操作方法...", "終了する"},
		},
		{
			name:         "when settings, values are separated from labels and folder path is note",
			keys:         settings,
			wantTitle:    "設定",
			wantParents:  []string{"メニュー"},
			wantItems:    []string{"ウィンドウの大きさ", "フルスクリーン", "FPS を表示", "情報パネルを表示", "常時録画", "1ファイルの長さ", "残す世代", "保存先:", "  ~/always", "ボタンの割り当て...", "保存する", "戻る"},
			wantValues:   []string{"2 倍", "オフ", "オフ", "オフ", "オフ", "5 分", "3", "", "", "", "", ""},
			wantNotes:    []string{"  ~/always"},
			wantContents: []string{"ウィンドウの大きさ: 2 倍", "フルスクリーン: オフ", "FPS を表示: オフ", "情報パネルを表示: オフ", "常時録画: オフ", "1ファイルの長さ: 5 分", "残す世代: 3", "保存先:", "  ~/always", "ボタンの割り当て...", "保存する", "戻る"},
		},
		{
			name:         "when bindings, parents are menu and settings and guide is note",
			keys:         bindings,
			wantTitle:    "ボタンの割り当て",
			wantParents:  []string{"メニュー", "設定"},
			wantItems:    []string{"キーボード...", "ゲームパッド...", "入力を確かめる...", "変えた割り当ては、設定のページで", "「保存する」を選ぶと残ります", "戻る"},
			wantValues:   []string{"", "", "", "", "", ""},
			wantNotes:    []string{"変えた割り当ては、設定のページで", "「保存する」を選ぶと残ります"},
			wantContents: []string{"キーボード...", "ゲームパッド...", "入力を確かめる...", "変えた割り当ては、設定のページで", "「保存する」を選ぶと残ります", "戻る"},
		},
		{
			name:         "when input check, way to go back by gamepad is note",
			keys:         append(slices.Clone(bindings), MenuKeyDown, MenuKeyDown, MenuKeyEnter),
			wantTitle:    "入力を確かめる",
			wantParents:  []string{"メニュー", "設定", "ボタンの割り当て"},
			wantItems:    []string{"戻る", "パッドは下のボタンを 1 秒押し続けて戻る", "ゲームに届く: なし", "キーボード: 押していません", "ゲームパッドはつながっていません"},
			wantValues:   []string{"", "", "", "", ""},
			wantNotes:    []string{"パッドは下のボタンを 1 秒押し続けて戻る"},
			wantContents: []string{"戻る", "パッドは下のボタンを 1 秒押し続けて戻る", "ゲームに届く: なし", "キーボード: 押していません", "ゲームパッドはつながっていません"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			st := newFakeStorage(map[string]string{testConfigPath: `{"recent_roms":["/g/a.nes"]}`})
			a := NewApp(NewCatalog(badROMFactory{}), st, AppOptions{
				Controls: testControls, ROMChooser: &fakeChooser{}, ConfigPath: testConfigPath, HomeDir: "/cache", Clock: testClock(),
				Video: &fakeVideo{}, AlwaysRecordDir: testAlwaysDir,
			})
			a.MenuView(20)
			press(a, tt.keys...)

			v := a.MenuView(20)
			if v.Title != tt.wantTitle || !reflect.DeepEqual(v.Parents, tt.wantParents) {
				t.Errorf("wrong title and parents\nwant:%q %q\ngot :%q %q", tt.wantTitle, tt.wantParents, v.Title, v.Parents)
			}
			if !reflect.DeepEqual(v.Items, tt.wantItems) {
				t.Errorf("wrong items\nwant:%#v\ngot :%#v", tt.wantItems, v.Items)
			}
			if !reflect.DeepEqual(v.Values, tt.wantValues) {
				t.Errorf("wrong values\nwant:%#v\ngot :%#v", tt.wantValues, v.Values)
			}
			var notes []string
			for i, note := range v.Notes {
				if note {
					notes = append(notes, v.Items[i])
				}
			}
			if !reflect.DeepEqual(notes, tt.wantNotes) {
				t.Errorf("wrong notes\nwant:%#v\ngot :%#v", tt.wantNotes, notes)
			}
			if _, got := a.menu.contents(); !reflect.DeepEqual(got, tt.wantContents) {
				t.Errorf("wrong contents\nwant:%#v\ngot :%#v", tt.wantContents, got)
			}
		})
	}
}

func TestAppOpenFailureKeepsState(t *testing.T) {
	t.Parallel()

	a := newTestApp(t, true)
	before := a.Session()
	a.OpenMenu()
	if err := a.Open("/r/missing.nes"); err == nil {
		t.Fatalf("wrong error\nwant:error\ngot :<nil>")
	}
	if a.Session() != before || a.ROMPath() != "/r/fake.nes" {
		t.Errorf("wrong state after failed open\nwant:%v\ngot :%v", "/r/fake.nes", a.ROMPath())
	}
	if !a.MenuVisible() {
		t.Errorf("wrong menu visible after failed open\nwant:true\ngot :false")
	}
	if err := a.Open("/r/fake.nes"); err != nil {
		t.Fatalf("failed to open ROM: %v", err)
	}
	if !a.Running() || a.Session() == before {
		t.Errorf("wrong state after open\nwant running new session\ngot running:%v", a.Running())
	}
}

func TestAppToggleMenu(t *testing.T) {
	t.Parallel()

	a := newTestApp(t, true)
	a.ToggleMenu()
	if !a.MenuVisible() {
		t.Fatalf("wrong menu visible after first toggle\nwant:true\ngot :false")
	}
	a.ToggleMenu()
	if a.MenuVisible() || !a.Running() {
		t.Errorf("wrong state after second toggle\nwant:closed and running\ngot :visible:%v running:%v", a.MenuVisible(), a.Running())
	}
}

func TestAppMenuClosedIgnoresInput(t *testing.T) {
	t.Parallel()

	a := newTestApp(t, true)
	a.Press(MenuKeyEnter)
	a.Point(0)
	a.Click(0)
	if a.MenuVisible() || !a.Running() || a.QuitRequested() {
		t.Errorf("wrong state\nwant:closed, running, no quit\ngot :visible:%v running:%v quit:%v", a.MenuVisible(), a.Running(), a.QuitRequested())
	}
	if v := a.MenuView(10); !reflect.DeepEqual(v, MenuView{}) {
		t.Errorf("wrong view\nwant:%#v\ngot :%#v", MenuView{}, v)
	}
}

func TestAppMenuWithoutROM(t *testing.T) {
	t.Parallel()

	a := newTestApp(t, false)
	want := []string{"ROM を選ぶ...", "設定...", "操作方法...", "終了する"}
	if got := a.MenuView(10).Items; !reflect.DeepEqual(got, want) {
		t.Errorf("wrong items\nwant:%#v\ngot :%#v", want, got)
	}
	if a.Running() {
		t.Errorf("wrong running\nwant:false\ngot :true")
	}
	if err := a.PowerCycle(); err != nil || a.Session() != nil {
		t.Errorf("wrong power cycle without ROM\nwant:<nil>, no session\ngot :%v, %v", err, a.Session())
	}
}

func TestAppPowerCycleFailure(t *testing.T) {
	t.Parallel()

	st := newFakeStorage(map[string]string{"/r/fake.nes": "rom"})
	factory := &switchableFactory{}
	a := NewApp(NewCatalog(factory), st, AppOptions{Controls: testControls, ROMChooser: &fakeChooser{}, Clock: testClock()})
	if err := a.Open("/r/fake.nes"); err != nil {
		t.Fatalf("failed to open ROM: %v", err)
	}
	before := a.Session()
	factory.newErr = errors.New("broken")
	a.OpenMenu()
	a.MenuView(10)
	press(a, keysToPowerCycle...)
	if err := a.TakeError(); err == nil {
		t.Errorf("wrong error\nwant:error\ngot :<nil>")
	}
	if err := a.TakeError(); err != nil {
		t.Errorf("wrong error after take\nwant:<nil>\ngot :%v", err)
	}
	if a.Session() != before || !a.MenuVisible() {
		t.Errorf("wrong state after failed power cycle\nwant:same session, menu visible\ngot :visible:%v", a.MenuVisible())
	}
}

// switchableFactory は newErr をあとから変えられる fakeFactory（.nes を自分のものと判定する）。
type switchableFactory struct {
	newErr error
}

func (f *switchableFactory) System() machine.System { return machine.SystemNES }

func (f *switchableFactory) Extensions() []string { return []string{".nes"} }

func (f *switchableFactory) Detect(name string, rom []byte) bool {
	return fakeFactory{ext: ".nes"}.Detect(name, rom)
}

func (f *switchableFactory) New(rom []byte, opts machine.Options) (machine.Machine, error) {
	return fakeFactory{ext: ".nes", newErr: f.newErr}.New(rom, opts)
}

func TestMenuPageMoveEdges(t *testing.T) {
	t.Parallel()

	newPage := func(labels []string, selectable []bool) *menuPage {
		return &menuPage{title: "t", build: func(p *menuPage) {
			for i, l := range labels {
				var action func()
				if selectable[i] {
					action = func() {}
				}
				p.add(l, action)
			}
		}}
	}
	tests := []struct {
		name       string
		labels     []string
		selectable []bool
		keys       []MenuKey
		rows       int
		wantCursor int
		wantLess   bool
	}{
		{
			name:       "when last items are not selectable, cursor stops at last selectable",
			labels:     []string{"0", "1", "2"},
			selectable: []bool{true, true, false},
			keys:       []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyDown},
			rows:       10,
			wantCursor: 1,
		},
		{
			name:       "when first items are not selectable, cursor starts at first selectable",
			labels:     []string{"h", "h", "back"},
			selectable: []bool{false, false, true},
			rows:       10,
			wantCursor: 2,
		},
		{
			name:       "when page up after scrolling down, cursor goes back and top is shown",
			labels:     []string{"0", "1", "2", "3", "4", "5"},
			selectable: []bool{true, true, true, true, true, true},
			keys:       []MenuKey{MenuKeyPageDown, MenuKeyPageDown, MenuKeyPageUp, MenuKeyPageUp},
			rows:       3,
			wantCursor: 0,
		},
		{
			name:       "when page has no items, keys do nothing",
			labels:     nil,
			selectable: nil,
			keys:       []MenuKey{MenuKeyDown, MenuKeyEnter},
			rows:       3,
			wantCursor: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var m menu
			m.open(newPage(tt.labels, tt.selectable))
			m.view(tt.rows)
			for _, k := range tt.keys {
				m.press(k)
			}
			v := m.view(tt.rows)
			if v.Cursor != tt.wantCursor || v.Less != tt.wantLess {
				t.Errorf("wrong view\nwant:cursor %v less %v\ngot :cursor %v less %v", tt.wantCursor, tt.wantLess, v.Cursor, v.Less)
			}
		})
	}
}

// testClock は 2026-12-11 12:03:04（UTC）で止まった時計。
func testClock() *fakeClock {
	return &fakeClock{now: time.Date(2026, 12, 11, 12, 3, 4, 0, time.UTC)}
}

// TestShowsRemotePause は、AI がゲームを止めたことを画面に出す時機と、人がメニューを開いて閉じるとゲームに戻ることを確かめる。
func TestShowsRemotePause(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		noPause     bool
		after       time.Duration // 止めてから過ぎた時間
		during      func(a *App)  // 時間が過ぎたあとに行うこと
		want        bool
		wantRunning bool
		wantMenu    bool
	}{
		{name: "when not paused, hide", noPause: true, after: time.Hour, wantRunning: true},
		{name: "when just paused, hide not to flicker between scripts", after: remotePauseShownAfter - time.Millisecond},
		{name: "when paused for a while, show", after: remotePauseShownAfter, want: true},
		{name: "when paused again, keep showing", after: remotePauseShownAfter, during: func(a *App) { a.pauseByRemote() }, want: true},
		{name: "when person opens menu, hide and stay paused by menu", after: time.Hour, during: func(a *App) { a.OpenMenu() }, wantMenu: true},
		{
			name:        "when person opens and closes menu, go back to game",
			after:       time.Hour,
			during:      func(a *App) { a.ToggleMenu(); a.ToggleMenu() },
			wantRunning: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newTestApp(t, true)
			now := testClock().now
			a.remote.now = func() time.Time { return now }
			if !tt.noPause {
				a.pauseByRemote()
			}
			now = now.Add(tt.after)
			if tt.during != nil {
				tt.during(a)
			}

			if got := a.ShowsRemotePause(); got != tt.want {
				t.Errorf("wrong shown\nwant:%v\ngot :%v", tt.want, got)
			}
			if a.Running() != tt.wantRunning || a.MenuVisible() != tt.wantMenu {
				t.Errorf("wrong state\nwant:running %v, menu %v\ngot :running %v, menu %v", tt.wantRunning, tt.wantMenu, a.Running(), a.MenuVisible())
			}
		})
	}
}
