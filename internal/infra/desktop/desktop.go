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
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// 最初のフレームを描くまでのハードの画面の大きさ（NES の画面）。最初のフレームからはハードの画面の大きさに合わせる。
const (
	defaultScreenWidth  = 256
	defaultScreenHeight = 240
)

// Options はウィンドウの開き方。
type Options struct {
	// Title はウィンドウのタイトル。
	Title string
	// Scale はウィンドウの大きさを、ハードの画面の何倍にするか。
	Scale int
	// DisableSound が true なら音を鳴らさず、オーディオデバイスも開かない。速さは経過時間で合わせる。
	// オーディオデバイスが無い環境では、ebiten がゲームループをエラーで止めるので、これで避ける。
	DisableSound bool
}

// Run はウィンドウを開いて app を回し、ウィンドウが閉じられるか、メニューで「終了する」を選ぶまで戻らない。
// app が ROM を開いていなければ、ROM を選ぶ画面から始まる。音を鳴らすなら、app のハードは SampleRate で音を作るように作っておく。
//
// ebiten の Update（1 秒に 60 回）ごとに、メニューを閉じていれば emulator.Pacer が決めた回数（0〜2 回）だけ Session.Step を呼び、
// キーボードとゲームパッドの入力を 1P に入れる。メニューを開いているあいだは、入力をメニューの操作に使い、ゲームは止める。
func Run(app *emulator.App, opts Options) error {
	if opts.Scale < 1 {
		opts.Scale = 1
	}
	face, err := newMenuFace()
	if err != nil {
		return err
	}
	ebiten.SetWindowTitle(opts.Title)
	ebiten.SetWindowSize(defaultScreenWidth*opts.Scale, defaultScreenHeight*opts.Scale)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	g := &game{
		app:    app,
		title:  opts.Title,
		scale:  opts.Scale,
		width:  defaultScreenWidth,
		height: defaultScreenHeight,
		face:   face,
	}
	if !opts.DisableSound {
		g.audio = newAudioQueue(audioQueueCapacity)
		player, err := startAudio(g.audio)
		if err != nil {
			return err
		}
		g.player = player
	}
	if err := ebiten.RunGame(g); err != nil && !errors.Is(err, ebiten.Termination) {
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
	scale    int
	face     *text.GoTextFace

	frame  *image.RGBA   // 最後に Step で受け取った画面。次の Step で中身が変わる
	screen *ebiten.Image // frame を写す画像。大きさが変わったら作り直す
	width  int           // ハードの画面の大きさ
	height int

	screenW, screenH float64 // 描く画面の大きさ（LayoutF が決めた実際の画素数）

	menuInput menuInput // メニューを動かす入力
	// holdUntilRelease はメニューを閉じたあと、ボタンをすべて離すまでゲームに入力を渡さないか。
	// メニューで「ゲームに戻る」を選んだ A ボタンが、そのままゲームに入らないようにする
	holdUntilRelease bool
}

func (g *game) Update() error {
	hand := withoutOpposites(pressedButtons(defaultKeyBindings, ebiten.IsKeyPressed) | g.gamepads.pressedButtons())

	wasMenu := g.app.MenuVisible()
	if paths := droppedPaths(ebiten.DroppedFiles()); len(paths) > 0 {
		g.app.Drop(paths)
	}
	g.menuInput.update(g.app, &g.gamepads, g.menuLayout())
	if err := g.app.TakeError(); err != nil {
		slog.Error("failed to do menu action", slog.Any("error", err))
	}
	if g.app.QuitRequested() {
		return ebiten.Termination
	}
	g.followROM()
	if !g.app.Running() {
		return nil
	}
	if wasMenu {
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
	session := g.session
	if frame := g.pacer.Tick(func() machine.Output { return session.Step(hand) }); frame != nil {
		// 画面が来なかったときは前の画面を出し続ける
		g.frame = frame
	}
	if g.frame == nil {
		return nil
	}
	if w, h := g.frame.Rect.Dx(), g.frame.Rect.Dy(); w != g.width || h != g.height {
		// ハードの画面の大きさが変わったら（ROM を開き直したときなど）、ウィンドウの大きさも合わせ直す
		g.width, g.height = w, h
		ebiten.SetWindowSize(w*g.scale, h*g.scale)
	}
	return nil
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
	if g.frame != nil {
		g.drawFrame(screen)
	}
	if g.app.MenuVisible() {
		g.drawMenu(screen)
		return
	}
	s := g.app.Session()
	switch {
	case s == nil:
	case s.Playing():
		g.drawHint(screen, playingText)
	case g.hintLeft > 0:
		g.drawHint(screen, hintText)
	}
}

// drawFrame はハードの画面を、縦横の比を保ったままウィンドウいっぱいに拡大して真ん中に描く。
func (g *game) drawFrame(screen *ebiten.Image) {
	if g.screen == nil || g.screen.Bounds().Dx() != g.width || g.screen.Bounds().Dy() != g.height {
		if g.screen != nil {
			g.screen.Deallocate()
		}
		g.screen = ebiten.NewImage(g.width, g.height)
	}
	g.screen.WritePixels(packedPixels(g.frame))
	sw, sh := screen.Bounds().Dx(), screen.Bounds().Dy()
	scale, x, y := fitRect(g.width, g.height, sw, sh)
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(scale, scale)
	op.GeoM.Translate(x, y)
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
func packedPixels(img *image.RGBA) []byte {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	if img.Stride == 4*w && len(img.Pix) == 4*w*h {
		return img.Pix
	}
	out := make([]byte, 0, 4*w*h)
	for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
		i := img.PixOffset(img.Rect.Min.X, y)
		out = append(out, img.Pix[i:i+4*w]...)
	}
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
