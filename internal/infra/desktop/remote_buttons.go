package desktop

import "github.com/canpok1/game-emulator/internal/domain/machine"

// shownButtonsTicks は、AI が離したボタンを AI の帯に出しておくティック数（ebiten の既定の 60 TPS で約 1 秒）。
// AI は短く（100 ミリ秒ほど）押すことが多く、押しているあいだだけ出すと一瞬で消えて読めないため。
const shownButtonsTicks = 60

// buttonBits は machine.Buttons のビットの数。
const buttonBits = 16

// shownButtons は AI の帯に出す、AI（MCP）が入れたボタン。ボタンごとに、押しているあいだと、離してから shownButtonsTicks のあいだ出す
// （右を押したまま A を短く押したときも、A を残すため）。
// 出しているボタンだけをまた押したら、押した回数を数える（会話を送る連打でも、何回押したか読めるように）。
// 出していないボタンを押したら、離したあとの残りを消して入れ替え、1 から数え直す。
//
// 押したかどうかはゲームのフレームごとに見て（observe）、残す時間はティックごとに減らす（tick）。1 ティックに 2 フレーム進むことも、
// 1 フレームだけの押下もあるので、ティックごとに見るだけでは短い押下を取りこぼすため。
type shownButtons struct {
	held  machine.Buttons // いま押しているボタン
	left  [buttonBits]int // ボタン（ビット）ごとの、離してから出しておく残りのティック数
	count int             // 出しているボタンを続けて押した回数。出していなければ 0
	prev  machine.Buttons // 前のフレームに入れていたボタン
}

// buttons は出すボタン（押しているボタンと、離してから時間の経っていないボタン）を返す。
func (s *shownButtons) buttons() machine.Buttons {
	bs := s.held
	for i, n := range s.left {
		if n > 0 {
			bs |= machine.Buttons(1) << i
		}
	}
	return bs
}

// observe は、ゲームを 1 フレーム進めたときに AI が入れていたボタン bs で、出すボタンを決め直す。フレームを進めるたびに呼ぶ。
func (s *shownButtons) observe(bs machine.Buttons) {
	pressed := bs &^ s.prev
	s.prev = bs
	if pressed != 0 {
		if shown := s.buttons(); shown != 0 && pressed&^shown == 0 {
			// 出しているボタンをまた押した
			s.count++
		} else {
			// 出していないボタンを押したので、離したあとの残りを消して入れ替える
			s.left = [buttonBits]int{}
			s.count = 1
		}
	}
	s.held = bs
	for i := range s.left {
		if bs&(machine.Buttons(1)<<i) != 0 {
			s.left[i] = shownButtonsTicks
		}
	}
}

// tick は 1 ティックごとに呼び、離したボタンを出しておく残りの時間を減らす。cur は AI がいま入れているボタン。
// ゲームを止めている（フレームが進まない）あいだに AI が離したときも、cur で離したことに気づいて残りを減らし始める。
func (s *shownButtons) tick(cur machine.Buttons) {
	s.held &= cur
	for i, n := range s.left {
		if n > 0 && s.held&(machine.Buttons(1)<<i) == 0 {
			s.left[i] = n - 1
		}
	}
	if s.buttons() == 0 {
		s.count = 0
	}
}
