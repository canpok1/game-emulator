package desktop

import (
	"image"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
)

// videoPanelCache は録画の画面の下に足す、AI の様子を出す帯（ウィンドウと同じもの）を、描いた画素ごと覚えておく。画面の拡大と合成は、動画を書く側（internal/infra/ffmpeg）がする。
// 帯は描くのに手間がかかる（ebiten の画像に描いて画素を読み出す）ので、中身が変わったときだけ描き直す。中身はティックごとに 1 度だけ見て、そのティックで進めたフレームすべてに同じ帯を使う。
type videoPanelCache struct {
	image  *ebiten.Image // 帯を描く画像
	pixels *image.RGBA   // image から読み出した画素。録画があとで読むので書き換えず、描き直すたびに作り直す
	state  aiPanelState  // pixels に描いた中身
	fresh  bool          // このティックに中身を見たか。Update の初めに false にする
	lines  thoughtLines  // 帯の考えを折り返した行（ウィンドウとは大きさが違うので別に持つ）
}

// videoPanelSize は、w×h のハードの画面の動画に足す帯の大きさ（動画の画素の数）を返す。
func videoPanelSize(w, h int) (int, int) {
	return w * emulator.VideoScale, aiPanelHeight(h) * emulator.VideoScale
}

// videoPanel は w×h のハードの画面の録画に足す帯を返す（emulator.VideoPanel。AI の様子を出す帯を出すときだけ App に渡す）。
// Update の中で、App.Step から呼ばれる。帯の中身か大きさが前に描いたものと違えば描き直す。
func (g *game) videoPanel(w, h int) *image.RGBA {
	v := &g.video
	pw, ph := videoPanelSize(w, h)
	if v.needsRender(pw, ph, g.aiPanelState) {
		g.renderVideoPanel(pw, ph)
	}
	return v.pixels
}

// needsRender は、w×h の帯を描き直すか（中身か大きさが、前に描いたものと違うか）を返す。描き直すなら、描く中身を v.state に入れておく。
// 中身（state）を見るのは、ティックで初めて呼んだときと、大きさが変わったときだけ。
func (v *videoPanelCache) needsRender(w, h int, state func() aiPanelState) bool {
	resized := v.pixels == nil || v.pixels.Rect.Dx() != w || v.pixels.Rect.Dy() != h
	if v.fresh && !resized {
		return false
	}
	v.fresh = true
	s := state()
	if s == v.state && !resized {
		return false
	}
	v.state = s
	return true
}

// renderVideoPanel は録画に入れる帯を、w×h（動画の画素の数）で v.state の中身（needsRender が入れる）に描き、画素を読み出しておく。
func (g *game) renderVideoPanel(w, h int) {
	v := &g.video
	if v.image == nil || v.image.Bounds().Dx() != w || v.image.Bounds().Dy() != h {
		if v.image != nil {
			v.image.Deallocate()
		}
		v.image = ebiten.NewImage(w, h)
	}
	v.image.Clear()
	g.drawAIPanel(v.image, area{w: float64(w), h: float64(h)}, v.state, &v.lines)
	v.pixels = image.NewRGBA(image.Rect(0, 0, w, h))
	v.image.ReadPixels(v.pixels.Pix)
}
