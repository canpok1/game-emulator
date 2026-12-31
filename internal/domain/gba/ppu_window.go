package gba

// 仕様: docs/spec/gba/ppu.md の「ウィンドウ」

// windowEffect は、WININ・WINOUT の 6 ビットのうち、特殊効果を使うかのビットの番号。
// 0〜4 は背景とスプライトを出すかで、BLDCNT と同じ並び。5 だけが BLDCNT（layerBackdrop）と違う。
const windowEffect = 5

// windows はウィンドウのレジスタ。
type windows struct {
	// horizontal・vertical は WIN0・WIN1 の範囲（上位 8 ビットが始まり、下位が終わり）
	horizontal, vertical [2]uint16
	inside, outside      uint16
}

// drawWindows は、今のラインのドットごとに、出してよい層を決める。
// objects は、スプライトを出しているか（出していなければ、スプライトのウィンドウも無い）。
func (p *ppu) drawWindows(objects bool) {
	l, w := &p.lines, &p.windows
	for x := range l.enable {
		l.enable[x] = uint8(w.outside)
	}
	// 手前（優先）のウィンドウほど、あとに書く。スプライトのウィンドウ、WIN1、WIN0 の順
	if objects && p.dispcnt&dispOBJWindow != 0 {
		for x, in := range l.obj.window {
			if in {
				l.enable[x] = uint8(w.outside >> 8)
			}
		}
	}
	for i := 1; i >= 0; i-- {
		if p.dispcnt&(dispWindow0<<i) == 0 || !inWindow(w.vertical[i], p.line) {
			continue
		}
		enable := uint8(w.inside >> (8 * i))
		for x := range l.enable {
			if inWindow(w.horizontal[i], x) {
				l.enable[x] = enable
			}
		}
	}
}

// inWindow は、位置 at が、範囲 v（上位 8 ビットが始まり、下位が終わりの次）の中かを返す。
// 始まりが終わりより後ろなら、画面の端を越えて反対側に続く。
func inWindow(v uint16, at int) bool {
	start, end := int(v>>8), int(v&0xFF)
	if start <= end {
		return at >= start && at < end
	}
	return at >= start || at < end
}
