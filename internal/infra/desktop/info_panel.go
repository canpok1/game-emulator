package desktop

import (
	"fmt"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// 情報パネルは、ゲームの画面に重ねずに情報を出す、画面の下に足す場所。上から順に、状態の行（FPS・速さ・録画中などの印と、
// 案内や知らせの文）と、AI の様子を出す帯（menu.go の drawAIPanel。Options.AIPanel のときだけ）を並べる。
// パネルを出さないときは、同じ印と文をゲームの画面に重ねて出す（drawOverlay）。
// 録画に入れるのは AI の帯だけで、状態の行は入れない（video.go）。

// statusRowDen は、状態の行の高さをハードの画面の高さの何分の 1 にするか。重ねて出すとき（drawTopRight）と同じくらいの
// 文字の大きさになり、ゲームの画面をあまり小さくしない高さにする。
const statusRowDen = 20

// statusRowHeight は、高さ h のハードの画面の下に足す、状態の行の高さ（ハードの画素の数、切り上げ）を返す。
func statusRowHeight(h int) int {
	return (h + statusRowDen - 1) / statusRowDen
}

// statusRowColor は状態の行の下地の色。すぐ下の AI の帯の下地（aiPanelBackColor）と見分けられるように、少し明るくする。
var statusRowColor = color.RGBA{R: 0x28, G: 0x28, B: 0x28, A: 0xff}

// showsPanel は情報パネルを出すかを返す。AI の帯を出すときは、設定に関わらず出す。
func (g *game) showsPanel() bool {
	return g.aiPanel || g.display.InfoPanel
}

// indicator は、いまの状態を表す印（「FPS 60.0」「● 録画中 0:05」など）。
type indicator struct {
	text  string
	color color.Color
}

// indicators はいま出す印を、左（重ねて出すときは上）から順に返す。入りきらないときは前から省くので、後ろほど大事なものを置く。
func (g *game) indicators() []indicator {
	var parts []indicator
	if g.display.ShowFPS {
		parts = append(parts, indicator{fmt.Sprintf("FPS %.1f", ebiten.ActualFPS()), menuTextColor})
	}
	if n := g.app.Speed(); n > 1 {
		parts = append(parts, indicator{speedLabel(n), speedColor})
	}
	if g.app.AlwaysRecording() {
		parts = append(parts, indicator{alwaysRecordingText, alwaysRecordingColor})
	}
	if t, ok := g.app.Recording(); ok {
		parts = append(parts, indicator{recordingLabel(t), recordingColor})
	}
	if g.app.CableStalled() {
		parts = append(parts, indicator{waitingCablePeerText, speedColor})
	}
	return parts
}

// message はいま出す案内か知らせの文を返す（無ければ空）。notice は、録画を保存したなどの知らせ（数秒で消えるので、印より優先して出す）か。
// メニューを開いているあいだは出さない。
func (g *game) message() (s string, notice bool) {
	session := g.app.Session()
	switch {
	case g.app.MenuVisible(), session == nil:
		return "", false
	case g.noticeLeft > 0:
		// 自動操作スクリプトが渡した文（stop の理由など）には、改行が入っていることがある
		return printable(g.notice), true
	case g.app.ShowsRemotePause():
		return pausedText, false
	case session.Playing() && !g.app.PlayingRemoteScript():
		// AI が始めた再生では案内を出さない。AI の帯に、スクリプトの名前と時間と、スクリプトが入れているボタンを出すため
		// （Draw は Update と同じ goroutine で呼ばれるので、App を直接読んでよい）
		return playingText, false
	case g.hintLeft > 0:
		return hintText, false
	}
	return "", false
}

// drawOverlay は、情報パネルを出さないときに、印を画面の右上に、案内や知らせの文を画面の下に、ゲームの画面に重ねて描く。
// メニューを開いているあいだは見出しと重なるので描かない。
func (g *game) drawOverlay(screen *ebiten.Image) {
	if g.app.MenuVisible() {
		return
	}
	if s, _ := g.message(); s != "" {
		g.drawHint(screen, s)
	}
	y := 0.0
	for _, p := range g.indicators() {
		y = g.drawTopRight(screen, p.text, y, p.color)
	}
}

// drawStatusRow は情報パネルの状態の行 a に、案内や知らせの文を左に、印を右にそろえて描く。
func (g *game) drawStatusRow(screen *ebiten.Image, a area) {
	vector.FillRect(screen, float32(a.x), float32(a.y), float32(a.w), float32(a.h), statusRowColor, false)
	// GB の画面を 1 倍で出すときなど、行が低くても、読める大きさより小さくしない（行の高さには収まる）
	g.face.Size = max(menuMinFontSize, a.h/menuLineRatio)
	margin := g.face.Size / 2
	width := a.w - margin*2
	y := textTop(a.y, a.h, g.face)

	s, notice := g.message()
	s, parts := fitStatusRow(s, notice, g.indicators(), width, g.face)
	g.drawText(screen, s, a.x+margin, y, menuTextColor)
	x := a.x + margin + width - indicatorsWidth(parts, g.face)
	for _, p := range parts {
		g.drawText(screen, p.text, x, y, p.color)
		x += textWidth(p.text, g.face) + g.face.Size
	}
}

// indicatorsWidth は、印 parts を 1 文字ぶん（文字の大きさ）ずつ空けて横に並べた幅を返す。
func indicatorsWidth(parts []indicator, face *text.GoTextFace) float64 {
	w := 0.0
	for i, p := range parts {
		if i > 0 {
			w += face.Size
		}
		w += textWidth(p.text, face)
	}
	return w
}

// fitStatusRow は、文 s と印 parts を、face で描いた幅が width の 1 行に収まるようにする。
// 印だけで入らなければ前の印から省く。文は印の残りの幅で右を切る。ただし知らせ（notice）は、切ると理由などが読めなくなるので、
// 印と並べて入らなければ、印を省いて行全体に出す。
func fitStatusRow(s string, notice bool, parts []indicator, width float64, face *text.GoTextFace) (string, []indicator) {
	for len(parts) > 0 && indicatorsWidth(parts, face) > width {
		parts = parts[1:]
	}
	rest := width
	if len(parts) > 0 {
		// 文と印のあいだも 1 文字ぶん空ける
		rest -= indicatorsWidth(parts, face) + face.Size
	}
	if notice && textWidth(s, face) > rest {
		return truncateRight(s, width, face), nil
	}
	if rest < textWidth(ellipsis, face) {
		return "", parts
	}
	return truncateRight(s, rest, face), parts
}
