package emulator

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
	// ShowFPS は FPS を出すか（情報パネルがあればその中、無ければ画面の右上）。
	ShowFPS bool
	// InfoPanel は、FPS・録画中などの状態をゲームの画面に重ねずに出す情報パネルを、画面の下に足すか。
	InfoPanel bool
}

// DisplayOverride は表示の設定のうち、上書きするもの。nil の項目は上書きしない。
type DisplayOverride struct {
	// Scale はウィンドウの倍率（1〜MaxWindowScale）。
	Scale *int
	// Fullscreen はフルスクリーンで表示するか。
	Fullscreen *bool
	// ShowFPS は FPS を出すか（情報パネルがあればその中、無ければ画面の右上）。
	ShowFPS *bool
	// InfoPanel は画面の下に情報パネルを足すか。
	InfoPanel *bool
}

// apply は d を o で上書きした表示の設定を返す。
func (o DisplayOverride) apply(d Display) Display {
	if o.Scale != nil {
		d.Scale = *o.Scale
	}
	if o.Fullscreen != nil {
		d.Fullscreen = *o.Fullscreen
	}
	if o.ShowFPS != nil {
		d.ShowFPS = *o.ShowFPS
	}
	if o.InfoPanel != nil {
		d.InfoPanel = *o.InfoPanel
	}
	return d
}

// displayFromConfig は設定から表示の設定を作る。倍率が範囲外なら DefaultWindowScale にする。
func displayFromConfig(c *Config) Display {
	d := Display{Scale: c.WindowScale, Fullscreen: c.Fullscreen, ShowFPS: c.ShowFPS, InfoPanel: c.InfoPanel}
	if d.Scale < 1 || d.Scale > MaxWindowScale {
		d.Scale = DefaultWindowScale
	}
	return d
}

// Display はいまの表示の設定を返す。倍率は SetMaxWindowScale で決めた上限を超えない。
func (a *App) Display() Display {
	return a.limitScale(a.display)
}

// limitScale は d の倍率を、モニタに収まる上限までに絞る。
func (a *App) limitScale(d Display) Display {
	d.Scale = min(d.Scale, a.maxScale())
	return d
}

// SetMaxWindowScale はモニタに収まる倍率の上限を決める（インフラ層がモニタの大きさから決める）。1 未満なら 1 にする。
// 上限が変わったときに設定のページを開いていれば、項目を作り直して、絞ったあとの倍率を出す。
func (a *App) SetMaxWindowScale(n int) {
	n = max(1, n)
	if n == a.maxWindowScale {
		return
	}
	a.maxWindowScale = n
	if a.menu.visible() {
		a.menu.top().rebuild()
	}
}

// maxScale は選べる倍率の上限。
func (a *App) maxScale() int {
	if a.maxWindowScale == 0 {
		return MaxWindowScale
	}
	return min(MaxWindowScale, a.maxWindowScale)
}

// ToggleFullscreen はフルスクリーンを切り替える（F11 キーなど）。設定のファイルには、設定のページで「保存する」を選ぶまで書かない。
// ファイルを選ぶ画面を出しているあいだは何もしない。
func (a *App) ToggleFullscreen() {
	if a.ChoosingROM() {
		return
	}
	a.setDisplay(func(d *Display) { d.Fullscreen = !d.Fullscreen })
}

// setDisplay は表示の設定を変える。設定のファイルには書かない（saveSettings で書く）。
// 設定のページを開いていれば、項目を作り直して新しい値を出す（F11 で切り替えたとき）。
func (a *App) setDisplay(change func(d *Display)) {
	change(&a.display)
	if a.menu.visible() {
		a.menu.top().rebuild()
	}
}
