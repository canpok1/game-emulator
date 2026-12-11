package emulator

import (
	"reflect"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// newTestApp は fake.nes を開ける App を作る。open が true なら開いておく。
func newTestApp(t *testing.T, open bool) *App {
	t.Helper()
	st := newFakeStorage(map[string]string{"/r/fake.nes": "rom"})
	a := NewApp(NewCatalog(fakeFactory{system: machine.SystemNES, ext: ".nes"}), st, machine.Options{})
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
		wantFrames  int // 操作のあとの Session の Step の回数（電源を入れ直すと 0 になる）
		wantTitle   string
	}{
		{
			name:        "when menu is opened, game stops",
			keys:        nil,
			wantVisible: true,
			wantFrames:  3,
			wantTitle:   "メニュー",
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
			keys:        []MenuKey{MenuKeyDown, MenuKeyEnter},
			wantRunning: true,
			wantFrames:  0,
		},
		{
			name:        "when controls is chosen, controls page opens",
			keys:        []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyEnter},
			wantVisible: true,
			wantFrames:  3,
			wantTitle:   "操作方法",
		},
		{
			name:        "when back key is pressed on controls page, first page shows again",
			keys:        []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyEnter, MenuKeyBack},
			wantVisible: true,
			wantFrames:  3,
			wantTitle:   "メニュー",
		},
		{
			name:        "when quit is chosen, quit is requested",
			keys:        []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyEnter},
			wantVisible: true,
			wantQuit:    true,
			wantFrames:  3,
			wantTitle:   "メニュー",
		},
		{
			name:        "when cursor goes past last item, it stays at last",
			keys:        []MenuKey{MenuKeyPageDown, MenuKeyDown, MenuKeyEnter},
			wantVisible: true,
			wantQuit:    true,
			wantFrames:  3,
			wantTitle:   "メニュー",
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
			wantTitle:  "メニュー",
		},
		{
			name:       "when mouse points outside items, cursor stays",
			point:      10,
			click:      -1,
			wantCursor: 0,
			wantTitle:  "メニュー",
		},
		{
			name:        "when first row is clicked, game runs",
			point:       -1,
			click:       0,
			wantRunning: true,
		},
		{
			name:       "when third row is clicked, controls page opens",
			point:      -1,
			click:      2,
			wantCursor: 9,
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
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong view\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}
