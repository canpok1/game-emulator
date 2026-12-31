package desktop

import (
	"fmt"
	"image/color"
	"slices"
	"strings"
	"time"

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

// MenuShortcutKeys はメニューの項目の右端に添える、同じことをするキーの表記。emulator.NewApp に渡す。
// キーの割り当て（game.Update の F8・F9・F11、menuInput と inputCheck の Esc）を変えたら、ここと Controls も合わせる。
func MenuShortcutKeys() emulator.ShortcutKeys {
	return emulator.ShortcutKeys{Fullscreen: "F11", Record: "F9", Speed: "F8", Back: "Esc 長押し", CloseChooser: "Esc"}
}

// Controls はメニューの「操作方法」に出す行を、いまの割り当て b から作る。emulator.NewApp に渡す。
// メニューのボタン（menuInput・reservedKeys）を変えたら、ここも合わせる。
func Controls(b emulator.Bindings) []string {
	lines := []string{"■ キーボード"}
	lines = append(lines, bindingLines(b.Keyboard, func(n string) string { return labelOf(keyLabels, n) })...)
	lines = append(lines,
		"メニュー: Esc（決定 Enter・戻る Esc）",
		"フルスクリーン: F11（macOS は fn+F11）",
		"録画: F9（もう一度押すと止めて保存。macOS は fn+F9）",
		"速さ: F8（等速 → 2 倍 → 4 倍 → 8 倍 → 20 倍。macOS は fn+F8）",
		"■ ゲームパッド",
	)
	lines = append(lines, bindingLines(b.Gamepad, func(n string) string { return labelOf(gamepadLabels, n) })...)
	return append(lines,
		"メニュー: ホーム・SELECT+START",
		"メニューの中: 十字ボタン・左スティック・決定 右・戻る 下",
		"■ マウス（メニュー）",
		"左クリック: 決定　右クリック: 戻る",
	)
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
	// menuKeyColor は項目の右端に添えるショートカットキーの表記。項目の文言より目立たないように薄くする
	menuKeyColor = color.Gray{Y: 0xa0}
	// menuSeparatorColor はまとまりの間に引く区切りの線
	menuSeparatorColor = color.Gray{Y: 0x60}
	// menuValueColor は設定の値。項目の文言と見分けられるように色を付ける
	menuValueColor = color.RGBA{R: 0x8c, G: 0xc8, B: 0xff, A: 0xff}
	// remoteBackColor は AI の様子を出す帯の「AI 操作中」の行の下地。人の操作の案内と見分けられるように色を付ける
	remoteBackColor = color.RGBA{R: 0x20, G: 0x70, B: 0x40, A: 0xe0}
	// remoteScriptBackColor は、AI が始めた自動操作スクリプトを再生しているあいだの、AI の帯の 1 行目の下地。AI がボタンを押しているときと見分けられるように色を変える
	remoteScriptBackColor = color.RGBA{R: 0x50, G: 0x38, B: 0x90, A: 0xe0}
	// releasedButtonsColor は、AI の帯に残している、AI が離したボタンの文字の色。いま押しているボタン（白）と見分けるため
	releasedButtonsColor = color.Gray{Y: 0xa8}
)

// メニューの文字の大きさの強弱と、行などの高さ（どれも項目の文字の大きさを 1 としたとき）。
const (
	menuTitleRatio = 1.35 // ページの見出し
	menuNoteRatio  = 0.8  // 補足の説明とショートカットキーの表記
	menuLineRatio  = 1.4  // 1 行の高さ
	menuCrumbRatio = 1.1  // 見出しの上の、上の階層の名前の行の高さ
	menuHeadRatio  = 3.35 // 画面の上端から最初の項目までの高さ（上の階層の名前と見出しを描く）

	menuMinFontSize = 8 // 文字の大きさの下限（ドット）。これより小さいと読めない
)

// menuLayout はメニューを描く位置と大きさ。画面の大きさから決め、描くときとマウスの位置を行に直すときで同じものを使う。
type menuLayout struct {
	fontSize float64 // 項目の文字の大きさ
	line     float64 // 1 行の高さ
	margin   float64 // 画面の端からの余白
	crumbsH  float64 // 見出しの上の、上の階層の名前の行の高さ
	itemsTop float64 // 最初の項目の行の上端
	rows     int     // 項目を出せる行数
	height   float64 // メニューと案内を描く高さ（画面の上からこの高さまでに描く）
	left     float64 // メニューと案内を描く範囲の左端（ハードの画面を置いた場所の左端）
	width    float64 // メニューと案内を描く範囲の幅（left から右へこの幅までに描く）
}

// newMenuLayout は、縦は画面の上から高さ h、横は left から幅 w の範囲に描くときのメニューの位置と大きさを決める。文字の大きさは h の 1/24。
func newMenuLayout(left, w, h float64) menuLayout {
	fontSize := max(menuMinFontSize, h/24)
	l := menuLayout{fontSize: fontSize, line: fontSize * menuLineRatio, margin: fontSize, height: h, left: left, width: w}
	l.crumbsH = fontSize * menuCrumbRatio
	l.itemsTop = fontSize * menuHeadRatio
	// いちばん下の 1 行は知らせ（MenuView.Message）に空けておく
	l.rows = max(1, int((h-l.itemsTop-l.margin-l.line)/l.line))
	return l
}

// noteSize は補足の説明とショートカットキーの文字の大きさを返す。
func (l menuLayout) noteSize() float64 {
	return max(menuMinFontSize, l.fontSize*menuNoteRatio)
}

// moreY は、下に続きがあることを表す「▼」の行の上端を返す。項目のすぐ下に置くが、いちばん下の知らせの行には重ねない。
func (l menuLayout) moreY() float64 {
	return min(l.itemsTop+float64(l.rows)*l.line, l.height-l.line*2)
}

// itemY は、区切りの線の有無が separated の項目を並べたときの、i 番目の項目の行の上端を返す。区切りの線は項目の上に
// 半行ぶん（emulator.MenuSeparatorHeight）の高さを取る。
func (l menuLayout) itemY(separated []bool, i int) float64 {
	y := l.itemsTop + float64(i)*l.line
	for _, s := range separated[:min(i+1, len(separated))] {
		if s {
			y += l.line * emulator.MenuSeparatorHeight
		}
	}
	return y
}

// row は、区切りの線の有無が separated の項目を並べたときに、画面の (x, y) が何番目の項目かを返す。
// 項目の行の外（左右の余白・区切りの線を含む）なら -1。
func (l menuLayout) row(x, y float64, separated []bool) int {
	if x < l.left || x >= l.left+l.width {
		return -1
	}
	for i := range separated {
		if top := l.itemY(separated, i); y >= top && y < top+l.line {
			return i
		}
	}
	return -1
}

// menuLayout はいまの画面でのメニューの位置と大きさを返す。横はハードの画面と同じ範囲に描く（フルスクリーンなどで左右に余白があっても、
// 文字が余白へはみ出さないように）。AI の様子を出す帯を足しているときは、帯の上までに描く。
func (g *game) menuLayout() menuLayout {
	gameArea, panel := g.areas()
	if !g.aiPanel {
		return newMenuLayout(gameArea.x, gameArea.w, g.screenH)
	}
	return newMenuLayout(gameArea.x, gameArea.w, panel.y)
}

// menuInput はキーボード・ゲームパッド・マウスの操作をメニューの操作に直す。
type menuInput struct {
	lastMouseX, lastMouseY int // 前のティックのマウスの位置。動いたときだけカーソルを合わせる
}

// followMouse は、マウスの位置 (x, y) を覚え、メニューのカーソルをマウスに合わせるかを返す。前のティックから動いていて、
// ウィンドウが前面にある（focused）ときだけ合わせる。ebiten はウィンドウが前面にないあいだも、ウィンドウからの相対の位置を返す。
// 別のアプリのウィンドウの上でマウスを動かしても、その下に隠れているメニューのカーソルが動かないようにする。
//
// 位置はメニューを閉じているあいだも、前面にないあいだも覚えておく。開いた直後や前面に戻った直後に、
// 動かしていないマウスの下の項目へカーソルが飛ばないように。
func (in *menuInput) followMouse(x, y int, focused bool) bool {
	moved := x != in.lastMouseX || y != in.lastMouseY
	in.lastMouseX, in.lastMouseY = x, y
	return moved && focused
}

// update は 1 ティックぶんの操作を app に渡す。メニューを開く・閉じるのもここで行う。
func (in *menuInput) update(app *emulator.App, pads *gamepads, l menuLayout) {
	x, y := ebiten.CursorPosition()
	follow := in.followMouse(x, y, ebiten.IsFocused())

	if app.ChoosingROM() {
		// ファイルを選ぶ画面を閉じるのは Esc とゲームパッドの「戻る」だけにする。Backspace や右クリックは、選ぶ画面を操作している
		// つもりの入力がこちらに届いたときに、画面を閉じてしまわないように使わない
		if inpututil.IsKeyJustPressed(ebiten.KeyEscape) || pads.justPressed(menuBackButton) {
			app.Press(emulator.MenuKeyBack)
		}
		return
	}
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
	case keyRepeated(ebiten.KeyArrowUp), pads.repeated(ebiten.StandardGamepadButtonLeftTop), pads.stickRepeated(gamepadLeftStickUp):
		app.Press(emulator.MenuKeyUp)
	case keyRepeated(ebiten.KeyArrowDown), pads.repeated(ebiten.StandardGamepadButtonLeftBottom), pads.stickRepeated(gamepadLeftStickDown):
		app.Press(emulator.MenuKeyDown)
	case keyRepeated(ebiten.KeyPageUp), keyRepeated(ebiten.KeyArrowLeft), pads.repeated(ebiten.StandardGamepadButtonLeftLeft), pads.stickRepeated(gamepadLeftStickLeft):
		app.Press(emulator.MenuKeyPageUp)
	case keyRepeated(ebiten.KeyPageDown), keyRepeated(ebiten.KeyArrowRight), pads.repeated(ebiten.StandardGamepadButtonLeftRight), pads.stickRepeated(gamepadLeftStickRight):
		app.Press(emulator.MenuKeyPageDown)
	}

	// マウスの座標は LayoutF の画面の座標で来る。キーでページが替わったかもしれないので、いまのページの区切りで項目に直す
	v := app.MenuView(l.rows)
	if follow {
		app.Point(l.row(float64(x), float64(y), v.Separated))
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		if r := l.row(float64(x), float64(y), v.Separated); r >= 0 {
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
	sw, sh := float32(screen.Bounds().Dx()), float32(l.height)
	// 下地は左右の余白も含めて敷き、文字はハードの画面の範囲（l.left から l.width）に描く
	vector.FillRect(screen, 0, 0, sw, sh, menuBackColor, false)
	left, w := l.left, l.width

	g.drawMenuTitle(screen, l, v)
	for i := range v.Items {
		y := l.itemY(v.Separated, i)
		if v.Separated[i] {
			// 線は項目の上に空けた半行の真ん中に引く
			ly := float32(y - l.line*emulator.MenuSeparatorHeight/2)
			vector.StrokeLine(screen, float32(left+l.margin), ly, float32(left+w-l.margin), ly, 1, menuSeparatorColor, false)
		}
		if i == v.Cursor {
			vector.FillRect(screen, float32(left+l.margin/2), float32(y), float32(w-l.margin), float32(l.line), menuCursorColor, false)
		}
		g.drawMenuItem(screen, l, v, i, y)
	}
	g.face.Size = l.fontSize
	if v.Less {
		g.drawText(screen, "▲", left+w-l.margin*2, textTop(l.itemsTop-l.line, l.line, g.face), menuTextColor)
	}
	if v.More {
		g.drawText(screen, "▼", left+w-l.margin*2, textTop(l.moreY(), l.line, g.face), menuTextColor)
	}
	if v.Message != "" {
		// 知らせは画面のいちばん下の行に出す
		y := float64(sh) - l.line
		vector.FillRect(screen, float32(left), float32(y), float32(w), float32(l.line), menuMessageColor, false)
		g.drawText(screen, truncateRight(printable(v.Message), w-l.margin*2, g.face), left+l.margin, textTop(y, l.line, g.face), menuTextColor)
	}
}

// itemColumns は、メニューの 1 行の中で、文言の右に並べるものの位置。
type itemColumns struct {
	maxLabelW float64 // 文言を描ける幅（超えたら右を切る）
	keyX      float64 // ショートカットキーの表記の左端
	valueX    float64 // 設定の値の左端
}

// itemColumns は、幅が labelW の文言・valueW の設定の値・keyW のキーの表記（無ければ 0）を 1 行に並べるときの位置を返す。
// 値は右端にそろえる。キーは、値があれば文言のすぐ右、無ければ右端にそろえる。文言は、値とキーに重ならない幅で切る。
func (l menuLayout) itemColumns(labelW, valueW, keyW float64) itemColumns {
	x, right := l.left+l.margin, l.left+l.width-l.margin*1.5
	maxW := right - x
	if valueW > 0 {
		maxW -= valueW + l.margin
	}
	if keyW > 0 {
		maxW -= keyW + l.margin
	}
	c := itemColumns{maxLabelW: max(0, maxW), keyX: right - keyW, valueX: right - valueW}
	if valueW > 0 {
		c.keyX = x + min(labelW, c.maxLabelW) + l.margin/2
	}
	return c
}

// maxValueW は、幅が labelW の文言・keyW のキーの表記（無ければ 0）と同じ行で、設定の値を描ける幅を返す。
// 文言とキーを残した幅にするが、文言が長くても、行の半分までは値に使う（文言のほうを切る）。
func (l menuLayout) maxValueW(labelW, keyW float64) float64 {
	w := l.width - l.margin*2.5
	rest := w - labelW - l.margin
	if keyW > 0 {
		rest -= keyW + l.margin
	}
	return max(w/2, rest)
}

// drawMenuItem は v の i 番目の項目の文言・設定の値・ショートカットキーを、上端が y の行に描く。
func (g *game) drawMenuItem(screen *ebiten.Image, l menuLayout, v emulator.MenuView, i int, y float64) {
	label, value, key := printable(v.Items[i]), printable(v.Values[i]), v.Keys[i]
	labelSize, labelColor := l.fontSize, color.Color(menuTextColor)
	if v.Notes[i] {
		labelSize = l.noteSize()
	}
	if !v.Selectable[i] {
		labelColor = menuDisabledColor
	}
	valueColor := color.Color(menuValueColor)
	if i == v.Cursor || !v.Selectable[i] {
		// カーソルの青の上では水色が読みにくいので文言と同じ白に、選べない項目では文言と同じ灰色にする
		valueColor = labelColor
	}

	// 幅は文字の大きさで変わるので、描く大きさにしてから測る
	g.face.Size = l.noteSize()
	keyW := textWidth(key, g.face)
	g.face.Size = labelSize
	labelW := textWidth(label, g.face)
	g.face.Size = l.fontSize
	// 値は末尾を残す（割り当てる入力を待っているあいだ、最後に押した入力が見えるように）
	value = truncateLeft(value, l.maxValueW(labelW, keyW), g.face)
	c := l.itemColumns(labelW, textWidth(value, g.face), keyW)

	g.face.Size = labelSize
	g.drawText(screen, truncateRight(label, c.maxLabelW, g.face), l.left+l.margin, textTop(y, l.line, g.face), labelColor)
	g.face.Size = l.fontSize
	g.drawText(screen, value, c.valueX, textTop(y, l.line, g.face), valueColor)
	g.face.Size = l.noteSize()
	g.drawText(screen, key, c.keyX, textTop(y, l.line, g.face), menuKeyColor)
}

// drawMenuTitle はメニューの見出しを大きく描き、その上に、上の階層のページの名前（パンくず）を小さく薄く描く。
func (g *game) drawMenuTitle(screen *ebiten.Image, l menuLayout, v emulator.MenuView) {
	x, width := l.left+l.margin, l.width-l.margin*3
	top := 0.0 // 見出しを描く範囲の上端。最初のページは、上の階層の行のぶんも使って上下の真ん中に置く
	if len(v.Parents) > 0 {
		top = l.margin/4 + l.crumbsH
		g.face.Size = l.noteSize()
		g.drawText(screen, breadcrumbs(v.Parents, width, g.face), x, textTop(l.margin/4, l.crumbsH, g.face), menuKeyColor)
	}
	title := printable(v.Title)
	g.face.Size = titleSize(title, width, l.fontSize, g.face)
	g.drawText(screen, truncateRight(title, width, g.face), x, textTop(top, l.itemsTop-top, g.face), menuTextColor)
}

// playingText は自動操作スクリプトを再生しているあいだ、画面の下に出す文。
const playingText = "自動操作スクリプトを再生中（Esc / ホームボタン / SELECT+START: メニュー）"

// drawHint は画面の下に、案内の文 hint（メニューの開き方など）を 1 行描く。
func (g *game) drawHint(screen *ebiten.Image, hint string) {
	l := g.menuLayout()
	g.face.Size = l.noteSize()
	sh := float32(l.height)
	h := float32(l.line * 0.8)
	vector.FillRect(screen, float32(l.left), sh-h, float32(l.width), h, menuBackColor, false)
	g.drawText(screen, truncateRight(hint, l.width-l.margin, g.face), l.left+l.margin/2, textTop(float64(sh-h), float64(h), g.face), menuTextColor)
}

// drawFPS は画面の右上に、1 秒あたりの描画回数（ebiten.ActualFPS）を描き、描いた行の下端を返す。
// メニューを開いているあいだは見出しと重なるので呼ばない。
func (g *game) drawFPS(screen *ebiten.Image) float64 {
	return g.drawTopRight(screen, fmt.Sprintf("FPS %.1f", ebiten.ActualFPS()), 0, menuTextColor)
}

// recordingColor は録画中の印の色。
var recordingColor = color.RGBA{R: 0xff, G: 0x40, B: 0x40, A: 0xff}

// drawRecording は画面の右上の y の高さに、録画していることと録画した長さを描き、描いた行の下端を返す。この印は動画には入らない。
func (g *game) drawRecording(screen *ebiten.Image, t time.Duration, y float64) float64 {
	return g.drawTopRight(screen, recordingLabel(t), y, recordingColor)
}

// recordingLabel は録画中の印の文（「● 録画中 1:23」）。
func recordingLabel(t time.Duration) string {
	sec := int(t / time.Second)
	return fmt.Sprintf("● 録画中 %d:%02d", sec/60, sec%60)
}

// speedColor は倍速の印の色。
var speedColor = color.RGBA{R: 0xff, G: 0xd0, B: 0x40, A: 0xff}

// speedLabel は、ゲームの速さが実機の n 倍のときに画面の右上に出す印の文（「▶▶ 2 倍速」）。この印は動画には入らない。
func speedLabel(n int) string {
	return fmt.Sprintf("▶▶ %d 倍速", n)
}

// drawTopRight はハードの画面を置いた場所の右端の、y の高さに、下地を付けて s を 1 行描き、描いた行の下端を返す。
func (g *game) drawTopRight(screen *ebiten.Image, s string, y float64, c color.Color) float64 {
	l := g.menuLayout()
	g.face.Size = l.noteSize()
	w := textWidth(s, g.face) + l.margin
	x := l.left + l.width - w
	h := l.line * 0.8
	vector.FillRect(screen, float32(x), float32(y), float32(w), float32(h), menuBackColor, false)
	g.drawText(screen, s, x+l.margin/2, textTop(y, h, g.face), c)
	return y + h
}

// remoteSymbols は AI の帯に出すボタンの名前のうち、記号にするもの。
var remoteSymbols = map[string]string{"UP": "↑", "DOWN": "↓", "LEFT": "←", "RIGHT": "→"}

// remoteLabel は AI（MCP）が操作しているあいだ、AI の帯の 1 行目の左に出す文（スクリプトを再生していないとき）。
const remoteLabel = "AI 操作中"

// remoteScriptLabel は、AI が始めた自動操作スクリプトを再生しているあいだ、AI の帯の 1 行目の左に、スクリプトの名前の前に出す文。
const remoteScriptLabel = "▶ スクリプト"

// remoteScriptTextName は、AI が文字列で渡した（ファイル名の無い）自動操作スクリプトの名前の代わりに出す文。
const remoteScriptTextName = "（AI が書いたスクリプト）"

// buttonsPart は AI の帯の 1 行目の右に出す文の一部（ボタン 1 つか、押した回数）。held なら白、でなければ灰色で描く。
type buttonsPart struct {
	text string
	held bool
}

// buttonsLabel は、AI の帯の 1 行目の右に出す、ボタン shown を並べた文を、ボタンごとに分けて返す。held は shown のうちいま押しているボタン。
// count が 2 以上なら、続けて押した回数を「×3」のように添える（出しているボタンをすべて押しているときだけ白）。
func buttonsLabel(shown, held machine.Buttons, count int) []buttonsPart {
	heldNames := emulator.ButtonNames(held)
	var parts []buttonsPart
	for _, n := range emulator.ButtonNames(shown) {
		p := buttonsPart{text: n, held: slices.Contains(heldNames, n)}
		if s, ok := remoteSymbols[n]; ok {
			p.text = s
		}
		parts = append(parts, p)
	}
	if len(parts) > 0 && count >= 2 {
		parts = append(parts, buttonsPart{text: fmt.Sprintf("×%d", count), held: shown&^held == 0})
	}
	return parts
}

// formatPlayTime は d を「分:秒」（1 時間を超えたら「時:分:秒」）にする。秒より細かいぶんは切り捨てる。
func formatPlayTime(d time.Duration) string {
	sec := int(d / time.Second)
	if sec >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", sec/3600, sec/60%60, sec%60)
	}
	return fmt.Sprintf("%d:%02d", sec/60, sec%60)
}

// remoteScriptText は、AI が始めた自動操作スクリプトの様子 st を、face で描いた幅が width に収まる「▶ スクリプト 名前 0:12 / 0:30」にする。
// 収まらないときは、時間を残すように名前を「…」で切り、それでも入らなければ名前を外す（それでも入らないほど狭ければ右を切る）。
// 全体の長さが分からない（Lua）ときは経過時間だけ出す。
func remoteScriptText(st emulator.RemoteScriptStatus, width float64, face text.Face) string {
	name := st.Name
	if name == "" {
		name = remoteScriptTextName
	}
	elapsed := formatPlayTime(st.Elapsed)
	if st.Total > 0 {
		elapsed += " / " + formatPlayTime(st.Total)
	}
	head, tail := remoteScriptLabel+" ", " "+elapsed
	if nameWidth := width - textWidth(head, face) - textWidth(tail, face); nameWidth >= textWidth(ellipsis, face) {
		return head + truncateRight(printable(name), nameWidth, face) + tail
	}
	// 名前を「…」にしても入らないほど狭いときは、名前を外し、それでも入らなければ右を切る
	return truncateRight(remoteScriptLabel+tail, width, face)
}

// AI の様子を出す帯の大きさ。ハードの画面の高さの aiPanelRatioNum/aiPanelRatioDen にし、全部で aiPanelLines 行に分ける。
// 1 行目は AI が操作していること（AI が始めたスクリプトの再生中はその名前と時間）と入れているボタン、残りの aiPanelLines-1 行は考えていること。GB（高さ 144）でも、考えを 3 行出せる高さにする。
const (
	aiPanelRatioNum = 3
	aiPanelRatioDen = 10
	aiPanelLines    = 4
)

// aiIdleText は、AI の様子を出す帯に、AI が使われていないあいだ出す文。
const aiIdleText = "AI 待機中"

// AI の様子を出す帯の色。
var (
	aiPanelBackColor = color.RGBA{R: 0x18, G: 0x18, B: 0x18, A: 0xff}
	aiIdleTextColor  = color.Gray{Y: 0x90}
)

// thoughtLines は、考えていることを帯の幅で折り返した行を覚えておく（同じ考えを毎フレーム折り返し直さないため）。
type thoughtLines struct {
	thought string
	width   float64
	size    float64
	lines   []string
}

// get は thought を、face で描いた幅が width に収まるように折り返した行（考えを出す行の数まで）を返す。
func (c *thoughtLines) get(thought string, width float64, face *text.GoTextFace) []string {
	if thought != c.thought || width != c.width || face.Size != c.size {
		c.thought, c.width, c.size = thought, width, face.Size
		c.lines = wrapText(printable(thought), width, face, aiPanelLines-1)
	}
	return c.lines
}

// aiPanelHeight は、高さ h のハードの画面の下に足す、AI の様子を出す帯の高さ（ハードの画素の数、切り上げ）を返す。
func aiPanelHeight(h int) int {
	return (h*aiPanelRatioNum + aiPanelRatioDen - 1) / aiPanelRatioDen
}

// aiPanelState は AI の様子を出す帯に描く中身。描くものはすべてここに入れる
// （録画は、これが前と同じなら帯を描き直さない。ここに無いものを描くと、録画の帯が古いまま残る）。
type aiPanelState struct {
	active        bool // AI が使われているか。false ならほかは空
	thought       string
	scriptPlaying bool                        // AI が始めたスクリプトを再生しているか
	script        emulator.RemoteScriptStatus // 再生しているスクリプト。経過時間は秒より下を切り捨てる
	buttons       machine.Buttons             // 出すボタン（shownButtons）
	held          machine.Buttons             // そのうち、いま押しているボタン
	pressCount    int                         // 続けて押した回数
}

// aiPanelState は、AI の様子を出す帯に描く、いまの中身を返す。
func (g *game) aiPanelState() aiPanelState {
	r := g.app.Remote()
	if !r.Active() {
		return aiPanelState{}
	}
	s := aiPanelState{active: true, thought: r.Thought(), buttons: g.shownButtons.buttons(), held: g.shownButtons.held, pressCount: g.shownButtons.count}
	st, playing := g.app.RemoteScript()
	s.script, s.scriptPlaying = panelScriptStatus(st), playing
	return s
}

// panelScriptStatus は st の経過時間の、帯に出す秒より下を切り捨てる。残すと、フレームごとに帯の中身が変わったことになり、描き直してしまう。
// 全体の長さは変わらないのでそのままにする（1 秒より短いものを 0 にすると、長さが分からないスクリプトと同じ表示になる）。
func panelScriptStatus(st emulator.RemoteScriptStatus) emulator.RemoteScriptStatus {
	st.Elapsed = st.Elapsed.Truncate(time.Second)
	return st
}

// drawAIPanel は a に、AI の様子 s（操作しているか・押している入力・考えていること）を描く。
// 1 行目は、AI が使われていれば色を付けて「AI 操作中」（AI が始めたスクリプトの再生中はその名前と時間）と入れているボタンを（drawRemoteLine）、使われていなければ「AI 待機中」を出す。2 行目からは考えていることを折り返して出す。
// 描く中身は s だけで決める。lines は考えを折り返した行を覚えておくもの（ウィンドウと録画で大きさが違うので、別々に持つ）。
func (g *game) drawAIPanel(screen *ebiten.Image, a area, s aiPanelState, lines *thoughtLines) {
	if a.h <= 0 {
		return
	}
	vector.FillRect(screen, float32(a.x), float32(a.y), float32(a.w), float32(a.h), aiPanelBackColor, false)
	line := a.h / aiPanelLines
	// 行の高さに上下の隙間を残す（メニューの行と同じくらいの詰まり具合）
	g.face.Size = line / 1.4
	margin := g.face.Size / 2
	width := a.w - margin*2
	textY := func(i int) float64 { return a.y + line*float64(i) + (line-g.face.Size)/2 }

	if !s.active {
		g.drawText(screen, truncateRight(aiIdleText, width, g.face), a.x+margin, textY(0), aiIdleTextColor)
		return
	}
	g.drawRemoteLine(screen, area{x: a.x, y: a.y, w: a.w, h: line}, s, margin, textY(0))
	for i, l := range lines.get(s.thought, width, g.face) {
		g.drawText(screen, l, a.x+margin, textY(i+1), menuTextColor)
	}
}

// drawRemoteLine は AI の帯の 1 行目 a に、AI が操作していること（AI が始めたスクリプトを再生していれば、その名前と時間）を左に、
// 入れているボタン（離したあとも少し残す。shownButtons）を右にそろえて描く。文字は左右に margin だけ空け、上端を y にする。
func (g *game) drawRemoteLine(screen *ebiten.Image, a area, s aiPanelState, margin, y float64) {
	back := remoteBackColor
	if s.scriptPlaying {
		back = remoteScriptBackColor
	}
	vector.FillRect(screen, float32(a.x), float32(a.y), float32(a.w), float32(a.h), back, false)

	width := a.w - margin*2
	if bw := g.drawButtonsLabel(screen, s, a.x+a.w-margin, y, width); bw > 0 {
		// 左の文とのあいだに 1 文字ぶん（文字の大きさ）空ける
		width -= bw + g.face.Size
	}
	left := truncateRight(remoteLabel, width, g.face)
	if s.scriptPlaying {
		left = remoteScriptText(s.script, width, g.face)
	}
	if width > 0 {
		g.drawText(screen, left, a.x+margin, y, menuTextColor)
	}
}

// drawButtonsLabel は AI が入れたボタン（shownButtons）を、右端を right、上端を y にして、押しているボタンは白、離したあとの残りは灰色で描く。
// 描いた幅を返す。幅 width に入りきらないときは、まとめて灰色で右を切って描く。
func (g *game) drawButtonsLabel(screen *ebiten.Image, s aiPanelState, right, y, width float64) float64 {
	parts := buttonsLabel(s.buttons, s.held, s.pressCount)
	if len(parts) == 0 {
		return 0
	}
	texts := make([]string, len(parts))
	for i, p := range parts {
		texts[i] = p.text
	}
	all := strings.Join(texts, " ")
	if w := textWidth(all, g.face); w > width {
		all = truncateRight(all, width, g.face)
		w = textWidth(all, g.face)
		g.drawText(screen, all, right-w, y, releasedButtonsColor)
		return w
	}
	w := textWidth(all, g.face)
	x := right - w
	for _, p := range parts {
		c := color.Color(menuTextColor)
		if !p.held {
			c = releasedButtonsColor
		}
		g.drawText(screen, p.text, x, y, c)
		x += textWidth(p.text+" ", g.face)
	}
	return w
}

// drawText は s を (x, y) を左上にして描く。s は printable と truncateRight を通しておく。
func (g *game) drawText(screen *ebiten.Image, s string, x, y float64, c color.Color) {
	op := &text.DrawOptions{}
	op.GeoM.Translate(x, y)
	op.ColorScale.ScaleWithColor(c)
	text.Draw(screen, s, g.face, op)
}
