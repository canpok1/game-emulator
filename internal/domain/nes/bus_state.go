package nes

import (
	"errors"
	"fmt"
)

// busState はバスの状態（CPU の RAM・I/O・カートリッジの RAM・CHR-RAM・ネームテーブル・パレット・コントローラの読み出し位置）。
// コントローラのボタンの状態は含めない（フレームの区切りで保存すると、読み込んだ次の RunFrame で入れ直すため）。
type busState struct {
	RAM         hexBytes   `json:"wram"`
	IO          hexBytes   `json:"io"`
	PRGRAM      hexBytes   `json:"exram"`
	CHRRAM      hexBytes   `json:"chr_ram,omitempty"` // CHR-RAM のカートリッジのときだけ
	Nametables  []hexBytes `json:"name_tables"`       // $2000・$2400・$2800・$2C00 の 4 面（属性テーブルを含む 1KB ずつ）
	Palette     hexBytes   `json:"palettes"`          // $3F00〜$3F1F
	StallCycles int        `json:"stall_cycles"`
	PadStrobe   bool       `json:"pad_strobe"`
	PadReads    []int      `json:"pad_read_counts"`    // 1P・2P
	OpenBus     byte       `json:"open_bus,omitempty"` // CPU のデータバスに最後に載った値（nes-go には無い）
	// OAMDMAPending・OAMDMAPage は $4014 に書かれ、次の CPU の読み出しで始まる OAMDMA（nes-go には無い）
	OAMDMAPending bool `json:"oam_dma_pending,omitempty"`
	OAMDMAPage    byte `json:"oam_dma_page,omitempty"`
}

func (b *bus) state() busState {
	s := busState{
		RAM:         hexBytes(append([]byte(nil), b.ram[:]...)),
		IO:          hexBytes(append([]byte(nil), b.io[:]...)),
		PRGRAM:      hexBytes(append([]byte(nil), b.cart.prgRAM[:]...)),
		Palette:     hexBytes(append([]byte(nil), b.palette[:]...)),
		StallCycles: b.stallCycles,
		PadStrobe:   b.padStrobe,
		PadReads:    []int{b.pads[0].readCount, b.pads[1].readCount},
		OpenBus:     b.openBus,

		OAMDMAPending: b.oamDMAPending,
		OAMDMAPage:    b.oamDMAPage,
	}
	if b.cart.chrWritable {
		s.CHRRAM = hexBytes(append([]byte(nil), b.cart.chr...))
	}
	for _, nt := range b.nametables {
		s.Nametables = append(s.Nametables, hexBytes(append([]byte(nil), nt[:]...)))
	}
	return s
}

// validate は領域の大きさと値の範囲を確かめる。chrWritable はカートリッジが CHR-RAM か。
func (s *busState) validate(chrWritable bool) error {
	errs := []error{
		checkStateSize("bus.wram", s.RAM, len(bus{}.ram)),
		checkStateSize("bus.io", s.IO, len(bus{}.io)),
		checkStateSize("bus.exram", s.PRGRAM, prgRAMSize),
		checkStateSize("bus.palettes", s.Palette, len(bus{}.palette)),
		checkStateRange("bus.stall_cycles", s.StallCycles, maxStateCycles),
	}
	switch {
	case chrWritable:
		errs = append(errs, checkStateSize("bus.chr_ram", s.CHRRAM, chrRAMSize))
	case len(s.CHRRAM) != 0:
		errs = append(errs, fmt.Errorf("failed to validate NES state, state has chr_ram but cartridge has CHR-ROM; key: bus.chr_ram, size: %v", len(s.CHRRAM)))
	}
	if len(s.Nametables) != len(bus{}.nametables) {
		errs = append(errs, fmt.Errorf("failed to validate NES state, name table count mismatch; key: bus.name_tables, want: %v, got: %v", len(bus{}.nametables), len(s.Nametables)))
	} else {
		for i, nt := range s.Nametables {
			errs = append(errs, checkStateSize(fmt.Sprintf("bus.name_tables[%v]", i), nt, len(bus{}.nametables[i])))
		}
	}
	if len(s.PadReads) != len(bus{}.pads) {
		errs = append(errs, fmt.Errorf("failed to validate NES state, pad count mismatch; key: bus.pad_read_counts, want: %v, got: %v", len(bus{}.pads), len(s.PadReads)))
	} else {
		for i, c := range s.PadReads {
			errs = append(errs, checkStateRange(fmt.Sprintf("bus.pad_read_counts[%v]", i), c, len(controllerButtons)))
		}
	}
	return errors.Join(errs...)
}

// setState は validate を通った状態を戻す。
func (b *bus) setState(s busState) {
	copy(b.ram[:], s.RAM)
	copy(b.io[:], s.IO)
	copy(b.cart.prgRAM[:], s.PRGRAM)
	// 電池付き RAM が読み込んだ中身に変わったので、.sav に書き戻すように印を付ける
	b.cart.prgRAMDirty = true
	if b.cart.chrWritable {
		copy(b.cart.chr, s.CHRRAM)
	}
	for i, nt := range s.Nametables {
		copy(b.nametables[i][:], nt)
	}
	copy(b.palette[:], s.Palette)
	b.stallCycles = s.StallCycles
	b.padStrobe = s.PadStrobe
	b.openBus = s.OpenBus
	b.oamDMAPending = s.OAMDMAPending
	b.oamDMAPage = s.OAMDMAPage
	b.pads[0].readCount = s.PadReads[0]
	b.pads[1].readCount = s.PadReads[1]
}
