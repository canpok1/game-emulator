package gb

import (
	"fmt"
	"time"
)

// 仕様: docs/spec/gb/cartridge.md の「MBC3」「時計のレジスタ」

const (
	// mbc3ROMBankMask は ROM のバンク番号（7 ビット）。
	mbc3ROMBankMask = 0x7F
	// mbc3ClockSelect は、$4000〜$5FFF に書く値のうち時計のレジスタを選ぶ最初の値。これより小さい値（$00〜$07）は RAM のバンクを選ぶ。
	mbc3ClockSelect = rtcSeconds
	// mbc3RAMBankMask は MBC3 の RAM のバンク（4 バンク）。$04〜$07 は MBC30 用で、RAM の大きさで折り返す。
	mbc3RAMBankMask = 0x07
)

// mbc3 は MBC3 のカートリッジ。ROM は最大 2MB、RAM は最大 32KB、時計付きのものがある。MBC30 は見分けない。
type mbc3 struct {
	rom     []byte
	romMask int // ROM のバンク数 − 1
	ram     *extRAM
	clock   *rtc // 時計。無ければ nil
	romBank int  // 0 は 1 として扱う
	// sel は $4000〜$5FFF に書いた値（$00〜$07 なら RAM のバンク、$08〜$0C なら時計のレジスタ）
	sel byte
	// hasBattery が true なら、外部 RAM と時計を電池で保つ（.sav に書く）。外部 RAM の battery は使わず、MBC3 が RAM と時計をまとめて持つ
	hasBattery bool
	now        func() time.Time
	// clockDirty は、時計を .sav に書く必要があるか。時計のレジスタに書いたときと、.sav から一度も戻していないとき
	// （.sav がまだ無いので、時計を一度は書いておく）に true
	clockDirty bool
}

// newMBC3 は rom と外部 RAM を差した MBC3 を作る。hasClock なら時計を持つ。now は .sav から戻すときの時刻（nil なら進めない）。
func newMBC3(rom []byte, ram *extRAM, hasClock, hasBattery bool, now func() time.Time) *mbc3 {
	c := &mbc3{rom: rom, romMask: len(rom)/romBankSize - 1, ram: ram, romBank: 1, hasBattery: hasBattery, now: now}
	if hasClock {
		c.clock = &rtc{}
		c.clockDirty = true
	}
	return c
}

// read は ROM か、外部 RAM か時計のレジスタを読む。
func (c *mbc3) read(addr uint16) byte {
	switch {
	case addr < romBankSize:
		return c.rom[addr]
	case addr < romOnlySize:
		return c.rom[(c.romBank&c.romMask)*romBankSize+int(addr-romBankSize)]
	case c.sel < mbc3ClockSelect:
		return c.ram.read(int(c.sel&mbc3RAMBankMask), addr)
	case c.clockSelected():
		return c.clock.read(int(c.sel))
	default:
		return openBus
	}
}

// write は $0000〜$7FFF ならレジスタに、$A000〜$BFFF なら外部 RAM か時計のレジスタに書く。
func (c *mbc3) write(addr uint16, data byte) {
	switch {
	case addr < 0x2000:
		c.ram.setEnable(data)
	case addr < 0x4000:
		c.romBank = int(data & mbc3ROMBankMask)
		if c.romBank == 0 {
			c.romBank = 1
		}
	case addr < 0x6000:
		c.sel = data
	case addr < romOnlySize:
		if c.clock != nil {
			c.clock.latch(data)
		}
	case c.sel < mbc3ClockSelect:
		c.ram.write(int(c.sel&mbc3RAMBankMask), addr, data)
	case c.clockSelected():
		c.clock.write(int(c.sel), data)
		c.clockDirty = true
	}
}

// clockSelected は、時計のレジスタを選んでいて、使える（$0A を書いた）ときに true を返す。
func (c *mbc3) clockSelected() bool {
	return c.clock != nil && c.ram.enabled && c.sel >= rtcSeconds && c.sel <= rtcDayHigh
}

// advance は時計を cycles M サイクル進める。
func (c *mbc3) advance(cycles int) {
	if c.clock != nil {
		c.clock.tick(cycles)
	}
}

// battery は電池で保たれるもの（外部 RAM と時計）を返す。電池が無いか、外部 RAM も時計も無ければ nil。
func (c *mbc3) battery() batteryStore {
	if !c.hasBattery || (c.clock == nil && len(c.ram.data) == 0) {
		return nil
	}
	return c
}

// snapshot は .sav の中身（外部 RAM、時計があれば後ろに時計とそのときの時刻）を返す（batteryStore）。
func (c *mbc3) snapshot() []byte {
	data := c.ram.snapshot()
	c.clockDirty = false
	if c.clock == nil {
		return data
	}
	return append(data, c.clock.save(c.nowOrZero())...)
}

// restore は .sav の中身を戻す（batteryStore）。時計があれば、保存した時刻からいまのあいだを進める。
// 時計の部分の無い .sav（外部 RAM だけ）も受け付け、そのときは時計を変えない。
func (c *mbc3) restore(data []byte) error {
	n := len(c.ram.data)
	switch {
	case c.clock != nil && (len(data) == n+rtcSaveSize || len(data) == n+rtcSaveSizeShort):
		if err := c.ram.restore(data[:n]); err != nil {
			return fmt.Errorf("failed to restore MBC3 RAM: %w", err)
		}
		c.clock.load(data[n:], c.nowOrZero())
	case len(data) == n:
		if err := c.ram.restore(data); err != nil {
			return fmt.Errorf("failed to restore MBC3 RAM: %w", err)
		}
	default:
		return fmt.Errorf("failed to restore MBC3 battery, size mismatch; got: %d, ram: %d, has clock: %v: %w", len(data), n, c.clock != nil, errBatterySize)
	}
	c.clockDirty = false
	return nil
}

// changed は、外部 RAM か時計のレジスタが書き換わったかを返す（batteryStore）。時計が進んだだけでは書き換わったとしない
// （.sav に保存した時刻から実際に過ぎた時間だけ進めるので、毎秒書く必要が無い）。
func (c *mbc3) changed() bool {
	return c.ram.changed() || c.clockDirty
}

// nowOrZero は now があればいまの時刻を、無ければ zero を返す。
func (c *mbc3) nowOrZero() time.Time {
	if c.now == nil {
		return time.Time{}
	}
	return c.now()
}
