package gba

import (
	"errors"
	"fmt"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

var _ machine.Battery = (*gba)(nil)

// errNoBattery は、セーブの無いカートリッジに .sav を戻そうとしたときのエラー。
var errNoBattery = errors.New("cartridge has no save memory")

// HasBattery は、カートリッジにセーブ（SRAM・Flash・EEPROM）があるかを返す（machine.Battery）。
func (g *gba) HasBattery() bool {
	return g.bus.cart.battery() != nil
}

// BatteryRAM はセーブの中身の写しを返し、書き換わった印を消す（machine.Battery）。セーブが無ければ nil。
func (g *gba) BatteryRAM() []byte {
	m := g.bus.cart.battery()
	if m == nil {
		return nil
	}
	return m.snapshot()
}

// LoadBatteryRAM はセーブの中身を data から戻す（machine.Battery）。大きさが違えば、変えずにエラーを返す。
func (g *gba) LoadBatteryRAM(data []byte) error {
	cart := g.bus.cart
	var err error
	switch m := cart.battery(); {
	case m == nil:
		err = errNoBattery
	case cart.eeprom != nil:
		err = cart.eeprom.restore(data)
	default:
		err = m.restore(data)
	}
	if err != nil {
		return fmt.Errorf("failed to load battery RAM: %w", err)
	}
	return nil
}

// BatteryDirty は最後に BatteryRAM（か LoadBatteryRAM）を呼んでから、セーブが書き換わったかを返す（machine.Battery）。
func (g *gba) BatteryDirty() bool {
	m := g.bus.cart.battery()
	return m != nil && m.dirty
}
