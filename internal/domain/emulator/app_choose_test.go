package emulator

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"testing/synctest"
)

// fakeChooser はファイルを選ぶ画面の偽物。path と err を返す。wait が true なら ctx が終わるまで選び終えない。
type fakeChooser struct {
	path string
	err  error
	wait bool

	calls int
	dir   string
	exts  []string
}

func (f *fakeChooser) ChooseROM(ctx context.Context, dir string, exts []string) (string, error) {
	f.calls++
	f.dir, f.exts = dir, exts
	if f.wait {
		<-ctx.Done()
		return "", ctx.Err() //nolint:wrapcheck // 偽物なのでそのまま返す
	}
	return f.path, f.err
}

func TestAppChooseROM(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		chooser     fakeChooser
		wantROM     string
		wantMenu    bool
		wantMessage string
		wantErr     bool // TakeError でエラーが返る
	}{
		{name: "when ROM is chosen, open it and close menu", chooser: fakeChooser{path: "/g/a.nes"}, wantROM: "/g/a.nes"},
		{
			name: "when chosen ROM cannot be opened, show reason", chooser: fakeChooser{path: "/g/bad.nes"},
			wantMenu: true, wantMessage: "bad.nes を開けません: 対応していない形式です", wantErr: true,
		},
		{name: "when canceled, stay on menu without message", chooser: fakeChooser{err: ErrChooseCanceled}, wantMenu: true},
		{
			name: "when chooser is unavailable, tell what to install", chooser: fakeChooser{err: ErrChooserUnavailable},
			wantMenu: true, wantMessage: "選ぶ画面を出すには zenity を入れてください", wantErr: true,
		},
		{
			name: "when chooser fails, show that it could not be opened", chooser: fakeChooser{err: errFakeState},
			wantMenu: true, wantMessage: "ROM を選ぶ画面を開けませんでした", wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				st := newFakeStorage(map[string]string{"/g/a.nes": "rom", "/g/bad.nes": "bad"})
				a := NewApp(NewCatalog(badROMFactory{}), st, AppOptions{ROMChooser: &tt.chooser, HomeDir: "/home"})
				a.Press(MenuKeyEnter)
				synctest.Wait()
				a.CollectChosenROM()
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
		})
	}
}

func TestAppChooseROMOnlyOnce(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		chooser := &fakeChooser{wait: true}
		a := NewApp(NewCatalog(badROMFactory{}), newFakeStorage(nil), AppOptions{ROMChooser: chooser, HomeDir: "/home"})
		a.Press(MenuKeyEnter)
		synctest.Wait()
		a.CollectChosenROM()
		// 選ぶ画面を出しているあいだにもう一度選んでも、2 つ目は出さない
		a.Press(MenuKeyEnter)
		synctest.Wait()
		if chooser.calls != 1 {
			t.Errorf("wrong number of choosers\nwant:%v\ngot :%v", 1, chooser.calls)
		}
		if got, want := a.MenuView(20).Message, "ROM を選ぶ画面を開いています"; got != want {
			t.Errorf("wrong message\nwant:%q\ngot :%q", want, got)
		}
		// 終わるときに画面を閉じる。閉じなければ goroutine が残り、synctest が失敗にする
		a.Close()
	})
}

func TestAppChooseROMAgain(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		chooser := &fakeChooser{err: ErrChooseCanceled}
		a := NewApp(NewCatalog(badROMFactory{}), newFakeStorage(nil), AppOptions{ROMChooser: chooser, HomeDir: "/home"})
		for want := 1; want <= 2; want++ {
			a.Press(MenuKeyEnter)
			synctest.Wait()
			a.CollectChosenROM()
			if chooser.calls != want {
				t.Errorf("wrong number of choosers\nwant:%v\ngot :%v", want, chooser.calls)
			}
		}
	})
}

func TestAppChooseROMClosedByOtherROM(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		st := newFakeStorage(map[string]string{"/g/a.nes": "rom"})
		a := NewApp(NewCatalog(badROMFactory{}), st, AppOptions{ROMChooser: &fakeChooser{wait: true}, HomeDir: "/home"})
		a.Press(MenuKeyEnter)
		if err := a.Open("/g/a.nes"); err != nil {
			t.Fatalf("failed to open ROM: %v", err)
		}
		// 別の方法で ROM を開いたら、選ぶ画面は閉じて、その結果は使わない
		synctest.Wait()
		a.CollectChosenROM()
		if a.ROMPath() != "/g/a.nes" || a.TakeError() != nil {
			t.Errorf("wrong ROM\nwant:%q\ngot :%q", "/g/a.nes", a.ROMPath())
		}
	})
}

func TestAppWithoutROMChooser(t *testing.T) {
	t.Parallel()

	a := NewApp(NewCatalog(badROMFactory{}), newFakeStorage(nil), AppOptions{HomeDir: "/home"})
	for _, item := range a.MenuView(20).Items {
		if item == "ROM を選ぶ..." {
			t.Errorf("wrong menu\nwant:%v\ngot :%q", "no chooser item", item)
		}
	}
}

func TestAppChooseStart(t *testing.T) {
	t.Parallel()

	files := map[string]string{"/open/a.nes": "rom", "/dir/b.nes": "rom", "/recent/c.nes": "rom"}
	tests := []struct {
		name   string
		config string
		open   string
		want   string
	}{
		{name: "when ROM is open, start from its folder", config: `{"rom_dir":"/dir"}`, open: "/open/a.nes", want: "/open"},
		{name: "when ROM folder is set, start from it", config: `{"rom_dir":"/dir","recent_roms":["/recent/c.nes"]}`, want: "/dir"},
		{name: "when ROM folder is gone, start from folder of previous ROM", config: `{"rom_dir":"/gone","recent_roms":["/recent/c.nes"]}`, want: "/recent"},
		{name: "when nothing is remembered, start from home", config: `{}`, want: "/home"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				st := newFakeStorage(files)
				st.files[testConfigPath] = []byte(tt.config)
				chooser := &fakeChooser{err: errors.New("not chosen")}
				a := NewApp(NewCatalog(badROMFactory{}), st, AppOptions{ROMChooser: chooser, ConfigPath: testConfigPath, HomeDir: "/home"})
				if tt.open != "" {
					if err := a.Open(tt.open); err != nil {
						t.Fatalf("failed to open ROM: %v", err)
					}
				}
				a.chooseROMAction()
				synctest.Wait()
				if want := []string{".nes"}; chooser.dir != tt.want || !reflect.DeepEqual(chooser.exts, want) {
					t.Errorf("wrong chooser args\nwant:%q %q\ngot :%q %q", tt.want, want, chooser.dir, chooser.exts)
				}
			})
		})
	}
}
