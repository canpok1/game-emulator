package emulator

import (
	"strings"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// 設定のページの「ボタンの割り当て...」。論理ボタンを選び、次に押した入力をその論理ボタンに足す。
// 割り当てた時点で効き、設定のファイルに書くのは設定のページで「保存する」を選んだときだけ（ほかの設定と同じ）。

// InputKind は人の入力の種類。
type InputKind int

// 人の入力の種類。
const (
	// InputKeyboard はキーボード。
	InputKeyboard InputKind = iota + 1
	// InputGamepad はゲームパッド。
	InputGamepad
)

// CaptureTimeoutTicks は、割り当てる入力を待ち始めてから、何も押されなければ取り消すまでのティック数（1 秒 60 ティックで約 5 秒）。
// ゲームパッドだけで操作しているときに、待つのをやめられなくならないようにする。インフラ層が数えて CancelCapture を呼ぶ。
const CaptureTimeoutTicks = 300

// capture は割り当てる入力を待っているところ。
type capture struct {
	kind   InputKind
	button machine.Button
	page   *menuPage // 「足す...」を選んだページ。メニューがほかのページへ移ったら、もう待たない
}

// Capturing は、割り当てる入力を待っているか（「足す...」を選んだあと）と、待っている入力の種類を返す。
// 待っているあいだ、インフラ層はメニューの操作をせず、押された入力の名前を Capture で渡す。
// メニューが閉じたか、「足す...」を選んだページから移っていたら、待つのをやめて false を返す。
func (a *App) Capturing() (InputKind, bool) {
	if a.capture == nil || !a.menu.visible() || a.menu.top() != a.capture.page {
		a.capture = nil
		return 0, false
	}
	return a.capture.kind, true
}

// Capture は（「足す...」で待っているときに押された）入力を受け取り、待っている論理ボタンに入力 name（インフラ層が決める名前）を足し、待つのをやめる。
// 別の論理ボタンに割り当てていた入力なら、そこから外して移す。待っていなければ何もしない。
func (a *App) Capture(name string) {
	if _, ok := a.Capturing(); !ok {
		return
	}
	c := a.capture
	a.capture = nil
	from := a.bindInput(c.kind, c.button, name)
	label := a.inputsLabel(c.kind, expandInput(a.expandOf(c.kind), name))
	if from != 0 {
		a.message = label + " を " + ButtonName(from) + " から " + ButtonName(c.button) + " に移しました"
	} else {
		a.message = label + " を " + ButtonName(c.button) + " に割り当てました"
	}
	a.menu.top().rebuild()
}

// CancelCapture は割り当てる入力を待つのをやめる（Esc・時間切れ）。
func (a *App) CancelCapture() {
	if _, ok := a.Capturing(); !ok {
		return
	}
	a.capture = nil
	a.message = "割り当てを取り消しました"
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

// bindInput は論理ボタン b に入力 name を足す。名前は InputNames でそろえ、別の論理ボタンに割り当てていたらそこから外す。
// 外した論理ボタンを返す（無ければ 0）。割り当ては写しを書き換えてから置き換える（App.Bindings が前に返した map は変えない。
// インフラ層は前に受け取った割り当ての写しと比べて、変わったことに気づく）。外して入力が無くなった論理ボタンは空のリストになる
// （equal は書いていないのと同じとみなす）。
func (a *App) bindInput(kind InputKind, b machine.Button, name string) machine.Button {
	ib := a.bindings.inputBindings(kind).clone()
	if ib == nil {
		ib = InputBindings{}
	}
	var from machine.Button
	for _, n := range expandInput(a.expandOf(kind), name) {
		for other, names := range ib {
			kept := names[:0]
			for _, existing := range names {
				if !strings.EqualFold(existing, n) {
					kept = append(kept, existing)
				} else if other != b {
					from = other
				}
			}
			ib[other] = kept
		}
		ib[b] = append(ib[b], n)
	}
	a.bindings = a.bindings.withInputBindings(kind, ib)
	return from
}

// unbindInput は論理ボタン b から入力 name を外す。name が空なら b の入力をすべて外す。
func (a *App) unbindInput(kind InputKind, b machine.Button, name string) {
	ib := a.bindings.inputBindings(kind).clone()
	if ib == nil {
		ib = InputBindings{}
	}
	kept := []string{}
	if name != "" {
		for _, existing := range ib[b] {
			if !strings.EqualFold(existing, name) {
				kept = append(kept, existing)
			}
		}
	}
	ib[b] = kept
	a.bindings = a.bindings.withInputBindings(kind, ib)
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
		p.add("変えた割り当ては、設定のページで", nil)
		p.add("「保存する」を選ぶと残ります", nil)
		p.sep()
		p.add("戻る", a.menu.back)
	}}
}

// kindBindingsPage は種類 kind の割り当ての一覧。論理ボタンを選ぶと、そのボタンのページを開く。
func (a *App) kindBindingsPage(kind InputKind) *menuPage {
	return &menuPage{title: kindName(kind) + "の割り当て", build: func(p *menuPage) {
		ib := a.bindings.inputBindings(kind)
		for _, b := range BindingButtons {
			p.add(ButtonName(b)+": "+a.inputsLabel(kind, ib[b]), func() { a.menu.push(a.buttonBindingsPage(kind, b)) })
		}
		p.sep()
		p.add("既定に戻す", func() {
			a.bindings = a.bindings.withInputBindings(kind, a.defaultInputBindings(kind))
			a.message = kindName(kind) + "の割り当てを既定に戻しました"
		})
		p.add("戻る", a.menu.back)
	}}
}

// buttonBindingsPage は論理ボタン b に割り当てた入力のページ。入力を足す・外す。
func (a *App) buttonBindingsPage(kind InputKind, b machine.Button) *menuPage {
	page := &menuPage{title: ButtonName(b) + "（" + kindName(kind) + "）"}
	page.build = func(p *menuPage) {
		p.add("足す...", func() {
			a.capture = &capture{kind: kind, button: b, page: page}
			if kind == InputGamepad {
				a.message = "割り当てるゲームパッドのボタンを押してください（Esc か 5 秒で取り消し）"
			} else {
				a.message = "割り当てるキーを押してください（Esc で取り消し）"
			}
		})
		names := a.bindings.inputBindings(kind)[b]
		if len(names) > 0 {
			p.sep()
		}
		for _, n := range names {
			p.add("外す: "+a.inputLabel(kind, n), func() { a.unbindInput(kind, b, n) })
		}
		if len(names) > 1 {
			p.add("全部外す", func() { a.unbindInput(kind, b, "") })
		}
		p.sep()
		p.add("戻る", a.menu.back)
	}
	return page
}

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
