package gb

import (
	hexenc "encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
)

// ステート（状態の保存と読み込み）。形式は docs/development/state-format.md の「GB」に書く。
//
//   - JSON で、部品の種類（cpu・bus・ppu・apu・cartridge）をキーにして部品ごとの状態を置く。キーは英語の snake_case
//   - 読み込むときは、電源を入れた直後の値を初期値にして、JSON にあるキーだけ上書きする。知らないキーは無視する
//   - 形式の版（stateVersion）は、キーの意味が変わって古い JSON を正しく読めなくなるときだけ上げる
//   - 外側の version・system・rom_sha256 はエミュレータの機能がこの JSON を包んで付けるので、ここには含めない

// stateVersion は GB の状態の形式の版。
const stateVersion = 1

var (
	// errStateFormat は状態の JSON が壊れているか、値が範囲外のときのエラー。
	errStateFormat = errors.New("broken GB state")
	// errStateVersion は状態の形式の版が、このプログラムの知らない版のときのエラー。
	errStateVersion = errors.New("unsupported GB state version")
)

// gbState は GB 全体の状態。
type gbState struct {
	Version   int            `json:"version"`
	CPU       cpuState       `json:"cpu"`
	Bus       busState       `json:"bus"`
	PPU       ppuState       `json:"ppu"`
	APU       apuState       `json:"apu"`
	Cartridge cartridgeState `json:"cartridge"`
}

// cpuState は CPU のレジスタと、割り込み・HALT・STOP の状態。
type cpuState struct {
	Registers cpuRegisters `json:"registers"`
	IME       bool         `json:"ime"`
	EIDelay   int          `json:"ei_delay"`
	Halted    bool         `json:"halted"`
	HaltBug   bool         `json:"halt_bug"`
	Stopped   bool         `json:"stopped"`
	Locked    bool         `json:"locked"`
}

// cpuRegisters は CPU のレジスタ。
type cpuRegisters struct {
	A  byte   `json:"a"`
	F  byte   `json:"f"`
	B  byte   `json:"b"`
	C  byte   `json:"c"`
	D  byte   `json:"d"`
	E  byte   `json:"e"`
	H  byte   `json:"h"`
	L  byte   `json:"l"`
	SP uint16 `json:"sp"`
	PC uint16 `json:"pc"`
}

// cpuFlagBits は F のうち使うビット（下位 4 ビットはいつも 0）。
const cpuFlagBits = 0xF0

// eiDelayMax は cpu.eiDelay の最大（EI が入れる値）。
const eiDelayMax = 2

func (c *cpu) state() cpuState {
	return cpuState{
		Registers: cpuRegisters{A: c.a, F: c.f, B: c.b, C: c.c, D: c.d, E: c.e, H: c.h, L: c.l, SP: c.sp, PC: c.pc},
		IME:       c.ime,
		EIDelay:   c.eiDelay,
		Halted:    c.halted,
		HaltBug:   c.haltBug,
		Stopped:   c.stopped,
		Locked:    c.locked,
	}
}

func (c *cpu) setState(s cpuState) {
	r := s.Registers
	c.a, c.f, c.b, c.c, c.d, c.e, c.h, c.l, c.sp, c.pc = r.A, r.F&cpuFlagBits, r.B, r.C, r.D, r.E, r.H, r.L, r.SP, r.PC
	c.ime = s.IME
	c.eiDelay = s.EIDelay
	c.halted = s.Halted
	c.haltBug = s.HaltBug
	c.stopped = s.Stopped
	c.locked = s.Locked
}

// busState はバスが持つ RAM と I/O の部品（割り込み・タイマー・ジョイパッド・シリアル・OAM DMA）の状態。
type busState struct {
	WRAM            hexBytes    `json:"wram"`
	HRAM            hexBytes    `json:"hram"`
	InterruptFlag   byte        `json:"interrupt_flag"`
	InterruptEnable byte        `json:"interrupt_enable"`
	Stopped         bool        `json:"stopped"`
	JoypadSelect    byte        `json:"joypad_select"`
	Timer           timerState  `json:"timer"`
	Serial          serialState `json:"serial"`
	DMA             dmaState    `json:"dma"`
	// GBC で増えるレジスタ（白黒の GB ではすべて 0）
	WRAMBank     byte      `json:"wram_bank"`
	RP           byte      `json:"rp"`
	OPRI         byte      `json:"opri"`
	Undocumented hexBytes  `json:"undocumented"` // $FF72〜$FF75
	VDMA         vdmaState `json:"vdma"`
	// GBC の倍速モード
	DoubleSpeed     bool `json:"double_speed"`
	SpeedPrepare    bool `json:"speed_prepare"`
	SpeedSwitchWait int  `json:"speed_switch_wait"` // 速さを切り替えたあと CPU が止まっている残りの M サイクル数
	OddCycle        bool `json:"odd_cycle"`         // 倍速モードで、ふつうの速さの 1 M サイクルの前半か
}

// vdmaState は GBC の VRAM への DMA。
type vdmaState struct {
	Src        uint16 `json:"src"`
	Dst        uint16 `json:"dst"`
	Blocks     int    `json:"blocks"`
	HBlank     bool   `json:"hblank"`
	Running    bool   `json:"running"`
	HBlankEdge bool   `json:"hblank_edge"`
	Missed     bool   `json:"missed"`
}

// timerState はタイマー。
type timerState struct {
	Counter    uint16 `json:"counter"`
	TIMA       byte   `json:"tima"`
	TMA        byte   `json:"tma"`
	TAC        byte   `json:"tac"`
	Overflowed bool   `json:"overflowed"`
	Reloading  bool   `json:"reloading"`
}

// serialState はシリアル転送。
type serialState struct {
	SB        byte `json:"sb"`
	SC        byte `json:"sc"`
	ClockHigh bool `json:"clock_high"`
	Count     int  `json:"count"`
}

// dmaState は OAM DMA。
type dmaState struct {
	Register   byte   `json:"register"`
	Starting   int    `json:"starting"`
	PendingSrc uint16 `json:"pending_src"`
	Active     bool   `json:"active"`
	Src        uint16 `json:"src"`
	Index      int    `json:"index"`
}

// dmaStartingMax は dma.starting の最大（$FF46 に書いたときに入れる値）。
const dmaStartingMax = 1

func (b *bus) state() busState {
	return busState{
		WRAM:            hexBytes(b.wram[:wramSize(b.model)]),
		HRAM:            hexBytes(b.hram[:]),
		InterruptFlag:   b.intr.flag,
		InterruptEnable: b.intr.enable,
		Stopped:         b.stopped,
		JoypadSelect:    b.joypad.sel,
		Timer: timerState{
			Counter: b.timer.counter, TIMA: b.timer.tima, TMA: b.timer.tma, TAC: b.timer.tac,
			Overflowed: b.timer.overflowed, Reloading: b.timer.reloading,
		},
		Serial: serialState{SB: b.serial.sb, SC: b.serial.sc, ClockHigh: b.serial.clockHigh, Count: b.serial.count},
		DMA: dmaState{
			Register: b.dma.reg, Starting: b.dma.starting, PendingSrc: b.dma.pendingSrc,
			Active: b.dma.active, Src: b.dma.src, Index: b.dma.index,
		},
		WRAMBank: b.cgb.wbk, RP: b.cgb.rp, OPRI: b.cgb.opri, Undocumented: hexBytes(b.cgb.undocumented[:]),
		DoubleSpeed: b.cgb.doubleSpeed, SpeedPrepare: b.cgb.prepare, SpeedSwitchWait: b.cgb.switchWait, OddCycle: b.cgb.oddCycle,
		VDMA: vdmaState{
			Src: b.vdma.src, Dst: b.vdma.dst, Blocks: b.vdma.blocks, HBlank: b.vdma.hblank, Running: b.vdma.running,
			HBlankEdge: b.vdma.hblankEdge, Missed: b.vdma.missed,
		},
	}
}

// wramBankMax は m の WBK の最大値。白黒の GB には WBK が無いので 0。
func wramBankMax(m model) int {
	if m == modelCGB {
		return wbkMask
	}
	return 0
}

// cgbFlagMax は、m で GBC だけのフラグ（VRAM への DMA の running・hblank、倍速モード）が真でよいか（1）。白黒の GB には無いので 0（偽だけ）。
func cgbFlagMax(m model) int {
	if m == modelCGB {
		return 1
	}
	return 0
}

// speedSwitchMax は、m で速さを切り替えたあと CPU が止まる M サイクル数の最大。白黒の GB には倍速モードが無いので 0。
func speedSwitchMax(m model) int {
	if m == modelCGB {
		return speedSwitchMCycles
	}
	return 0
}

// checkVDMABlocks は、VRAM への DMA が進んでいる（running か hblank）のに残りが 0 でないかを確かめる。
func checkVDMABlocks(v vdmaState) error {
	if (v.Running || v.HBlank) && v.Blocks == 0 {
		return fmt.Errorf("failed to validate GB state, VRAM DMA is running with no blocks; key: bus.vdma.blocks")
	}
	return nil
}

// boolInt は b を 0 か 1 にする（範囲の検査に使う）。
func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// wramSize は m の WRAM の大きさ。
func wramSize(m model) int {
	if m == modelCGB {
		return wramSizeCGB
	}
	return wramSizeDMG
}

func (s *busState) validate(m model) error {
	return errors.Join(
		checkStateSize("bus.wram", len(s.WRAM), wramSize(m)),
		checkStateRange("bus.wram_bank", int(s.WRAMBank), wramBankMax(m)),
		checkStateSize("bus.undocumented", len(s.Undocumented), len(cgbRegs{}.undocumented)),
		checkStateRange("bus.vdma.blocks", s.VDMA.Blocks, vdmaLenMask+1),
		checkVDMABlocks(s.VDMA),
		checkStateRange("bus.double_speed", boolInt(s.DoubleSpeed), cgbFlagMax(m)),
		checkStateRange("bus.speed_switch_wait", s.SpeedSwitchWait, speedSwitchMax(m)),
		checkStateRange("bus.vdma.running", boolInt(s.VDMA.Running), cgbFlagMax(m)),
		checkStateRange("bus.vdma.hblank", boolInt(s.VDMA.HBlank), cgbFlagMax(m)),
		checkStateSize("bus.hram", len(s.HRAM), ieAddr-hramStart),
		checkStateRange("bus.timer.counter", int(s.Timer.Counter), systemCounterMask),
		checkStateRange("bus.serial.count", s.Serial.Count, serialBits-1),
		checkStateRange("bus.dma.starting", s.DMA.Starting, dmaStartingMax),
		checkStateRange("bus.dma.index", s.DMA.Index, dmaLength), // 転送を終えると dmaLength のまま
	)
}

func (b *bus) setState(s busState) {
	copy(b.wram[:], s.WRAM)
	copy(b.hram[:], s.HRAM)
	b.intr.flag = s.InterruptFlag & intMask
	b.intr.enable = s.InterruptEnable
	b.stopped = s.Stopped
	b.joypad.sel = s.JoypadSelect & joypSelectMask
	t := s.Timer
	b.timer.counter, b.timer.tima, b.timer.tma, b.timer.tac = t.Counter, t.TIMA, t.TMA, t.TAC&^tacUnused
	b.timer.overflowed, b.timer.reloading = t.Overflowed, t.Reloading
	b.serial.sb, b.serial.sc, b.serial.clockHigh, b.serial.count = s.Serial.SB, s.Serial.SC&^b.serial.unused(), s.Serial.ClockHigh, s.Serial.Count
	d := s.DMA
	b.dma.reg, b.dma.starting, b.dma.pendingSrc, b.dma.active, b.dma.src, b.dma.index = d.Register, d.Starting, d.PendingSrc, d.Active, d.Src, d.Index
	// RP・OPRI・$FF75 は、レジスタに書いたときと同じく書けるビットだけを残す（範囲の検査はしない）
	b.cgb.wbk, b.cgb.rp, b.cgb.opri = s.WRAMBank, s.RP&rpWritable, s.OPRI&opriMask
	copy(b.cgb.undocumented[:], s.Undocumented)
	b.cgb.undocumented[ff75Addr-ff72Addr] &= ff75Mask
	b.cgb.doubleSpeed, b.cgb.prepare, b.cgb.switchWait, b.cgb.oddCycle = s.DoubleSpeed, s.SpeedPrepare, s.SpeedSwitchWait, s.OddCycle
	b.timer.doubleSpeed = s.DoubleSpeed
	v := s.VDMA
	b.vdma = vdma{src: v.Src, dst: v.Dst, blocks: v.Blocks, hblank: v.HBlank, running: v.Running, hblankEdge: v.HBlankEdge, missed: v.Missed}
}

func (g *gb) state() gbState {
	return gbState{
		Version:   stateVersion,
		CPU:       g.cpu.state(),
		Bus:       g.bus.state(),
		PPU:       g.bus.ppu.state(),
		APU:       g.bus.apu.state(),
		Cartridge: g.bus.cart.state(),
	}
}

// SaveState はいまの状態を JSON にする。RunFrame の合間に呼ぶ。
// RunFrame はフレームを描き終えたところで返るので、読み込んだあとの次の RunFrame の入力から続きを再生できる。
func (g *gb) SaveState() ([]byte, error) {
	data, err := json.MarshalIndent(g.state(), "", "  ")
	if err != nil {
		return nil, fmt.Errorf("failed to encode GB state: %w", err)
	}
	return data, nil
}

// LoadState は SaveState が作った JSON から状態を戻す。失敗したときは状態を変えない。
func (g *gb) LoadState(data []byte) error {
	var v struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return fmt.Errorf("failed to load GB state: %w: %w", errStateFormat, err)
	}
	if v.Version < 1 {
		return fmt.Errorf("failed to load GB state, version is missing or invalid; version: %v: %w", v.Version, errStateFormat)
	}
	if v.Version > stateVersion {
		return fmt.Errorf("failed to load GB state, version is newer; version: %v, supported: %v: %w", v.Version, stateVersion, errStateVersion)
	}
	// 電源を入れた直後の値を初期値にする（カートリッジの RAM も電源を入れた直後の 0）
	s := g.powerOnState()
	if err := json.Unmarshal(data, &s); err != nil {
		return fmt.Errorf("failed to load GB state: %w: %w", errStateFormat, err)
	}
	if err := errors.Join(checkStateRange("cpu.ei_delay", s.CPU.EIDelay, eiDelayMax), s.Bus.validate(g.model), s.PPU.validate(g.model), s.APU.validate(), g.bus.cart.validateState(s.Cartridge)); err != nil {
		return fmt.Errorf("failed to load GB state: %w: %w", errStateFormat, err)
	}

	// ここから先は失敗しない
	if g.bus.link != nil {
		g.bus.setLink(nil) // 相手の状態は戻せず、時刻もそろわなくなるので、通信ケーブルは抜く
	}
	g.cpu.setState(s.CPU)
	g.bus.setState(s.Bus)
	g.bus.ppu.setState(s.PPU)
	g.bus.apu.setState(s.APU)
	g.bus.cart.setState(s.Cartridge)
	g.bus.frameDots = 0
	// RunFrame の合間なので先送りは残っていない。何も起きない M サイクル数は、読み込んだ状態で数え直す
	g.bus.changed()
	return nil
}

// powerOnState は、いまのカートリッジと同じ種類のカートリッジを差し、同じハード（白黒の GB か GBC か）で電源を入れた直後の状態を返す。
func (g *gb) powerOnState() gbState {
	return newGB(g.bus.cart.powerOnCopy(), g.checksum, g.model, 0).state()
}

// checkStateRange は状態の値が 0〜maxValue に入っているかを確かめる。範囲外の値をそのまま使うと、表を引くところで範囲外になる。
func checkStateRange(key string, v, maxValue int) error {
	if v < 0 || v > maxValue {
		return fmt.Errorf("failed to validate GB state, value is out of range; key: %v, value: %v, max: %v", key, v, maxValue)
	}
	return nil
}

// checkStateSize は状態のバイト列（や並び）の長さ n が size かを確かめる。
func checkStateSize(key string, n, size int) error {
	if n != size {
		return fmt.Errorf("failed to validate GB state, size mismatch; key: %v, want: %v, got: %v", key, size, n)
	}
	return nil
}

// hexBytes は JSON では 16 進の文字列（"00ff..."、1 バイト 2 文字）で表すバイト列。
type hexBytes []byte

// MarshalJSON は 16 進の文字列にする。
func (h hexBytes) MarshalJSON() ([]byte, error) {
	data, err := json.Marshal(hexenc.EncodeToString(h))
	if err != nil {
		return nil, fmt.Errorf("failed to encode hex bytes: %w", err)
	}
	return data, nil
}

// UnmarshalJSON は 16 進の文字列を読む。
func (h *hexBytes) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return fmt.Errorf("failed to decode hex bytes: %w", err)
	}
	b, err := hexenc.DecodeString(s)
	if err != nil {
		return fmt.Errorf("failed to decode hex bytes: %w", err)
	}
	*h = b
	return nil
}
