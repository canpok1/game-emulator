// Package desktop は ebiten を包み、ウィンドウへの描画と入力を受け持つ（docs/development/architecture.md）。
// ebiten を import してよいのはこのパッケージと cmd/ だけ。
package desktop

import (
	"fmt"
	"image"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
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
}

// Run はウィンドウを開いて s を回し、ウィンドウが閉じられるまで戻らない。
// ebiten の Update（1 秒に 60 回）ごとに s.Step を 1 回呼び、キーボードの入力を 1P に入れる。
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
	if err := ebiten.RunGame(g); err != nil {
		return fmt.Errorf("failed to run game: %w", err)
	}
	return nil
}

// game は ebiten.Game の実装。Update・Draw・Layout は ebiten が同じ goroutine から順に呼ぶ。
type game struct {
	session *emulator.Session
	scale   int

	frame  *image.RGBA   // 最後に Step で受け取った画面。次の Step で中身が変わる
	screen *ebiten.Image // frame を写す画像。大きさが変わったら作り直す
	width  int           // 論理画面の大きさ（ハードの画面の大きさ）
	height int
}

func (g *game) Update() error {
	out := g.session.Step(pressedButtons(defaultKeyBindings, ebiten.IsKeyPressed))
	g.frame = out.Frame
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
	g.screen.WritePixels(g.frame.Pix)
	screen.DrawImage(g.screen, nil)
}

func (g *game) Layout(_, _ int) (int, int) {
	return g.width, g.height
}
