package nes

import "fmt"

// 仕様: docs/spec/nes/cartridge.md の「マッパー0（NROM）」

// nrom はマッパー0（NROM）。バンク切り替えもレジスタも無い。
type nrom struct {
	banks bankLayout
}

// validateNROM は PRG-ROM が 16KB か 32KB かを確かめる。
func validateNROM(h inesHeader) error {
	if h.prgROMSize != 1 && h.prgROMSize != 2 {
		return fmt.Errorf("failed to validate NROM, prg-rom size must be 16KB or 32KB; units: %d", h.prgROMSize)
	}
	return nil
}

// newNROM は NROM を作る。16KB なら $C000〜$FFFF は $8000〜$BFFF のミラー。ミラーリングはヘッダで固定。
func newNROM(h inesHeader) *nrom {
	upper := 0
	if h.prgROMSize == 2 {
		upper = prgBankSize
	}
	return &nrom{banks: bankLayout{
		prg:       [2]int{0, upper},
		chr:       [2]int{0, chrBankSize},
		mirroring: h.mirroring,
	}}
}

// writeRegister は何もしない（NROM にレジスタは無い）。
func (m *nrom) writeRegister(uint16, byte) {}

// layout は固定のバンクの配置を返す。
func (m *nrom) layout() bankLayout {
	return m.banks
}
