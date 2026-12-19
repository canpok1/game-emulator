package desktop

import "github.com/canpok1/game-emulator/internal/domain/machine"

// shownButtonsTicks は、AI が離したボタンを AI の帯に出しておくティック数（ebiten の既定の 60 TPS で約 1 秒）。
// AI は短く（100 ミリ秒ほど）押すことが多く、押しているあいだだけ出すと一瞬で消えて読めないため。
const shownButtonsTicks = 60

// shownButtons は AI の帯に出す、AI（MCP）が入れたボタン。押しているあいだと、離してから shownButtonsTicks のあいだ出す。
// 出しているあいだ（離したあとの残りも含む）に同じボタンをまた押したら、押した回数を数える（会話を送る連打でも、何回押したか読めるように）。
//
// 押したかどうかはゲームのフレームごとに見て（observe）、残す時間はティックごとに減らす（tick）。1 ティックに 2 フレーム進むことも、
// 1 フレームだけの押下もあるので、ティックごとに見るだけでは短い押下を取りこぼすため。
type shownButtons struct {
	buttons machine.Buttons // 出しているボタン。0 なら出さない
	count   int             // buttons を続けて押した回数
	held    bool            // buttons をいま押しているか。false なら離したあとの残り
	left    int             // 離してから出しておく残りのティック数
	prev    machine.Buttons // 前のフレームに入れていたボタン
}

// observe は、ゲームを 1 フレーム進めたときに AI が入れていたボタン bs で、出すボタンを決め直す。フレームを進めるたびに呼ぶ。
// 新しく押したボタンがあれば出すボタンを入れ替える（出しているのと同じなら回数を足す）。
// 一部だけ離したときは、残りを出す（押しているボタンが変わったので、回数は 1 から数え直す）。
func (s *shownButtons) observe(bs machine.Buttons) {
	pressed := (bs &^ s.prev) != 0
	s.prev = bs
	switch {
	case pressed && bs == s.buttons:
		// 出しているボタンをまた押した
		s.count++
	case pressed:
		// 別のボタンを押した
		s.buttons, s.count = bs, 1
	case bs != 0 && bs != s.buttons:
		// 押しているボタンの一部を離した
		s.buttons, s.count = bs, 1
	}
	if bs != 0 {
		s.held, s.left = true, shownButtonsTicks
	} else {
		s.held = false
	}
}

// tick は 1 ティックごとに呼び、離したボタンを出しておく残りの時間を減らす。cur は AI がいま入れているボタン。
// ゲームを止めている（フレームが進まない）あいだに AI が離したときも、cur で離したことに気づいて残りを減らし始める。
func (s *shownButtons) tick(cur machine.Buttons) {
	if cur == 0 {
		s.held = false
	}
	if s.held {
		return
	}
	if s.left > 0 {
		s.left--
	}
	if s.left == 0 {
		s.buttons, s.count = 0, 0
	}
}
