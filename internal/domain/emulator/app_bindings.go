package emulator

import (
	"slices"
	"strings"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// 設定のページの「ボタンの割り当て...」。一覧で論理ボタンを選ぶと、ページを移らずにその行で入力を待ち、押した入力をその行に順に並べる。決定すると、その論理ボタンの割り当てを
// 押した入力だけに置き換える。割り当てた時点で効き、設定のファイルに書くのは設定のページで「保存する」を選んだときだけ（ほかの設定と同じ）。

// InputKind は人の入力の種類。
type InputKind int

// 人の入力の種類。
const (
	// InputKeyboard はキーボード。
	InputKeyboard InputKind = iota + 1
	// InputGamepad はゲームパッド。
	InputGamepad
)

// CaptureTimeoutTicks は、入力を待っているあいだ最後に押してから（何も押していなければ待ち始めてから）、何も押されなければ決定するまでの
// ティック数（1 秒 60 ティックで約 5 秒）。ゲームパッドだけで操作しているときにも決定できるようにする。インフラ層が数えて FinishCapture を呼ぶ。
const CaptureTimeoutTicks = 300

// capture は割り当てる入力を待っているところ。
type capture struct {
	kind   InputKind
	button machine.Button
	names  []string  // 押した入力の名前（InputNames でそろえたもの）。押した順
	page   *menuPage // 入力を待っている一覧のページ。メニューがほかのページへ移ったら、もう待たない
}

// Capturing は、割り当てる入力を待っているか（一覧で論理ボタンを選んだあと）と、待っている入力の種類を返す。
// 待っているあいだ、インフラ層はメニューの操作をせず、押された入力の名前を Capture で渡し、決定の操作で FinishCapture を呼ぶ。
// メニューが閉じたか、入力を待っている一覧から移っていたら、待つのをやめて false を返す。
func (a *App) Capturing() (InputKind, bool) {
	if a.capture == nil || !a.menu.visible() || a.menu.top() != a.capture.page {
		a.capture = nil
		return 0, false
	}
	return a.capture.kind, true
}

// Capture は（入力を待っているときに押された）入力 name（インフラ層が決める名前）を、押した入力の並びに足す。すでに並んでいれば何もしない。
// 待っていなければ何もしない。
func (a *App) Capture(name string) {
	if _, ok := a.Capturing(); !ok {
		return
	}
	c := a.capture
	for _, n := range expandInput(a.expandOf(c.kind), name) {
		if !slices.ContainsFunc(c.names, func(e string) bool { return strings.EqualFold(e, n) }) {
			c.names = append(c.names, n)
		}
	}
	c.page.rebuild()
}

// FinishCapture は入力を待つのをやめ、論理ボタンの割り当てを押した入力だけに置き換える（Esc・時間切れ・待っている行のクリック）。
// 別の論理ボタンに割り当てていた入力は、そこから外して移す。何も押していなければ、割り当てはそのまま。
func (a *App) FinishCapture() {
	if _, ok := a.Capturing(); !ok {
		return
	}
	c := a.capture
	if len(c.names) == 0 {
		a.endCapture(ButtonName(c.button) + " の割り当てはそのままです")
		return
	}
	moved := a.setInputs(c.kind, c.button, c.names)
	msg := ButtonName(c.button) + " を " + a.inputsLabel(c.kind, c.names) + " にしました"
	if len(moved) > 0 {
		msg += "（" + strings.Join(moved, "・") + " から移しました）"
	}
	a.endCapture(msg)
}

// CancelCapture は入力を待つのをやめ、割り当てを変えない（マウスの右ボタン・「取り消す」）。
func (a *App) CancelCapture() {
	if _, ok := a.Capturing(); !ok {
		return
	}
	a.endCapture(ButtonName(a.capture.button) + " の割り当てはそのままです")
}

// ClearCapture は入力を待つのをやめ、論理ボタンの割り当てを空にする（Esc の長押し・「空にする」）。
func (a *App) ClearCapture() {
	if _, ok := a.Capturing(); !ok {
		return
	}
	c := a.capture
	a.setInputs(c.kind, c.button, nil)
	a.endCapture(ButtonName(c.button) + " の割り当てを空にしました")
}

// endCapture は入力を待つのをやめ、知らせ msg を出して一覧をふだんの形に戻す。カーソルは割り当てた行に残る。
func (a *App) endCapture(msg string) {
	page := a.capture.page
	a.capture = nil
	page.rebuild()
	a.message = msg
}

// inputBindings は種類 kind の割り当てを返す。
func (b Bindings) inputBindings(kind InputKind) InputBindings {
	if kind == InputGamepad {
		return b.Gamepad
	}
	return b.Keyboard
}

// withInputBindings は種類 kind の割り当てを ib にした Bindings を返す。
func (b Bindings) withInputBindings(kind InputKind, ib InputBindings) Bindings {
	if kind == InputGamepad {
		b.Gamepad = ib
	} else {
		b.Keyboard = ib
	}
	return b
}

// expandOf は種類 kind の入力の名前をそろえる関数を返す。
func (a *App) expandOf(kind InputKind) func(string) []string {
	if kind == InputGamepad {
		return a.opts.InputNames.Gamepad
	}
	return a.opts.InputNames.Keyboard
}

// inputLabel は入力の名前を画面に出す表記にする（InputNames の KeyboardLabel・GamepadLabel。無ければ名前のまま）。
func (a *App) inputLabel(kind InputKind, name string) string {
	label := a.opts.InputNames.KeyboardLabel
	if kind == InputGamepad {
		label = a.opts.InputNames.GamepadLabel
	}
	if label == nil {
		return name
	}
	return label(name)
}

// inputsLabel は論理ボタンに割り当てた入力を、表記にして並べる。割り当てが無ければ「なし」。
func (a *App) inputsLabel(kind InputKind, names []string) string {
	if len(names) == 0 {
		return "なし"
	}
	labels := make([]string, len(names))
	for i, n := range names {
		labels[i] = a.inputLabel(kind, n)
	}
	return strings.Join(labels, "/")
}

// setInputs は論理ボタン b の割り当てを入力 names（InputNames でそろえたもの）だけにする。別の論理ボタンに割り当てていた入力は、そこから外す。
// 外した入力を「表記 を 論理ボタン」の形で返す（知らせに使う）。割り当ては写しを書き換えてから置き換える（App.Bindings が前に返した map は
// 変えない。インフラ層は前に受け取った割り当ての写しと比べて、変わったことに気づく）。入力が無くなった論理ボタンは空のリストになる
// （equal は書いていないのと同じとみなす）。
func (a *App) setInputs(kind InputKind, b machine.Button, names []string) []string {
	ib := a.bindings.inputBindings(kind).clone()
	if ib == nil {
		ib = InputBindings{}
	}
	var moved []string
	for _, other := range BindingButtons {
		if other == b {
			continue
		}
		kept := []string{}
		for _, existing := range ib[other] {
			if slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(n, existing) }) {
				moved = append(moved, a.inputLabel(kind, existing)+" を "+ButtonName(other))
				continue
			}
			kept = append(kept, existing)
		}
		if _, ok := ib[other]; ok {
			ib[other] = kept
		}
	}
	ib[b] = append([]string{}, names...)
	a.bindings = a.bindings.withInputBindings(kind, ib)
	return moved
}

// defaultInputBindings は種類 kind の既定の割り当て（名前をそろえたもの）を返す。
func (a *App) defaultInputBindings(kind InputKind) InputBindings {
	ib, _ := resolveBindings(nil, a.opts.DefaultBindings.inputBindings(kind), a.expandOf(kind))
	return ib
}

// kindName は入力の種類を画面に出す名前にする。
func kindName(kind InputKind) string {
	if kind == InputGamepad {
		return "ゲームパッド"
	}
	return "キーボード"
}

// bindingsPage は「ボタンの割り当て」のページ。キーボードとゲームパッドを選ぶ。
func (a *App) bindingsPage() *menuPage {
	return &menuPage{title: "ボタンの割り当て", build: func(p *menuPage) {
		p.add("キーボード...", func() { a.menu.push(a.kindBindingsPage(InputKeyboard)) })
		p.add("ゲームパッド...", func() { a.menu.push(a.kindBindingsPage(InputGamepad)) })
		p.add("入力を確かめる...", func() { a.menu.push(a.inputCheckPage()) })
		p.addNote("変えた割り当ては、設定のページで")
		p.addNote("「保存する」を選ぶと残ります")
		p.sep()
		p.add("戻る", a.menu.back)
	}}
}

// kindBindingsPage は種類 kind の割り当ての一覧。論理ボタンを選ぶと、その行で割り当てる入力を待つ。
// 待っているあいだは、待っている行に押した入力を並べ、一覧の下にマウスで選ぶ「取り消す」「空にする」を出す
// （ほかの行は選べない。待っている行を選ぶと決定）。決め方はメニューの下の知らせに出す（一覧が長く、下の行は画面に収まらないことがあるため）。
func (a *App) kindBindingsPage(kind InputKind) *menuPage {
	return &menuPage{title: kindName(kind) + "の割り当て", build: func(p *menuPage) {
		c := a.capture
		if c != nil && c.page != p {
			c = nil
		}
		ib := a.bindings.inputBindings(kind)
		for _, b := range BindingButtons {
			switch {
			case c == nil:
				p.addValue(ButtonName(b), a.inputsLabel(kind, ib[b]), "", func() { a.startCapture(p, kind, b) })
			case c.button == b:
				pressed := "押してください"
				if len(c.names) > 0 {
					pressed = a.inputsLabel(kind, c.names)
				}
				// 入力待ちの印は、押した入力が増えて長くなっても切れないように、ボタンの名前の側に付ける
				p.addValue(ButtonName(b)+" ◀ 入力待ち", pressed, "", a.FinishCapture)
			default:
				p.addValue(ButtonName(b), a.inputsLabel(kind, ib[b]), "", nil)
			}
		}
		p.sep()
		if c != nil {
			p.add("取り消す（今の割り当てのまま）", a.CancelCapture)
			p.add("空にする（割り当てなし）", a.ClearCapture)
			return
		}
		p.add("既定に戻す", func() {
			a.bindings = a.bindings.withInputBindings(kind, a.defaultInputBindings(kind))
			a.message = kindName(kind) + "の割り当てを既定に戻しました"
		})
		p.add("戻る", a.menu.back)
	}}
}

// startCapture は一覧 page の論理ボタン b の行で、割り当てる入力を待ち始める。
func (a *App) startCapture(page *menuPage, kind InputKind, b machine.Button) {
	a.capture = &capture{kind: kind, button: b, page: page}
	page.rebuild()
	a.message = captureHint
}

// captureHint は入力を待っているあいだ、メニューの下の知らせに出す決め方。
const captureHint = "押して Esc か 5 秒で決定・Esc 長押しで空にする"

// bindingsToConfig は割り当てを、設定のファイルに書く形（論理ボタンの名前ごとの入力の名前）にする。
// 既定の割り当て def と同じなら nil（設定のファイルに書かない。既定が変わったときに追従させる）。
func bindingsToConfig(ib, def InputBindings) map[string][]string {
	if ib.equal(def) {
		return nil
	}
	c := map[string][]string{}
	for _, b := range BindingButtons {
		names := ib[b]
		if names == nil {
			names = []string{}
		}
		c[ButtonName(b)] = names
	}
	return c
}
