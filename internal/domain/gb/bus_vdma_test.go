package gb

import "testing"

// newVDMATestGB は fakeCartridge を差した GBC を作り、WRAM の $C000 から 64 バイトに 1, 2, 3, … を書き、
// 写し元を $C000、写し先を $8000 にする。
func newVDMATestGB(t *testing.T) *gb {
	t.Helper()

	g := newGB(&fakeCartridge{}, 0, modelCGB, 0)
	for i := range 64 {
		g.bus.wram[i] = byte(i + 1)
	}
	for _, w := range []cgbWrite{{vdmaSrcHighAddr, 0xC0}, {vdmaSrcLowAddr, 0x00}, {vdmaDstHighAddr, 0x80}, {vdmaDstLowAddr, 0x00}} {
		g.bus.write(w.addr, w.v)
	}
	return g
}

// copiedBlocks は、VRAM バンク bank の先頭から、newVDMATestGB の写し元と同じ値が並んでいる 16 バイトの数を返す。
func copiedBlocks(g *gb, bank int) int {
	n := 0
	for ; n < 4; n++ {
		for i := range vdmaBlockBytes {
			if g.bus.ppu.vram[bank*vramBankSize+n*vdmaBlockBytes+i] != byte(n*vdmaBlockBytes+i+1) {
				return n
			}
		}
	}
	return n
}

func TestVDMAGeneral(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		lcdOff     bool
		double     bool // 倍速モード
		vbk        byte
		length     byte // VDMA_LEN に書く値
		wantBlocks int
		wantBank   int
		wantCycles int // VDMA_LEN に書いてから、CPU が次にバスを使い終えるまでの M サイクル数
		wantLen    byte
	}{
		{name: "when GDMA of 2 blocks runs, copy 32 bytes in 16 M cycles", lcdOff: true, length: 0x01, wantBlocks: 2, wantCycles: 1 + 16 + 1, wantLen: 0xFF},
		{name: "when GDMA of 1 block runs, copy 16 bytes in 8 M cycles", lcdOff: true, length: 0x00, wantBlocks: 1, wantCycles: 1 + 8 + 1, wantLen: 0xFF},
		{name: "when VBK is 1, copy to VRAM bank 1", lcdOff: true, vbk: 1, length: 0x01, wantBlocks: 2, wantBank: 1, wantCycles: 1 + 16 + 1, wantLen: 0xFF},
		{name: "when double speed, copy 16 bytes in 16 M cycles", lcdOff: true, double: true, length: 0x00, wantBlocks: 1, wantCycles: 1 + 16 + 1, wantLen: 0xFF},
		{name: "when LCD is on, GDMA still copies", length: 0x00, wantBlocks: 1, wantCycles: 1 + 8 + 1, wantLen: 0xFF},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newVDMATestGB(t)
			if tt.lcdOff {
				g.bus.write(lcdcAddr, 0x00)
			}
			g.bus.write(vbkAddr, tt.vbk)
			if tt.double {
				g.bus.write(spdAddr, spdPrepare)
				g.bus.stop(false)
				g.bus.cgb.switchWait = 0
			}
			before := g.bus.frameDots
			g.write(vdmaLenAddr, tt.length)
			got := g.read(vdmaLenAddr)
			if cycles := (g.bus.frameDots - before) / g.bus.dotsPerCycle(); cycles != tt.wantCycles {
				t.Errorf("wrong M cycles\nwant:%v\ngot :%v", tt.wantCycles, cycles)
			}
			if n := copiedBlocks(g, tt.wantBank); n != tt.wantBlocks {
				t.Errorf("wrong copied blocks\nwant:%v\ngot :%v", tt.wantBlocks, n)
			}
			if got != tt.wantLen {
				t.Errorf("wrong VDMA_LEN\nwant:%#02x\ngot :%#02x", tt.wantLen, got)
			}
		})
	}
}

func TestVDMAHBlank(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		hblanks    int  // HDMA を始めてから進める HBlank の数
		stop       bool // HBlank を進めたあと、VDMA_LEN に $00 を書いて止める
		wantBlocks int
		wantLen    byte
	}{
		{name: "when HDMA starts outside HBlank, copy nothing yet", hblanks: 0, wantBlocks: 0, wantLen: 0x02},
		{name: "when one HBlank passes, copy 16 bytes", hblanks: 1, wantBlocks: 1, wantLen: 0x01},
		{name: "when three HBlanks pass, copy all and finish", hblanks: 3, wantBlocks: 3, wantLen: 0xFF},
		{name: "when more HBlanks pass after finish, copy no more", hblanks: 4, wantBlocks: 3, wantLen: 0xFF},
		{name: "when HDMA is stopped, bit 7 is set and copying stops", hblanks: 1, stop: true, wantBlocks: 1, wantLen: 0x80},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newVDMATestGB(t)
			// モード 3 のあいだに始める
			for g.bus.ppu.mode != modeDraw {
				g.idle()
			}
			g.write(vdmaLenAddr, 0x82)
			for range tt.hblanks {
				for g.bus.ppu.mode == modeHBlank {
					g.idle()
				}
				for g.bus.ppu.mode != modeHBlank {
					g.idle()
				}
				g.idle() // HBlank に入ったのを見て写す
			}
			if tt.stop {
				g.write(vdmaLenAddr, 0x00)
				for range 2 * dotsPerLine {
					g.idle()
				}
			}
			if n := copiedBlocks(g, 0); n != tt.wantBlocks {
				t.Errorf("wrong copied blocks\nwant:%v\ngot :%v", tt.wantBlocks, n)
			}
			if got := g.read(vdmaLenAddr); got != tt.wantLen {
				t.Errorf("wrong VDMA_LEN\nwant:%#02x\ngot :%#02x", tt.wantLen, got)
			}
		})
	}
}

func TestVDMAHalt(t *testing.T) {
	t.Parallel()

	g := newVDMATestGB(t)
	for g.bus.ppu.mode != modeDraw {
		g.idle()
	}
	g.write(vdmaLenAddr, 0x80)
	g.cpu.halted = true
	for g.bus.ppu.mode != modeHBlank {
		g.idle()
	}
	g.idle()
	if n := copiedBlocks(g, 0); n != 0 {
		t.Errorf("wrong copied blocks while halted\nwant:0\ngot :%v", n)
	}
	g.cpu.halted = false
	g.idle()
	if n := copiedBlocks(g, 0); n != 1 {
		t.Errorf("wrong copied blocks after waking in HBlank\nwant:1\ngot :%v", n)
	}
}

func TestVDMARegisters(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		model   model // 0 なら白黒の GB
		writes  []cgbWrite
		addr    uint16
		want    byte
		wantSrc uint16
		wantDst uint16
	}{
		{name: "when GBC power is on, VDMA_LEN is $FF", model: modelCGB, addr: vdmaLenAddr, want: 0xFF},
		{name: "when source registers are read, read $FF", model: modelCGB, writes: []cgbWrite{{vdmaSrcHighAddr, 0x12}}, addr: vdmaSrcHighAddr, want: 0xFF, wantSrc: 0x1200},
		{name: "when low bits are written, ignore low 4 bits", model: modelCGB, writes: []cgbWrite{{vdmaSrcLowAddr, 0x3F}, {vdmaDstLowAddr, 0x4F}}, addr: vdmaLenAddr, want: 0xFF, wantSrc: 0x0030, wantDst: 0x0040},
		{name: "when source is in echo RAM, treat it as $F000 or above", model: modelCGB, writes: []cgbWrite{{vdmaSrcHighAddr, 0xE1}}, addr: vdmaLenAddr, want: 0xFF, wantSrc: 0xF100},
		{name: "when DMG writes VDMA_LEN, read open bus", writes: []cgbWrite{{vdmaLenAddr, 0x00}}, addr: vdmaLenAddr, want: 0xFF},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newBus(&fakeCartridge{}, 0, tt.model)
			for _, w := range tt.writes {
				b.write(w.addr, w.v)
			}
			if got := b.read(tt.addr); got != tt.want {
				t.Errorf("wrong value\nwant:%#02x\ngot :%#02x", tt.want, got)
			}
			if b.vdma.src != tt.wantSrc || b.vdma.dst != tt.wantDst {
				t.Errorf("wrong addresses\nwant:src %#04x, dst %#04x\ngot :src %#04x, dst %#04x", tt.wantSrc, tt.wantDst, b.vdma.src, b.vdma.dst)
			}
		})
	}
}

func TestVDMADestinationWrap(t *testing.T) {
	t.Parallel()

	// 写し先の上位を $FF にすると、1 ブロック写したところで写し先が 0 に戻り、転送が止まる
	g := newVDMATestGB(t)
	g.bus.write(lcdcAddr, 0x00)
	g.bus.write(vdmaDstHighAddr, 0xFF)
	g.bus.write(vdmaDstLowAddr, 0xF0)
	g.write(vdmaLenAddr, 0x03)
	g.idle()
	// 止まったときの VDMA_LEN は出典でも調べ中。SameBoy（GB_hdma_run）と同じく、残りの 3 ブロックが進んでいない形（bit 7 が 1）で読める
	if got := g.read(vdmaLenAddr); got != 0x82 {
		t.Errorf("wrong VDMA_LEN\nwant:%#02x\ngot :%#02x", 0x82, got)
	}
	if got := g.bus.ppu.vram[vramBankSize-1]; got != vdmaBlockBytes {
		t.Errorf("wrong last byte of VRAM\nwant:%#02x\ngot :%#02x", vdmaBlockBytes, got)
	}
	if got := g.bus.vdma.dst; got != 0 {
		t.Errorf("wrong destination\nwant:0\ngot :%#04x", got)
	}
}

func TestVDMASource(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		srcHigh byte // 写し元の上位
		want    byte // 写し先の先頭に写る値
	}{
		{name: "when source is WRAM, copy its value", srcHigh: 0xC0, want: 0x01},
		{name: "when source is VRAM, copy $FF", srcHigh: 0x90, want: 0xFF},
		{name: "when source is in echo RAM range, copy $FF", srcHigh: 0xE0, want: 0xFF},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newVDMATestGB(t)
			g.bus.write(lcdcAddr, 0x00)
			g.bus.ppu.vram[0x1000] = 0x55 // $9000（VRAM を写し元にしたときに読まれないこと）
			g.bus.write(vdmaSrcHighAddr, tt.srcHigh)
			g.write(vdmaLenAddr, 0x00)
			g.idle()
			if got := g.bus.ppu.vram[0]; got != tt.want {
				t.Errorf("wrong copied value\nwant:%#02x\ngot :%#02x", tt.want, got)
			}
		})
	}
}

// TestVDMASpeedSwitchWait は、速さを切り替えたあと CPU が止まっているあいだの HBlank では HDMA が写さず、
// CPU が動き出したあとの HBlank で写すことを確かめる（SameBoy と同じ。docs/spec/gb/cgb.md の「VRAM への DMA」）。
func TestVDMASpeedSwitchWait(t *testing.T) {
	t.Parallel()

	g := newVDMATestGB(t)
	g.write(vdmaLenAddr, 0x80)
	g.write(spdAddr, spdPrepare)
	g.cpu.stop()
	// 止まっている 2050 M サイクル（倍速で約 4100 ドット）のあいだに HBlank が何度も来る
	for g.cpu.stopped {
		g.cpu.step()
	}
	if n := copiedBlocks(g, 0); n != 0 {
		t.Errorf("wrong copied blocks while waiting for speed switch\nwant:0\ngot :%v", n)
	}
	// 動き出した時点で HBlank なら写すので、次の行の HBlank が終わるまで進める
	for range 2 * dotsPerLine / g.bus.dotsPerCycle() {
		g.idle()
	}
	if n := copiedBlocks(g, 0); n == 0 {
		t.Errorf("wrong copied blocks after speed switch\nwant:>0\ngot :%v", n)
	}
}
