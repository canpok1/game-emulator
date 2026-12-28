package emulator

import "slices"

// speeds は選べるゲームの速さ（実機の何倍か）。CycleSpeed はこの順に切り替え、最後の次は最初に戻る。
// 変えたら、操作方法の行（internal/infra/desktop の Controls）・MCP の set_speed の説明（internal/infra/mcp）・docs/usage/ も合わせる。
var speeds = []int{1, 2, 4, 8, 20}

// Speed はいまのゲームの速さ（実機の何倍か）を返す。1 なら等速。
// インフラ層は毎ティックこれを見て、Pacer に渡す。設定のファイルには書かず、起動したときは必ず等速から始まる
// （前に倍速にしたのを忘れたまま始まらないように）。電源を入れ直しても、別の ROM を開いても変わらない。
func (a *App) Speed() int {
	return a.speed
}

// CycleSpeed はゲームの速さを次の段階に切り替える（メニューの「速さ」と F8 キー）。
// ROM を開いていないときと、ファイルを選ぶ画面を出しているあいだは何もしない。
func (a *App) CycleSpeed() {
	if a.session == nil || a.ChoosingROM() {
		return
	}
	a.setSpeed(speeds[(slices.Index(speeds, a.speed)+1)%len(speeds)])
}

// setSpeed は速さを speed（speeds のどれか）にする。メニューを開いていれば、項目を作り直して新しい値を出す。
func (a *App) setSpeed(speed int) {
	a.speed = speed
	if a.menu.visible() {
		a.menu.top().rebuild()
	}
}
