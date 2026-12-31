package gba

import (
	"bytes"
	"errors"
	"fmt"
)

// 仕様: docs/spec/gba/cartridge.md の「セーブの種類」「SRAM」

const (
	sramSize = 32 << 10
	// erasedByte は、何も書いていない場所の値
	erasedByte = 0xFF
)

// errSaveSize は、戻そうとしたセーブの大きさが、カートリッジのものと違うときのエラー。
var errSaveSize = errors.New("save data size mismatch")

// saveMemory は、電源を切っても残るメモリの中身。
type saveMemory struct {
	data []byte
	// dirty は、最後に写すか戻してから書き換わったか
	dirty bool
}

func newSaveMemory(size int) saveMemory {
	return saveMemory{data: bytes.Repeat([]byte{erasedByte}, size)}
}

// memory は saveChip を満たす。
func (m *saveMemory) memory() *saveMemory {
	return m
}

func (m *saveMemory) set(off uint32, v byte) {
	m.data[off] = v
	m.dirty = true
}

// snapshot は中身の写しを返し、書き換わった印を消す。
func (m *saveMemory) snapshot() []byte {
	m.dirty = false
	return bytes.Clone(m.data)
}

// restore は中身を data にする。大きさが違えば、変えずにエラーを返す。
func (m *saveMemory) restore(data []byte) error {
	if len(data) != len(m.data) {
		return fmt.Errorf("failed to restore save data; got: %d, want: %d: %w", len(data), len(m.data), errSaveSize)
	}
	copy(m.data, data)
	m.dirty = false
	return nil
}

// saveChip は、カートリッジの SRAM の場所（$0E000000 から）につながるもの。
type saveChip interface {
	read(addr uint32) byte
	write(addr uint32, v byte)
	memory() *saveMemory
}

// sram は電池付きの SRAM。FRAM も動きは同じ。
type sram struct {
	saveMemory
}

func (s *sram) read(addr uint32) byte {
	return s.data[addr%sramSize]
}

func (s *sram) write(addr uint32, v byte) {
	s.set(addr%sramSize, v)
}

// saveIDs は、セーブの種類を表す、ROM の中の文字列。後ろに版の番号が続く。
var saveIDs = [...]struct {
	id     string
	attach func(c *cartridge)
}{
	{"SRAM_V", func(c *cartridge) { c.save = &sram{newSaveMemory(sramSize)} }},
	{"SRAM_F_V", func(c *cartridge) { c.save = &sram{newSaveMemory(sramSize)} }},
	{"FLASH_V", func(c *cartridge) { c.save = newFlash(flashBankSize) }},
	{"FLASH512_V", func(c *cartridge) { c.save = newFlash(flashBankSize) }},
	{"FLASH1M_V", func(c *cartridge) { c.save = newFlash(2 * flashBankSize) }},
	{"EEPROM_V", func(c *cartridge) { c.eeprom = newEEPROM() }},
}

// attachSave は、ROM の中の文字列からセーブの種類を決めてつなぐ。文字列は 4 の倍数の場所にあり、最初に見つかったものを使う。無ければセーブは無い。
func (c *cartridge) attachSave() {
	for off := headerSize; off < len(c.rom); off += romAlign {
		if b := c.rom[off]; b != 'S' && b != 'F' && b != 'E' { // saveIDs の先頭の文字。ほとんどの場所を、文字列を比べずに飛ばす
			continue
		}
		for _, s := range saveIDs {
			if bytes.HasPrefix(c.rom[off:], []byte(s.id)) {
				s.attach(c)
				return
			}
		}
	}
}

// battery は、電源を切っても残るメモリを返す。無ければ nil。
func (c *cartridge) battery() *saveMemory {
	switch {
	case c.eeprom != nil:
		return &c.eeprom.saveMemory
	case c.save != nil:
		return c.save.memory()
	default:
		return nil
	}
}
