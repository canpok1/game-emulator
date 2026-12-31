package gba

// 仕様: docs/spec/gba/ppu.md の「重ねる順番」

// transparent は、透明なドットを表す値。15 ビットの色には無い値なので、色は必ず colorMask で切ってから使う。
const transparent = 0x8000

var transparentTile = [tileSize]uint16{
	transparent, transparent, transparent, transparent, transparent, transparent, transparent, transparent,
}

// 重ねるもの（層）の番号。BLDCNT のビットの番号でもある。BG0〜BG3 は 0〜3。
const (
	layerOBJ      = 4
	layerBackdrop = 5
)

// lineBuffers は、1 ラインを描くあいだだけ使う場所。
type lineBuffers struct {
	// bg は描いている背景。左端のタイルの途中から始まるぶん、1 枚多い
	bg  [screenWidth + tileSize]uint16
	obj objLine
	// top・below は、重ねた結果のいちばん上と、そのすぐ下のドット（色と、特殊効果の印）
	top, below [screenWidth]uint32
	// enable は、ドットごとの、WININ・WINOUT の 6 ビット。ウィンドウを使うとき（windowed）だけ中身がある
	enable [screenWidth]uint8
}

// composeLine は、今のラインの背景とスプライトを重ね、特殊効果を付けて返す。
// 下位 15 ビットが色で、上のビットには特殊効果の印が残っている。
func (b *bus) composeLine() *[screenWidth]uint32 {
	p := &b.ppu
	l := &p.lines
	objects := p.dispcnt&dispOBJ != 0
	if objects {
		b.drawObjects()
	}
	windowed := p.dispcnt&(dispWindow0|dispWindow1|dispOBJWindow) != 0
	if windowed {
		p.drawWindows(objects)
	}
	backdrop := uint32(b.color(0)) | p.blend.flags(layerBackdrop)
	for x := range l.top {
		l.top[x], l.below[x] = backdrop, 0
	}
	// 奥から重ねる。優先度が同じなら、スプライト、BG0、…、BG3 の順に手前
	kinds := &bgKinds[p.dispcnt&dispMode]
	for priority := bgPriority; priority >= 0; priority-- {
		for i := bgCount - 1; i >= 0; i-- {
			if kinds[i] == bgNone || p.dispcnt&(dispBG0<<i) == 0 || int(p.bg[i].control&bgPriority) != priority {
				continue
			}
			l.overlay(b.drawBG(i, kinds[i]), p.blend.flags(i), i, windowed)
		}
		if objects && l.obj.used>>priority&1 != 0 {
			l.overlayObjects(uint8(priority), p.blend.flags(layerOBJ), windowed)
		}
	}
	p.applyEffects(windowed)
	return &l.top
}

// overlay は、層 layer の 1 ラインの背景 src を手前に重ねる。flags は、ドットに付ける特殊効果の印。
// windowed なら、ウィンドウで出してよいドットだけを重ねる。
func (l *lineBuffers) overlay(src []uint16, flags uint32, layer int, windowed bool) {
	src = src[:screenWidth]
	if windowed {
		for x, c := range src {
			if c != transparent && l.enable[x]>>layer&1 != 0 {
				l.below[x], l.top[x] = l.top[x], uint32(c)|flags
			}
		}
		return
	}
	for x, c := range src {
		if c != transparent {
			l.below[x], l.top[x] = l.top[x], uint32(c)|flags
		}
	}
}

// overlayObjects は、優先度が priority のスプライトを手前に重ねる。ほかの引数は overlay と同じ。
func (l *lineBuffers) overlayObjects(priority uint8, flags uint32, windowed bool) {
	for x, c := range l.obj.color {
		if c == transparent || l.obj.priority[x] != priority || windowed && l.enable[x]>>layerOBJ&1 == 0 {
			continue
		}
		dot := uint32(c) | flags
		if l.obj.semi[x] {
			dot |= dotSemi
		}
		l.below[x], l.top[x] = l.top[x], dot
	}
}
