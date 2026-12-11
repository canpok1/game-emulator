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
