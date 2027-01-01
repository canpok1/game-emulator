package desktop

import (
	"bytes"
	"image"
	"math"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
)

func TestPackedPixels(t *testing.T) {
	t.Parallel()

	// 3x2 の画像の各画素に、行と列が分かる値を入れる
	full := image.NewRGBA(image.Rect(0, 0, 3, 2))
	for i := range full.Pix {
		full.Pix[i] = byte(i)
	}

	tests := []struct {
		name string
		img  *image.RGBA
		want []byte
	}{
		{
			name: "when image starts at origin without padding, return pixels as is",
			img:  full,
			want: full.Pix,
		},
		{
			name: "when image is a sub image, pack rows without gaps",
			img:  full.SubImage(image.Rect(1, 0, 3, 2)).(*image.RGBA),
			want: []byte{4, 5, 6, 7, 8, 9, 10, 11, 16, 17, 18, 19, 20, 21, 22, 23},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var buf []byte
			got := packedPixels(tt.img, &buf)
			if !bytes.Equal(got, tt.want) {
				t.Errorf("wrong pixels\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}

func TestPackedPixelsReusesBuffer(t *testing.T) {
	t.Parallel()

	full := image.NewRGBA(image.Rect(0, 0, 3, 2))
	for i := range full.Pix {
		full.Pix[i] = byte(i)
	}
	var buf []byte
	// 大きい SubImage を詰めてから小さい SubImage を詰めると、同じ領域に書き、前の残りは混ざらない
	_ = packedPixels(full.SubImage(image.Rect(1, 0, 3, 2)).(*image.RGBA), &buf)
	before := cap(buf)
	got := packedPixels(full.SubImage(image.Rect(2, 0, 3, 2)).(*image.RGBA), &buf)
	want := []byte{8, 9, 10, 11, 20, 21, 22, 23}
	if !bytes.Equal(got, want) || cap(buf) != before || &got[0] != &buf[0] {
		t.Errorf("wrong packed pixels\nwant:%v (cap %v, in buf)\ngot :%v (cap %v, in buf %v)", want, before, got, cap(buf), &got[0] == &buf[0])
	}
}

func TestFitRect(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name                    string
		w, h, outW, outH        int
		wantScale, wantX, wantY float64
	}{
		{name: "when window is exactly double, fill it", w: 256, h: 240, outW: 512, outH: 480, wantScale: 2},
		{name: "when window is wide, center horizontally", w: 256, h: 240, outW: 800, outH: 480, wantScale: 2, wantX: 144},
		{name: "when window is tall, center vertically", w: 256, h: 240, outW: 512, outH: 600, wantScale: 2, wantY: 60},
		{name: "when scale is not integer, keep aspect ratio", w: 256, h: 240, outW: 640, outH: 600, wantScale: 2.5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			scale, x, y := fitRect(tt.w, tt.h, tt.outW, tt.outH)
			if scale != tt.wantScale || x != tt.wantX || y != tt.wantY {
				t.Errorf("wrong rect\nwant:%v,%v,%v\ngot :%v,%v,%v", tt.wantScale, tt.wantX, tt.wantY, scale, x, y)
			}
		})
	}
}

func TestSplitScreen(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name                string
		w, h, panelH        int
		outW, outH          int
		wantGame, wantPanel area
	}{
		{
			name: "when no panel, game fills window like fitRect", w: 256, h: 240, panelH: 0, outW: 512, outH: 480,
			wantGame: area{w: 512, h: 480}, wantPanel: area{y: 480, w: 512},
		},
		{
			name: "when panel is added, put it below game", w: 256, h: 240, panelH: 72, outW: 512, outH: 624,
			wantGame: area{w: 512, h: 480}, wantPanel: area{y: 480, w: 512, h: 144},
		},
		{
			name: "when window is wide, center game and panel together", w: 160, h: 144, panelH: 44, outW: 800, outH: 376,
			wantGame: area{x: 240, w: 320, h: 288}, wantPanel: area{x: 240, y: 288, w: 320, h: 88},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			gotGame, gotPanel := splitScreen(tt.w, tt.h, tt.panelH, tt.outW, tt.outH)
			if gotGame != tt.wantGame || gotPanel != tt.wantPanel {
				t.Errorf("wrong areas\nwant:%+v %+v\ngot :%+v %+v", tt.wantGame, tt.wantPanel, gotGame, gotPanel)
			}
		})
	}
}

func TestGamePanelLayout(t *testing.T) {
	t.Parallel()

	// 256×240 の画面では、状態の行は 12、AI の帯は 72 の高さになる。画面は、ウィンドウの倍率を 2 にしたちょうどの大きさ
	tests := []struct {
		name         string
		aiPanel      bool
		infoPanel    bool
		wantW, wantH int
		want         screenAreas
	}{
		{
			name: "when no panel, window is only game", wantW: 512, wantH: 480,
			want: screenAreas{game: area{w: 512, h: 480}, status: area{y: 480, w: 512}, ai: area{y: 480, w: 512}},
		},
		{
			name: "when info panel is on, add status row only", infoPanel: true, wantW: 512, wantH: 504,
			want: screenAreas{game: area{w: 512, h: 480}, status: area{y: 480, w: 512, h: 24}, ai: area{y: 504, w: 512}},
		},
		{
			name: "when AI panel is added, status row is shown above it regardless of setting", aiPanel: true, wantW: 512, wantH: 648,
			want: screenAreas{game: area{w: 512, h: 480}, status: area{y: 480, w: 512, h: 24}, ai: area{y: 504, w: 512, h: 144}},
		},
		{
			name: "when AI panel is added and info panel is on, same as AI panel only", aiPanel: true, infoPanel: true, wantW: 512, wantH: 648,
			want: screenAreas{game: area{w: 512, h: 480}, status: area{y: 480, w: 512, h: 24}, ai: area{y: 504, w: 512, h: 144}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := &game{width: 256, height: 240, aiPanel: tt.aiPanel, display: emulator.Display{InfoPanel: tt.infoPanel}}
			w, h := g.windowSize(2)
			if w != tt.wantW || h != tt.wantH {
				t.Errorf("wrong window size\nwant:%vx%v\ngot :%vx%v", tt.wantW, tt.wantH, w, h)
			}
			g.screenW, g.screenH = float64(w), float64(h)
			if got := g.areas(); got != tt.want {
				t.Errorf("wrong areas\nwant:%+v\ngot :%+v", tt.want, got)
			}
			// メニューは情報パネルの上まで（ゲームの画面の高さ）に描く
			if got := g.menuLayout().height; got != tt.want.game.h {
				t.Errorf("wrong menu height\nwant:%v\ngot :%v", tt.want.game.h, got)
			}
		})
	}
}

func TestNeedsResize(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		old, d  emulator.Display
		aiPanel bool
		want    bool
	}{
		{name: "when nothing changed, keep size", old: emulator.Display{Scale: 2}, d: emulator.Display{Scale: 2}},
		{name: "when scale changed, resize", old: emulator.Display{Scale: 2}, d: emulator.Display{Scale: 3}, want: true},
		{name: "when info panel is turned on, resize", old: emulator.Display{Scale: 2}, d: emulator.Display{Scale: 2, InfoPanel: true}, want: true},
		{name: "when info panel is turned on with AI panel, keep size", old: emulator.Display{Scale: 2}, d: emulator.Display{Scale: 2, InfoPanel: true}, aiPanel: true},
		{name: "when only FPS changed, keep size", old: emulator.Display{Scale: 2}, d: emulator.Display{Scale: 2, ShowFPS: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := needsResize(tt.old, tt.d, tt.aiPanel); got != tt.want {
				t.Errorf("wrong result\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

func TestGameMenuLayoutFollowsGameArea(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name             string
		aiPanel          bool
		screenW, screenH float64
		wantLeft, wantW  float64
		wantH            float64
	}{
		{name: "when screen fits game, menu spans whole width", screenW: 480, screenH: 480, wantLeft: 0, wantW: 480, wantH: 480},
		{name: "when screen is wider than game, menu stays over game", screenW: 1920, screenH: 1080, wantLeft: 420, wantW: 1080, wantH: 1080},
		// 状態の行の高さは 12、AI の帯の高さは 72 なので、ハードの画面と合わせた 240×324 を 1080 の高さに収めると 1 ドットは 1080/324 倍
		{name: "when panel is added and screen is wider, menu stays over game and above panel", aiPanel: true, screenW: 1920, screenH: 1080, wantLeft: 960 - 120*1080.0/324, wantW: 240 * 1080.0 / 324, wantH: 240 * 1080.0 / 324},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := &game{width: 240, height: 240, aiPanel: tt.aiPanel, screenW: tt.screenW, screenH: tt.screenH}
			l := g.menuLayout()
			if math.Abs(l.left-tt.wantLeft) > 1e-9 || math.Abs(l.width-tt.wantW) > 1e-9 || math.Abs(l.height-tt.wantH) > 1e-9 {
				t.Errorf("wrong menu range\nwant:left %v width %v height %v\ngot :left %v width %v height %v", tt.wantLeft, tt.wantW, tt.wantH, l.left, l.width, l.height)
			}
		})
	}
}

func TestAIPanelHeight(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		h    int
		want int
	}{
		{name: "when NES screen, round up to 68", h: 224, want: 68},
		{name: "when GB screen, round up to 44", h: 144, want: 44},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := aiPanelHeight(tt.h); got != tt.want {
				t.Errorf("wrong height\nwant:%d\ngot :%d", tt.want, got)
			}
		})
	}
}

func TestMaxWindowScale(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		monW, monH int
		want       int
	}{
		{name: "when monitor is full HD, height limits scale to 4", monW: 1920, monH: 1080, want: 4},
		{name: "when monitor is 1366x768, scale is 2", monW: 1366, monH: 768, want: 2},
		{name: "when monitor is 4K, scale can exceed 4", monW: 3840, monH: 2160, want: 8},
		{name: "when monitor is smaller than screen, scale is still 1", monW: 200, monH: 200, want: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := maxWindowScale(tt.monW, tt.monH, 256, 240); got != tt.want {
				t.Errorf("wrong scale\nwant:%d\ngot :%d", tt.want, got)
			}
		})
	}
}

func TestIsClosed(t *testing.T) {
	t.Parallel()

	done := make(chan struct{})
	close(done)

	tests := []struct {
		name string
		c    <-chan struct{}
		want bool
	}{
		{name: "when channel is nil, return false", c: nil, want: false},
		{name: "when channel is open, return false", c: make(chan struct{}), want: false},
		{name: "when channel is closed, return true", c: done, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := isClosed(tt.c); got != tt.want {
				t.Errorf("wrong result\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}
