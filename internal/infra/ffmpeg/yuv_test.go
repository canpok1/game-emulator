package ffmpeg

import (
	"bytes"
	"fmt"
	"image"
	"math/rand/v2"
	"os/exec"
	"testing"
)

// TestYUVImageDraw は、画面を拡大して帯を足した yuvImage が、同じ画面を ffmpeg で拡大・変換したものと同じになることを確かめる
// （帯を足す動画と足さない動画で、色と拡大の仕方がそろう）。
// x86-64 の ffmpeg 6.1 とは 1 バイトも違わないが、ffmpeg の版や CPU で丸め方が変わりうるので、yuvTolerance までの違いは許す
// （色差を作る画素を取り違えると、色がばらばらの画像では大きく違うので、これでも分かる）。
func TestYUVImageDraw(t *testing.T) {
	t.Parallel()

	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not in PATH")
	}

	tests := []struct {
		name         string
		w, h, panelH int
		scale        int
	}{
		{name: "when scaled frame has even height, match ffmpeg", w: 32, h: 20, panelH: 12, scale: 3},
		{name: "when panel starts at odd line, match ffmpeg", w: 32, h: 21, panelH: 13, scale: 3},
		{name: "when frame is not scaled, match ffmpeg", w: 32, h: 20, panelH: 12, scale: 1},
		{name: "when scale is even, match ffmpeg", w: 32, h: 20, panelH: 12, scale: 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rng := rand.New(rand.NewPCG(1, 2))
			frame, panel := randomImage(rng, tt.w, tt.h), randomImage(rng, tt.w*tt.scale, tt.panelH)
			got := newYUVImage(tt.w*tt.scale, tt.h*tt.scale+tt.panelH)
			// 前のフレームが残らないことも確かめるため、別の画面を描いてから描き直す
			got.draw(randomImage(rng, tt.w, tt.h), 0, tt.scale)
			got.draw(panel, tt.h*tt.scale, 1)
			got.draw(frame, 0, tt.scale)

			want := ffmpegYUV(t, ffmpeg, stack(frame, panel, tt.scale))
			if len(got.pix) != len(want) {
				t.Fatalf("wrong size\nwant:%v\ngot :%v", len(want), len(got.pix))
			}
			for i := range want {
				if d := int(got.pix[i]) - int(want[i]); max(d, -d) > yuvTolerance {
					t.Fatalf("wrong byte at %v (y: %v bytes, u and v: %v bytes each)\nwant:%v\ngot :%v", i, len(got.y), len(got.u), want[i], got.pix[i])
				}
			}
		})
	}
}

// TestVideoWriterFillFrameBytes は、帯を変えたら新しい帯が、変えなければ前の帯が、画面の下に出ることを確かめる。
func TestVideoWriterFillFrameBytes(t *testing.T) {
	t.Parallel()

	const scale = 3
	rng := rand.New(rand.NewPCG(3, 4))
	frameA, frameB := randomImage(rng, 8, 4), randomImage(rng, 8, 4)
	panelA, panelB := randomImage(rng, 8*scale, 6), randomImage(rng, 8*scale, 6)
	tests := []struct {
		name  string
		frame *image.RGBA // frameA と panelA の次に書くフレーム
		panel *image.RGBA
	}{
		{name: "when panel changes, draw new panel", frame: frameA, panel: panelB},
		{name: "when only frame changes, keep panel", frame: frameB, panel: panelA},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			yuv := newYUVImage(8*scale, 4*scale+6)
			v := &videoWriter{scale: scale, yuv: yuv, frameBytes: yuv.pix}
			v.fillFrameBytes(frameA, panelA)
			v.fillFrameBytes(tt.frame, tt.panel)

			want := newYUVImage(8*scale, 4*scale+6)
			want.draw(tt.frame, 0, scale)
			want.draw(tt.panel, 4*scale, 1)
			if !bytes.Equal(v.frameBytes, want.pix) {
				t.Errorf("wrong frame bytes\nwant:%v\ngot :%v", want.pix, v.frameBytes)
			}
		})
	}
}

// yuvTolerance は、ffmpeg が変えた値との違いを許す幅。
const yuvTolerance = 2

// randomImage は w×h の、不透明で色がばらばらの画像を作る。同じ色が横に続く所も混ぜる。
func randomImage(rng *rand.Rand, w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		if i > 0 && rng.IntN(3) == 0 {
			copy(img.Pix[i:i+4], img.Pix[i-4:i])
			continue
		}
		for c := range 3 {
			img.Pix[i+c] = byte(rng.IntN(256))
		}
		img.Pix[i+3] = 0xff
	}
	return img
}

// stack は frame を scale 倍（最近傍）にした下に panel を足した画像を返す。
func stack(frame, panel *image.RGBA, scale int) *image.RGBA {
	fh := frame.Rect.Dy() * scale
	img := image.NewRGBA(image.Rect(0, 0, panel.Rect.Dx(), fh+panel.Rect.Dy()))
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			if y < fh {
				img.SetRGBA(x, y, frame.RGBAAt(x/scale, y/scale))
			} else {
				img.SetRGBA(x, y, panel.RGBAAt(x, y-fh))
			}
		}
	}
	return img
}

// ffmpegYUV は img を、画面だけの録画と同じ scale フィルターで yuv420p に変える。
func ffmpegYUV(t *testing.T, ffmpeg string, img *image.RGBA) []byte {
	t.Helper()
	size := img.Rect.Size()
	cmd := exec.Command(ffmpeg, "-v", "error", "-f", "rawvideo", "-pix_fmt", "rgba", "-s", fmt.Sprintf("%dx%d", size.X, size.Y), "-i", "-",
		"-vf", fmt.Sprintf("scale=%d:%d:flags=neighbor", size.X, size.Y), "-pix_fmt", "yuv420p", "-f", "rawvideo", "-")
	var stderr bytes.Buffer
	cmd.Stdin, cmd.Stderr = bytes.NewReader(img.Pix), &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("failed to convert image: %v; ffmpeg: %v", err, stderr.String())
	}
	return out
}
