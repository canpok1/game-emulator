package emulator

import "strconv"

// ウィンドウの大きさ（ハードの画面の何倍か）の決まり。
const (
	// DefaultWindowScale は設定で決めていないときの倍率。
	DefaultWindowScale = 2
	// MaxWindowScale は設定で選べる倍率の上限。モニタに収まらない倍率は SetMaxWindowScale でさらに絞る。
	MaxWindowScale = 4
)

// Display はウィンドウの表示の設定。インフラ層は毎ティック App.Display を見て、変わっていればウィンドウに映す。
type Display struct {
	// Scale はウィンドウの大きさを、ハードの画面の何倍にするか。
	Scale int
	// Fullscreen はフルスクリーンで表示するか。
	Fullscreen bool
	// ShowFPS は画面の右上に FPS を出すか。
	ShowFPS bool
}

// displayFromConfig は設定から表示の設定を作る。倍率が範囲外なら DefaultWindowScale にする。
func displayFromConfig(c *Config) Display {
	d := Display{Scale: c.WindowScale, Fullscreen: c.Fullscreen, ShowFPS: c.ShowFPS}
	if d.Scale < 1 || d.Scale > MaxWindowScale {
		d.Scale = DefaultWindowScale
	}
	return d
}

// Display はいまの表示の設定を返す。倍率は SetMaxWindowScale で決めた上限を超えない。
func (a *App) Display() Display {
	d := a.display
	d.Scale = min(d.Scale, a.maxScale())
	return d
}

// SetMaxWindowScale はモニタに収まる倍率の上限を決める（インフラ層がモニタの大きさから決める）。1 未満なら 1 にする。
func (a *App) SetMaxWindowScale(n int) {
	a.maxWindowScale = max(1, n)
}

// maxScale は選べる倍率の上限。
func (a *App) maxScale() int {
	if a.maxWindowScale == 0 {
		return MaxWindowScale
	}
	return min(MaxWindowScale, a.maxWindowScale)
}

// ToggleFullscreen はフルスクリーンを切り替えて、設定に覚える（F11 キーなど）。
func (a *App) ToggleFullscreen() {
	a.setDisplay(func(d *Display) { d.Fullscreen = !d.Fullscreen })
}

// setDisplay は表示の設定を変えて、設定のファイルに覚える。
// 設定のページを開いていれば、項目を作り直して新しい値を出す（F11 で切り替えたとき）。
func (a *App) setDisplay(change func(d *Display)) {
	change(&a.display)
	d := a.display
	a.updateConfig(func(c *Config) {
		c.WindowScale, c.Fullscreen, c.ShowFPS = d.Scale, d.Fullscreen, d.ShowFPS
	})
	if a.menu.visible() {
		a.menu.top().rebuild()
	}
}

// onOff は設定の値を画面に出す文にする。
func onOff(b bool) string {
	if b {
		return "オン"
	}
	return "オフ"
}

// settingsPage はウィンドウの大きさ・フルスクリーン・FPS の表示を変えるページ。選ぶたびに値が切り替わり、すぐ設定に覚える。
func (a *App) settingsPage() *menuPage {
	return &menuPage{title: "設定", build: func(p *menuPage) {
		now := a.Display()
		p.add("ウィンドウの大きさ: "+strconv.Itoa(now.Scale)+" 倍", func() {
			// 1 → 2 → … → 上限 → 1 と回す
			next := now.Scale%a.maxScale() + 1
			a.setDisplay(func(d *Display) { d.Scale = next })
		})
		p.addKey("フルスクリーン: "+onOff(now.Fullscreen), a.opts.Keys.Fullscreen, a.ToggleFullscreen)
		p.add("FPS を表示: "+onOff(now.ShowFPS), func() { a.setDisplay(func(d *Display) { d.ShowFPS = !d.ShowFPS }) })
		p.add("戻る", a.menu.back)
	}}
}
