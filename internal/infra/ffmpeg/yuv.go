package ffmpeg

import (
	"encoding/binary"
	"image"
)

// RGB を YUV（BT.601、輝度 16〜235・色差 16〜240）に変える係数。1<<yuvShift 倍した整数で持つ。
// ffmpeg（swscale）が RGBA を yuv420p に変えるときと同じ値で、帯を足す動画の色が、足さない動画（ffmpeg が変える）とずれないようにする。
const (
	yuvShift = 15

	// 例えば yFromR は、輝度のうち赤から作る割合（0.257）の 1<<yuvShift 倍
	yFromR, yFromG, yFromB = 8414, 16519, 3208
	uFromR, uFromG, uFromB = -4865, -9528, 14392
	vFromR, vFromG, vFromB = 14392, -12061, -2332

	yOffset  = 16
	uvOffset = 128

	// yuvMidBits は、swscale が途中の値に残す、小数の部分のビット数。同じ所で丸めないと、1 だけずれる画素が出る
	yuvMidBits = 6
)

// yuvImage は yuv420p の画像。輝度（y）は画素ごとに、色差（u・v）は 2×2 画素ごとに 1 つ持つ。幅と高さは偶数にする。
type yuvImage struct {
	w, h    int
	pix     []byte // y・u・v を続けて並べたもの。ffmpeg の rawvideo（yuv420p）と同じ並び
	y, u, v []byte // pix の中の、それぞれの部分
}

// newYUVImage は w×h の yuvImage を作る。中身は、描くまで決まらない。
func newYUVImage(w, h int) *yuvImage {
	n, c := w*h, w/2*(h/2)
	pix := make([]byte, n+c*2)
	return &yuvImage{w: w, h: h, pix: pix, y: pix[:n], u: pix[n : n+c], v: pix[n+c:]}
}

// draw は src を scale 倍（最近傍）にして、上から top 行目に、左端にそろえて描く。top は奇数でもよい。拡大した幅は m の幅と同じで、高さは m に収まること。
func (m *yuvImage) draw(src *image.RGBA, top, scale int) {
	m.drawLuma(src, top, scale)
	m.drawChroma(src, top, scale)
}

// drawLuma は draw のうち、輝度を描く。
func (m *yuvImage) drawLuma(src *image.RGBA, top, scale int) {
	w := src.Rect.Dx()
	for sy := range src.Rect.Dy() {
		in := src.Pix[sy*src.Stride:][:w*4]
		rows := m.y[(top+sy*scale)*m.w:][:scale*m.w]
		first := rows[:m.w]
		var last uint32 // 左の画素（初めは 0 で、luma もそれに合わせておく）。同じ色が続くことが多いので、同じなら luma を使い回す
		luma := lumaOf(0)
		for x := range w {
			if px := binary.LittleEndian.Uint32(in[x*4:]); px != last {
				last, luma = px, lumaOf(px)
			}
			out := first[x*scale:][:scale]
			for i := range out {
				out[i] = luma
			}
		}
		for i := 1; i < scale; i++ {
			copy(rows[i*m.w:], first)
		}
	}
}

// drawChroma は draw のうち、色差を描く。
// 色差 1 つは、拡大したあとの 2×2 画素のうち、下の行の左右 2 画素の平均から作る（ffmpeg の scale=flags=neighbor と同じ取り方）。
func (m *yuvImage) drawChroma(src *image.RGBA, top, scale int) {
	cw := m.w / 2
	// 拡大したあとの x ごとの、src の行の中での画素の位置。行ごとに割り算をすると遅いので、先に求めておく
	pos := make([]int, m.w)
	for x := range pos {
		pos[x] = x / scale * 4
	}
	lastRow := -1 // 1 つ上の行の色差を作った src の行。同じなら上の行を写す
	for cy := top / 2; cy < m.h/2 && cy*2+1 < top+src.Rect.Dy()*scale; cy++ {
		u, v := m.u[cy*cw:][:cw], m.v[cy*cw:][:cw]
		sy := (cy*2 + 1 - top) / scale
		if sy == lastRow {
			copy(u, m.u[(cy-1)*cw:])
			copy(v, m.v[(cy-1)*cw:])
			continue
		}
		lastRow = sy
		in := src.Pix[sy*src.Stride:][:src.Rect.Dx()*4]
		var lastA, lastB uint32 // 左の色差を作った 2 画素。同じなら使い回す
		cu, cv := chromaOf(0, 0)
		for cx := range cw {
			a := binary.LittleEndian.Uint32(in[pos[cx*2]:])
			b := binary.LittleEndian.Uint32(in[pos[cx*2+1]:])
			if a != lastA || b != lastB {
				lastA, lastB = a, b
				cu, cv = chromaOf(a, b)
			}
			u[cx], v[cx] = cu, cv
		}
	}
}

// rgbOf は、RGBA の並びをリトルエンディアンで読んだ画素 px の赤・緑・青を返す。
func rgbOf(px uint32) (r, g, b int32) {
	return int32(px & 0xff), int32(px >> 8 & 0xff), int32(px >> 16 & 0xff)
}

// lumaOf は画素 px の輝度を返す。
func lumaOf(px uint32) byte {
	r, g, b := rgbOf(px)
	return roundYUV(yFromR*r+yFromG*g+yFromB*b, yOffset, yuvShift)
}

// chromaOf は画素 a と b の平均の色差を返す。
func chromaOf(a, b uint32) (u, v byte) {
	ar, ag, ab := rgbOf(a)
	br, bg, bb := rgbOf(b)
	r, g, bl := ar+br, ag+bg, ab+bb
	// 2 画素の和なので、1 ビット多く割って平均にする
	return roundYUV(uFromR*r+uFromG*g+uFromB*bl, uvOffset, yuvShift+1), roundYUV(vFromR*r+vFromG*g+vFromB*bl, uvOffset, yuvShift+1)
}

// roundYUV は 1<<shift 倍した値 sum を元の大きさに戻し、offset を足して返す。swscale と同じく、yuvMidBits だけ小数を残して丸めてから、もう一度丸める。
func roundYUV(sum, offset int32, shift int) byte {
	drop := shift - yuvMidBits
	mid := (sum + offset<<shift + 1<<(drop-1)) >> drop
	return byte((mid + 1<<(yuvMidBits-1)) >> yuvMidBits)
}
