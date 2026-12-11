package nes

import (
	"fmt"
	"testing"
)

func TestPPUMaskDelay(t *testing.T) {
	t.Parallel()

	// 表示のビットは ppuMaskDelayDots ドットあとに効き、グレースケールと色の強調はすぐに効く
	tests := []struct {
		name     string
		data     byte
		dots     int // 書いてから進めるドット数
		wantMask ppuMask
	}{
		{name: "when just written, keep rendering bits and apply grayscale", data: 0x19, dots: 0, wantMask: 0x01},
		{name: "when delay is not over, keep rendering bits", data: 0x18, dots: ppuMaskDelayDots - 1, wantMask: 0x00},
		{name: "when delay is over, apply rendering bits", data: 0x18, dots: ppuMaskDelayDots, wantMask: 0x18},
		{name: "when emphasis is written, apply it at once", data: 0xE0, dots: 0, wantMask: 0xE0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, _ := newTestPPU(t)
			p.scanline = 250
			p.writeRegister(0x2001, tt.data)
			p.run(tt.dots)
			checkEqual(t, "mask", tt.wantMask, p.mask)
		})
	}
}

func TestPPUOAMCorruption(t *testing.T) {
	t.Parallel()

	// 描画中のラインで描画を止めると、そのときのセカンダリ OAM のアドレスの行が、次に描画中のラインで描画が有効になったときに
	// 行 0 の値で上書きされる（セカンダリ OAM も同じ番号が 0 番目の値になる）
	tests := []struct {
		name       string
		scanline   uint16 // 描画を止めるライン
		dot        uint16 // 描画を止めるドット（このドットの初めに止まる）
		enableLine uint16 // 描画を有効にし直すライン
		runToLine  uint16 // 有効にし直したあと、このラインの dot 1 まで進めてから確かめる（0 ならすぐ確かめる）
		wantRow    int    // 上書きされる行（-1 なら上書きされない）
	}{
		// dot 9 の初めのセカンダリ OAM のアドレスは 4（dot 1〜64 で 2 ドットに 1 進む）
		{name: "when disabled at dot 9 and enabled on rendering line, corrupt row 4", scanline: 0, dot: 9, enableLine: 10, wantRow: 4},
		{name: "when disabled at dot 21, corrupt row 10", scanline: 5, dot: 21, enableLine: 10, wantRow: 10},
		{name: "when enabled in VBlank, do not corrupt yet", scanline: 0, dot: 9, enableLine: 245, wantRow: -1},
		{name: "when enabled in VBlank, corrupt on pre-render line", scanline: 0, dot: 9, enableLine: 245, runToLine: ppuPreRenderLine, wantRow: 4},
		{name: "when disabled in VBlank, do not corrupt", scanline: 245, dot: 9, enableLine: 10, wantRow: -1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := newCorruptionTestPPU(t)
			p.scanline, p.dot = tt.scanline, 0
			disableRendering(p, tt.dot)
			// 止めた直後は上書きしない
			checkEqual(t, "corrupted rows just after disabling", "[]", fmt.Sprint(corruptedRows(p)))

			p.scanline, p.dot = tt.enableLine, 100
			p.writeRegister(0x2001, 0x18)
			p.run(ppuMaskDelayDots + 1)
			for tt.runToLine != 0 && (p.scanline != tt.runToLine || p.dot < 2) {
				p.run(1)
			}
			var want []int
			if tt.wantRow >= 0 {
				want = []int{tt.wantRow}
				checkEqual(t, "secondary OAM", p.eval.secondary[0], p.eval.secondary[tt.wantRow])
			}
			checkEqual(t, "corrupted rows", fmt.Sprint(want), fmt.Sprint(corruptedRows(p)))
			// 上書きしたら待ちは消える
			checkEqual(t, "pending", tt.wantRow < 0 && tt.scanline < screenHeight, p.oamCorruption.pending)
		})
	}
}

// newCorruptionTestPPU は描画が有効で、OAM の行 0 が 1〜8、ほかが $FF の PPU を作る。
func newCorruptionTestPPU(t *testing.T) *ppu {
	t.Helper()
	p, _ := newTestPPU(t)
	for i := range p.oam {
		p.oam[i] = 0xFF
	}
	copy(p.oam[:oamRowBytes], []byte{1, 2, 3, 4, 5, 6, 7, 8})
	for i := range p.eval.secondary {
		p.eval.secondary[i] = byte(i)
	}
	p.mask = 0x18
	// 描画中のラインでは dot 1 で 0 に戻る。VBlank ではこのまま（上書きされれば行 7 が壊れる）
	p.eval.addr = 7
	return p
}

// disableRendering は今のラインの dot 0 から進め、dot の初めに描画が止まるように PPUMASK に 0 を書く。
func disableRendering(p *ppu, dot uint16) {
	// 書いたあと ppuMaskDelayDots 個目のドットの初めに止まる
	p.run(int(dot) - ppuMaskDelayDots + 1)
	p.writeRegister(0x2001, 0x00)
	p.run(ppuMaskDelayDots)
}

// corruptedRows は OAM の行 1〜31 のうち、行 0 の値で上書きされた行。
func corruptedRows(p *ppu) []int {
	var rows []int
	for row := 1; row < oamCorruptionRows; row++ {
		if p.oam[row*oamRowBytes] == 1 && p.oam[row*oamRowBytes+7] == 8 {
			rows = append(rows, row)
		}
	}
	return rows
}
