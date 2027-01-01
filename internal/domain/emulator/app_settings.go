package emulator

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

// 設定のページ（メニューの「設定...」）。表示の設定（app_display.go）・ボタンの割り当て（app_bindings.go）と常時録画の設定（app_always_record.go）を変える。
// 選ぶたびに値が切り替わってすぐ効き、「保存する」を選んだときだけ設定のファイルに書く。
// 項目を足すときは、同じ意味の起動オプションも足す（cmd/game-emulator/settings_flags.go、docs/development/coding-rules.md）。
// ボタンの割り当ては例外で、起動オプションは作らない（coding-rules.md）。

// SettingsUnsaved は、いま効いている設定が、起動したときに設定のファイルから読んだ値（保存したらその値）と違うかを返す。
// 起動オプションで上書きした項目があれば、起動した直後から違う（起動オプションの値は保存していないため）。
// 倍率はどちらもモニタに収まるように絞ってから比べる（小さいモニタで、設定のファイルの倍率を絞っただけなら変更とみなさない）。
// 常時録画の項目を出していないとき（CanAlwaysRecord が false）は、常時録画の設定は比べない。
func (a *App) SettingsUnsaved() bool {
	return a.Display() != a.limitScale(a.savedDisplay) || (a.CanAlwaysRecord() && a.always != a.savedAlways) ||
		!a.bindings.Equal(a.savedBindings)
}

// saveSettings は、いま効いている設定（設定のページに出している値。倍率は絞ったもの）を設定のファイルに書き、
// 結果をメニューの下に知らせる（人が「保存する」を選んだ結果なので、失敗もログだけでなく画面に出す）。
// 起動オプションで上書きした値も、設定のページに出ているので書く。常時録画の項目を出していないときは、常時録画の設定は書き換えない。
func (a *App) saveSettings() {
	d, r := a.Display(), a.always
	if !a.CanAlwaysRecord() {
		r = a.savedAlways
	}
	if a.opts.ConfigPath == "" {
		a.message = "設定のフォルダが分からないので保存できません"
		return
	}
	err := UpdateConfig(a.st, a.opts.ConfigPath, func(c *Config) {
		c.WindowScale, c.Fullscreen, c.ShowFPS, c.InfoPanel = d.Scale, d.Fullscreen, d.ShowFPS, d.InfoPanel
		c.AlwaysRecord, c.AlwaysRecordMinutes, c.AlwaysRecordKeep = r.On, r.Minutes, r.Keep
		// 割り当ては、変えた種類だけ書く（設定のファイルを手で書き換えた割り当てを、ほかの設定の保存で消さないように）
		if !a.bindings.Keyboard.equal(a.savedBindings.Keyboard) {
			c.KeyBindings = bindingsToConfig(a.bindings.Keyboard, a.defaultInputBindings(InputKeyboard))
		}
		if !a.bindings.Gamepad.equal(a.savedBindings.Gamepad) {
			c.GamepadBindings = bindingsToConfig(a.bindings.Gamepad, a.defaultInputBindings(InputGamepad))
		}
	})
	if err != nil {
		a.addErr(err)
		a.message = "設定を保存できませんでした"
		return
	}
	// 保存した値と、いま効いている値をそろえる（モニタを替えても、絞る前の倍率に戻らないように）
	a.display, a.savedDisplay = d, d
	a.always, a.savedAlways = r, r
	a.savedBindings = a.bindings
	a.message = "設定を保存しました"
}

// onOff は設定の値を画面に出す文にする。
func onOff(b bool) string {
	if b {
		return "オン"
	}
	return "オフ"
}

// settingsPage は設定のページ。保存していない変更があれば「保存する」の右端に「未保存」と添える。
// 常時録画の項目は、常時録画ができるとき（CanAlwaysRecord）だけ出す。
func (a *App) settingsPage() *menuPage {
	return &menuPage{title: "設定", build: func(p *menuPage) {
		now := a.Display()
		p.addValue("ウィンドウの大きさ", strconv.Itoa(now.Scale)+" 倍", "", func() {
			// 1 → 2 → … → 上限 → 1 と回す
			next := now.Scale%a.maxScale() + 1
			a.setDisplay(func(d *Display) { d.Scale = next })
		})
		p.addValue("フルスクリーン", onOff(now.Fullscreen), a.opts.Keys.Fullscreen, a.ToggleFullscreen)
		p.addValue("FPS を表示", onOff(now.ShowFPS), "", func() { a.setDisplay(func(d *Display) { d.ShowFPS = !d.ShowFPS }) })
		if a.opts.InfoPanelAlways {
			// 設定に関わらず出しているので、選べない行にする
			p.addValue("情報パネルを表示", "常にオン", "", nil)
		} else {
			p.addValue("情報パネルを表示", onOff(now.InfoPanel), "", func() { a.setDisplay(func(d *Display) { d.InfoPanel = !d.InfoPanel }) })
		}
		if a.CanAlwaysRecord() {
			a.addAlwaysRecordItems(p)
		}
		p.sep()
		p.add("ボタンの割り当て...", func() { a.menu.push(a.bindingsPage()) })
		p.sep()
		unsaved := ""
		if a.SettingsUnsaved() {
			unsaved = "未保存"
		}
		p.addKey("保存する", unsaved, a.saveSettings)
		p.add("戻る", a.menu.back)
	}}
}

// addAlwaysRecordItems は設定のページに常時録画の項目と、保存先のフォルダを足す。action が nil の項目は選べない行になる。
func (a *App) addAlwaysRecordItems(p *menuPage) {
	r := a.always
	p.sep()
	p.addValue("常時録画", onOff(r.On), "", func() { a.setAlwaysRecord(func(r *AlwaysRecord) { r.On = !r.On }) })
	p.addValue("1ファイルの長さ", strconv.Itoa(r.Minutes)+" 分", "", func() {
		a.setAlwaysRecord(func(r *AlwaysRecord) { r.Minutes = nextMinutes(r.Minutes) })
	})
	p.addValue("残す世代", strconv.Itoa(r.Keep), "", func() {
		// 1 → 2 → … → 上限 → 1 と回す
		a.setAlwaysRecord(func(r *AlwaysRecord) { r.Keep = r.Keep%MaxAlwaysRecordKeep + 1 })
	})
	// パスは長く、ウィンドウが小さいと右が切れるので、パスとは別の行に、ファイルマネージャで開く項目を置く
	if a.opts.Folders != nil {
		p.add("保存先のフォルダを開く", a.openAlwaysRecordDir)
	} else {
		p.add("保存先:", nil)
	}
	p.addNote("  " + a.shortPath(a.opts.AlwaysRecordDir))
}

// shortPath は path がホームのフォルダの中なら、ホームの部分を ~ にして短くする（メニューに収まりやすくするため）。
func (a *App) shortPath(path string) string {
	home := a.opts.HomeDir
	if home == "" {
		return path
	}
	if rel, err := filepath.Rel(home, path); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return filepath.Join("~", rel)
	}
	return path
}

// openAlwaysRecordDir は常時録画の保存先を、まだ無ければ作ってから、ファイルマネージャで開く。開けなければメニューの下に出す。
func (a *App) openAlwaysRecordDir() {
	dir := a.opts.AlwaysRecordDir
	if err := a.st.MkdirAll(dir); err != nil {
		a.addErr(fmt.Errorf("failed to open always recording dir, dir cannot be made; dir: %v: %w", dir, err))
		a.message = "保存先のフォルダを開けませんでした"
		return
	}
	if err := a.opts.Folders.OpenFolder(dir); err != nil {
		a.addErr(fmt.Errorf("failed to open always recording dir, file manager cannot open it; dir: %v: %w", dir, err))
		a.message = "保存先のフォルダを開けませんでした"
	}
}
