package gba

import "testing"

// TestBusMirror は、メモリの繰り返しを確かめる。
func TestBusMirror(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		write, mirror uint32
	}{
		{"when EWRAM, repeat every 256KB", 0x02000010, 0x02FC0010},
		{"when IWRAM, repeat every 32KB", 0x03007FFC, 0x03FFFFFC},
		{"when palette, repeat every 1KB", 0x05000020, 0x05FFFC20},
		{"when VRAM, repeat every 128KB", 0x06000020, 0x06020020},
		{"when VRAM last 32KB, same as the previous 32KB", 0x06010020, 0x06018020},
		{"when OAM, repeat every 1KB", 0x07000020, 0x07000420},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			const want = 0x12345678
			b := newTestBus()
			b.write32(tt.write, want)
			if got := b.read32(tt.mirror); got != want {
				t.Errorf("wrong value\nwant:%#x\ngot :%#x", want, got)
			}
		})
	}
}

// TestBusByteWrite は、画面用メモリへの 8 ビットの書き込みを確かめる。もとの値は 0。
func TestBusByteWrite(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		dispcnt uint32
		addr    uint32
		want    uint32
	}{
		{"when IWRAM, write 1 byte", 0, 0x03000001, 0xAB00},
		{"when palette, write both bytes", 0, 0x05000001, 0xABAB},
		{"when background VRAM, write both bytes", 0, 0x0600FFFF, 0xABAB},
		{"when object VRAM, ignore", 0, 0x06010001, 0},
		{"when bitmap mode, background VRAM is longer", 3, 0x06013FFF, 0xABAB},
		{"when bitmap mode, ignore object VRAM", 3, 0x06014001, 0},
		{"when OAM, ignore", 0, 0x07000001, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newTestBus()
			b.write16(0x04000000, tt.dispcnt)
			b.write8(tt.addr, 0xAB)
			if got := b.read16(tt.addr); got != tt.want {
				t.Errorf("wrong value\nwant:%#x\ngot :%#x", tt.want, got)
			}
		})
	}
}

// TestBusReadOnly は、ROM・BIOS・SRAM（まだ無い）に書いても、読める値が変わらないことを確かめる。
func TestBusReadOnly(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		addr uint32
	}{
		{"when ROM, ignore", testROM},
		{"when SRAM, ignore", 0x0E000000},
		{"when BIOS, ignore", 0x00000000},
		{"when nothing is mapped, ignore", 0x01000000},
		{"when KEYINPUT, ignore", 0x04000130},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newTestBus()
			want := b.read32(tt.addr)
			b.write32(tt.addr, ^want&0xFFFF)
			b.write16(tt.addr, ^want)
			b.write8(tt.addr, ^want)
			if got := b.read32(tt.addr); got != want {
				t.Errorf("wrong value\nwant:%#x\ngot :%#x", want, got)
			}
		})
	}
}

// TestBusSpecialRead は、そのまま読めるメモリでない場所の読み出しを確かめる。
// CPU は ROM の先頭の命令（$11111111）を実行する直前で、先読みしているのはその次の命令（$22222222）。
func TestBusSpecialRead(t *testing.T) {
	t.Parallel()

	const opcode = 0x22222222
	tests := []struct {
		name string
		read func(*bus) uint32
		want uint32
	}{
		{"when nothing is mapped, last prefetched opcode", func(b *bus) uint32 { return b.read32(0x01000000) }, opcode},
		{"when above $10000000, last prefetched opcode", func(b *bus) uint32 { return b.read32(0x12000000) }, opcode},
		{"when write only register, last prefetched opcode", func(b *bus) uint32 { return b.read32(0x04000010) }, opcode},
		{"when unused half next to readable register, 0", func(b *bus) uint32 { return b.read16(0x0400020A) }, 0},
		{"when DMA count, 0", func(b *bus) uint32 { return b.read16(0x040000B8) }, 0},
		{"when BIOS from outside, startup opcode", func(b *bus) uint32 { return b.read32(0) }, biosStartupLatch},
		{"when BIOS byte from outside, byte of startup opcode", func(b *bus) uint32 { return b.read8(3) }, 0xE1},
		{"when end of ROM, half of address", func(b *bus) uint32 { return b.read32(0x08001000) }, 0x08010800},
		{"when second ROM window, same ROM", func(b *bus) uint32 { return b.read32(0x0A000004) }, opcode},
		{"when no SRAM, all bits set", func(b *bus) uint32 { return b.read8(0x0E000000) }, 0xFF},
		{"when memory control, initial value", func(b *bus) uint32 { return b.read32(0x04010800) }, memoryControlInitial},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newTestGBA(0x11111111, opcode).bus
			if got := tt.read(b); got != tt.want {
				t.Errorf("wrong value\nwant:%#x\ngot :%#x", tt.want, got)
			}
		})
	}
}

// TestBusOpenBusThumb は、Thumb 状態での、使われていない場所の読み出しを、命令のある場所ごとに確かめる。
func TestBusOpenBusThumb(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		addr uint32 // 実行中の命令のアドレス。+ 2 が $2222、+ 4 が $4444、+ 6 が $6666
		want uint32
	}{
		{"when EWRAM, same halfword twice", 0x02000000, 0x44444444},
		{"when IWRAM aligned, + 4 and + 2", 0x03000000, 0x22224444},
		{"when IWRAM not aligned, + 2 and + 4", 0x03000002, 0x44442222},
		{"when OAM aligned, + 4 and + 6", 0x07000000, 0x66664444},
		{"when OAM not aligned, + 2 and + 4", 0x07000002, 0x44442222},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newTestBus()
			for i, op := range []uint32{0x0000, 0x2222, 0x4444, 0x6666} {
				b.write16(tt.addr+uint32(i)*2, op)
			}
			c := b.cpu
			c.thumb = true
			c.jump(tt.addr)
			c.pipe = [2]uint32{0x2222, 0x4444} // 命令を実行しているあいだの先読み

			if got := b.read32(0x01000000); got != tt.want {
				t.Errorf("wrong value\nwant:%#x\ngot :%#x", tt.want, got)
			}
		})
	}
}

// TestBusWaitControl は、WAITCNT と $04000800 を書くと、サイクル数が変わることを確かめる。
func TestBusWaitControl(t *testing.T) {
	t.Parallel()

	b := newTestBus()
	b.write16(0x04000204, 0xFFFF)
	if got, want := b.read16(0x04000204), uint32(0x5FFF); got != want {
		t.Errorf("wrong WAITCNT\nwant:%#x\ngot :%#x", want, got)
	}
	// CPU は ROM の上の ARM 命令を実行している。待ちは N = 8、S = 1。32 ビットなので、2 回目の 16 ビット（1 + 1）が足される
	if got, want := [2]int64{b.cpu.codeN, b.cpu.codeS}, [2]int64{9 + 2, 2 + 2}; got != want {
		t.Errorf("wrong code cycles\nwant:%v\ngot :%v", want, got)
	}
	b.write32(0x04000800, 0x0E000020)
	if got, want := b.wait.n16[regionEWRAM], int64(2); got != want {
		t.Errorf("wrong EWRAM cycles\nwant:%d\ngot :%d", want, got)
	}
}

// TestBusStoredRegister は、まだ作っていない部品のレジスタに書いた値が読めることを確かめる。
func TestBusStoredRegister(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		addr  uint32
		write func(b *bus, addr uint32)
		want  uint32
	}{
		{"when background control, keep 16bit", 0x04000008, func(b *bus, addr uint32) { b.write16(addr, 0x1234) }, 0x1234},
		{"when sound, keep 16bit", 0x04000088, func(b *bus, addr uint32) { b.write16(addr, 0x0200) }, 0x0200},
		{"when write upper byte, keep lower byte", 0x04000050, func(b *bus, addr uint32) {
			b.write16(addr, 0x1234)
			b.write8(addr+1, 0x56)
		}, 0x5634},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newTestBus()
			tt.write(b, tt.addr)
			if got := b.read16(tt.addr); got != tt.want {
				t.Errorf("wrong value\nwant:%#x\ngot :%#x", tt.want, got)
			}
		})
	}
}
