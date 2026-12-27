package emulator

import (
	"reflect"
	"testing"
)

func TestAppCycleSpeed(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		noROM bool
		count int
		after func(t *testing.T, a *App) // 切り替えたあとに行うこと
		want  int
	}{
		{name: "when app starts, speed is 1", count: 0, want: 1},
		{name: "when cycled once, speed is 2", count: 1, want: 2},
		{name: "when cycled twice, speed is 4", count: 2, want: 4},
		{name: "when cycled three times, speed returns to 1", count: 3, want: 1},
		{name: "when ROM is not open, speed does not change", noROM: true, count: 1, want: 1},
		{
			name:  "when power is cycled, speed is kept",
			count: 1,
			after: func(t *testing.T, a *App) {
				t.Helper()
				if err := a.PowerCycle(); err != nil {
					t.Fatalf("failed to power cycle: %v", err)
				}
			},
			want: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := NewApp(NewCatalog(fakeFactory{system: "nes", ext: ".nes"}), newFakeStorage(map[string]string{"/g/a.nes": "rom"}), AppOptions{})
			if !tt.noROM {
				if err := a.Open("/g/a.nes"); err != nil {
					t.Fatalf("failed to open ROM: %v", err)
				}
			}
			for range tt.count {
				a.CycleSpeed()
			}
			if tt.after != nil {
				tt.after(t, a)
			}
			if got := a.Speed(); got != tt.want {
				t.Errorf("wrong speed\nwant:%d\ngot :%d", tt.want, got)
			}
		})
	}
}

func TestAppCycleSpeedWhileChoosingROM(t *testing.T) {
	t.Parallel()

	a := NewApp(NewCatalog(fakeFactory{system: "nes", ext: ".nes"}), newFakeStorage(map[string]string{"/g/a.nes": "rom"}), AppOptions{})
	if err := a.Open("/g/a.nes"); err != nil {
		t.Fatalf("failed to open ROM: %v", err)
	}
	a.choosing = &choosing{}
	a.CycleSpeed()
	if got := a.Speed(); got != 1 {
		t.Errorf("wrong speed\nwant:1\ngot :%d", got)
	}
}

// TestAppSpeedMenuItem は、メニューの「速さ」を選ぶか、メニューを開いたまま F8 キーを押すと、項目の値がすぐ変わるかを確かめる。
func TestAppSpeedMenuItem(t *testing.T) {
	t.Parallel()

	a := NewApp(NewCatalog(fakeFactory{system: "nes", ext: ".nes"}), newFakeStorage(map[string]string{"/g/a.nes": "rom"}),
		AppOptions{Keys: ShortcutKeys{Speed: "F8"}})
	if err := a.Open("/g/a.nes"); err != nil {
		t.Fatalf("failed to open ROM: %v", err)
	}
	a.OpenMenu()
	// ゲームに戻る → ステートを読み込む... → 自動操作スクリプトを再生... → 速さ
	const row = 3
	value := func() []string {
		v := a.MenuView(20)
		return []string{v.Items[row], v.Values[row], v.Keys[row]}
	}
	got := [][]string{value()}
	press(a, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyEnter)
	got = append(got, value())
	a.CycleSpeed()
	got = append(got, value())
	want := [][]string{{"速さ", "等速", "F8"}, {"速さ", "2 倍", "F8"}, {"速さ", "4 倍", "F8"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("wrong menu items\nwant:%v\ngot :%v", want, got)
	}
}
