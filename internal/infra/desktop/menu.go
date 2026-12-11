package desktop

import (
	"fmt"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// hintFrames は電源を入れてから、画面の下にメニューの開き方を出しておくティック数（約 5 秒）。
const hintFrames = 300

// hintText は遊び始めに出す、メニューの開き方の案内。
const hintText = "Esc / ホームボタン / SELECT+START: メニュー"

// Controls はメニューの「操作方法」に出す行（キーボードとゲームパッドの割り当て）。emulator.NewApp に渡す。
// 割り当て（defaultKeyBindings・defaultGamepadBindings・メニューのボタン）を変えたら、ここも合わせる。
func Controls() []string {
	return []string{
		"■ キーボード",
		"十字: 矢印キー",
		"A・B・X・Y・L・R: 同じ文字のキー",
		"START: Space　SELECT: Shift",
		"メニュー: Esc（決定 Enter・戻る Esc）",
		"フルスクリーン: F11（macOS は fn+F11）",
		"■ ゲームパッド",
		"十字: 十字ボタン・左スティック",
		"A・B・X・Y: 右・下・上・左のボタン",
		"L・R: LB・RB",
		"START・SELECT: スタート・セレクト",
		"メニュー: ホーム・SELECT+START",
		"メニューの中: 十字ボタン・決定 右・戻る 下",
		"■ マウス（メニュー）",
		"左クリック: 決定　右クリック: 戻る",
	}
}

// キーを押し続けたときに繰り返す間隔（ティック数）。
const (
	repeatDelay    = 24
	repeatInterval = 4
)

// メニューの色。
var (
	menuBackColor     = color.RGBA{A: 0xd0}
	menuCursorColor   = color.RGBA{R: 0x30, G: 0x60, B: 0xc0, A: 0xff}
	menuTextColor     = color.White
	menuDisabledColor = color.Gray{Y: 0x90}
	menuMessageColor  = color.RGBA{R: 0x80, G: 0x30, B: 0x30, A: 0xff}
	// remoteBackColor は「AI 操作中」の下地。人の操作の案内と見分けられるように色を付ける
	remoteBackColor = color.RGBA{R: 0x20, G: 0x70, B: 0x40, A: 0xe0}
)

// menuLayout はメニューを描く位置と大きさ。画面の大きさから決め、描くときとマウスの位置を行に直すときで同じものを使う。
type menuLayout struct {
	fontSize float64
	line     float64 // 1 行の高さ
	margin   float64 // 画面の端からの余白
	itemsTop float64 // 最初の項目の行の上端
	rows     int     // 項目を出せる行数
}

// newMenuLayout は高さ h の画面に描くときのメニューの位置と大きさを決める。文字の大きさは画面の高さの 1/24。
func newMenuLayout(h float64) menuLayout {
	fontSize := max(8, h/24)
	l := menuLayout{fontSize: fontSize, line: fontSize * 1.5, margin: fontSize}
	l.itemsTop = l.margin + l.line*1.5
	// いちばん下の 1 行は知らせ（MenuView.Message）に空けておく
	l.rows = max(1, int((h-l.itemsTop-l.margin-l.line)/l.line))
	return l
}

// row は画面の y 座標が何行目の項目かを返す。項目の行の外なら -1。
func (l menuLayout) row(y float64) int {
	if y < l.itemsTop {
		return -1
	}
	r := int((y - l.itemsTop) / l.line)
	if r >= l.rows {
		return -1
	}
	return r
}

func (g *game) menuLayout() menuLayout {
	return newMenuLayout(g.screenH)
}

// menuInput はキーボード・ゲームパッド・マウスの操作をメニューの操作に直す。
type menuInput struct {
	lastMouseX, lastMouseY int // 前のティックのマウスの位置。動いたときだけカーソルを合わせる
}

// update は 1 ティックぶんの操作を app に渡す。メニューを開く・閉じるのもここで行う。
func (in *menuInput) update(app *emulator.App, pads *gamepads, l menuLayout) {
	// マウスの位置はメニューを閉じているあいだも覚えておく。開いた直後に、動かしていないマウスの下の項目へカーソルが飛ばないように
	x, y := ebiten.CursorPosition()
	mouseMoved := x != in.lastMouseX || y != in.lastMouseY
	in.lastMouseX, in.lastMouseY = x, y

	if pads.justPressedMenuButton() {
		app.ToggleMenu()
		return
	}
	if !app.MenuVisible() {
		if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
			app.OpenMenu()
		}
		return
	}
	app.MenuView(l.rows) // ページ送りの幅を合わせる

	switch {
	case inpututil.IsKeyJustPressed(ebiten.KeyEscape), inpututil.IsKeyJustPressed(ebiten.KeyBackspace),
		inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight), pads.justPressed(menuBackButton):
		app.Press(emulator.MenuKeyBack)
	case inpututil.IsKeyJustPressed(ebiten.KeyEnter), inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter), pads.justPressed(menuEnterButton):
		app.Press(emulator.MenuKeyEnter)
	case keyRepeated(ebiten.KeyArrowUp), pads.repeated(ebiten.StandardGamepadButtonLeftTop):
		app.Press(emulator.MenuKeyUp)
	case keyRepeated(ebiten.KeyArrowDown), pads.repeated(ebiten.StandardGamepadButtonLeftBottom):
		app.Press(emulator.MenuKeyDown)
	case keyRepeated(ebiten.KeyPageUp), keyRepeated(ebiten.KeyArrowLeft), pads.repeated(ebiten.StandardGamepadButtonLeftLeft):
		app.Press(emulator.MenuKeyPageUp)
	case keyRepeated(ebiten.KeyPageDown), keyRepeated(ebiten.KeyArrowRight), pads.repeated(ebiten.StandardGamepadButtonLeftRight):
		app.Press(emulator.MenuKeyPageDown)
	}

	// マウスの座標は LayoutF の画面の座標で来る
	if mouseMoved {
		app.Point(l.row(float64(y)))
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		if r := l.row(float64(y)); r >= 0 {
			app.Click(r)
		}
	}
}

// keyRepeated はキーを押した瞬間と、押し続けたときの繰り返しで true を返す。
func keyRepeated(k ebiten.Key) bool {
	return isRepeat(inpututil.KeyPressDuration(k))
}

// isRepeat は押してからのティック数 d が、押した瞬間か繰り返しのティックかを返す。
func isRepeat(d int) bool {
	return d == 1 || (d >= repeatDelay && (d-repeatDelay)%repeatInterval == 0)
}

// drawMenu はゲームの画面の上に、半透明の黒を敷いてメニューを描く。
func (g *game) drawMenu(screen *ebiten.Image) {
	l := g.menuLayout()
	v := g.app.MenuView(l.rows)
	sw, sh := float32(screen.Bounds().Dx()), float32(screen.Bounds().Dy())
	vector.FillRect(screen, 0, 0, sw, sh, menuBackColor, false)

	g.face.Size = l.fontSize
	g.drawText(screen, truncateRight(printable(v.Title), float64(sw)-l.margin*3, g.face), l.margin, l.margin, menuTextColor)
	for i, item := range v.Items {
		y := l.itemsTop + float64(i)*l.line
		if i == v.Cursor {
			vector.FillRect(screen, float32(l.margin/2), float32(y), sw-float32(l.margin), float32(l.line), menuCursorColor, false)
		}
		c := color.Color(menuTextColor)
		if !v.Selectable[i] {
			c = menuDisabledColor
		}
		g.drawText(screen, truncateRight(printable(item), float64(sw)-l.margin*3, g.face), l.margin, y+(l.line-l.fontSize)/2, c)
	}
	if v.Less {
		g.drawText(screen, "▲", float64(sw)-l.margin*2, l.itemsTop-l.line, menuTextColor)
	}
	if v.More {
		g.drawText(screen, "▼", float64(sw)-l.margin*2, l.itemsTop+float64(l.rows)*l.line, menuTextColor)
	}
	if v.Message != "" {
		// 知らせは画面のいちばん下の行に出す
		y := float64(sh) - l.line
		vector.FillRect(screen, 0, float32(y), sw, float32(l.line), menuMessageColor, false)
		g.drawText(screen, truncateRight(printable(v.Message), float64(sw)-l.margin*2, g.face), l.margin, y+(l.line-l.fontSize)/2, menuTextColor)
	}
}

// playingText は自動操作スクリプトを再生しているあいだ、画面の下に出す文。
const playingText = "自動操作スクリプトを再生中（Esc / ホームボタン / SELECT+START: メニュー）"

// drawHint は画面の下に、案内の文 hint（メニューの開き方など）を 1 行描く。
func (g *game) drawHint(screen *ebiten.Image, hint string) {
	l := g.menuLayout()
	g.face.Size = l.fontSize * 0.8
	sw, sh := float32(screen.Bounds().Dx()), float32(screen.Bounds().Dy())
	h := float32(l.line * 0.8)
	vector.FillRect(screen, 0, sh-h, sw, h, menuBackColor, false)
	g.drawText(screen, truncateRight(hint, float64(sw)-l.margin, g.face), l.margin/2, float64(sh-h)+(float64(h)-g.face.Size)/2, menuTextColor)
}

// drawFPS は画面の右上に、1 秒あたりの描画回数（ebiten.ActualFPS）を描く。メニューを開いているあいだは見出しと重なるので呼ばない。
func (g *game) drawFPS(screen *ebiten.Image) {
	l := g.menuLayout()
	g.face.Size = l.fontSize * 0.8
	s := fmt.Sprintf("FPS %.1f", ebiten.ActualFPS())
	w := textWidth(s, g.face) + l.margin
	x := float64(screen.Bounds().Dx()) - w
	vector.FillRect(screen, float32(x), 0, float32(w), float32(l.line*0.8), menuBackColor, false)
	g.drawText(screen, s, x+l.margin/2, (l.line*0.8-g.face.Size)/2, menuTextColor)
}

// remoteSymbols は「AI 操作中」の横に出すボタンの名前のうち、記号にするもの。
var remoteSymbols = map[string]string{"UP": "↑", "DOWN": "↓", "LEFT": "←", "RIGHT": "→"}

// remoteLabel は AI（MCP）が操作しているあいだに出す文。押しているボタン bs を並べる。
func remoteLabel(bs machine.Buttons) string {
	label := "AI 操作中"
	for _, n := range emulator.ButtonNames(bs) {
		if s, ok := remoteSymbols[n]; ok {
			n = s
		}
		label += " " + n
	}
	return label
}

// drawRemote は画面の右上に、AI が操作していることを知らせる文 label を描く（見ている人が分かるように）。
// メニューを開いているときも出す（AI がメニューを開いたことも分かるように）。FPS を出しているときはその下に描く。
func (g *game) drawRemote(screen *ebiten.Image, label string, belowFPS bool) {
	l := g.menuLayout()
	g.face.Size = l.fontSize * 0.8
	h := l.line * 0.8
	w := textWidth(label, g.face) + l.margin
	x := float64(screen.Bounds().Dx()) - w
	y := 0.0
	if belowFPS {
		y = h
	}
	vector.FillRect(screen, float32(x), float32(y), float32(w), float32(h), remoteBackColor, false)
	g.drawText(screen, label, x+l.margin/2, y+(h-g.face.Size)/2, menuTextColor)
}

// drawText は s を (x, y) を左上にして描く。s は printable と truncateRight を通しておく。
func (g *game) drawText(screen *ebiten.Image, s string, x, y float64, c color.Color) {
	op := &text.DrawOptions{}
	op.GeoM.Translate(x, y)
	op.ColorScale.ScaleWithColor(c)
	text.Draw(screen, s, g.face, op)
}
