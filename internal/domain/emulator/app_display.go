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

// DisplayOverride は表示の設定のうち、上書きするもの。nil の項目は上書きしない。
type DisplayOverride struct {
	// Scale はウィンドウの倍率（1〜MaxWindowScale）。
	Scale *int
	// Fullscreen はフルスクリーンで表示するか。
	Fullscreen *bool
	// ShowFPS は画面の右上に FPS を出すか。
	ShowFPS *bool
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
	return d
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
	return a.limitScale(a.display)
}

// limitScale は d の倍率を、モニタに収まる上限までに絞る。
func (a *App) limitScale(d Display) Display {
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

// ToggleFullscreen はフルスクリーンを切り替える（F11 キーなど）。設定のファイルには、設定のページで「保存する」を選ぶまで書かない。
func (a *App) ToggleFullscreen() {
	a.setDisplay(func(d *Display) { d.Fullscreen = !d.Fullscreen })
}

// setDisplay は表示の設定を変える。設定のファイルには書かない（saveDisplay で書く）。
// 設定のページを開いていれば、項目を作り直して新しい値を出す（F11 で切り替えたとき）。
func (a *App) setDisplay(change func(d *Display)) {
	change(&a.display)
	if a.menu.visible() {
		a.menu.top().rebuild()
	}
}

// DisplayUnsaved は、いま効いている表示の設定が、起動したときに設定のファイルから読んだ値（保存したらその値）と違うかを返す。
// 起動オプションで上書きした項目があれば、起動した直後から違う（起動オプションの値は保存していないため）。
// 倍率はどちらもモニタに収まるように絞ってから比べる（小さいモニタで、設定のファイルの倍率を絞っただけなら変更とみなさない）。
func (a *App) DisplayUnsaved() bool {
	return a.Display() != a.limitScale(a.savedDisplay)
}

// saveDisplay は、いま効いている表示の設定（設定のページに出している値。倍率は絞ったもの）を設定のファイルに書き、
// 結果をメニューの下に知らせる（人が「保存する」を選んだ結果なので、失敗もログだけでなく画面に出す）。
func (a *App) saveDisplay() {
	d := a.Display()
	if a.opts.ConfigPath == "" {
		a.message = "設定のフォルダが分からないので保存できません"
		return
	}
	err := UpdateConfig(a.st, a.opts.ConfigPath, func(c *Config) {
		c.WindowScale, c.Fullscreen, c.ShowFPS = d.Scale, d.Fullscreen, d.ShowFPS
	})
	if err != nil {
		a.addErr(err)
		a.message = "設定を保存できませんでした"
		return
	}
	// 保存した値と、いま効いている値をそろえる（モニタを替えても、絞る前の倍率に戻らないように）
	a.display, a.savedDisplay = d, d
	a.message = "設定を保存しました"
}

// onOff は設定の値を画面に出す文にする。
func onOff(b bool) string {
	if b {
		return "オン"
	}
	return "オフ"
}

// settingsPage はウィンドウの大きさ・フルスクリーン・FPS の表示を変えるページ。選ぶたびに値が切り替わってすぐ効き、
// 「保存する」を選んだときだけ設定のファイルに書く。保存していない変更があれば「保存する」の右端に「未保存」と添える。
// 項目を足すときは、同じ意味の起動オプションも足す（cmd/game-emulator/settings_flags.go、docs/development/coding-rules.md）。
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
		p.sep()
		unsaved := ""
		if a.DisplayUnsaved() {
			unsaved = "未保存"
		}
		p.addKey("保存する", unsaved, a.saveDisplay)
		p.add("戻る", a.menu.back)
	}}
}
