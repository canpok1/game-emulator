package emulator

import (
	"strconv"
	"strings"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// 「ボタンの割り当て」のページの「入力を確かめる...」。いま押しているキーとゲームパッドのボタン、つながっているゲームパッドの名前と
// 使えるか、それぞれが割り当てでどの論理ボタンになるかを出す。ゲームパッドが認識されないとき、どこで止まっているかを見分けるため。
// 押している入力はインフラ層が毎ティック集めて ShowInputs で渡す。

// InputDevice は人の入力の機器 1 つの、いまの様子。
type InputDevice struct {
	// Name は機器の名前（ゲームパッドの名前）。キーボードでは使わない。
	Name string
	// Unusable は、標準の配置として読めないので使えない（使っていない）か（ゲームパッドだけ）。
	Unusable bool
	// Pressed は押している入力の表記（↑・左Shift・右・ボタン 3 など）。
	Pressed []string
	// Buttons は Pressed を割り当てで論理ボタンにしたもの。
	Buttons machine.Buttons
}

// InputStatus は人の入力のいまの様子。
type InputStatus struct {
	// Keyboard はキーボード。
	Keyboard InputDevice
	// Gamepads はつながっているゲームパッド。
	Gamepads []InputDevice
}

// CheckingInputs は「入力を確かめる」のページを出しているかを返す。出しているあいだ、インフラ層は押した入力をメニューの操作に使わず
// （ゲームのボタンを試すとメニューが動いてしまうため）、毎ティック ShowInputs で入力の様子を渡す。インフラ層が戻る操作（Esc など）を
// 受けたら、Press(MenuKeyBack) で前のページへ戻す。
func (a *App) CheckingInputs() bool {
	return a.menu.visible() && a.inputCheck != nil && a.menu.top() == a.inputCheck
}

// ShowInputs は入力の様子 s を「入力を確かめる」のページに映す（ページの build は作り直すたびに a.inputStatus を読む）。
// ページを出していなければ何もしない。
func (a *App) ShowInputs(s InputStatus) {
	if !a.CheckingInputs() {
		return
	}
	a.inputStatus = s
	a.inputCheck.rebuild()
}

// inputCheckPage は「入力を確かめる」のページ。
func (a *App) inputCheckPage() *menuPage {
	a.inputStatus = InputStatus{}
	a.inputCheck = &menuPage{title: "入力を確かめる", build: func(p *menuPage) {
		p.addKey("戻る", a.opts.Keys.Back, a.menu.back)
		p.add("パッドは下のボタンを 1 秒押し続けて戻る", nil)
		p.sep()
		// ゲームパッドが多くて下が切れても見えるように、まとめを先に出す
		s := a.inputStatus
		p.add("ゲームに届く: "+buttonsLabel(a.reachingButtons()), nil)
		p.add("キーボード: "+devicePressed(s.Keyboard), nil)
		if len(s.Gamepads) == 0 {
			p.add("ゲームパッドはつながっていません", nil)
		}
		for i, d := range s.Gamepads {
			p.add("パッド "+strconv.Itoa(i+1)+": "+d.Name, nil)
			p.add("  "+devicePressed(d), nil)
		}
	}}
	return a.inputCheck
}

// reachingButtons は、いま押している入力のうちゲームに届く論理ボタンの組を返す。使えないゲームパッドの入力は入れず、
// 左右（上下）の同時押しは App.Step と同じく両方とも除く。
func (a *App) reachingButtons() machine.Buttons {
	bs := a.inputStatus.Keyboard.Buttons
	for _, d := range a.inputStatus.Gamepads {
		if !d.Unusable {
			bs |= d.Buttons
		}
	}
	return withoutOpposites(bs)
}

// devicePressed は機器 d で押している入力と、それがなる論理ボタンを 1 行にする。
func devicePressed(d InputDevice) string {
	pressed := strings.Join(d.Pressed, " ")
	if len(d.Pressed) == 0 {
		pressed = "押していません"
	}
	if d.Unusable {
		return "標準の配置で読めず使えません: " + pressed
	}
	if len(d.Pressed) == 0 {
		return pressed
	}
	if d.Buttons == 0 {
		return pressed + " → 割り当てなし"
	}
	return pressed + " → " + buttonsLabel(d.Buttons)
}

// buttonsLabel は論理ボタンの組を BindingButtons の順に並べる。無ければ「なし」。
func buttonsLabel(bs machine.Buttons) string {
	var names []string
	for _, b := range BindingButtons {
		if bs.Has(b) {
			names = append(names, ButtonName(b))
		}
	}
	if len(names) == 0 {
		return "なし"
	}
	return strings.Join(names, " ")
}
