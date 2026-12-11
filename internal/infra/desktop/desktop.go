// Package desktop は ebiten を包み、ウィンドウへの描画と入力を受け持つ（docs/development/architecture.md）。
// ebiten を import してよいのはこのパッケージと cmd/ だけ。
package desktop

import (
	"fmt"
	"image"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// 最初のフレームを描くまでの論理画面の大きさ（NES の画面）。最初のフレームからはハードの画面の大きさに合わせる。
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

// Run はウィンドウを開いて s を回し、ウィンドウが閉じられるまで戻らない。音を鳴らすなら、s のハードは SampleRate で音を作るように作っておく。
// ebiten の Update（1 秒に 60 回）ごとに、emulator.Pacer が決めた回数（0〜2 回）だけ s.Step を呼び、キーボードとゲームパッドの入力を 1P に入れる。
func Run(s *emulator.Session, opts Options) error {
	if opts.Scale < 1 {
		opts.Scale = 1
	}
	ebiten.SetWindowTitle(opts.Title)
	ebiten.SetWindowSize(defaultScreenWidth*opts.Scale, defaultScreenHeight*opts.Scale)
	g := &game{
		session: s,
		scale:   opts.Scale,
		width:   defaultScreenWidth,
		height:  defaultScreenHeight,
	}
	if opts.DisableSound {
		g.pacer = emulator.NewPacer(s.Machine().Info().FPS, SampleRate, nil, systemClock{})
	} else {
		g.audio = newAudioQueue(audioQueueCapacity)
		player, err := startAudio(g.audio)
		if err != nil {
			return err
		}
		g.player = player
		g.pacer = emulator.NewPacer(s.Machine().Info().FPS, SampleRate, g.audio, systemClock{})
	}
	if err := ebiten.RunGame(g); err != nil {
		return fmt.Errorf("failed to run game: %w", err)
	}
	return nil
}

// game は ebiten.Game の実装。Update・Draw・Layout は ebiten が同じ goroutine から順に呼ぶ。
type game struct {
	session  *emulator.Session
	audio    *audioQueue   // nil なら音を鳴らさない。音は pacer が渡す
	player   *audio.Player // 鳴らしている Player。参照を持ち続けて止まらないようにする
	pacer    *emulator.Pacer
	gamepads gamepads
	scale    int

	frame  *image.RGBA   // 最後に Step で受け取った画面。次の Step で中身が変わる
	screen *ebiten.Image // frame を写す画像。大きさが変わったら作り直す
	width  int           // 論理画面の大きさ（ハードの画面の大きさ）
	height int
}

func (g *game) Update() error {
	// キーボードとゲームパッドのどちらで押しても 1P のボタンになる
	hand := withoutOpposites(pressedButtons(defaultKeyBindings, ebiten.IsKeyPressed) | g.gamepads.pressedButtons())
	if frame := g.pacer.Tick(func() machine.Output { return g.session.Step(hand) }); frame != nil {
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

func (g *game) Draw(screen *ebiten.Image) {
	if g.frame == nil {
		return
	}
	if g.screen == nil || g.screen.Bounds().Dx() != g.width || g.screen.Bounds().Dy() != g.height {
		if g.screen != nil {
			g.screen.Deallocate()
		}
		g.screen = ebiten.NewImage(g.width, g.height)
	}
	g.screen.WritePixels(packedPixels(g.frame))
	screen.DrawImage(g.screen, nil)
}

func (g *game) Layout(_, _ int) (int, int) {
	return g.width, g.height
}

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

// systemClock は OS の時計（emulator.Clock の実装）。
type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now() }
