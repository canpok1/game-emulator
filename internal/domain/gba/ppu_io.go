package gba

// 仕様: docs/spec/gba/memory-map.md の「I/O レジスタ」、docs/spec/gba/ppu.md

// 画面のレジスタの、I/O レジスタの先頭からの位置。
const (
	regDISPCNT  = 0x000
	regGREENSWP = 0x002
	regDISPSTAT = 0x004
	regVCOUNT   = 0x006
	regBG0CNT   = 0x008
	regBG0HOFS  = 0x010
	regBG2PA    = 0x020
	regWIN0H    = 0x040
	regWIN0V    = 0x044
	regWININ    = 0x048
	regWINOUT   = 0x04A
	regMOSAIC   = 0x04C
	regBLDCNT   = 0x050
	regBLDALPHA = 0x052
	regBLDY     = 0x054
	regPPUEnd   = 0x060
)

// 書けるビット。
const (
	bgControlMask  = 0xDFFF // BG0・BG1。bit 13 は BG2・BG3 だけ
	bgScrollMask   = 0x01FF
	windowMask     = 0x3F3F
	blendMask      = 0x3FFF
	blendAlphaMask = 0x1F1F
)

// windows はウィンドウのレジスタ。
type windows struct {
	// horizontal・vertical は WIN0・WIN1 の範囲（上位 8 ビットが始まり、下位が終わり）
	horizontal, vertical [2]uint16
	inside, outside      uint16
}

// blend は特殊効果のレジスタ（BLDCNT・BLDALPHA・BLDY）。
type blend struct {
	control, alpha, brightness uint16
}

// read は画面のレジスタを読む。書くだけのレジスタなら ok が false。
func (p *ppu) read(off uint32) (v uint16, ok bool) {
	switch {
	case off == regDISPCNT:
		return p.dispcnt, true
	case off == regGREENSWP:
		return p.greenSwap, true
	case off == regDISPSTAT:
		return p.dispstat, true
	case off == regVCOUNT:
		return uint16(p.line), true
	case off >= regBG0CNT && off < regBG0HOFS:
		return p.bg[(off-regBG0CNT)/2].control, true
	case off == regWININ:
		return p.windows.inside, true
	case off == regWINOUT:
		return p.windows.outside, true
	case off == regBLDCNT:
		return p.blend.control, true
	case off == regBLDALPHA:
		return p.blend.alpha, true
	default:
		return 0, false
	}
}

// write は画面のレジスタのうち、mask のビットに v を書く。
func (p *ppu) write(off uint32, v, mask uint16) {
	switch {
	case off == regDISPCNT:
		p.writeDISPCNT(v, mask)
	case off == regGREENSWP:
		merge(&p.greenSwap, v, mask)
	case off == regDISPSTAT:
		p.writeDISPSTAT(v, mask)
	case off >= regBG0CNT && off < regBG0HOFS:
		i := (off - regBG0CNT) / 2
		if i < 2 {
			mask &= bgControlMask
		}
		merge(&p.bg[i].control, v, mask)
	case off >= regBG0HOFS && off < regBG2PA:
		bg := &p.bg[(off-regBG0HOFS)/4]
		if off&2 == 0 {
			merge(&bg.x, v, mask&bgScrollMask)
		} else {
			merge(&bg.y, v, mask&bgScrollMask)
		}
	case off >= regBG2PA && off < regWIN0H:
		p.affine[(off-regBG2PA)/16].write(off%16, v, mask)
	case off >= regWIN0H && off < regWIN0V:
		merge(&p.windows.horizontal[(off-regWIN0H)/2], v, mask)
	case off >= regWIN0V && off < regWININ:
		merge(&p.windows.vertical[(off-regWIN0V)/2], v, mask)
	case off == regWININ:
		merge(&p.windows.inside, v, mask&windowMask)
	case off == regWINOUT:
		merge(&p.windows.outside, v, mask&windowMask)
	case off == regMOSAIC:
		merge(&p.mosaic, v, mask)
	case off == regBLDCNT:
		merge(&p.blend.control, v, mask&blendMask)
	case off == regBLDALPHA:
		merge(&p.blend.alpha, v, mask&blendAlphaMask)
	case off == regBLDY:
		merge(&p.blend.brightness, v, mask)
	}
}

// write は、BGxPA から off の位置のレジスタに書く。位置（BGxX・BGxY）を書くと、今のラインから使われる。
func (a *affineBG) write(off uint32, v, mask uint16) {
	switch off {
	case 0:
		merge(&a.pa, v, mask)
	case 2:
		merge(&a.pb, v, mask)
	case 4:
		merge(&a.pc, v, mask)
	case 6:
		merge(&a.pd, v, mask)
	case 8, 10: // BGxX の下位・上位
		mergeHalf(&a.refX, off-8, v, mask)
		a.x = signExtend28(a.refX)
	default: // BGxY の下位・上位
		mergeHalf(&a.refY, off-12, v, mask)
		a.y = signExtend28(a.refY)
	}
}
