package gba

import "fmt"

// 仕様: docs/spec/gba/cartridge.md

const (
	// headerSize は ROM のヘッダの大きさ
	headerSize = 0xC0
	// romWindow は、1 つのウェイトステートの場所の大きさ（ROM の最大の大きさ）
	romWindow = 32 << 20
	romAlign  = 4
)

// cartridge はカートリッジ。
type cartridge struct {
	// rom は ROM の中身（4 の倍数の長さ）
	rom []byte
	// save は SRAM の場所につながるもの（SRAM・Flash）。無ければ nil
	save saveChip
	// eeprom は EEPROM。無ければ nil
	eeprom *eeprom
}

func newCartridge(rom []byte) (*cartridge, error) {
	if len(rom) < headerSize {
		return nil, fmt.Errorf("failed to read GBA ROM, too short; size: %d, required: %d", len(rom), headerSize)
	}
	if len(rom) > romWindow {
		return nil, fmt.Errorf("failed to read GBA ROM, too large; size: %d, limit: %d", len(rom), romWindow)
	}
	// 32 ビットで読んでも終わりを越えないように、長さを 4 の倍数にそろえた写しを持つ
	aligned := make([]byte, (len(rom)+romAlign-1)/romAlign*romAlign)
	copy(aligned, rom)
	c := &cartridge{rom: aligned}
	c.attachSave()
	return c, nil
}

// readSRAM は、カートリッジの SRAM の場所を読む。何もつながっていなければ $FF。
func (c *cartridge) readSRAM(addr uint32) byte {
	if c.save == nil {
		return erasedByte
	}
	return c.save.read(addr)
}

// writeSRAM は、カートリッジの SRAM の場所に書く。
func (c *cartridge) writeSRAM(addr uint32, v byte) {
	if c.save != nil {
		c.save.write(addr, v)
	}
}
