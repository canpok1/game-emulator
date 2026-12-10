// Package desktop は ebiten を包み、ウィンドウへの描画と入力を受け持つ（docs/development/architecture.md）。
// ebiten を import してよいのはこのパッケージと cmd/ だけ。
package desktop

import (
	"fmt"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
)

// 論理画面の大きさ。ウィンドウはこの2倍で開く。
const (
	screenWidth  = 256
	screenHeight = 240
)

// Run はウィンドウを開いて message を表示し、ウィンドウが閉じられるまで戻らない。
func Run(title, message string) error {
	ebiten.SetWindowTitle(title)
	ebiten.SetWindowSize(screenWidth*2, screenHeight*2)
	if err := ebiten.RunGame(&game{message: message}); err != nil {
		return fmt.Errorf("failed to run game: %w", err)
	}
	return nil
}

// game は ebiten.Game の実装。
type game struct {
	message string
}

func (g *game) Update() error {
	return nil
}

func (g *game) Draw(screen *ebiten.Image) {
	ebitenutil.DebugPrint(screen, g.message)
}

func (g *game) Layout(_, _ int) (int, int) {
	return screenWidth, screenHeight
}
