package nes

// 仕様: docs/spec/nes/ppu.md（PPUMASK の遅れと OAM の破損）

const (
	// ppuMaskRenderingBits は PPUMASK のうち、書いてから遅れて効くビット（BG・スプライトの表示と、左端 8 ドットの表示）。
	// グレースケールと色の強調はすぐに効かせる（実機は 1〜2 ドット後。TriCNES の PPU_Update2001EmphasisBitsDelay）
	ppuMaskRenderingBits ppuMask = 0x1E
	// ppuMaskDelayDots は、CPU が PPUMASK に書いてから表示のビットが効くまでのドット数。
	// 実機は M2 が下がってから 2〜3 ドット（CPU と PPU の位置関係による。AccuracyCoin の OAM Corruption のコメント、TriCNES の
	// PPU_Update2001Delay）。CPU の読み書きの位置は M2 が下がる時点より前なので、それより長くなる。
	// AccuracyCoin の BG Serial In が通り、ほかの項目の同期がずれない値にした
	ppuMaskDelayDots = 3
	// oamCorruptionRows は OAM の破損で壊れうる行の数（1 行 8 バイト。セカンダリ OAM のアドレスで決まる）
	oamCorruptionRows = secondaryOAMSize
	// oamRowBytes は OAM の破損で写す 1 行のバイト数
	oamRowBytes = 8
)

// oamCorruption は、描画中（可視ラインかプリレンダーライン）に描画を止めたことで起きる OAM の破損の待ち。
//
// 描画を止めたときのセカンダリ OAM のアドレス n を覚え、次に描画中のラインで描画が有効になったドットで、
// OAM の行 n（n*8〜n*8+7）を行 0 の値で上書きし、セカンダリ OAM の n 番目を 0 番目の値で上書きする
// （AccuracyCoin の OAM Corruption のコメント、TriCNES の CorruptOAM）。
type oamCorruption struct {
	pending bool
	row     byte // セカンダリ OAM のアドレス（0〜31）
}

// writeMask は PPUMASK の書き込み。グレースケールと色の強調はすぐに、表示のビットは ppuMaskDelayDots ドットあとに効く。
func (p *ppu) writeMask(data byte) {
	m := ppuMask(data)
	p.mask = p.mask&ppuMaskRenderingBits | m&^ppuMaskRenderingBits
	p.maskPending = m
	p.maskDelay = ppuMaskDelayDots
}

// stepMask はドットの初めに、PPUMASK の表示のビットを写すのを 1 ドットぶん進め、待っている OAM の破損を起こす。
func (p *ppu) stepMask() {
	if p.maskDelay > 0 {
		p.maskDelay--
		if p.maskDelay == 0 {
			wasRendering := p.renderingLine()
			p.mask = p.mask&^ppuMaskRenderingBits | p.maskPending&ppuMaskRenderingBits
			// 待っているものがあれば描画中のラインで有効になったときに上書き済みなので、ここで待ちは無い
			if wasRendering && !p.mask.renderingEnabled() {
				p.oamCorruption = oamCorruption{pending: true, row: p.eval.addr}
			}
		}
	}
	if p.oamCorruption.pending && p.renderingLine() {
		p.corruptOAM()
	}
}

// corruptOAM は待っている OAM の破損を起こす。
func (p *ppu) corruptOAM() {
	row := p.oamCorruption.row % oamCorruptionRows
	copy(p.oam[int(row)*oamRowBytes:int(row+1)*oamRowBytes], p.oam[:oamRowBytes])
	p.eval.secondary[row] = p.eval.secondary[0]
	p.oamCorruption = oamCorruption{}
}
