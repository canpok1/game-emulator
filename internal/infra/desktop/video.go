package desktop

import (
	"image"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
)

// videoPanel は録画の画面の下に足す、AI の様子を出す帯（ウィンドウと同じもの）を作る。画面の拡大と合成は emulator がする。
// 帯は描くのに手間がかかる（ebiten の画像に描いて画素を読み出す）ので、中身が変わったときだけ描き直す。中身はティックごとに 1 度だけ見て、そのティックで進めたフレームすべてに同じ帯を使う。
type videoPanel struct {
	image  *ebiten.Image // 帯を描く画像
	pixels *image.RGBA   // image から読み出した画素
	state  aiPanelState  // pixels に描いた中身
	fresh  bool          // このティックに中身を見たか。Update の初めに false にする
	lines  thoughtLines  // 帯の考えを折り返した行（ウィンドウとは大きさが違うので別に持つ）
}

// videoPanelSize は、w×h のハードの画面の動画に足す帯の大きさ（動画の画素の数）を返す。
func videoPanelSize(w, h int) (int, int) {
	return w * emulator.VideoScale, aiPanelHeight(h) * emulator.VideoScale
}

// videoPanel は w×h のハードの画面の録画に足す帯を返す（emulator.VideoPanel。AI の様子を出す帯を出すときだけ App に渡す）。
// Update の中で、App.Step から呼ばれる。このティックで初めてなら、帯の中身を見て、前に描いたものと違えば描き直す。
func (g *game) videoPanel(w, h int) *image.RGBA {
	v := &g.video
	pw, ph := videoPanelSize(w, h)
	resized := v.pixels == nil || v.pixels.Rect.Dx() != pw || v.pixels.Rect.Dy() != ph
	if v.fresh && !resized {
		return v.pixels
	}
	v.fresh = true
	if s := g.aiPanelState(); resized || s != v.state {
		v.state = s
		g.renderVideoPanel(pw, ph)
	}
	return v.pixels
}

// renderVideoPanel は録画に入れる帯を、w×h（動画の画素の数）で v.state の中身に描き、画素を読み出しておく。
func (g *game) renderVideoPanel(w, h int) {
	v := &g.video
	if v.image == nil || v.image.Bounds().Dx() != w || v.image.Bounds().Dy() != h {
		if v.image != nil {
			v.image.Deallocate()
		}
		v.image = ebiten.NewImage(w, h)
		v.pixels = image.NewRGBA(image.Rect(0, 0, w, h))
	}
	v.image.Clear()
	g.drawAIPanel(v.image, area{w: float64(w), h: float64(h)}, v.state, &v.lines)
	v.image.ReadPixels(v.pixels.Pix)
}
