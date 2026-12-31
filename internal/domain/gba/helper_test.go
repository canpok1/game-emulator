package gba

import "encoding/binary"

// newTestROM は、先頭に ARM 命令 code を並べた ROM を作る。命令のあとは自分自身への分岐で止まる。
func newTestROM(code ...uint32) []byte {
	const idle = 0xEAFFFFFE // B（自分自身へ）
	rom := make([]byte, max(headerSize, (len(code)+1)*4))
	for i, op := range append(code, idle) {
		binary.LittleEndian.PutUint32(rom[i*4:], op)
	}
	return rom
}

// newTestGBA は、ROM の先頭の ARM 命令 code から動きだす GBA を作る。
func newTestGBA(code ...uint32) *gba {
	return newGBA(&cartridge{rom: newTestROM(code...)}, 0)
}

// newTestBus は、電源を入れた直後の bus を作る。
func newTestBus() *bus {
	return newTestGBA().bus
}

// advance は、CPU を止めたまま時刻を cycles だけ進め、そのあいだの画面・タイマー・DMA の処理をする。
func (b *bus) advance(cycles int64) {
	end := b.clk.now + cycles
	for {
		b.processEvents()
		if b.dma.active != 0 {
			b.runDMA()
			continue
		}
		if b.clk.next > end {
			b.clk.now = max(b.clk.now, end)
			return
		}
		b.clk.now = b.clk.next
	}
}
