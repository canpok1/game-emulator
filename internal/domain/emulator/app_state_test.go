package emulator

import (
	"errors"
	"fmt"
	"io/fs"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// openStateApp は /r/fake.nes を開いて 3 フレーム進め、メニューを開いた App を作る。files は ROM のほかに置くファイル。
func openStateApp(t *testing.T, files map[string]string) (*App, *fakeStorage) {
	t.Helper()
	all := map[string]string{"/r/fake.nes": "rom"}
	for p, s := range files {
		all[p] = s
	}
	st := newFakeStorage(all)
	a := NewApp(NewCatalog(fakeFactory{system: "nes", ext: ".nes"}), st, AppOptions{Controls: testControls, ROMChooser: &fakeChooser{}, Clock: testClock()})
	if err := a.Open("/r/fake.nes"); err != nil {
		t.Fatalf("failed to open ROM: %v", err)
	}
	for range 3 {
		a.Session().Step(0)
	}
	a.OpenMenu()
	a.MenuView(20)
	return a, st
}

// press は App のメニューで keys を順に押す。
func press(a *App, keys ...MenuKey) {
	for _, k := range keys {
		a.Press(k)
	}
}

// 開いた ROM のメニューで、「ステートを保存する」と「ステートを読み込む...」へ動かすキー。
var (
	keysToSaveState = []MenuKey{MenuKeyDown, MenuKeyEnter}
	keysToLoadState = []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyEnter}
)

func TestAppSaveState(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		files       map[string]string
		writeErr    error
		isDirErr    error
		wantPath    string // 保存されたファイル。空なら保存されない
		wantMessage string
	}{
		{
			name:        "when saved, write ROM name with date next to ROM and show it",
			wantPath:    "/r/fake-20261211-120304.state",
			wantMessage: "ステートを保存しました: fake-20261211-120304.state",
		},
		{
			name:        "when file of same name exists, add number and do not overwrite",
			files:       map[string]string{"/r/fake-20261211-120304.state": "old"},
			wantPath:    "/r/fake-20261211-120304-2.state",
			wantMessage: "ステートを保存しました: fake-20261211-120304-2.state",
		},
		{
			name:        "when existence of file cannot be checked, show reason and do not write",
			isDirErr:    fs.ErrPermission,
			wantMessage: "ステートを保存できません: 権限がありません",
		},
		{
			name:        "when write fails, show reason",
			writeErr:    errors.New("disk full"),
			wantMessage: "ステートを保存できません: 読み書きに失敗しました",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a, st := openStateApp(t, tt.files)
			st.writeErr = tt.writeErr
			st.isDirErr = tt.isDirErr
			press(a, keysToSaveState...)
			v := a.MenuView(20)
			if v.Message != tt.wantMessage || !a.MenuVisible() {
				t.Errorf("wrong message\nwant:%q (menu stays)\ngot :%q (menu:%v)", tt.wantMessage, v.Message, a.MenuVisible())
			}
			if (a.TakeError() != nil) != (tt.wantPath == "") {
				t.Errorf("wrong error\nwant error:%v", tt.wantPath == "")
			}
			if tt.wantPath == "" {
				if len(st.files) != 1 {
					t.Errorf("wrong files\nwant:only ROM\ngot :%d files", len(st.files))
				}
				return
			}
			data, ok := st.files[tt.wantPath]
			if !ok {
				t.Fatalf("state file not written; path: %v", tt.wantPath)
			}
			if err := LoadState(&fakeMachine{}, []byte("rom"), data); err != nil {
				t.Errorf("failed to load saved state: %v", err)
			}
		})
	}
}

func TestAppLoadState(t *testing.T) {
	t.Parallel()

	saved, err := SaveState(&fakeMachine{frames: 1}, []byte("rom"))
	if err != nil {
		t.Fatalf("failed to make state: %v", err)
	}
	other, err := SaveState(&fakeMachine{frames: 1}, []byte("other rom"))
	if err != nil {
		t.Fatalf("failed to make state: %v", err)
	}
	// 手で名前を付けたステートは、どれを読み込んだか分かるようにフレーム数を変える
	byHand, err := SaveState(&fakeMachine{frames: 7}, []byte("rom"))
	if err != nil {
		t.Fatalf("failed to make state: %v", err)
	}
	files := map[string]string{
		"/r/fake-20261210-090000.state":   string(saved),
		"/r/fake-20261211-090000.state":   string(saved),
		"/r/fake-20261211-090000-2.state": "broken",
		"/r/fake-20261201-000000.state":   string(other),
		"/r/fake-b-20261211-090000.state": string(other),  // 別の ROM（fake-b.nes）のステート
		"/r/my-save.STATE":                string(byHand), // 手で名前を付けたステート（拡張子の大文字・小文字は問わない）
		"/r/fake.state.txt":               "",             // 拡張子が .state でないもの
		"/r/fake.sav":                     "",
	}
	newer, err := SaveState(&fakeMachine{frames: 1}, []byte("rom"))
	if err != nil {
		t.Fatalf("failed to make state: %v", err)
	}
	newer = []byte(strings.Replace(string(newer), `"version": 1`, `"version": 99`, 1))
	files["/r/fake-20261111-000000.state"] = string(newer)
	listItems := []string{
		"fake-20261211-090000-2.state", "fake-20261211-090000.state", "fake-20261210-090000.state",
		"fake-20261201-000000.state", "fake-20261111-000000.state",
		"fake-b-20261211-090000.state", "my-save.STATE", "戻る",
	}

	tests := []struct {
		name        string
		files       map[string]string
		keys        []MenuKey // 一覧を開いたあとに押すキー
		wantItems   []string  // メニューが開いていれば、そのときの項目
		wantMessage string
		readDirErr  error
		wantFrames  int // ハードの RunFrame の回数（読み込めば 1 に戻る）
	}{
		{
			name:       "when states exist, list this ROM's dated states newest first, then others by name",
			files:      files,
			wantItems:  listItems,
			wantFrames: 3,
		},
		{
			name:       "when no state exists, show it",
			files:      nil,
			wantItems:  []string{"ステートがありません", "戻る"},
			wantFrames: 3,
		},
		{
			name:       "when state is chosen, ask before loading",
			files:      files,
			keys:       []MenuKey{MenuKeyEnter},
			wantItems:  []string{"いまの進み具合は消えます", "読み込む", "やめる"},
			wantFrames: 3,
		},
		{
			name:       "when loading is confirmed, load state and close menu",
			files:      files,
			keys:       []MenuKey{MenuKeyDown, MenuKeyEnter, MenuKeyEnter},
			wantFrames: 1,
		},
		{
			name:  "when state named by hand is confirmed, load it",
			files: files,
			// 7 番目（0 から数えて 6）の my-save.STATE を選んで読み込む
			keys:       []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyEnter, MenuKeyEnter},
			wantFrames: 7,
		},
		{
			name:  "when state named for another ROM is chosen, show reason and keep game",
			files: files,
			// 6 番目（0 から数えて 5）の fake-b-20261211-090000.state を選ぶ
			keys:        []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyEnter, MenuKeyEnter},
			wantItems:   []string{"いまの進み具合は消えます", "読み込む", "やめる"},
			wantMessage: "fake-b-20261211-090000.state を読み込めません: 別の ROM のステートです",
			wantFrames:  3,
		},
		{
			name:       "when loading is cancelled, go back to list",
			files:      files,
			keys:       []MenuKey{MenuKeyEnter, MenuKeyDown, MenuKeyEnter},
			wantItems:  listItems,
			wantFrames: 3,
		},
		{
			name:        "when state is broken, show reason and keep game",
			files:       files,
			keys:        []MenuKey{MenuKeyEnter, MenuKeyEnter},
			wantItems:   []string{"いまの進み具合は消えます", "読み込む", "やめる"},
			wantMessage: "fake-20261211-090000-2.state を読み込めません: ステートのファイルではないか、壊れています",
			wantFrames:  3,
		},
		{
			name:        "when state is for another ROM, show reason and keep game",
			files:       files,
			keys:        []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyEnter, MenuKeyEnter},
			wantItems:   []string{"いまの進み具合は消えます", "読み込む", "やめる"},
			wantMessage: "fake-20261201-000000.state を読み込めません: 別の ROM のステートです",
			wantFrames:  3,
		},
		{
			name:        "when state is from newer version, show reason and keep game",
			files:       files,
			keys:        []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyEnter, MenuKeyEnter},
			wantItems:   []string{"いまの進み具合は消えます", "読み込む", "やめる"},
			wantMessage: "fake-20261111-000000.state を読み込めません: 新しい版のプログラムで保存したステートです",
			wantFrames:  3,
		},
		{
			name:       "when folder cannot be listed, show it",
			files:      files,
			readDirErr: fs.ErrPermission,
			wantItems:  []string{"フォルダを開けません", "戻る"},
			wantFrames: 3,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a, st := openStateApp(t, tt.files)
			st.readDirErr = tt.readDirErr
			press(a, keysToLoadState...)
			press(a, tt.keys...)
			v := a.MenuView(20)
			if !reflect.DeepEqual(v.Items, tt.wantItems) {
				t.Errorf("wrong items\nwant:%#v\ngot :%#v", tt.wantItems, v.Items)
			}
			if v.Message != tt.wantMessage {
				t.Errorf("wrong message\nwant:%q\ngot :%q", tt.wantMessage, v.Message)
			}
			if got := a.Session().Machine().(*fakeMachine).frames; got != tt.wantFrames {
				t.Errorf("wrong frames\nwant:%d\ngot :%d", tt.wantFrames, got)
			}
		})
	}
}

func TestParseStateName(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 12, 11, 12, 3, 4, 0, time.UTC)
	tests := []struct {
		name   string
		file   string
		wantAt time.Time
		wantN  int
		wantOK bool
	}{
		{name: "when name has ROM name and date, return date and 1", file: "a-20261211-120304.state", wantAt: at, wantN: 1, wantOK: true},
		{name: "when name has number after date, return it", file: "a-20261211-120304-12.state", wantAt: at, wantN: 12, wantOK: true},
		{name: "when extension is upper case, return date and 1", file: "a-20261211-120304.STATE", wantAt: at, wantN: 1, wantOK: true},
		{name: "when name is for another ROM with hyphen, not ok", file: "a-b-20261211-120304.state"},
		{name: "when date is broken, not ok", file: "a-20261399-120304.state"},
		{name: "when extension differs, not ok", file: "a-20261211-120304.sav"},
		{name: "when something follows date, not ok", file: "a-20261211-120304x.state"},
		{name: "when number is 1, not ok", file: "a-20261211-120304-1.state"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			gotAt, gotN, ok := parseStateName(tt.file, "a-")
			if ok != tt.wantOK || !gotAt.Equal(tt.wantAt) || gotN != tt.wantN {
				t.Errorf("wrong result\nwant:%v %d %v\ngot :%v %d %v", tt.wantAt, tt.wantN, tt.wantOK, gotAt, gotN, ok)
			}
		})
	}
}

func TestStateErrorReason(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  error
		want string
	}{
		{name: "when state is for another ROM, say so", err: machine.ErrStateForAnotherROM, want: "別の ROM のステートです"},
		{name: "when state is for another system, say another ROM", err: errStateForAnotherSystem, want: "別の ROM のステートです"},
		{name: "when version is newer, say so", err: errStateVersion, want: "新しい版のプログラムで保存したステートです"},
		{name: "when version is too old, say so", err: machine.ErrStateTooOld, want: "古い版のプログラムで保存したステートで、もう読めません"},
		{name: "when file does not exist, say so", err: fs.ErrNotExist, want: "ファイルがありません"},
		{name: "when permission is denied, say so", err: fs.ErrPermission, want: "権限がありません"},
		{name: "when broken, say so", err: errStateFormat, want: "ステートのファイルではないか、壊れています"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := stateErrorReason(fmt.Errorf("wrapped: %w", tt.err)); got != tt.want {
				t.Errorf("wrong reason\nwant:%q\ngot :%q", tt.want, got)
			}
		})
	}
}

func TestAppStateWithoutROMOrClock(t *testing.T) {
	t.Parallel()

	a := NewApp(NewCatalog(fakeFactory{system: "nes", ext: ".nes"}), newFakeStorage(map[string]string{"/r/fake.nes": "rom"}), AppOptions{})
	if path, err := a.SaveState(); path != "" || err != nil {
		t.Errorf("wrong save without ROM\nwant:\"\", <nil>\ngot :%q, %v", path, err)
	}
	if err := a.LoadState("/r/x.state"); err != nil {
		t.Errorf("wrong load without ROM\nwant:<nil>\ngot :%v", err)
	}
	if err := a.Open("/r/fake.nes"); err != nil {
		t.Fatalf("failed to open ROM: %v", err)
	}
	a.OpenMenu()
	want := []string{"ゲームに戻る", "ステートを読み込む...", "自動操作スクリプトを再生...", "速さ", "電源を入れ直す", "別の ROM を開く...", "設定...", "操作方法...", "終了する"}
	if got := a.MenuView(20).Items; !reflect.DeepEqual(got, want) {
		t.Errorf("wrong items without clock\nwant:%#v\ngot :%#v", want, got)
	}
	if path, err := a.SaveState(); path != "" || err != nil {
		t.Errorf("wrong save without clock\nwant:\"\", <nil>\ngot :%q, %v", path, err)
	}
}
