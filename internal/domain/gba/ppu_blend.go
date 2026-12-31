package gba

// 仕様: docs/spec/gba/ppu.md の「特殊効果」

// 重ねたドットに付ける印（15 ビットの色より上のビット）。
const (
	dotFirst  = 1 << 16 // 特殊効果の 1 枚目になれる
	dotSecond = 1 << 17 // 特殊効果の 2 枚目になれる
	dotSemi   = 1 << 18 // 半透明のスプライト
)

// 特殊効果の種類（BLDCNT の bit 6〜7）。0 は効果なし。
const (
	effectAlpha    = 1
	effectBrighten = 2
	effectDarken   = 3
)

// blend は特殊効果のレジスタ（BLDCNT・BLDALPHA・BLDY）。
type blend struct {
	control, alpha, brightness uint16
}

// flags は、層 layer のドットに付ける、特殊効果の印を返す。
func (e *blend) flags(layer int) uint32 {
	var f uint32
	if e.control>>layer&1 != 0 {
		f |= dotFirst
	}
	if e.control>>(8+layer)&1 != 0 {
		f |= dotSecond
	}
	return f
}

// applyEffects は、重ねた結果に特殊効果を付ける。
func (p *ppu) applyEffects(windowed bool) {
	l := &p.lines
	effect := p.blend.control >> 6 & 3
	eva, evb := coefficient(p.blend.alpha), coefficient(p.blend.alpha>>8)
	evy := coefficient(p.blend.brightness)
	for x, dot := range l.top {
		if dot&(dotFirst|dotSemi) == 0 {
			continue
		}
		// 半透明のスプライトは、BLDCNT とウィンドウの設定によらず混ぜる
		if dot&dotSemi != 0 && l.below[x]&dotSecond != 0 {
			l.top[x] = mix(dot, l.below[x], eva, evb)
			continue
		}
		if dot&dotFirst == 0 || windowed && l.enable[x]>>windowEffect&1 == 0 {
			continue
		}
		switch effect {
		case effectAlpha:
			if l.below[x]&dotSecond != 0 {
				l.top[x] = mix(dot, l.below[x], eva, evb)
			}
		case effectBrighten:
			l.top[x] = mapChannels(dot, func(v uint32) uint32 { return v + (31-v)*evy/16 })
		case effectDarken:
			l.top[x] = mapChannels(dot, func(v uint32) uint32 { return v - v*evy/16 })
		}
	}
}

// coefficient は、特殊効果の強さ（16 分のいくつか）を返す。17 以上は 16 とみなす。
func coefficient(v uint16) uint32 {
	return min(uint32(v&0x1F), 16)
}

// mix は、2 つの色を eva : evb（16 分のいくつか）で足す。
func mix(first, second, eva, evb uint32) uint32 {
	var out uint32
	for shift := 0; shift < 15; shift += 5 {
		out |= min(31, ((first>>shift&31)*eva+(second>>shift&31)*evb)/16) << shift
	}
	return out
}

// mapChannels は、色の赤・緑・青のそれぞれを f で変える。
func mapChannels(c uint32, f func(uint32) uint32) uint32 {
	return f(c&31) | f(c>>5&31)<<5 | f(c>>10&31)<<10
}
