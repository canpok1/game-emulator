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
		setup func(a *App) // 切り替える前に行うこと
		count int
		after func(t *testing.T, a *App) // 切り替えたあとに行うこと
		want  int
	}{
		{name: "when app starts, speed is 1", count: 0, want: 1},
		{name: "when cycled once, speed is 2", count: 1, want: 2},
		{name: "when cycled twice, speed is 4", count: 2, want: 4},
		{name: "when cycled three times, speed is 8", count: 3, want: 8},
		{name: "when cycled four times, speed is 20", count: 4, want: 20},
		{name: "when cycled five times, speed returns to 1", count: 5, want: 1},
		{name: "when ROM is not open, speed does not change", noROM: true, count: 1, want: 1},
		{
			name:  "when file chooser is shown, speed does not change",
			setup: func(a *App) { a.choosing = &choosing{} },
			count: 1,
			want:  1,
		},
		{
			name:  "when another ROM is opened, speed is kept",
			count: 1,
			after: func(t *testing.T, a *App) {
				t.Helper()
				if err := a.Open("/g/b.nes"); err != nil {
					t.Fatalf("failed to open another ROM: %v", err)
				}
			},
			want: 2,
		},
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

			a := NewApp(NewCatalog(fakeFactory{system: "nes", ext: ".nes"}), newFakeStorage(map[string]string{"/g/a.nes": "rom", "/g/b.nes": "rom2"}), AppOptions{})
			if !tt.noROM {
				if err := a.Open("/g/a.nes"); err != nil {
					t.Fatalf("failed to open ROM: %v", err)
				}
			}
			if tt.setup != nil {
				tt.setup(a)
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

// TestAppSpeedMenuItem は、メニューの「速さ」を選ぶか、メニューを開いたまま F8 キーを押すと、項目の値がすぐ変わるかを確かめる。
func TestAppSpeedMenuItem(t *testing.T) {
	t.Parallel()

	choose := func(a *App) {
		// ゲームに戻る → ステートを読み込む... → 自動操作スクリプトを再生... → 速さ
		press(a, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyEnter)
	}
	tests := []struct {
		name string
		op   func(a *App) // メニューを開いたあとに行うこと
		want string       // 「速さ」の値
	}{
		{name: "when menu is opened, show normal speed", op: func(*App) {}, want: "等速"},
		{name: "when item is chosen, show next speed", op: choose, want: "2 倍"},
		{name: "when key is pressed with menu open, show next speed", op: (*App).CycleSpeed, want: "2 倍"},
		{name: "when item is chosen and key is pressed, show speed after next", op: func(a *App) { choose(a); a.CycleSpeed() }, want: "4 倍"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := NewApp(NewCatalog(fakeFactory{system: "nes", ext: ".nes"}), newFakeStorage(map[string]string{"/g/a.nes": "rom"}),
				AppOptions{Keys: ShortcutKeys{Speed: "F8"}})
			if err := a.Open("/g/a.nes"); err != nil {
				t.Fatalf("failed to open ROM: %v", err)
			}
			a.OpenMenu()
			tt.op(a)
			const row = 3
			v := a.MenuView(20)
			got, want := []string{v.Items[row], v.Values[row], v.Keys[row]}, []string{"速さ", tt.want, "F8"}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("wrong menu item\nwant:%q\ngot :%q", want, got)
			}
		})
	}
}
