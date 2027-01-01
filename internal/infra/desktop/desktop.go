// Package desktop は ebiten を包み、ウィンドウへの描画と入力を受け持つ（docs/development/architecture.md）。
// ebiten を import してよいのはこのパッケージと cmd/ だけ。
package desktop

import (
	"errors"
	"fmt"
	"image"
	"io/fs"
	"log/slog"
	"path/filepath"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// 最初のフレームを描くまでの画面の大きさ（NES のウィンドウに出す、左右 8 ドットずつと上下 8 ラインずつを切った画面）。最初のフレームからは App.Step が返す画面の大きさに合わせる。
// NES の ROM を開いたときにウィンドウの大きさが変わらないよう、NES に合わせておく。
const (
	defaultScreenWidth  = 240
	defaultScreenHeight = 224
)

// Options はウィンドウの開き方。
type Options struct {
	// Title はウィンドウのタイトル。
	Title string
	// DisableSound が true なら音を鳴らさず、オーディオデバイスも開かない。速さは経過時間で合わせる。
	// オーディオデバイスが無い環境では、ebiten がゲームループをエラーで止めるので、これで避ける。
	DisableSound bool
	// AIPanel が true なら、ゲームの画面の下の情報パネルに、AI（MCP）が操作しているか・押している入力・考えていることを出す帯を足す
	// （ウィンドウがそのぶん縦に伸びる）。情報パネルは、表示の設定（emulator.Display の InfoPanel）に関わらず出す。MCP のサーバーを立てるときに使う。
	AIPanel bool
	// Quit は終わらせたいときに close されるチャネル。Update（1 秒に 60 回）ごとに close されたかを見て、されていれば
	// ウィンドウを閉じたときと同じように、.sav を書き、録画を保存してから終わる。cmd/ が終了のシグナル（Ctrl+C・kill）を
	// 受けたときに close する。nil なら使わない。
	Quit <-chan struct{}
}

// Run はウィンドウを開いて app を回し、ウィンドウが閉じられるか、メニューで「終了する」を選ぶまで戻らない。
// app が ROM を開いていなければ、ROM を選ぶ画面から始まる。音を鳴らすなら、app のハードは SampleRate で音を作るように作っておく。
//
// ebiten の Update（1 秒に 60 回）ごとに、メニューを閉じていれば emulator.Pacer が決めた回数（等速なら 0〜2 回）だけ Session.Step を呼び、
// キーボードとゲームパッドの入力を 1P に入れる。メニューを開いているあいだは、入力をメニューの操作に使い、ゲームは止める。
func Run(app *emulator.App, opts Options) error {
	face, err := newMenuFace()
	if err != nil {
		return err
	}
	g := &game{
		app:     app,
		title:   opts.Title,
		width:   defaultScreenWidth,
		height:  defaultScreenHeight,
		face:    face,
		aiPanel: opts.AIPanel,
		quit:    opts.Quit,
	}
	g.display = app.Display() // 倍率の上限は情報パネルを出すかで変わるので、先に入れておく
	g.setMaxWindowScale()
	if opts.AIPanel {
		// AI の様子を出す帯も動画に入れる
		app.SetVideoPanel(g.videoPanel)
	}
	d := app.Display()
	g.display = d
	ebiten.SetWindowTitle(opts.Title)
	ebiten.SetWindowSize(g.windowSize(d.Scale))
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	ebiten.SetFullscreen(d.Fullscreen)
	// ウィンドウを閉じるときに、Update で .sav を書いてから終わる
	ebiten.SetWindowClosingHandled(true)
	if !opts.DisableSound {
		g.audio = newAudioQueue(audioQueueCapacity)
		player, err := startAudio(g.audio)
		if err != nil {
			return err
		}
		g.player = player
	}
	err = ebiten.RunGame(g)
	// Update で閉じるのを受け取らずに終わったときも、書き換わった電池付き RAM を .sav に書く（2 度目は何もしない）
	app.Close()
	g.logError()
	if err != nil && !errors.Is(err, ebiten.Termination) {
		return fmt.Errorf("failed to run game: %w", err)
	}
	return nil
}

// game は ebiten.Game の実装。Update・Draw・Layout は ebiten が同じ goroutine から順に呼ぶ。
type game struct {
	app      *emulator.App
	audio    *audioQueue       // nil なら音を鳴らさない。音は pacer が渡す
	player   *audio.Player     // 鳴らしている Player。参照を持ち続けて止まらないようにする
	pacer    *emulator.Pacer   // session の速さ合わせ。ROM を開き直したら作り直す
	session  *emulator.Session // pacer を作ったときの Session
	hintLeft int               // 画面の下にメニューの開き方を出しておく残りのティック数。電源を入れたときに hintFrames にする
	romPath  string            // ウィンドウのタイトルに出している ROM
	title    string
	gamepads gamepads
	inputs   inputBindings    // 人の入力の割り当て（App.Bindings を映したもの）
	capture  inputCapture     // 割り当てる入力を待つ（割り当ての一覧でボタンを選んだあと）
	check    inputCheck       // 押している入力を「入力を確かめる」のページに渡す
	display  emulator.Display // ウィンドウに映した表示の設定
	face     *text.GoTextFace

	frame  *image.RGBA   // 最後に Step で受け取った画面。次の Step で中身が変わる
	screen *ebiten.Image // frame を写す画像。大きさが変わったら作り直す
	pixels []byte        // frame が SubImage のとき、画素を詰め直す先（packedPixels）。毎フレーム作らないよう使い回す
	width  int           // 出す画面（App.Step が返す、Info.Visible で切ったあとの画面）の大きさ
	height int
	// aiPanel は、情報パネルに AI の様子を出す帯を足すか（Options.AIPanel）
	aiPanel      bool
	thoughtLines thoughtLines // 帯に出す考えを折り返した行

	video videoPanelCache // 録画の画面の下に足す、AI の様子を出す帯

	notice     string // 画面の下に出している知らせ（録画を保存したなど）
	noticeLeft int    // notice を出しておく残りのティック数

	screenW, screenH float64 // 描く画面の大きさ（LayoutF が決めた実際の画素数）

	menuInput menuInput // メニューを動かす入力
	// holdUntilRelease は、止めていたゲームに戻ったあと、ボタンをすべて離すまでゲームに入力を渡さないか。
	// メニューで「ゲームに戻る」を選んだ A ボタンや、AI が止めているあいだに人が押していたボタンが、そのままゲームに入らないようにする
	holdUntilRelease bool

	// shownButtons は AI の帯に出す、AI が入れたボタン（離したあとも少し残す）
	shownButtons shownButtons

	quit <-chan struct{} // close されたら終わる（Options.Quit）
}

func (g *game) Update() error {
	if err := g.inputs.update(g.app.Bindings()); err != nil {
		slog.Warn("some bindings are ignored", slog.Any("error", err))
	}
	hand := pressedButtons(g.inputs.keys, ebiten.IsKeyPressed) | g.gamepads.pressedButtons(g.inputs.gamepad)
	if g.aiPanel {
		// ゲームを止めているあいだも、離したボタンは消えていく
		g.shownButtons.tick(g.app.RemoteButtons())
	}

	wasStopped := !g.app.Running()
	if paths := droppedPaths(ebiten.DroppedFiles()); len(paths) > 0 {
		g.app.Drop(paths)
	}
	// 選んだ ROM を開くと Session が替わるので、followROM より前に呼ぶ
	g.app.CollectChosenROM()
	if inpututil.IsKeyJustPressed(ebiten.KeyF11) {
		g.app.ToggleFullscreen()
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF9) {
		g.app.ToggleRecording()
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF8) {
		g.app.CycleSpeed()
	}
	// 割り当てる入力を待っているあいだと、入力を確かめるページを出しているあいだは、押した入力をメニューの操作に使わない
	if !g.capture.update(g.app, &g.gamepads, g.menuLayout()) && !g.check.update(g.app, &g.gamepads, &g.inputs, g.menuLayout()) {
		g.menuInput.update(g.app, &g.gamepads, g.menuLayout())
	}
	// AI（MCP）から頼まれた操作は、人のメニューの操作のあと、ゲームを進める前に行う
	g.app.RunRemote()
	g.applyDisplay()
	g.app.SaveBattery()
	if g.app.QuitRequested() || ebiten.IsWindowBeingClosed() || isClosed(g.quit) {
		// 終わる前に、書き換わった電池付き RAM を .sav に書き、録画を保存する
		g.app.Close()
		g.logError()
		return ebiten.Termination
	}
	g.logError()
	g.followROM()
	g.app.CollectRecordings()
	g.app.UpdateCable()
	g.takeNotice()
	if !g.app.Running() {
		return nil
	}
	if wasStopped {
		g.holdUntilRelease = true
	}
	if g.holdUntilRelease {
		if hand != 0 {
			hand = 0
		} else {
			g.holdUntilRelease = false
		}
	}

	g.hintLeft = max(0, g.hintLeft-1)
	// 録画に入れる帯は、このティックで最初にフレームを書くときに確かめ、変わっていれば描き直す（videoPanel）
	g.video.fresh = false
	// キーボード・ゲームパッドのボタンと AI が押しているボタンは、App.StepInTick が合わせて（左右・上下の同時押しを除いて）1P に入れる
	step := func(seen bool) machine.Output {
		out := g.app.StepInTick(hand, seen)
		if g.aiPanel {
			// AI のボタンはフレームごとに見る（1 フレームだけの押下も帯に出すため）
			g.shownButtons.observe(g.app.StepRemoteButtons())
		}
		return out
	}
	g.pacer.SetSpeed(g.app.Speed())
	if frame := g.pacer.Tick(step); frame != nil {
		// 画面が来なかったときは前の画面を出し続ける
		g.frame = frame
	}
	if g.frame == nil {
		return nil
	}
	if w, h := g.frame.Rect.Dx(), g.frame.Rect.Dy(); w != g.width || h != g.height {
		// ハードの画面の大きさが変わったら（ROM を開き直したときなど）、ウィンドウの大きさも合わせ直す
		g.width, g.height = w, h
		ebiten.SetWindowSize(g.windowSize(g.display.Scale))
	}
	return nil
}

// waitingCablePeerText は、通信ケーブルの相手が止まっていて、ゲームを進められないときに出す印の文。
const waitingCablePeerText = "通信の相手を待っています"

// noticeFrames は知らせ（録画を保存したなど）を画面の下に出しておくティック数（約 4 秒）。
const noticeFrames = 240

// takeNotice は App の知らせがあれば、noticeFrames のあいだ画面の下に出すようにする。出している時間を 1 ティック減らす。
func (g *game) takeNotice() {
	g.noticeLeft = max(0, g.noticeLeft-1)
	if n := g.app.TakeNotice(); n != "" {
		g.notice, g.noticeLeft = n, noticeFrames
	}
}

// followROM は App が開いている ROM が変わったら、速さ合わせを作り直し、ウィンドウのタイトルを変える。
func (g *game) followROM() {
	s := g.app.Session()
	if s == g.session {
		return
	}
	g.session = s
	g.frame = nil
	if g.audio != nil {
		g.audio.Clear()
	}
	// ステートを読み込んでも Session は変わらないので、案内は電源を入れたとき（ROM を開いた・入れ直した）だけ出す
	g.hintLeft = hintFrames
	if s == nil {
		g.pacer = nil
		return
	}
	var out emulator.AudioOut
	if g.audio != nil {
		out = g.audio
	}
	g.pacer = emulator.NewPacer(s.Machine().Info().FPS, SampleRate, out, SystemClock{})
	if p := g.app.ROMPath(); p != g.romPath {
		g.romPath = p
		ebiten.SetWindowTitle(g.title + " - " + filepath.Base(p))
	}
}

func (g *game) Draw(screen *ebiten.Image) {
	a := g.areas()
	if g.frame != nil {
		g.drawFrame(screen, a.game)
	}
	if g.showsPanel() {
		// メニューは情報パネルの上までに描くので、メニューを開いていてもパネルは見える（AI の様子も分かるように）
		g.drawStatusRow(screen, a.status)
	} else {
		g.drawOverlay(screen)
	}
	if g.aiPanel {
		g.drawAIPanel(screen, a.ai, g.aiPanelState(), &g.thoughtLines)
	}
	if g.app.MenuVisible() {
		g.drawMenu(screen)
	}
}

// area は画面の中の長方形（LayoutF の画面の座標）。
type area struct {
	x, y, w, h float64
}

// screenAreas は画面の中の、ハードの画面と、その下の情報パネル（状態の行と AI の様子を出す帯）の場所。出さないものの高さは 0。
type screenAreas struct {
	game, status, ai area
}

// areas はいまの画面での、ハードの画面と情報パネルの場所を返す。
func (g *game) areas() screenAreas {
	statusH, aiH := g.panelHeights()
	gameArea, panel := splitScreen(g.width, g.height, statusH+aiH, int(g.screenW), int(g.screenH))
	scale := gameArea.h / float64(g.height)
	status, ai := panel, panel
	status.h = float64(statusH) * scale
	ai.y += status.h
	ai.h = float64(aiH) * scale
	return screenAreas{game: gameArea, status: status, ai: ai}
}

// panelHeights は情報パネルの、状態の行と AI の様子を出す帯の高さ（ハードの画素の数）を返す。出さないものは 0。
func (g *game) panelHeights() (statusH, aiH int) {
	if g.showsPanel() {
		statusH = statusRowHeight(g.height)
	}
	if g.aiPanel {
		aiH = aiPanelHeight(g.height)
	}
	return statusH, aiH
}

// splitScreen は、w×h のハードの画面と、その下に足す高さ panelH の情報パネルを合わせたものを、縦横の比を保って outW×outH に収まる
// 最大の大きさで真ん中に置いたときの、ハードの画面の場所とパネルの場所を返す。
func splitScreen(w, h, panelH, outW, outH int) (gameArea, panelArea area) {
	scale, x, y := fitRect(w, h+panelH, outW, outH)
	gameArea = area{x: x, y: y, w: float64(w) * scale, h: float64(h) * scale}
	panelArea = area{x: x, y: y + gameArea.h, w: gameArea.w, h: float64(panelH) * scale}
	return gameArea, panelArea
}

// windowSize は倍率 scale のときのウィンドウの大きさを返す。情報パネルを出すときは、そのぶん縦に伸ばす。
func (g *game) windowSize(scale int) (int, int) {
	return g.width * scale, g.windowHeight() * scale
}

// windowHeight は倍率 1 のときのウィンドウの高さ（ハードの画面と、情報パネルを合わせた高さ。ハードの画素の数）を返す。
func (g *game) windowHeight() int {
	statusH, aiH := g.panelHeights()
	return g.height + statusH + aiH
}

// drawFrame はハードの画面を、gameArea（areas が縦横の比を保って真ん中に置いた場所）いっぱいに拡大して描く。
func (g *game) drawFrame(screen *ebiten.Image, gameArea area) {
	if g.screen == nil || g.screen.Bounds().Dx() != g.width || g.screen.Bounds().Dy() != g.height {
		if g.screen != nil {
			g.screen.Deallocate()
		}
		g.screen = ebiten.NewImage(g.width, g.height)
	}
	g.screen.WritePixels(packedPixels(g.frame, &g.pixels))
	op := &ebiten.DrawImageOptions{}
	scale := gameArea.w / float64(g.width)
	op.GeoM.Scale(scale, scale)
	op.GeoM.Translate(gameArea.x, gameArea.y)
	screen.DrawImage(g.screen, op)
}

// fitRect は w×h を、縦横の比を保って W×H に収まる最大の大きさにしたときの倍率と、真ん中に置くときの左上の位置を返す。
func fitRect(w, h, outW, outH int) (scale, x, y float64) {
	scale = min(float64(outW)/float64(w), float64(outH)/float64(h))
	x = (float64(outW) - float64(w)*scale) / 2
	y = (float64(outH) - float64(h)*scale) / 2
	return scale, x, y
}

// Layout は ebiten.Game の実装。ebiten は LayoutF があればそちらを使うので、ここは同じ大きさを返すだけ。
func (g *game) Layout(outsideWidth, outsideHeight int) (int, int) {
	w, h := g.LayoutF(float64(outsideWidth), float64(outsideHeight))
	return int(w), int(h)
}

// logError はメニューの操作などで App に残ったエラーをログに出す。
func (g *game) logError() {
	if err := g.app.TakeError(); err != nil {
		slog.Error("failed to do app action", slog.Any("error", err))
	}
}

// applyDisplay は App の表示の設定が変わっていたら、ウィンドウに映す。
func (g *game) applyDisplay() {
	// 倍率の上限は情報パネルを出すかで変わるので、上限を決め直す前に映す
	old := g.display
	g.display.InfoPanel = g.app.Display().InfoPanel
	// ウィンドウを別のモニタへ移したときのために、毎ティック上限を決め直す
	g.setMaxWindowScale()
	d := g.app.Display()
	if needsResize(old, d, g.aiPanel) {
		ebiten.SetWindowSize(g.windowSize(d.Scale))
	}
	if d.Fullscreen != g.display.Fullscreen {
		ebiten.SetFullscreen(d.Fullscreen)
	}
	g.display = d
}

// needsResize は、表示の設定が old から d に変わったときに、ウィンドウの大きさを合わせ直すかを返す。倍率が変わったときと、情報パネルを
// 出すかが変わったときに合わせ直す。AI の帯を出すとき（aiPanel）は、設定に関わらずパネルを出していて高さが変わらないので、後者は見ない。
func needsResize(old, d emulator.Display, aiPanel bool) bool {
	return d.Scale != old.Scale || (d.InfoPanel != old.InfoPanel && !aiPanel)
}

// setMaxWindowScale は、いまのモニタに収まる倍率の上限を app に知らせる。モニタが分からない（nil）ときは何もしない。
func (g *game) setMaxWindowScale() {
	if m := ebiten.Monitor(); m != nil {
		mw, mh := m.Size()
		g.app.SetMaxWindowScale(maxWindowScale(mw, mh, g.width, g.windowHeight()))
	}
}

// maxWindowScale は、大きさ monW×monH のモニタに収まるウィンドウの倍率（画面 w×h の何倍か）の上限を返す。
// タイトルバーやタスクバーのぶん、モニタの 9 割に収める。収まらなくても 1 は返す。
func maxWindowScale(monW, monH, w, h int) int {
	return max(1, min(monW*9/10/w, monH*9/10/h))
}

// LayoutF は画面を、ウィンドウの大きさに画面の拡大率（高解像度ディスプレイ）を掛けた実際の画素数で描く
// （メニューの文字をなめらかに描くため）。ハードの画面は drawFrame で拡大する。
func (g *game) LayoutF(outsideWidth, outsideHeight float64) (float64, float64) {
	s := 1.0
	if m := ebiten.Monitor(); m != nil {
		// モニターが分からないときは nil が返る
		s = m.DeviceScaleFactor()
	}
	g.screenW, g.screenH = outsideWidth*s, outsideHeight*s
	return g.screenW, g.screenH
}

// SystemClock は OS の時計（emulator.Clock の実装）。
type SystemClock struct{}

// Now は今の時刻を返す。
func (SystemClock) Now() time.Time { return time.Now() }

// packedPixels は、img の画素を行の間に隙間なく並べたバイト列を返す（WritePixels が求める形）。
// NewRGBA で作った (0,0) から始まる画像なら Pix をそのまま返し、SubImage などで行の間に隙間があれば詰め直す。
// 詰め直すときは *buf の領域に書き（足りなければ append で広げる）、詰め直したものを *buf に残して次の呼び出しで使い回す。
func packedPixels(img *image.RGBA, buf *[]byte) []byte {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	if img.Stride == 4*w && len(img.Pix) == 4*w*h {
		return img.Pix
	}
	out := (*buf)[:0]
	for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
		i := img.PixOffset(img.Rect.Min.X, y)
		out = append(out, img.Pix[i:i+4*w]...)
	}
	*buf = out
	return out
}

// droppedPaths はウィンドウへドラッグ&ドロップされたファイルとフォルダの実際のパスを返す（ebiten.DroppedFiles の一番上の階層）。
// 実際のパスが分からないもの（ebiten.AbsPather でないもの）は使わない。
func droppedPaths(dropped fs.FS) []string {
	if dropped == nil {
		return nil
	}
	entries, err := fs.ReadDir(dropped, ".")
	if err != nil {
		return nil
	}
	var paths []string
	for _, e := range entries {
		f, err := dropped.Open(e.Name())
		if err != nil {
			continue
		}
		if p, ok := f.(ebiten.AbsPather); ok {
			paths = append(paths, p.AbsPath())
		}
		_ = f.Close()
	}
	return paths
}

// isClosed はチャネル c が close されていれば true を返す（待たずにすぐ返す）。c が nil なら false。
func isClosed(c <-chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}
