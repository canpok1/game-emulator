package gba

import (
	"bytes"
	"errors"
	"slices"
	"testing"
)

// newSaveGBA は、ヘッダのすぐ後ろに文字列 id を置いた、大きさ size の ROM を差した GBA を作る。
func newSaveGBA(t *testing.T, id string, size int) *gba {
	t.Helper()

	rom := make([]byte, size)
	copy(rom, newTestROM())
	copy(rom[headerSize:], id)
	cart, err := newCartridge(rom)
	if err != nil {
		t.Fatalf("failed to create cartridge: %v", err)
	}
	return newGBA(cart, 0)
}

// checkSave は、セーブの中身 got を want と比べ、違えば大きさと、最初に違う場所の値を出す。
func checkSave(t *testing.T, got, want []byte) {
	t.Helper()

	if len(got) != len(want) {
		t.Errorf("wrong save size\nwant:%d\ngot :%d", len(want), len(got))
		return
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("wrong save data; offset: %#x\nwant:%#x\ngot :%#x", i, want[i], got[i])
			return
		}
	}
}

// checkDirty は、セーブが書き換わった印を確かめる。
func checkDirty(t *testing.T, g *gba, when string, want bool) {
	t.Helper()

	if got := g.BatteryDirty(); got != want {
		t.Errorf("wrong BatteryDirty %s\nwant:%v\ngot :%v", when, want, got)
	}
}

// testSaveROMSize は、セーブのテストで使う ROM の大きさ。
const testSaveROMSize = 1 << 10

// TestAttachSave は、ROM の中の文字列で決まるセーブの種類を、大きさで確かめる。
func TestAttachSave(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		id         string
		want       int // セーブの大きさ。0 なら無い
		wantEEPROM bool
	}{
		{"when no ID, no save", "", 0, false},
		{"when SRAM, 32KB", "SRAM_V113", 32 << 10, false},
		{"when FRAM, 32KB", "SRAM_F_V100", 32 << 10, false},
		{"when old FLASH, 64KB", "FLASH_V124", 64 << 10, false},
		{"when FLASH512, 64KB", "FLASH512_V131", 64 << 10, false},
		{"when FLASH1M, 128KB", "FLASH1M_V103", 128 << 10, false},
		{"when EEPROM, 8KB until the size is known", "EEPROM_V122", 8 << 10, true},
		{"when ID is not word aligned, no save", "\x00\x00SRAM_V113", 0, false},
		{"when two IDs, first one", "SRAM_V113\x00\x00\x00FLASH1M_V103", 32 << 10, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newSaveGBA(t, tt.id, testSaveROMSize)
			if got := len(g.BatteryRAM()); got != tt.want {
				t.Errorf("wrong size\nwant:%d\ngot :%d", tt.want, got)
			}
			if got := g.HasBattery(); got != (tt.want > 0) {
				t.Errorf("wrong HasBattery\nwant:%v\ngot :%v", tt.want > 0, got)
			}
			if got := g.bus.cart.eeprom != nil; got != tt.wantEEPROM {
				t.Errorf("wrong EEPROM\nwant:%v\ngot :%v", tt.wantEEPROM, got)
			}
		})
	}
}

// TestSRAM は、32KB の SRAM が繰り返して見えることを確かめる。
func TestSRAM(t *testing.T) {
	t.Parallel()

	b := newSaveGBA(t, "SRAM_V113", testSaveROMSize).bus
	b.write8(0x0E000012, 0x5A)
	tests := []struct {
		name string
		addr uint32
		want uint32
	}{
		{"when same address, written value", 0x0E000012, 0x5A},
		{"when 32KB later, same", 0x0E008012, 0x5A},
		{"when 64KB later, same", 0x0E010012, 0x5A},
		{"when region $F, same", 0x0F000012, 0x5A},
		{"when unwritten, $FF", 0x0E000013, erasedByte},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := b.read8(tt.addr); got != tt.want {
				t.Errorf("wrong value\nwant:%#x\ngot :%#x", tt.want, got)
			}
		})
	}
}

// flashDo は、Flash のコマンド cmd を送る。
func (b *bus) flashDo(cmd uint32) {
	b.write8(0x0E005555, 0xAA)
	b.write8(0x0E002AAA, 0x55)
	b.write8(0x0E005555, cmd)
}

// flashPut は、Flash の addr に v を書く。
func (b *bus) flashPut(addr, v uint32) {
	b.flashDo(flashWrite)
	b.write8(addr, v)
}

// flashEraseAt は、addr のセクターを消す。
func (b *bus) flashEraseAt(addr uint32) {
	b.flashDo(flashErase)
	b.write8(0x0E005555, 0xAA)
	b.write8(0x0E002AAA, 0x55)
	b.write8(addr, flashEraseSector)
}

// TestFlash は、Flash のコマンドを確かめる。先に $0E000000・$0E000FFF・$0E001000 に 1・2・3 を書いてから op を行い、同じ場所を読む。
func TestFlash(t *testing.T) {
	t.Parallel()

	const (
		id64  = "FLASH512_V131"
		id128 = "FLASH1M_V103"
	)
	selectBank := func(b *bus, bank uint32) {
		b.flashDo(flashSelectBank)
		b.write8(0x0E000000, bank)
	}
	tests := []struct {
		name string
		id   string
		op   func(b *bus)
		want []uint32
	}{
		{"when nothing is done, written values", id64, func(*bus) {}, []uint32{1, 2, 3}},
		{"when written without command, keep", id64, func(b *bus) { b.write8(0x0E000000, 9) }, []uint32{1, 2, 3}},
		{"when one byte is written, only once", id64, func(b *bus) {
			b.flashPut(0x0E000000, 9)
			b.write8(0x0E000FFF, 9)
		}, []uint32{9, 2, 3}},
		{"when second unlock is wrong, ignore command", id64, func(b *bus) {
			b.write8(0x0E005555, 0xAA)
			b.write8(0x0E002AAA, 0x54)
			b.write8(0x0E005555, flashWrite)
			b.write8(0x0E000000, 9)
		}, []uint32{1, 2, 3}},
		{"when sector is erased, only the sector", id64, func(b *bus) { b.flashEraseAt(0x0E000000) }, []uint32{0xFF, 0xFF, 3}},
		{"when second sector is erased, only the sector", id64, func(b *bus) { b.flashEraseAt(0x0E001000) }, []uint32{1, 2, 0xFF}},
		{"when erase address is inside the sector, whole sector", id64, func(b *bus) { b.flashEraseAt(0x0E000FFF) }, []uint32{0xFF, 0xFF, 3}},
		{"when chip is erased, everything", id64, func(b *bus) {
			b.flashDo(flashErase)
			b.flashDo(flashEraseChip)
		}, []uint32{0xFF, 0xFF, 0xFF}},
		{"when chip erase has no first command, keep", id64, func(b *bus) { b.flashDo(flashEraseChip) }, []uint32{1, 2, 3}},
		{"when erase is canceled, keep", id64, func(b *bus) {
			b.flashDo(flashErase)
			b.write8(0x0E005555, flashLeaveID)
			b.flashDo(flashEraseChip)
		}, []uint32{1, 2, 3}},
		{"when another command comes after erase, erase is canceled", id64, func(b *bus) {
			b.flashDo(flashErase)
			b.flashDo(flashLeaveID)
			b.flashDo(flashEraseChip)
		}, []uint32{1, 2, 3}},
		{"when command is written to another address, ignore", id64, func(b *bus) {
			b.write8(0x0E005555, 0xAA)
			b.write8(0x0E002AAA, 0x55)
			b.write8(0x0E005554, flashEnterID)
		}, []uint32{1, 2, 3}},
		{"when bank is written to another address, ignore", id128, func(b *bus) {
			b.flashDo(flashSelectBank)
			b.write8(0x0E000001, 1)
		}, []uint32{1, 2, 3}},
		{"when 64KB shows ID, Panasonic", id64, func(b *bus) { b.flashDo(flashEnterID) }, []uint32{0x32, 2, 3}},
		{"when 128KB shows ID, Sanyo", id128, func(b *bus) { b.flashDo(flashEnterID) }, []uint32{0x62, 2, 3}},
		{"when ID is closed by command, values", id64, func(b *bus) {
			b.flashDo(flashEnterID)
			b.flashDo(flashLeaveID)
		}, []uint32{1, 2, 3}},
		{"when ID is closed by one write, values", id64, func(b *bus) {
			b.flashDo(flashEnterID)
			b.write8(0x0E005555, flashLeaveID)
		}, []uint32{1, 2, 3}},
		{"when 128KB selects bank 1, other values", id128, func(b *bus) { selectBank(b, 1) }, []uint32{0xFF, 0xFF, 0xFF}},
		{"when 128KB writes to bank 1 and returns, keep bank 0", id128, func(b *bus) {
			selectBank(b, 1)
			b.flashPut(0x0E000000, 9)
			selectBank(b, 0)
		}, []uint32{1, 2, 3}},
		{"when 128KB erases a sector of bank 1, keep bank 0", id128, func(b *bus) {
			selectBank(b, 1)
			b.flashEraseAt(0x0E000000)
			selectBank(b, 0)
		}, []uint32{1, 2, 3}},
		{"when 128KB erases the chip in bank 1, bank 0 too", id128, func(b *bus) {
			selectBank(b, 1)
			b.flashDo(flashErase)
			b.flashDo(flashEraseChip)
			selectBank(b, 0)
		}, []uint32{0xFF, 0xFF, 0xFF}},
		{"when 64KB selects bank 1, ignore", id64, func(b *bus) { selectBank(b, 1) }, []uint32{1, 2, 3}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newSaveGBA(t, tt.id, testSaveROMSize).bus
			addrs := []uint32{0x0E000000, 0x0E000FFF, 0x0E001000}
			for i, addr := range addrs {
				b.flashPut(addr, uint32(i+1))
			}
			tt.op(b)
			got := make([]uint32, len(addrs))
			for i, addr := range addrs {
				got[i] = b.read8(addr)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("wrong values\nwant:%#x\ngot :%#x", tt.want, got)
			}
		})
	}
}

// TestFlashID は、チップの番号（$0E000001）を確かめる。
func TestFlashID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		id   string
		want uint32
	}{
		{"when 64KB, Panasonic", "FLASH512_V131", 0x1B},
		{"when 128KB, Sanyo", "FLASH1M_V103", 0x13},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newSaveGBA(t, tt.id, testSaveROMSize).bus
			b.flashDo(flashEnterID)
			if got := b.read8(0x0E000001); got != tt.want {
				t.Errorf("wrong device ID\nwant:%#x\ngot :%#x", tt.want, got)
			}
		})
	}
}

// eepromBits は、数 v を上位から n ビットのビット列にする。
func eepromBits(v uint64, n int) []uint32 {
	out := make([]uint32, n)
	for i := range out {
		out[i] = uint32(v >> (n - 1 - i) & 1)
	}
	return out
}

// eepromSend は、ビット列を DMA3 で EEPROM の addr に送る。
func (b *bus) eepromSend(addr uint32, bits []uint32) {
	for i, v := range bits {
		b.write16(testDMASource+uint32(i)*2, v)
	}
	b.setDMA(3, testDMASource, addr, uint32(len(bits)), dmaEnable)
	b.advance(1)
}

// eepromPut は、番地 block（width ビット）に v を書く。
func (b *bus) eepromPut(addr uint32, block uint64, width int, v uint64) {
	bits := append(eepromBits(0b10, 2), eepromBits(block, width)...)
	bits = append(bits, eepromBits(v, 64)...)
	b.eepromSend(addr, append(bits, 0))
}

// eepromGet は、番地 block（width ビット）を読む。
func (b *bus) eepromGet(addr uint32, block uint64, width int) uint64 {
	const dest = testDMASource + 0x1000
	bits := append(eepromBits(0b11, 2), eepromBits(block, width)...)
	b.eepromSend(addr, append(bits, 0))
	b.setDMA(3, addr, dest, eepromReplyBits, dmaEnable)
	b.advance(1)
	var v uint64
	for i := uint32(4); i < eepromReplyBits; i++ {
		v = v<<1 | uint64(b.read16(dest+i*2)&1)
	}
	return v
}

// TestEEPROM は、DMA3 で書いた値が読めること、大きさが番地のビット数で決まることを確かめる。
func TestEEPROM(t *testing.T) {
	t.Parallel()

	const value = 0x0123456789ABCDEF
	tests := []struct {
		name     string
		romSize  int
		addr     uint32
		width    int
		block    uint64
		wantSize int
		wantOff  int
	}{
		{"when 6 bits, 512 bytes", testSaveROMSize, 0x0D000000, 6, 0x3F, 512, 0x3F * 8},
		{"when 14 bits, 8KB", testSaveROMSize, 0x0D000000, 14, 0x3FF, 8 << 10, 0x3FF * 8},
		{"when 14 bits, upper 4 bits are ignored", testSaveROMSize, 0x0D000000, 14, 0x3C01, 8 << 10, 8},
		{"when ROM is just 16MB, everywhere", 16 << 20, 0x0D000000, 14, 2, 8 << 10, 16},
		{"when ROM is over 16MB, last 256 bytes", 16<<20 + 4, 0x0DFFFF00, 14, 2, 8 << 10, 16},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newSaveGBA(t, "EEPROM_V122", tt.romSize)
			b := g.bus
			b.eepromPut(tt.addr, tt.block, tt.width, value)
			if got, want := b.read16(tt.addr), uint32(1); got != want {
				t.Errorf("wrong ready bit\nwant:%#x\ngot :%#x", want, got)
			}
			checkDirty(t, g, "after write", true)
			if got := b.eepromGet(tt.addr, tt.block, tt.width); got != value {
				t.Errorf("wrong value\nwant:%#x\ngot :%#x", uint64(value), got)
			}
			want := bytes.Repeat([]byte{erasedByte}, tt.wantSize)
			copy(want[tt.wantOff:], []byte{0x01, 0x23, 0x45, 0x67, 0x89, 0xAB, 0xCD, 0xEF})
			checkSave(t, g.BatteryRAM(), want)
		})
	}
}

// TestEEPROMSize は、一度決まった大きさが変わらないことを確かめる。
func TestEEPROMSize(t *testing.T) {
	t.Parallel()

	const addr = 0x0D000000
	tests := []struct {
		name    string
		prepare func(t *testing.T, g *gba)
		want    int
	}{
		{"when 6 bits then 14 bits, 512 bytes", func(_ *testing.T, g *gba) {
			g.bus.eepromPut(addr, 0, 6, 1)
			g.bus.eepromPut(addr, 0, 14, 1)
		}, 512},
		{"when 512 bytes are loaded then 14 bits, 512 bytes", func(t *testing.T, g *gba) {
			t.Helper()
			if err := g.LoadBatteryRAM(make([]byte, 512)); err != nil {
				t.Fatalf("failed to load: %v", err)
			}
			g.bus.eepromPut(addr, 0, 14, 1)
		}, 512},
		{"when 6 bits then 8KB is loaded, error and 512 bytes", func(t *testing.T, g *gba) {
			t.Helper()
			g.bus.eepromPut(addr, 0, 6, 1)
			if err := g.LoadBatteryRAM(make([]byte, 8<<10)); !errors.Is(err, errSaveSize) {
				t.Errorf("wrong error\nwant:%v\ngot :%v", errSaveSize, err)
			}
		}, 512},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newSaveGBA(t, "EEPROM_V122", testSaveROMSize)
			tt.prepare(t, g)
			if got := len(g.BatteryRAM()); got != tt.want {
				t.Errorf("wrong size\nwant:%d\ngot :%d", tt.want, got)
			}
		})
	}
}

// TestEEPROMReadyAfterWrite は、読んだ値を受け取りきらずに書いても、書き終わったこと（1）が読めるのを確かめる。
func TestEEPROMReadyAfterWrite(t *testing.T) {
	t.Parallel()

	const addr = 0x0D000000
	b := newSaveGBA(t, "EEPROM_V122", testSaveROMSize).bus
	b.eepromPut(addr, 0, 6, 0)
	b.eepromSend(addr, append(append(eepromBits(0b11, 2), eepromBits(0, 6)...), 0))
	b.eepromPut(addr, 1, 6, 0)
	if got, want := b.read16(addr), uint32(1); got != want {
		t.Errorf("wrong ready bit\nwant:%#x\ngot :%#x", want, got)
	}
}

// TestEEPROMIgnore は、頼み方が正しくないとき、EEPROM が変わらないことを確かめる。
func TestEEPROMIgnore(t *testing.T) {
	t.Parallel()

	write := append(append(eepromBits(0b10, 2), eepromBits(0, 14)...), make([]uint32, 65)...)
	tests := []struct {
		name    string
		romSize int
		send    func(b *bus)
	}{
		{"when length is wrong, ignore", testSaveROMSize, func(b *bus) { b.eepromSend(0x0D000000, write[:80]) }},
		{"when first bit is 0, ignore", testSaveROMSize, func(b *bus) { b.eepromSend(0x0D000000, append([]uint32{0}, write[1:]...)) }},
		{"when read bits have the length of write, ignore", testSaveROMSize, func(b *bus) { b.eepromSend(0x0D000000, append([]uint32{1, 1}, write[2:]...)) }},
		{"when CPU writes, ignore", testSaveROMSize, func(b *bus) {
			for _, v := range write {
				b.write16(0x0D000000, v)
			}
		}},
		{"when ROM is over 16MB and address is lower, ignore", 16<<20 + 4, func(b *bus) { b.eepromSend(0x0D000000, write) }},
		{"when sent by DMA2, ignore", testSaveROMSize, func(b *bus) {
			for i, v := range write {
				b.write16(testDMASource+uint32(i)*2, v)
			}
			b.setDMA(2, testDMASource, 0x0D000000, uint32(len(write)), dmaEnable)
			b.advance(1)
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newSaveGBA(t, "EEPROM_V122", tt.romSize)
			tt.send(g.bus)
			checkDirty(t, g, "after wrong request", false)
		})
	}
}

// TestBattery は、.sav の読み書きを確かめる。
func TestBattery(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		id      string
		size    int // 戻す .sav の大きさ
		wantErr error
	}{
		{"when no save, error", "", 32 << 10, errNoBattery},
		{"when SRAM and right size, load", "SRAM_V113", 32 << 10, nil},
		{"when SRAM and wrong size, error", "SRAM_V113", 64 << 10, errSaveSize},
		{"when FLASH and right size, load", "FLASH1M_V103", 128 << 10, nil},
		{"when FLASH and wrong size, error", "FLASH1M_V103", 64 << 10, errSaveSize},
		{"when EEPROM and 512 bytes, load", "EEPROM_V122", 512, nil},
		{"when EEPROM and 8KB, load", "EEPROM_V122", 8 << 10, nil},
		{"when EEPROM and wrong size, error", "EEPROM_V122", 1 << 10, errSaveSize},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newSaveGBA(t, tt.id, testSaveROMSize)
			before := g.BatteryRAM()
			data := bytes.Repeat([]byte{0x5A}, tt.size)
			if err := g.LoadBatteryRAM(data); !errors.Is(err, tt.wantErr) {
				t.Fatalf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
			want := data
			if tt.wantErr != nil {
				want = before
			}
			checkDirty(t, g, "after load", false)
			checkSave(t, g.BatteryRAM(), want)
		})
	}
}

// TestBatteryDirty は、書くと書き換わった印が付き、写すと消えることを確かめる。
func TestBatteryDirty(t *testing.T) {
	t.Parallel()

	g := newSaveGBA(t, "SRAM_V113", testSaveROMSize)
	checkDirty(t, g, "before write", false)
	g.bus.write8(0x0E000000, 0x12)
	checkDirty(t, g, "after write", true)
	if got, want := g.BatteryRAM()[0], byte(0x12); got != want {
		t.Errorf("wrong value\nwant:%#x\ngot :%#x", want, got)
	}
	checkDirty(t, g, "after copy", false)
}
