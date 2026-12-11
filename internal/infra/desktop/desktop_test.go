package desktop

import (
	"bytes"
	"image"
	"testing"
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

			got := packedPixels(tt.img)
			if !bytes.Equal(got, tt.want) {
				t.Errorf("wrong pixels\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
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
