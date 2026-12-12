package nes

import (
	"errors"
	"fmt"
)

// 仕様: docs/spec/nes/cartridge.md の「マッパー1（MMC1）」

const (
	mmc1RegisterBits = 5    // レジスタは 5 ビットで、1 ビットずつ 5 回書いて設定する
	mmc1PowerOn      = 0x0C // 電源を入れた直後とリセットの書き込みで、制御レジスタに OR する値（PRG のモード 3）
	mmc1OuterBanks   = 16   // 外側の 256KB を選ばないときに切り替えられる 16KB のバンクの数（バンク番号は 4 ビット）
)

// mmc1 はマッパー1（MMC1B）。SUROM（PRG-ROM 512KB）の外側 256KB の切り替えも含む。
type mmc1 struct {
	prgBanks int // PRG-ROM の 16KB のバンクの数
	chrBanks int // CHR の 4KB のバンクの数

	shift      byte // 送りかけのビット（下位から順に入る）
	shiftCount int  // 送ったビットの数（0〜4）
	control    byte // 制御（$8000〜$9FFF）
	chrBank0   byte // CHR バンク 0（$A000〜$BFFF）
	chrBank1   byte // CHR バンク 1（$C000〜$DFFF）
	prgBank    byte // PRG バンク（$E000〜$FFFF）

	// lastWriteCycle は最後にレジスタへ書いた CPU サイクル（hasLastWrite が true のときだけ意味がある）。
	// 続けたサイクルの書き込み（読み書きする命令の書き戻しと本当の書き込み）の 2 回目を無視するのに使う
	lastWriteCycle uint64
	hasLastWrite   bool
}

// mmc1State は MMC1 の状態（ステートの mapper.mmc1）。
type mmc1State struct {
	Shift          byte   `json:"shift"`
	ShiftCount     int    `json:"shift_count"`
	Control        byte   `json:"control"`
	CHRBank0       byte   `json:"chr_bank0"`
	CHRBank1       byte   `json:"chr_bank1"`
	PRGBank        byte   `json:"prg_bank"`
	LastWriteCycle uint64 `json:"last_write_cycle"`
	HasLastWrite   bool   `json:"has_last_write"`
}

// errMMC1State は MMC1 の状態が読み込めないときのエラー。
var errMMC1State = errors.New("invalid MMC1 state")

// newMMC1 は電源を入れた直後の MMC1 を作る。PRG-ROM は 32KB〜512KB の 2 のべき乗、CHR は 8KB 以上の 2 のべき乗に限る。
func newMMC1(h inesHeader) (*mmc1, error) {
	prgBanks := int(h.prgROMSize)
	if prgBanks < 2 || prgBanks > 2*mmc1OuterBanks || prgBanks&(prgBanks-1) != 0 {
		return nil, fmt.Errorf("failed to create MMC1, prg-rom size must be a power of two from 32KB to 512KB; units: %d", h.prgROMSize)
	}
	chrBanks := chrRAMSize / chrBankSize
	if h.chrROMSize != 0 {
		chrBanks = int(h.chrROMSize) * chrROMUnit / chrBankSize
		if h.chrROMSize&(h.chrROMSize-1) != 0 {
			return nil, fmt.Errorf("failed to create MMC1, chr-rom size must be a power of two; units: %d", h.chrROMSize)
		}
	}
	return &mmc1{prgBanks: prgBanks, chrBanks: chrBanks, control: mmc1PowerOn}, nil
}

// writeRegister はシリアル書き込みを 1 回受け取る。bit 7 が 1 ならリセット、0 なら bit 0 を送る。
func (m *mmc1) writeRegister(addr uint16, data byte, cycle uint64) {
	consecutive := m.hasLastWrite && cycle == m.lastWriteCycle+1
	m.lastWriteCycle = cycle
	m.hasLastWrite = true

	if data&0x80 != 0 {
		// リセットは続けたサイクルでも無視されない
		m.shift = 0
		m.shiftCount = 0
		m.control |= mmc1PowerOn
		return
	}
	if consecutive {
		return
	}
	m.shift |= (data & 0x01) << m.shiftCount
	m.shiftCount++
	if m.shiftCount < mmc1RegisterBits {
		return
	}
	// 5 回目の書き込みのアドレスの bit 14〜13 でレジスタを選ぶ
	switch (addr >> 13) & 0x03 {
	case 0:
		m.control = m.shift
	case 1:
		m.chrBank0 = m.shift
	case 2:
		m.chrBank1 = m.shift
	case 3:
		m.prgBank = m.shift
	}
	m.shift = 0
	m.shiftCount = 0
}

// layout はレジスタからバンクの配置を求める。
func (m *mmc1) layout() bankLayout {
	// SUROM（512KB）は CHR バンク 0 の bit 4 で外側の 256KB を選ぶ。固定のバンクにも効く
	outer := 0
	if m.prgBanks > mmc1OuterBanks {
		outer = int(m.chrBank0>>4&0x01) * mmc1OuterBanks
	}
	bank := int(m.prgBank & 0x0F)
	var lo, hi int
	switch (m.control >> 2) & 0x03 {
	case 0, 1: // 32KB を切り替え（bit 0 を無視）
		lo = bank &^ 1
		hi = lo + 1
	case 2: // $8000 に先頭を固定
		lo = 0
		hi = bank
	case 3: // $C000 に最後を固定
		lo = bank
		hi = mmc1OuterBanks - 1
	}

	var chr0, chr1 int
	if m.control&0x10 != 0 { // 4KB を 2 つ
		chr0 = int(m.chrBank0)
		chr1 = int(m.chrBank1)
	} else { // 8KB を 1 つ（bit 0 を無視）
		chr0 = int(m.chrBank0) &^ 1
		chr1 = chr0 + 1
	}

	return bankLayout{
		prg: [2]int{
			((outer + lo) % m.prgBanks) * prgBankSize,
			((outer + hi) % m.prgBanks) * prgBankSize,
		},
		chr: [2]int{
			(chr0 % m.chrBanks) * chrBankSize,
			(chr1 % m.chrBanks) * chrBankSize,
		},
		mirroring:      mmc1Mirroring[m.control&0x03],
		prgRAMDisabled: m.prgBank&0x10 != 0,
	}
}

// mmc1Mirroring は制御レジスタの bit 1〜0 のミラーリング。
var mmc1Mirroring = [4]mirroring{mirroringSingleA, mirroringSingleB, mirroringVertical, mirroringHorizontal}

// powerOnCopy は同じ大きさの ROM 向けの、電源を入れた直後の MMC1 を作る。
func (m *mmc1) powerOnCopy() mapper {
	return &mmc1{prgBanks: m.prgBanks, chrBanks: m.chrBanks, control: mmc1PowerOn}
}

// state は状態を返す。
func (m *mmc1) state() mapperState {
	return mapperState{MMC1: &mmc1State{
		Shift:          m.shift,
		ShiftCount:     m.shiftCount,
		Control:        m.control,
		CHRBank0:       m.chrBank0,
		CHRBank1:       m.chrBank1,
		PRGBank:        m.prgBank,
		LastWriteCycle: m.lastWriteCycle,
		HasLastWrite:   m.hasLastWrite,
	}}
}

// validateState は MMC1 の状態があり、レジスタが 5 ビットに収まっているかを確かめる。
func (m *mmc1) validateState(s mapperState) error {
	if s.MMC1 == nil {
		return fmt.Errorf("failed to validate NES state, mmc1 state is missing; key: mapper.mmc1: %w", errMMC1State)
	}
	const maxRegister = 1<<mmc1RegisterBits - 1
	st := s.MMC1
	return errors.Join(
		checkStateRange("mapper.mmc1.shift", int(st.Shift), maxRegister),
		checkStateRange("mapper.mmc1.shift_count", st.ShiftCount, mmc1RegisterBits-1),
		checkStateRange("mapper.mmc1.control", int(st.Control), maxRegister),
		checkStateRange("mapper.mmc1.chr_bank0", int(st.CHRBank0), maxRegister),
		checkStateRange("mapper.mmc1.chr_bank1", int(st.CHRBank1), maxRegister),
		checkStateRange("mapper.mmc1.prg_bank", int(st.PRGBank), maxRegister),
	)
}

// setState は validateState を通った状態を戻す。
func (m *mmc1) setState(s mapperState) {
	st := s.MMC1
	m.shift = st.Shift
	m.shiftCount = st.ShiftCount
	m.control = st.Control
	m.chrBank0 = st.CHRBank0
	m.chrBank1 = st.CHRBank1
	m.prgBank = st.PRGBank
	m.lastWriteCycle = st.LastWriteCycle
	m.hasLastWrite = st.HasLastWrite
}
