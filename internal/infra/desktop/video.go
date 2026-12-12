package desktop

import (
	"image"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
)

// videoCompositor は録画に書く画面（ハードの画面を emulator.VideoScale 倍にし、その下に AI の様子を出す帯を足したもの）を作る。
// 帯はティックごとに 1 度だけ描いて写しておき（renderVideoPanel）、そのティックで進めたフレームすべてに使う。
type videoCompositor struct {
	panelImage *ebiten.Image // 帯を描く画像
	panel      *image.RGBA   // panelImage から写した帯の画素
	out        *image.RGBA   // 動画に書く画面。大きさが変わるまで使い回す
	lines      thoughtLines  // 帯の考えを折り返した行（ウィンドウとは大きさが違うので別に持つ）
}

// videoPanelSize は、w×h のハードの画面の動画に足す帯の大きさ（動画の画素の数）を返す。
func videoPanelSize(w, h int) (int, int) {
	return w * emulator.VideoScale, aiPanelHeight(h) * emulator.VideoScale
}

// renderVideoPanel は録画に入れる帯を、動画の大きさでいまの様子に描き直して写す。
func (g *game) renderVideoPanel() {
	v := &g.video
	w, h := videoPanelSize(g.width, g.height)
	if v.panelImage == nil || v.panelImage.Bounds().Dx() != w || v.panelImage.Bounds().Dy() != h {
		if v.panelImage != nil {
			v.panelImage.Deallocate()
		}
		v.panelImage = ebiten.NewImage(w, h)
		v.panel = image.NewRGBA(image.Rect(0, 0, w, h))
	}
	v.panelImage.Clear()
	g.drawAIPanel(v.panelImage, area{w: float64(w), h: float64(h)}, &v.lines)
	v.panelImage.ReadPixels(v.panel.Pix)
}

// composeVideoFrame は録画に書く画面を作る（emulator.VideoComposer）。帯を写していなければ（大きさが合わなければ）帯の場所は黒くする。
func (g *game) composeVideoFrame(frame *image.RGBA) *image.RGBA {
	return g.video.compose(frame)
}

// compose は frame を emulator.VideoScale 倍にして上に置き、その下に写しておいた帯を置いた画面を返す。
func (v *videoCompositor) compose(frame *image.RGBA) *image.RGBA {
	const s = emulator.VideoScale
	fw, fh := frame.Rect.Dx(), frame.Rect.Dy()
	pw, ph := videoPanelSize(fw, fh)
	w, h := fw*s, fh*s+ph
	if v.out == nil || v.out.Rect.Dx() != w || v.out.Rect.Dy() != h {
		v.out = image.NewRGBA(image.Rect(0, 0, w, h))
	}
	// ハードの画面は、1 行を横に s 倍にしてから、それを s 行に写す（ドットをぼかさない）
	for y := range fh {
		src := frame.Pix[frame.PixOffset(frame.Rect.Min.X, frame.Rect.Min.Y+y):]
		top := v.out.Pix[y*s*v.out.Stride:]
		for x := range fw {
			px := src[x*4 : x*4+4]
			for i := range s {
				copy(top[(x*s+i)*4:], px)
			}
		}
		for i := 1; i < s; i++ {
			copy(v.out.Pix[(y*s+i)*v.out.Stride:(y*s+i)*v.out.Stride+w*4], top[:w*4])
		}
	}
	panelTop := v.out.Pix[fh*s*v.out.Stride:]
	if v.panel != nil && v.panel.Rect.Dx() == pw && v.panel.Rect.Dy() == ph {
		copy(panelTop, v.panel.Pix)
	} else {
		for i := 0; i < len(panelTop); i += 4 {
			panelTop[i], panelTop[i+1], panelTop[i+2], panelTop[i+3] = 0, 0, 0, 0xff
		}
	}
	return v.out
}
