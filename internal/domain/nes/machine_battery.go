package nes

import (
	"errors"
	"fmt"
)

// errBatterySize は戻そうとした電池付き RAM の大きさが、カートリッジの PRG-RAM と違うときのエラー。
var errBatterySize = errors.New("battery RAM size mismatch")

// HasBattery は ROM のヘッダ（フラグ 6 の bit 1）が、$6000〜$7FFF の PRG-RAM を電池で保つと言っているかを返す（machine.Battery）。
func (n *nes) HasBattery() bool {
	return n.bus.cart.header.hasBattery
}

// BatteryRAM は PRG-RAM（$6000〜$7FFF、8KB）の写しを返し、書き換わった印を消す（machine.Battery）。
func (n *nes) BatteryRAM() []byte {
	n.bus.cart.prgRAMDirty = false
	return append([]byte(nil), n.bus.cart.prgRAM[:]...)
}

// LoadBatteryRAM は PRG-RAM の中身を data にする（machine.Battery）。大きさが 8KB でなければ、変えずにエラーを返す。
func (n *nes) LoadBatteryRAM(data []byte) error {
	if len(data) != prgRAMSize {
		return fmt.Errorf("failed to load battery RAM; size: %v, want: %v: %w", len(data), prgRAMSize, errBatterySize)
	}
	copy(n.bus.cart.prgRAM[:], data)
	n.bus.cart.prgRAMDirty = false
	return nil
}

// BatteryDirty は最後に BatteryRAM（か LoadBatteryRAM）を呼んでから、PRG-RAM に書いたかを返す（machine.Battery）。
func (n *nes) BatteryDirty() bool {
	return n.bus.cart.prgRAMDirty
}
