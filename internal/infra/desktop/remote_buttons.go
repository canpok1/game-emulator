package desktop

import "github.com/canpok1/game-emulator/internal/domain/machine"

// remoteButtonsTicks は、AI が離したボタンを AI の帯に出しておくティック数（約 1 秒）。
// AI は短く（100 ミリ秒ほど）押すことが多く、押しているあいだだけ出すと一瞬で消えて読めないため。
const remoteButtonsTicks = 60

// remoteButtons は AI の帯に出す、AI（MCP）が入れたボタン。押しているあいだと、離してから remoteButtonsTicks のあいだ出す。
// 同じボタンを続けて押したら、押した回数を数える（会話を送る連打でも、何回押したか読めるように）。
type remoteButtons struct {
	buttons machine.Buttons // 出しているボタン。0 なら出さない
	count   int             // buttons を続けて押した回数
	held    bool            // buttons をいま押しているか。false なら離したあとの残り
	left    int             // 離してから出しておく残りのティック数
	prev    machine.Buttons // 前のティックに入れていたボタン
}

// update は、このティックに AI が入れているボタン bs で、出すボタンを決め直す。1 ティックに 1 回呼ぶ。
// 新しく押したボタンがあれば出すボタンを入れ替える（出しているのと同じなら回数を足す）。一部だけ離したときは残りを出す。
func (r *remoteButtons) update(bs machine.Buttons) {
	pressed := bs&^r.prev != 0
	r.prev = bs
	switch {
	case pressed && bs == r.buttons:
		r.count++
	case pressed || (bs != 0 && bs != r.buttons):
		r.buttons, r.count = bs, 1
	}
	if bs != 0 {
		r.held, r.left = true, remoteButtonsTicks
		return
	}
	r.held = false
	if r.left > 0 {
		r.left--
	}
	if r.left == 0 {
		r.buttons, r.count = 0, 0
	}
}
