package nes

import "testing"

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
	// 行 0 の値で上書きされる
	tests := []struct {
		name       string
		scanline   uint16 // 描画を止めるライン
		dot        uint16 // 描画を止めるドット（このドットの初めに止まる）
		enableLine uint16 // 描画を有効にし直すライン
		wantRow    int    // 上書きされる行（-1 なら上書きされない）
	}{
		// dot 9 の初めのセカンダリ OAM のアドレスは 4（dot 1〜64 で 2 ドットに 1 進む）
		{name: "when disabled at dot 9 and enabled on rendering line, corrupt row 4", scanline: 0, dot: 9, enableLine: 10, wantRow: 4},
		{name: "when disabled at dot 21, corrupt row 10", scanline: 5, dot: 21, enableLine: 10, wantRow: 10},
		{name: "when enabled in VBlank, do not corrupt yet", scanline: 0, dot: 9, enableLine: 245, wantRow: -1},
		{name: "when disabled in VBlank, do not corrupt", scanline: 245, dot: 9, enableLine: 10, wantRow: -1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, _ := newTestPPU(t)
			for i := range p.oam {
				p.oam[i] = 0xFF
			}
			copy(p.oam[:oamRowBytes], []byte{1, 2, 3, 4, 5, 6, 7, 8})
			p.mask = 0x18
			// 描画中のラインでは dot 1 で 0 に戻る。VBlank ではこのまま（上書きされれば行 7 が壊れる）
			p.eval.addr = 7
			p.scanline, p.dot = tt.scanline, 0
			// 書いたあと ppuMaskDelayDots 個目のドットの初めに止まる
			p.run(int(tt.dot) - ppuMaskDelayDots + 1)
			p.writeRegister(0x2001, 0x00)
			p.run(ppuMaskDelayDots)
			checkEqual(t, "mask", ppuMask(0), p.mask)
			// 止めた直後は上書きしない
			for row := 1; row < oamCorruptionRows; row++ {
				if p.oam[row*oamRowBytes] == 1 {
					t.Errorf("OAM row %v is corrupted just after rendering is disabled", row)
				}
			}

			p.scanline, p.dot = tt.enableLine, 100
			p.writeRegister(0x2001, 0x18)
			p.run(ppuMaskDelayDots + 1)
			for row := range oamCorruptionRows {
				want := row == tt.wantRow
				got := p.oam[row*oamRowBytes] == 1 && p.oam[row*oamRowBytes+7] == 8
				if row > 0 && got != want {
					t.Errorf("wrong corruption of row %v\nwant:%v\ngot :%v", row, want, got)
				}
			}
		})
	}
}
