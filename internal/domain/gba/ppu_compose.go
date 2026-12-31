package gba

// 仕様: docs/spec/gba/ppu.md の「重ねる順番」

// transparent は、透明なドットを表す値。15 ビットの色には無い値なので、色は必ず colorMask で切ってから使う。
const transparent = 0x8000

var transparentTile = [tileSize]uint16{
	transparent, transparent, transparent, transparent, transparent, transparent, transparent, transparent,
}

// lineBuffers は、1 ラインを描くあいだだけ使う場所。
type lineBuffers struct {
	// bg は描いている背景。左端のタイルの途中から始まるぶん、1 枚多い
	bg [screenWidth + tileSize]uint16
	// top は、重ねた結果のいちばん上のドット
	top [screenWidth]uint16
}

// composeLine は、今のラインの背景を重ねた色を返す。
func (b *bus) composeLine() *[screenWidth]uint16 {
	p := &b.ppu
	l := &p.lines
	backdrop := b.color(0)
	for x := range l.top {
		l.top[x] = backdrop
	}
	// 奥から重ねる。優先度が同じなら、番号の小さい背景が手前
	kinds := &bgKinds[p.dispcnt&dispMode]
	for priority := bgPriority; priority >= 0; priority-- {
		for i := bgCount - 1; i >= 0; i-- {
			if kinds[i] == bgNone || p.dispcnt&(dispBG0<<i) == 0 || int(p.bg[i].control&bgPriority) != priority {
				continue
			}
			l.overlay(b.drawBG(i, kinds[i]))
		}
	}
	return &l.top
}

// overlay は、1 ラインの背景を手前に重ねる。
func (l *lineBuffers) overlay(src []uint16) {
	src = src[:screenWidth]
	for x, c := range src {
		if c != transparent {
			l.top[x] = c
		}
	}
}
