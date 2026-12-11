package nes

import "github.com/canpok1/game-emulator/internal/domain/machine"

// 仕様: docs/spec/nes/controller.md

// controllerButtons は標準コントローラが読み出す順のボタン（A, B, Select, Start, 上, 下, 左, 右）。
var controllerButtons = [8]machine.Button{
	machine.ButtonA,
	machine.ButtonB,
	machine.ButtonSelect,
	machine.ButtonStart,
	machine.ButtonUp,
	machine.ButtonDown,
	machine.ButtonLeft,
	machine.ButtonRight,
}

// controller は標準コントローラ1つ。ボタンの状態はフレームの頭で1回だけ受け取る（nes-go と同じ）。
type controller struct {
	pressed   [8]bool // controllerButtons の順
	readCount int     // ストローブを下ろしてから読んだ回数
}

// load はフレームの頭で、そのフレームのボタンの状態を受け取る。
func (p *controller) load(bs machine.Buttons) {
	for i, b := range controllerButtons {
		p.pressed[i] = bs.Has(b)
	}
}

// read は1ビットを返す。strobe が 1 のあいだは A の状態を返し続ける。
// 8回読んだあとは 1 を返す。advance が false なら読んだ回数を進めない（実行ログ用）。
func (p *controller) read(strobe, advance bool) byte {
	if strobe {
		if p.pressed[0] {
			return 1
		}
		return 0
	}
	if p.readCount >= len(p.pressed) {
		return 1
	}
	var data byte
	if p.pressed[p.readCount] {
		data = 1
	}
	if advance {
		p.readCount++
	}
	return data
}
