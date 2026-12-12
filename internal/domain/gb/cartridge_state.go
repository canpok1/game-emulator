package gb

import (
	"errors"
	"fmt"
)

// errCartridgeState はカートリッジの状態が、差しているカートリッジの MBC のものでないときのエラー。
var errCartridgeState = errors.New("invalid cartridge state")

// cartridgeState はカートリッジの状態（docs/development/state-format.md の「GB」の cartridge）。
// 外部 RAM は MBC によらず ram・ram_enabled に、MBC のレジスタは MBC ごとのキーを 1 つだけ持つ（MBC の無いカートリッジは持たない）。
type cartridgeState struct {
	RAM        hexBytes   `json:"ram"`
	RAMEnabled bool       `json:"ram_enabled"`
	MBC1       *mbc1State `json:"mbc1,omitempty"`
	MBC3       *mbc3State `json:"mbc3,omitempty"`
	MBC5       *mbc5State `json:"mbc5,omitempty"`
}

// mbc1State は MBC1 のレジスタ。
type mbc1State struct {
	Bank1 byte `json:"bank1"`
	Bank2 byte `json:"bank2"`
	Mode  byte `json:"mode"`
}

// mbc3State は MBC3 のレジスタと時計。
type mbc3State struct {
	ROMBank int       `json:"rom_bank"`
	Select  byte      `json:"select"`
	Clock   *rtcState `json:"clock,omitempty"`
}

// rtcState は MBC3 の時計。
type rtcState struct {
	Registers  hexBytes `json:"registers"`
	Latched    hexBytes `json:"latched"`
	Sub        int      `json:"sub"`
	LatchArmed bool     `json:"latch_armed"`
}

// mbc5State は MBC5 のレジスタ。
type mbc5State struct {
	ROMBank int `json:"rom_bank"`
	RAMBank int `json:"ram_bank"`
}

// mbc5ROMBankMax は MBC5 の ROM のバンク番号（9 ビット）の最大。
const mbc5ROMBankMax = 0x1FF

// cartState は外部 RAM の状態を cartridgeState に入れて返す。
func (r *extRAM) cartState() cartridgeState {
	return cartridgeState{RAM: hexBytes(r.data), RAMEnabled: r.enabled}
}

// validateRAM は s の外部 RAM の大きさを確かめ、key の MBC 以外のキーがあれば断る。
// key の MBC のキーが null なら形式の誤りとして断る（key が空なら MBC のキーはどれも持たない）。
func (r *extRAM) validateRAM(s cartridgeState, key string) error {
	mbcs := []struct {
		key string
		has bool
	}{{"mbc1", s.MBC1 != nil}, {"mbc3", s.MBC3 != nil}, {"mbc5", s.MBC5 != nil}}
	errs := []error{checkStateSize("cartridge.ram", len(s.RAM), len(r.data))}
	for _, m := range mbcs {
		switch {
		case m.has && m.key != key:
			errs = append(errs, fmt.Errorf("failed to validate GB state, state is for another cartridge; key: cartridge.%v: %w", m.key, errCartridgeState))
		case !m.has && m.key == key:
			// 電源を入れた直後の値を初期値にするので、無いのは JSON で null と書いたときだけ
			errs = append(errs, fmt.Errorf("failed to validate GB state, MBC registers are null; key: cartridge.%v: %w", m.key, errStateFormat))
		}
	}
	return errors.Join(errs...)
}

// setRAM は外部 RAM を戻す。電池付き RAM が読み込んだ中身に変わったので、.sav に書き戻すように印を付ける。
func (r *extRAM) setRAM(s cartridgeState) {
	copy(r.data, s.RAM)
	r.enabled = s.RAMEnabled
	r.dirty = r.battery
}

// copyRAM は電源を入れた直後の（中身が 0 の）同じ大きさの外部 RAM を返す。
func (r *extRAM) copyRAM() *extRAM {
	return &extRAM{data: make([]byte, len(r.data)), battery: r.battery}
}

// powerOnCopy は自分を返す。MBC の無いカートリッジは状態を持たないので、写す必要が無い。
func (c *romOnly) powerOnCopy() cartridge { return c }

func (*romOnly) state() cartridgeState { return cartridgeState{RAM: hexBytes{}} }

func (*romOnly) validateState(s cartridgeState) error {
	return (&extRAM{}).validateRAM(s, "")
}

func (*romOnly) setState(cartridgeState) {}

func (c *mbc1) powerOnCopy() cartridge { return newMBC1(c.rom, c.ram.copyRAM()) }

func (c *mbc1) state() cartridgeState {
	s := c.ram.cartState()
	s.MBC1 = &mbc1State{Bank1: c.bank1, Bank2: c.bank2, Mode: c.mode}
	return s
}

func (c *mbc1) validateState(s cartridgeState) error {
	errs := []error{c.ram.validateRAM(s, "mbc1")}
	if m := s.MBC1; m != nil {
		errs = append(errs,
			checkStateRange("cartridge.mbc1.bank1", int(m.Bank1), mbc1Bank1Mask),
			checkStateRange("cartridge.mbc1.bank2", int(m.Bank2), mbc1Bank2Mask),
			checkStateRange("cartridge.mbc1.mode", int(m.Mode), 1),
		)
	}
	return errors.Join(errs...)
}

func (c *mbc1) setState(s cartridgeState) {
	c.ram.setRAM(s)
	if m := s.MBC1; m != nil {
		c.bank1, c.bank2, c.mode = m.Bank1, m.Bank2, m.Mode
	}
}

func (c *mbc3) powerOnCopy() cartridge {
	return newMBC3(c.rom, c.ram.copyRAM(), c.clock != nil, c.hasBattery, c.now)
}

func (c *mbc3) state() cartridgeState {
	s := c.ram.cartState()
	m := &mbc3State{ROMBank: c.romBank, Select: c.sel}
	if c.clock != nil {
		m.Clock = &rtcState{
			Registers: hexBytes(c.clock.regs[:]), Latched: hexBytes(c.clock.latched[:]),
			Sub: c.clock.sub, LatchArmed: c.clock.latchArmed,
		}
	}
	s.MBC3 = m
	return s
}

func (c *mbc3) validateState(s cartridgeState) error {
	errs := []error{c.ram.validateRAM(s, "mbc3")}
	m := s.MBC3
	if m == nil {
		return errors.Join(errs...)
	}
	if m.ROMBank == 0 {
		// 0 を書くと 1 になるので、0 のままにはならない
		errs = append(errs, errors.New("failed to validate GB state, value is out of range; key: cartridge.mbc3.rom_bank, value: 0, min: 1"))
	}
	errs = append(errs, checkStateRange("cartridge.mbc3.rom_bank", m.ROMBank, mbc3ROMBankMask))
	switch {
	case m.Clock != nil && c.clock == nil:
		errs = append(errs, fmt.Errorf("failed to validate GB state, cartridge has no clock; key: cartridge.mbc3.clock: %w", errCartridgeState))
	case m.Clock == nil && c.clock != nil:
		errs = append(errs, fmt.Errorf("failed to validate GB state, clock is null; key: cartridge.mbc3.clock: %w", errStateFormat))
	case m.Clock != nil:
		errs = append(errs,
			checkStateSize("cartridge.mbc3.clock.registers", len(m.Clock.Registers), rtcRegisters),
			checkStateSize("cartridge.mbc3.clock.latched", len(m.Clock.Latched), rtcRegisters),
			checkStateRange("cartridge.mbc3.clock.sub", m.Clock.Sub, rtcCyclesPerSecond-1),
		)
	}
	return errors.Join(errs...)
}

// setState は MBC3 を戻す。時計は保存したときの値のまま戻し、そのあいだに過ぎた時間は進めない（.sav から戻すときと違う）。
func (c *mbc3) setState(s cartridgeState) {
	c.ram.setRAM(s)
	m := s.MBC3
	if m == nil {
		return
	}
	c.romBank, c.sel = m.ROMBank, m.Select
	if c.clock != nil && m.Clock != nil {
		for i := range rtcRegisters {
			c.clock.regs[i] = m.Clock.Registers[i] & rtcMasks[i]
			c.clock.latched[i] = m.Clock.Latched[i] & rtcMasks[i]
		}
		c.clock.sub, c.clock.latchArmed = m.Clock.Sub, m.Clock.LatchArmed
	}
	// MBC3 は外部 RAM の battery を使わない（hasBattery でまとめて持つ）ので、RAM と時計の両方をここで .sav に書き戻す印にする
	c.clockDirty = c.hasBattery
}

func (c *mbc5) powerOnCopy() cartridge { return newMBC5(c.rom, c.ram.copyRAM(), c.rumble) }

func (c *mbc5) state() cartridgeState {
	s := c.ram.cartState()
	s.MBC5 = &mbc5State{ROMBank: c.romBank, RAMBank: c.ramBank}
	return s
}

func (c *mbc5) validateState(s cartridgeState) error {
	errs := []error{c.ram.validateRAM(s, "mbc5")}
	if m := s.MBC5; m != nil {
		errs = append(errs,
			checkStateRange("cartridge.mbc5.rom_bank", m.ROMBank, mbc5ROMBankMax),
			checkStateRange("cartridge.mbc5.ram_bank", m.RAMBank, mbc5RAMBankMask),
		)
	}
	return errors.Join(errs...)
}

func (c *mbc5) setState(s cartridgeState) {
	c.ram.setRAM(s)
	if m := s.MBC5; m != nil {
		c.romBank, c.ramBank = m.ROMBank, m.RAMBank
	}
}
