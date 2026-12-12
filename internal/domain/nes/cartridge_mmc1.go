package nes

import (
	"errors"
	"fmt"
)

// 仕様: docs/spec/nes/cartridge.md の「マッパー1（MMC1）」

const (
	mmc1RegisterBits  = 5                       // レジスタは 5 ビットで、1 ビットずつ 5 回書いて設定する
	mmc1MaxRegister   = 1<<mmc1RegisterBits - 1 // 5 ビットのレジスタの最大値
	mmc1MaxShiftCount = mmc1RegisterBits - 1    // 送りかけのビットの数の最大値（5 回目で レジスタに入って 0 に戻る）
	mmc1ControlReset  = 0x0C                    // 電源を入れた直後の制御レジスタの値。リセットの書き込みでも OR する（PRG のモード 3）
	mmc1BanksPer256KB = 0x40000 / prgBankSize   // PRG バンクのレジスタ（4 ビット）で選べる 16KB のバンクの数。SUROM はこれを 1 組として外側の 256KB を選ぶ
	mmc1PRGModeMask   = 0x0C                    // 制御レジスタの PRG のモード（bit 3〜2）
	mmc1CHR4KB        = 0x10                    // 制御レジスタの CHR のモード（bit 4）。1 なら 4KB を 2 つ別々に切り替える
	mmc1MirroringMask = 0x03                    // 制御レジスタのミラーリング（bit 1〜0）。mmc1Mirroring の添字
	mmc1PRGBankMask   = 0x0F                    // PRG バンクのレジスタのバンク番号（bit 3〜0）
	mmc1PRGRAMDisable = 0x10                    // PRG バンクのレジスタの bit 4。1 なら PRG-RAM を切り離す
	mmc1SUROMOuterBit = 0x10                    // CHR バンク 0 の bit 4。SUROM では PRG-ROM の A18（外側の 256KB）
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

// newMMC1 は電源を入れた直後の MMC1 を作る。PRG-ROM は 32KB〜512KB の 2 のべき乗、CHR は 8KB 以上の 2 のべき乗に限る。
func newMMC1(h inesHeader) (*mmc1, error) {
	prgBanks := int(h.prgROMSize)
	if prgBanks < 2 || prgBanks > 2*mmc1BanksPer256KB || prgBanks&(prgBanks-1) != 0 {
		return nil, fmt.Errorf("failed to create MMC1, prg-rom size must be a power of two from 32KB to 512KB; units: %d", h.prgROMSize)
	}
	chrBanks := chrRAMSize / chrBankSize
	if h.chrROMSize != 0 {
		chrBanks = int(h.chrROMSize) * chrROMUnit / chrBankSize
		if h.chrROMSize&(h.chrROMSize-1) != 0 {
			return nil, fmt.Errorf("failed to create MMC1, chr-rom size must be a power of two; units: %d", h.chrROMSize)
		}
	}
	return &mmc1{prgBanks: prgBanks, chrBanks: chrBanks, control: mmc1ControlReset}, nil
}

// writeRegister はシリアル書き込みを 1 回受け取る。bit 7 が 1 ならリセット、0 なら bit 0 を送る。
// cycle は書き込んだ CPU サイクルの番号（バスが APU の数える CPU サイクルを渡す）。前の書き込みの次のサイクルなら、続けたサイクルの書き込みとして bit 0 を無視する。
// 無視した書き込みも「最後に書いたサイクル」にするので、続けて何回書いても最初の 1 回だけが効く。
func (m *mmc1) writeRegister(addr uint16, data byte, cycle uint64) {
	consecutive := m.hasLastWrite && cycle == m.lastWriteCycle+1
	m.lastWriteCycle = cycle
	m.hasLastWrite = true

	if data&0x80 != 0 {
		// リセットは続けたサイクルでも無視されない
		m.shift = 0
		m.shiftCount = 0
		m.control |= mmc1ControlReset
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
	// 実機は CHR が 4KB のモードでは PPU が読んでいる側の CHR バンクの bit 4 が効くが、ゲームは両方をそろえて使うので CHR バンク 0 だけを見る
	outer := 0
	if m.prgBanks > mmc1BanksPer256KB && m.chrBank0&mmc1SUROMOuterBit != 0 {
		outer = mmc1BanksPer256KB
	}
	bank := int(m.prgBank & mmc1PRGBankMask)
	var lo, hi int
	switch (m.control & mmc1PRGModeMask) >> 2 {
	case 0, 1: // 32KB を切り替え（bit 0 を無視）
		lo = bank &^ 1
		hi = lo + 1
	case 2: // $8000 に先頭を固定
		lo = 0
		hi = bank
	case 3: // $C000 に最後を固定
		lo = bank
		hi = mmc1BanksPer256KB - 1
	}

	var chr0, chr1 int
	if m.control&mmc1CHR4KB != 0 { // 4KB を 2 つ
		chr0 = int(m.chrBank0)
		chr1 = int(m.chrBank1)
	} else { // 8KB を 1 つ（bit 0 を無視）
		chr0 = int(m.chrBank0) &^ 1
		chr1 = chr0 + 1
	}

	// ROM がレジスタで選べる数より小さいときは、使われないアドレスの上位ビットを捨てる（ROM の大きさは 2 のべき乗に限っている）
	return bankLayout{
		prg: [2]int{
			((outer + lo) % m.prgBanks) * prgBankSize,
			((outer + hi) % m.prgBanks) * prgBankSize,
		},
		chr: [2]int{
			(chr0 % m.chrBanks) * chrBankSize,
			(chr1 % m.chrBanks) * chrBankSize,
		},
		mirroring:      mmc1Mirroring[m.control&mmc1MirroringMask],
		prgRAMDisabled: m.prgBank&mmc1PRGRAMDisable != 0,
	}
}

// mmc1Mirroring は制御レジスタの bit 1〜0 のミラーリング（0 = 1画面 A、1 = 1画面 B、2 = 垂直、3 = 水平）。
var mmc1Mirroring = [4]mirroring{mirroringSingleA, mirroringSingleB, mirroringVertical, mirroringHorizontal}

// powerOnCopy は同じ大きさの ROM 向けの、電源を入れた直後の MMC1 を作る。
func (m *mmc1) powerOnCopy() mapper {
	return &mmc1{prgBanks: m.prgBanks, chrBanks: m.chrBanks, control: mmc1ControlReset}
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
		return fmt.Errorf("failed to validate NES state, mmc1 state is missing; key: mapper.mmc1: %w", errMapperState)
	}
	st := s.MMC1
	return errors.Join(
		checkStateRange("mapper.mmc1.shift", int(st.Shift), mmc1MaxRegister),
		checkStateRange("mapper.mmc1.shift_count", st.ShiftCount, mmc1MaxShiftCount),
		checkStateRange("mapper.mmc1.control", int(st.Control), mmc1MaxRegister),
		checkStateRange("mapper.mmc1.chr_bank0", int(st.CHRBank0), mmc1MaxRegister),
		checkStateRange("mapper.mmc1.chr_bank1", int(st.CHRBank1), mmc1MaxRegister),
		checkStateRange("mapper.mmc1.prg_bank", int(st.PRGBank), mmc1MaxRegister),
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
