package nes

import "fmt"

// 仕様: docs/spec/nes/cartridge.md の「マッパー0（NROM）」

// nrom はマッパー0（NROM）。バンク切り替えもレジスタも無い。
type nrom struct {
	banks bankLayout
}

// newNROM は NROM を作る。PRG-ROM が 16KB なら $C000〜$FFFF は $8000〜$BFFF のミラー。ミラーリングはヘッダで固定。
func newNROM(h inesHeader) (*nrom, error) {
	if h.prgROMSize != 1 && h.prgROMSize != 2 {
		return nil, fmt.Errorf("failed to create NROM, prg-rom size must be 16KB or 32KB; units: %d", h.prgROMSize)
	}
	upper := 0
	if h.prgROMSize == 2 {
		upper = prgBankSize
	}
	return &nrom{banks: bankLayout{
		prg:       [2]int{0, upper},
		chr:       [2]int{0, chrBankSize},
		mirroring: h.mirroring,
	}}, nil
}

// writeRegister は書き込みを無視する（NROM にレジスタは無い）。
func (m *nrom) writeRegister(_ uint16, _ byte, _ uint64) {}

// layout は固定のバンクの配置を返す。
func (m *nrom) layout() bankLayout {
	return m.banks
}

// powerOnCopy は自身を返す（NROM には変わる状態が無い）。
func (m *nrom) powerOnCopy() mapper {
	return m
}

// state は空の状態を返す（NROM には変わる状態が無い）。
func (m *nrom) state() mapperState {
	return mapperState{}
}

// validateState は、ほかのマッパーの状態が入っていたら断る。
func (m *nrom) validateState(s mapperState) error {
	if s.MMC1 != nil {
		return fmt.Errorf("failed to validate NES state, state is for another mapper; key: mapper.mmc1: %w", errMapperState)
	}
	return nil
}

// setState は何もしない。
func (m *nrom) setState(mapperState) {}
