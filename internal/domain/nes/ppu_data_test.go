package nes

import (
	"fmt"
	"testing"
)

func TestPPUDataAccessTiming(t *testing.T) {
	t.Parallel()

	// 描画していないとき、PPUDATA を読むとバッファの値を返し、ppuDataAccessDots ドットあとに v の位置を読んで v を進める。
	// 書くと、その 1 ドット前に v の位置へ書く
	tests := []struct {
		name       string
		write      bool
		dots       int
		wantBuffer byte
		wantVRAM   byte
		wantV      uint16
	}{
		{name: "when PPUDATA is read and 1 dot is left, keep buffer and v", dots: ppuDataAccessDots - 1, wantBuffer: 0x11, wantV: 0x2400},
		{name: "when PPUDATA is read and all dots pass, fill buffer and increment v", dots: ppuDataAccessDots, wantBuffer: 0x22, wantV: 0x2401},
		{name: "when PPUDATA is written and 2 dots are left, keep VRAM", write: true, dots: ppuDataAccessDots - 2, wantBuffer: 0x11, wantVRAM: 0x22, wantV: 0x2400},
		{name: "when PPUDATA is written and 1 dot is left, write VRAM and keep v", write: true, dots: ppuDataAccessDots - 1, wantBuffer: 0x11, wantVRAM: 0x5A, wantV: 0x2400},
		{name: "when PPUDATA is written and all dots pass, increment v", write: true, dots: ppuDataAccessDots, wantBuffer: 0x11, wantVRAM: 0x5A, wantV: 0x2401},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, b := newTestPPU(t)
			p.scanline = 250
			p.scroll.v = 0x2400
			p.readBuffer = 0x11
			b.vram[0x2400] = 0x22
			if tt.write {
				p.writeRegister(0x2007, 0x5A)
			} else {
				checkEqual(t, "value", byte(0x11), p.readRegister(0x2007))
			}
			p.run(tt.dots)
			checkEqual(t, "read buffer", tt.wantBuffer, p.readBuffer)
			checkEqual(t, "v", tt.wantV, p.scroll.v)
			if tt.write {
				checkEqual(t, "VRAM[$2400]", tt.wantVRAM, b.vram[0x2400])
			}
		})
	}
}

func TestPPUDataReadsOverlap(t *testing.T) {
	t.Parallel()

	// DMA で 1 CPU サイクル（3 ドット）おきに読むと、前の読み出しを終える前に次が始まる。どちらも v を進める
	p, b := newTestPPU(t)
	p.scanline = 250
	p.scroll.v = 0x2400
	b.vram[0x2400], b.vram[0x2401] = 0x22, 0x33
	p.readRegister(0x2007)
	p.run(ppuDotsPerCPUCycle)
	p.readRegister(0x2007)
	p.run(ppuDataAccessDots)
	checkEqual(t, "read buffer", byte(0x33), p.readBuffer)
	checkEqual(t, "v", uint16(0x2402), p.scroll.v)
}

func TestPPUDataIncrementDuringRendering(t *testing.T) {
	t.Parallel()

	// 描画中に PPUDATA を読み書きすると、v の coarse X と Y を同時に進める。BG の取得が同じドットで進めた分は二重に進めない
	tests := []struct {
		name  string
		write bool   // 書き込みなら true、読み出しなら false
		dot   uint16 // v を進めるドット
		wantV uint16
	}{
		// coarse X 2 → 3、fine Y 0 → 1
		{name: "when no increment by BG fetch, increment coarse X and fine Y", dot: 100, wantV: 0x1003},
		// dot 104 は BG の取得が coarse X を進める
		{name: "when BG fetch increments coarse X on same dot, increment coarse X once", dot: 104, wantV: 0x1003},
		// dot 256 は BG の取得が coarse X と Y を進める
		{name: "when BG fetch increments both on same dot, increment each once", dot: 256, wantV: 0x1003},
		{name: "when written, increment coarse X and fine Y", write: true, dot: 100, wantV: 0x1003},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, _ := newTestPPU(t)
			p.mask = 0x08
			p.scanline = 10
			p.dot = tt.dot - ppuDataAccessDots + 1
			if tt.write {
				p.writeRegister(0x2007, 0x55)
			} else {
				p.readRegister(0x2007)
			}
			p.run(ppuDataAccessDots - 1)
			// 進めるドットの直前に v を決める（BG の取得が途中で進めた分を除く）
			p.scroll.v = 0x0002
			p.run(1)
			checkEqual(t, "v", tt.wantV, p.scroll.v)
		})
	}
}

func TestPPUDataReadWithBackgroundFetch(t *testing.T) {
	t.Parallel()

	// PPUDATA のアドレスを出すドットが BG の取得の属性のアドレスと、読むドットがパターンのアドレスと重なる
	// （AccuracyCoin の ALE + Read のコメントの dot 227〜230）。読むドットは、前のドットで読んだ値をオクタルラッチに取り、
	// パターンのアドレスの上位 6 ビットとオクタルラッチのアドレスを読む。続くパターンの取得も、その値を下位 8 ビットにして読む
	p, b := newTestPPU(t)
	p.mask = 0x08
	p.scanline = 10
	p.scroll.v = 0x2C00
	b.vram[0x2C00] = 0xF0 // ネームテーブルのタイル番号
	b.vram[0x2FC0] = 0xFF // 属性
	b.vram[0x0FFF] = 0xFF
	b.vram[0x0F00] = 0x00 // ふつうに読めば透明
	// dot 3 にアドレスを出し、dot 5 に読む
	p.dot = 3 - (ppuDataAccessDots - 3)
	p.readRegister(0x2007)
	runUntil(t, p, 10, 7)
	checkEqual(t, "read buffer", byte(0xFF), p.readBuffer)
	checkEqual(t, "pattern low", byte(0xFF), p.bg.nextPatternL)
}

func TestPPUAddrWriteDelay(t *testing.T) {
	t.Parallel()

	// $2006 の 2 回目の書き込みは、ppuVUpdateDots ドットあとに t を v へ写す
	p, _ := newTestPPU(t)
	p.scanline = 250
	p.writeRegister(0x2006, 0x23)
	p.writeRegister(0x2006, 0x45)
	checkEqual(t, "t", uint16(0x2345), p.scroll.t)
	p.run(ppuVUpdateDots - 1)
	checkEqual(t, "v before delay", uint16(0), p.scroll.v)
	p.run(1)
	checkEqual(t, "v after delay", uint16(0x2345), p.scroll.v)
	checkEqual(t, "address bus after delay", uint16(0x2345), p.addressBus)
}

func TestPPUAddrWriteDuringBackgroundFetch(t *testing.T) {
	t.Parallel()

	// BG の取得がネームテーブルのアドレスを出したあと、読む前に v が変わると、上位 6 ビットが新しい v、
	// 下位 8 ビットがオクタルラッチのアドレスを読む（AccuracyCoin の Hybrid Addresses）
	p, b := newTestPPU(t)
	p.mask = 0x08
	p.scanline = 10
	p.dot = 9
	p.scroll.v = 0x2C19
	b.vram[0x2F19] = 0xCA
	b.vram[0x2C19] = 0x24
	p.run(1) // dot 9: ネームテーブルのアドレスを出す
	p.scroll.v = 0x2F00
	p.run(1) // dot 10: 読む
	checkEqual(t, "tile", byte(0xCA), p.bg.nextTile)
}

func TestPPUBackgroundShiftSerialIn(t *testing.T) {
	t.Parallel()

	// シフトで右から入るビットは、パターンの下位プレーンが 0、上位プレーンが 1、属性はラッチのビット
	tests := []struct {
		name      string
		latch     byte
		wantAttrL byte
		wantAttrH byte
	}{
		{name: "when attribute latch is 0, shift 0 into both", latch: 0x00, wantAttrL: 0x00, wantAttrH: 0x00},
		{name: "when attribute latch is 1, shift 1 into low", latch: 0x01, wantAttrL: 0x01, wantAttrH: 0x00},
		{name: "when attribute latch is 2, shift 1 into high", latch: 0x02, wantAttrL: 0x00, wantAttrH: 0x01},
		{name: "when attribute latch is 3, shift 1 into both", latch: 0x03, wantAttrL: 0x01, wantAttrH: 0x01},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var b ppuBackground
			b.attributeLatch = tt.latch
			b.shift()
			checkEqual(t, "pattern low", uint16(0x0000), b.patternL)
			checkEqual(t, "pattern high", uint16(0x0001), b.patternH)
			checkEqual(t, "attribute low", tt.wantAttrL, b.attributeL)
			checkEqual(t, "attribute high", tt.wantAttrH, b.attributeH)
		})
	}
}

func TestPPUBackgroundAttributeState(t *testing.T) {
	t.Parallel()

	// 状態のファイルの属性は 16 ビット。上位 8 ビットがシフトレジスタ、下位 8 ビットの bit 7 がラッチ
	tests := []struct {
		name      string
		low, high uint16
		want      ppuBackground
	}{
		{name: "when saved by this emulator, restore shift registers and latch", low: 0xA5FF, high: 0x3C00, want: ppuBackground{attributeL: 0xA5, attributeH: 0x3C, attributeLatch: 0x01}},
		// nes-go は下位 8 ビットに 0 を入れながらシフトするが、bit 7 は次のタイルの属性のまま
		{name: "when saved by nes-go after 3 shifts, take latch from bit 7", low: 0xFFF8, high: 0x00F8, want: ppuBackground{attributeL: 0xFF, attributeH: 0x00, attributeLatch: 0x03}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var b ppuBackground
			b.setAttributeState(tt.low, tt.high)
			checkEqual(t, "background", tt.want, b)
		})
	}
}

func TestPPUAttributeStateShifts(t *testing.T) {
	t.Parallel()

	// 状態のファイルの属性の下位 8 ビットは、ラッチを最後に入れてからシフトした回数だけ 0 を入れながらずらす（nes-go と同じ値）。
	// ラッチは 8 ドットごと（dot 8, 16, …, 256, 328, 336）に入れ直す。dot 257 のシフトは数えない
	tests := []struct {
		name      string
		mask      ppuMask
		stopAtDot uint16 // dot 0 から進め、p.dot がこの値になったところで保存する
		want      uint16 // attribute_shift_low の下位 8 ビット
	}{
		{name: "when line starts, no shift", mask: 0x08, stopAtDot: 1, want: 0xFF},
		{name: "when 3 dots are drawn, shift 3 times", mask: 0x08, stopAtDot: 4, want: 0xF8},
		{name: "when latch is loaded at dot 8, no shift", mask: 0x08, stopAtDot: 9, want: 0xFF},
		{name: "when dot 257 is done, do not count its shift", mask: 0x08, stopAtDot: 300, want: 0xFF},
		{name: "when 3 prefetch dots are done, shift 3 times", mask: 0x08, stopAtDot: 324, want: 0xF8},
		{name: "when prefetch is done, no shift", mask: 0x08, stopAtDot: 338, want: 0xFF},
		{name: "when rendering is disabled, no shift", mask: 0x00, stopAtDot: 4, want: 0xFF},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, b := newTestPPU(t)
			for i := 0x23C0; i < 0x2400; i++ {
				b.vram[i] = 0xFF // 属性はどこも 3
			}
			p.mask = tt.mask
			p.scanline, p.dot = 10, 0
			p.scroll.v, p.scroll.t = 0x2000, 0x2000
			p.bg.attributeLatch = 0x03
			p.run(int(tt.stopAtDot))
			s := p.state()
			checkEqual(t, "attribute low", tt.want, s.Background.AttributeL&0x00FF)
			checkEqual(t, "attribute high", tt.want, s.Background.AttributeH&0x00FF)
		})
	}
}

func TestPPUFetchOutsideVisibleDots(t *testing.T) {
	t.Parallel()

	// dot 337〜340 はネームテーブルを 2 回読み、1 回目のタイル番号のパターンのアドレスを dot 0 に出す。
	// dot 0 は読むドットなので、dot 340 で読んだ値をオクタルラッチに取る
	p, b := newTestPPU(t)
	p.mask = 0x08
	p.ctrl = 0x10 // BG はパターンテーブル 1
	p.scanline, p.dot = 10, ppuDotDummyNametableFirst
	p.scroll.v = 0x3005 // fine Y 3、coarse X 5
	b.vram[0x2005] = 0x7A
	p.run(ppuDotsPerLine - ppuDotDummyNametableFirst + 1)
	checkEqual(t, "tile", byte(0x7A), p.bg.nextTile)
	checkEqual(t, "address bus", uint16(0x17A3), p.addressBus)
	checkEqual(t, "octal latch", byte(0x7A), p.octalLatch)
}

func TestPPUSpriteFetchReadsAddressBus(t *testing.T) {
	t.Parallel()

	// スプライトの取得の 8 ドットは、ネームテーブル・ネームテーブル・パターンの下位・上位の順にアドレスを出して読む
	p, b := newTestPPU(t)
	p.mask = 0x18
	p.scanline, p.dot = 10, ppuDotSpriteFetchFirst
	// dot 257 の水平コピーで v が変わらないよう、t も同じにする
	p.scroll.v, p.scroll.t = 0x2005, 0x2005
	p.eval.secondary = initialSpriteEvaluation().secondary
	copy(p.eval.secondary[:], []byte{10, 0x12, 0, 0})
	b.vram[0x2005] = 0x5A
	b.vram[0x0120] = 0x81 // タイル $12 の行 0 の下位
	wantBus := []uint16{0x2005, 0x205A, 0x2005, 0x205A, 0x0120, 0x0181, 0x0128, 0x0100}
	for i, want := range wantBus {
		p.run(1)
		checkEqual(t, fmt.Sprintf("address bus at step %v", i), want, p.addressBus)
	}
	checkEqual(t, "pattern low", byte(0x81), p.sprites.lines[0].patternL)
}

func TestPPURestoreAddressBus(t *testing.T) {
	t.Parallel()

	// アドレスバスを持たない状態のファイルを読んだとき、取得が前のドットで出したアドレスを入れる。
	// 描画中のラインを 1 ドットずつ進め、読むドットの前で求め直した値が実際の値と同じかを確かめる
	p, b := newTestPPU(t)
	for i := range b.vram {
		b.vram[i] = byte(i*7 + i>>8)
	}
	p.mask = 0x18
	p.scanline, p.dot = 9, 0
	p.scroll.v, p.scroll.t = 0x2C00, 0x2C00
	p.eval.secondary = initialSpriteEvaluation().secondary
	copy(p.eval.secondary[:], []byte{10, 0x12, 0x80, 0, 9, 0x34, 0x40, 8})
	for range ppuDotsPerLine {
		p.run(1)
		if p.dot%2 != 0 || p.dot == 0 {
			// dot 0 の前の dot 340 は読むドットなので求め直さない
			continue
		}
		want := p.addressBus<<8 | uint16(p.octalLatch)
		q := *p
		q.restoreAddressBus()
		got := q.addressBus<<8 | uint16(q.octalLatch)
		if got != want {
			t.Errorf("wrong address bus at dot %v\nwant:%#06x\ngot :%#06x", p.dot, want, got)
		}
	}
}
