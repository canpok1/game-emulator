package desktop

import (
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
)

func TestVideoCompositorCompose(t *testing.T) {
	t.Parallel()

	const s = emulator.VideoScale
	// 2×10 の画面。左の列は赤、右の列は緑
	frame := image.NewRGBA(image.Rect(0, 0, 2, 10))
	red, green := color.RGBA{R: 0xff, A: 0xff}, color.RGBA{G: 0xff, A: 0xff}
	for y := range 10 {
		frame.SetRGBA(0, y, red)
		frame.SetRGBA(1, y, green)
	}
	pw, ph := videoPanelSize(2, 10)
	blue := color.RGBA{B: 0xff, A: 0xff}
	panel := image.NewRGBA(image.Rect(0, 0, pw, ph))
	for y := range ph {
		for x := range pw {
			panel.SetRGBA(x, y, blue)
		}
	}
	black := color.RGBA{A: 0xff}

	tests := []struct {
		name      string
		panel     *image.RGBA
		wantPanel color.RGBA
	}{
		{name: "when panel is rendered, put it under scaled frame", panel: panel, wantPanel: blue},
		{name: "when panel is not rendered, fill its place with black", wantPanel: black},
		{name: "when panel size does not match, fill its place with black", panel: image.NewRGBA(image.Rect(0, 0, 1, 1)), wantPanel: black},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			v := videoCompositor{panel: tt.panel}
			got := v.compose(frame)
			if want := image.Rect(0, 0, 2*s, 10*s+ph); got.Rect != want {
				t.Fatalf("wrong size\nwant:%v\ngot :%v", want, got.Rect)
			}
			for y := range 10 * s {
				for x := range 2 * s {
					want := red
					if x >= s {
						want = green
					}
					if c := got.RGBAAt(x, y); c != want {
						t.Fatalf("wrong frame pixel at (%v, %v)\nwant:%#v\ngot :%#v", x, y, want, c)
					}
				}
			}
			for y := 10 * s; y < got.Rect.Dy(); y++ {
				for x := range 2 * s {
					if c := got.RGBAAt(x, y); c != tt.wantPanel {
						t.Fatalf("wrong panel pixel at (%v, %v)\nwant:%#v\ngot :%#v", x, y, tt.wantPanel, c)
					}
				}
			}
		})
	}
}

func TestRecordingLabel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		t    time.Duration
		want string
	}{
		{name: "when under a minute, show seconds with zero", t: 5*time.Second + 900*time.Millisecond, want: "● 録画中 0:05"},
		{name: "when over a minute, show minutes and seconds", t: 83 * time.Second, want: "● 録画中 1:23"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := recordingLabel(tt.t); got != tt.want {
				t.Errorf("wrong label\nwant:%q\ngot :%q", tt.want, got)
			}
		})
	}
}
