package gb

import (
	"encoding/binary"
	"image/color"
	"math"
)

// PPU をまとめて進める。run は、レジスタが変わらないあいだを、変わり目の無いドットをまとめて（tickMany）、変わり目は 1 ドットずつ（tick）進める。
// 結果は tick を 1 ドットずつ呼ぶのと同じになる（machine_run_test.go で比べる）。

// run は dots ドット進める。最後の lastDots ドットのあいだに HBlank に入ったら true を返す。
// レジスタを書いたあとに tick で 1 ドット以上進めてあり（STAT 割り込みの線が決まっている）、OAM DMA が動いていないときに呼ぶ（bus.quietCycles）。
func (p *ppu) run(dots, lastDots int) (hblank bool) {
	if p.lcdc&lcdcEnable == 0 {
		return false
	}
	for dots > 0 {
		n := p.tickMany(dots)
		if n == 0 {
			p.tick()
			n = 1
		}
		dots -= n
		if p.hblankStarted {
			p.hblankStarted = false
			hblank = dots < lastDots
		}
	}
	return hblank
}

// tickMany は、変わり目（モードかラインが変わるドット）の手前まで、limit ドット以内をまとめて進め、進めたドット数を返す。
// 次のドットが変わり目なら、何もせずに 0 を返す。モード 3 の終わり（HBlank に入る）だけは、ここで進める。
func (p *ppu) tickMany(limit int) int {
	n := min(limit, p.nextChange()-1-p.dot)
	if n <= 0 {
		return 0
	}
	if p.mode == modeDraw {
		if p.line >= screenHeight {
			return 0 // 壊れたステートを読み込んだときだけ
		}
		return p.drawMany(n)
	}
	p.dot += n
	p.compareLine()
	return n
}

// nextChange は、いまのラインで次にモード・ライン・LY が変わるドットを返す（tick の場合分けと同じ）。モード 3 の終わりは描いてみないと決まらないので含めない。
func (p *ppu) nextChange() int {
	switch {
	case p.line == lastLine && p.dot < lyResetDots:
		return lyResetDots
	case p.line == 0 && p.dot < line0OAMDelay:
		return line0OAMDelay
	case p.line < screenHeight && p.dot < oamScanDots:
		return oamScanDots
	case p.line < screenHeight-1 && p.dot < dotsPerLine-earlyOAMDots:
		return dotsPerLine - earlyOAMDots
	default:
		return dotsPerLine
	}
}

// dotsToEvent は、CPU に何かを知らせうるドットを終えるまでのドット数の下限を返す。知らせるものを足したら、ここにも足す。
// いま知らせるのは、VBlank に入ること（割り込みとフレームの終わり）・STAT 割り込み・HBlank に入ること（hdmaWaiting が true のとき。HDMA が HBlank を待っている）。
func (p *ppu) dotsToEvent(hdmaWaiting bool) int {
	now := p.line*dotsPerLine + p.dot
	n := dotsUntil(now, screenHeight*dotsPerLine)
	if hdmaWaiting || p.stat&statMode0 != 0 {
		n = min(n, p.dotsToHBlank())
	}
	if p.stat&statLYC != 0 {
		switch {
		case p.lyc == 0:
			n = min(n, dotsUntil(now, lastLine*dotsPerLine+lyResetDots))
		case p.lyc <= lastLine:
			n = min(n, dotsUntil(now, int(p.lyc)*dotsPerLine))
		}
	}
	if p.stat&statMode2 != 0 {
		// 次のラインのモード 2。ライン 0 だけ始まる位置が違うので、ラインの初めでも区切る
		n = min(n, p.dotsToDot(dotsPerLine-earlyOAMDots), p.dotsToDot(0), p.dotsToDot(line0OAMDelay))
	}
	return n
}

// dotsUntil は、フレームの中の位置 now から、次に位置 target に来るまでのドット数を返す（now が target なら 1 フレーム）。
func dotsUntil(now, target int) int {
	if target <= now {
		target += dotsPerFrame
	}
	return target - now
}

// dotsToDot は、次にラインの中のドット dot に来るまでのドット数を返す。
func (p *ppu) dotsToDot(dot int) int {
	if dot <= p.dot {
		dot += dotsPerLine
	}
	return dot - p.dot
}

// dotsToHBlank は、次に HBlank に入るまでのドット数の下限を返す。モード 3 の長さは描いてみないと決まらないので、残りの画素の数だけを数える。
func (p *ppu) dotsToHBlank() int {
	switch {
	case p.mode == modeDraw:
		return screenWidth - p.x
	case p.line < screenHeight && p.dot < oamScanDots:
		return oamScanDots - p.dot + screenWidth
	default:
		// いまのラインの HBlank か VBlank。次に描くのは早くても次のライン
		return dotsPerLine - p.dot + oamScanDots + screenWidth
	}
}

// drawMany はモード 3 を limit ドット以内でまとめて進め、進めたドット数を返す。次のドットで、ウィンドウに切り替えるか
// スプライトを取り込むかもしれないときは、何もせずに 0 を返す（drawDot で進める）。
func (p *ppu) drawMany(limit int) int {
	if p.x >= screenWidth {
		return 0 // 壊れたステートを読み込んだときだけ
	}
	n := min(limit, p.dotsToWindow())
	if n <= 0 {
		return 0
	}
	if p.stall > 0 {
		n = min(n, p.stall)
		p.stall -= n
		p.dot += n
		p.compareLine()
		return n
	}
	switch {
	case p.bgLen == 0:
		// 画素を出せるようになるのは、FIFO に入れた次のドットから
		n = min(n, p.fetch.dotsToPush())
		p.fetchDots(n)
	case p.discard > 0:
		n = min(n, p.discard, p.bgLen)
		p.discard -= n
		p.consumeBG(n)
	default:
		n = min(n, p.bgLen, tileWidth, screenWidth-p.x, p.dotsToObj())
		if n == 0 {
			return 0
		}
		p.outputPixels(n)
		p.consumeBG(n)
	}
	p.dot += n
	if p.x == screenWidth {
		p.mode = modeHBlank
		p.hblankStarted = true
	}
	p.compareLine()
	return n
}

// dotsToWindow は、ウィンドウに切り替えるかを決める画素まで、早くて何ドットあるかを返す（0 なら次のドット）。
// 1 ドットに出すのは多くても 1 画素なので、画素の数がドット数の下限になる。
func (p *ppu) dotsToWindow() int {
	if p.windowActive || !p.windowY || p.lcdc&lcdcWindowEnable == 0 || int(p.wx) < p.x+windowXOffset {
		return math.MaxInt
	}
	return int(p.wx) - windowXOffset - p.x
}

// dotsToObj は、まだ取り込んでいないスプライトの左端まで、あと何画素あるかを返す（0 なら次のドットで取り込む）。
func (p *ppu) dotsToObj() int {
	n := math.MaxInt
	if p.lcdc&lcdcOBJEnable == 0 {
		return n
	}
	for i := range p.objs {
		o := &p.objs[i]
		if left := max(int(o.x)-objXOffset, 0); !o.fetched && left >= p.x {
			n = min(n, left-p.x)
		}
	}
	return n
}

// consumeBG は背景の FIFO から n 画素（FIFO にある数まで）を取り除き、そのあいだのタイルの取得を進める。
func (p *ppu) consumeBG(n int) {
	// FIFO が空になるのは多くても最後のドットなので、次の 8 画素を入れられるのも最後のドットだけ
	p.fetchDots(n - 1)
	p.bgHead = (p.bgHead + n) % bgFIFOSize
	p.bgLen -= n
	p.fetchDot()
}

// dotsToPush は、FIFO が空のとき、8 画素を入れるドットを終えるまでのドット数を返す。
func (f *fetcher) dotsToPush() int {
	if f.step == fetchPush {
		return 1
	}
	return (fetchPush-f.step)*fetchStepDots - f.dots
}

// fetchDots はタイルの取得を n ドット進める（fetchDot を n 回呼ぶのと同じ）。
func (p *ppu) fetchDots(n int) {
	f := &p.fetch
	for n > 0 {
		if f.step == fetchPush && p.bgLen > 0 {
			return // FIFO が空くのを待つだけ
		}
		if f.step != fetchPush && f.dots == 0 && n > 1 {
			// 1 手順の 1 ドット目は待つだけ
			f.dots++
			n--
		}
		p.fetchDot()
		n--
	}
}

// outputPixels は背景の FIFO の先頭から n 画素を画面に描き、x とスプライト用の FIFO を進める（背景の FIFO は consumeBG が進める）。
func (p *ppu) outputPixels(n int) {
	noObj := p.objFIFO == [tileWidth]objPixel{}
	if !p.hideFrame {
		offset := p.frame.PixOffset(p.x, p.line)
		pix := p.frame.Pix[offset : offset+n*4]
		if noObj && p.frozenAccess == accessAll && p.model == modelCGB {
			// 多くのところはスプライトが無く、画面が VRAM・OAM を使えるので、背景の色をそのまま出す
			for i := range n {
				c := p.bg[(p.bgHead+i)%bgFIFOSize] & (bgPixelPalette | bgPixelColor)
				binary.LittleEndian.PutUint32(pix[i*4:], p.bgPalette.colors[c%paletteColors])
			}
		} else {
			for i := range n {
				putRGBA(pix[i*4:], p.frozenPixel(p.bg[(p.bgHead+i)%bgFIFOSize], p.objFIFO[i]))
			}
		}
	}
	if !noObj {
		copy(p.objFIFO[:], p.objFIFO[n:])
		clear(p.objFIFO[tileWidth-n:])
	}
	p.x += n
}

// putRGBA は色 c を画面のバイト列（R・G・B・A の順）の先頭に入れる。
func putRGBA(pix []byte, c color.RGBA) {
	binary.LittleEndian.PutUint32(pix, packRGBA(c))
}

// packRGBA は色 c を、リトルエンディアンで書くと画面のバイト列（R・G・B・A の順）になる値にする。
func packRGBA(c color.RGBA) uint32 {
	return uint32(c.R) | uint32(c.G)<<8 | uint32(c.B)<<16 | uint32(c.A)<<24
}

// tileBits は、タイルデータの 1 バイトの 8 ビットを、左の画素（bit 7）から順に 1 バイトずつ（0 か 1）に広げた値。
// リトルエンディアンで書くと、先頭のバイトが左の画素になる。
var tileBits = func() (t [256]uint64) {
	for v := range t {
		for i := range tileWidth {
			t[v] |= uint64(v>>(tileWidth-1-i)&1) << (8 * i)
		}
	}
	return t
}()

// repeatByte を掛けると、1 バイトの値が 8 バイトに並ぶ。
const repeatByte = 0x0101010101010101

// pushTile は、取ったタイルの 8 画素を空の背景の FIFO に入れる。attr は色番号と一緒に入れる属性のビット。
func (p *ppu) pushTile(lo, hi, attr byte) {
	v := tileBits[lo] | tileBits[hi]<<1 | uint64(attr)*repeatByte
	if p.bgHead%tileWidth == 0 {
		// ふつうは 0 か 8 なので、FIFO の終わりで折り返さない。ほかの値になるのはステートを読み込んだときだけ
		binary.LittleEndian.PutUint64(p.bg[p.bgHead:], v)
	} else {
		for i := range tileWidth {
			p.bg[(p.bgHead+i)%bgFIFOSize] = byte(v >> (8 * i))
		}
	}
	p.bgLen = tileWidth
}
