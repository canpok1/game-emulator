package gba

import (
	hexenc "encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
)

// ステート（状態の保存と読み込み）。形式は docs/development/state-format.md の「GBA」に書く。
//
//   - JSON で、部品の種類（cpu・bus・ppu・apu・timers・dma・cartridge）をキーにして部品ごとの状態を置く。キーは英語の snake_case
//   - 読み込むときは、電源を入れた直後の値を初期値にして、JSON にあるキーだけ上書きする。知らないキーは無視する
//   - 形式の版（stateVersion）は、キーの意味が変わって古い JSON を正しく読めなくなるときだけ上げる
//   - 時刻（bus.now・ppu.next_at・apu.at・apu.next_step）は互いに合っていないと断るので、時刻の進んだ状態では省けない
//   - 範囲を確かめるのは、そのまま使うと、表の外を引く・終わらない・時刻がずれる値だけ。レジスタの使われないビットなどは、保存した値をそのまま使う
//   - 外側の version・system・rom_sha256 はエミュレータの機能がこの JSON を包んで付けるので、ここには含めない

// stateVersion は GBA の状態の形式の版。
const stateVersion = 1

var (
	// errStateFormat は状態の JSON が壊れているか、値が範囲外のときのエラー。
	errStateFormat = errors.New("broken GBA state")
	// errStateVersion は状態の形式の版が、このプログラムの知らない版のときのエラー。
	errStateVersion = errors.New("unsupported GBA state version")
)

// gbaState は GBA 全体の状態。時刻はどれも、電源を入れてからのサイクル数。
type gbaState struct {
	Version   int                    `json:"version"`
	CPU       cpuState               `json:"cpu"`
	Bus       busState               `json:"bus"`
	PPU       ppuState               `json:"ppu"`
	APU       apuState               `json:"apu"`
	Timers    [timerCount]timerState `json:"timers"`
	DMA       dmaState               `json:"dma"`
	Cartridge cartridgeState         `json:"cartridge"`
}

// cpuState は CPU の状態。
type cpuState struct {
	R    [16]uint32 `json:"r"`
	CPSR uint32     `json:"cpsr"`
	// SPLR と SPSR は、モードごとの R13・R14 と SPSR。UserHi と FIQHi は、使っていないほうの R8〜R12
	SPLR   [][2]uint32 `json:"banked_sp_lr"`
	UserHi [5]uint32   `json:"user_r8_r12"`
	FIQHi  [5]uint32   `json:"fiq_r8_r12"`
	SPSR   []uint32    `json:"spsr"`

	Pipe       [2]uint32 `json:"pipe"`
	Halted     bool      `json:"halted"`
	FetchN     bool      `json:"fetch_n"`
	Prefetched int64     `json:"prefetched"`
	BIOSLatch  uint32    `json:"bios_latch"`
}

func (c *cpu) state() cpuState {
	return cpuState{
		R: c.r, CPSR: c.cpsr(), SPLR: append([][2]uint32(nil), c.spLR[:]...), UserHi: c.userHi, FIQHi: c.fiqHi, SPSR: append([]uint32(nil), c.spsr[:]...),
		Pipe: c.pipe, Halted: c.halted, FetchN: c.fetchN, Prefetched: c.prefetched, BIOSLatch: c.biosLatch,
	}
}

func (s *cpuState) validate() error {
	return errors.Join(
		checkStateSize("cpu.banked_sp_lr", len(s.SPLR), bankCount),
		checkStateSize("cpu.spsr", len(s.SPSR), bankCount),
		checkStateRange("cpu.prefetched", s.Prefetched, 0, cyclesPerLine),
	)
}

// setState は状態を戻す。命令を読む範囲とサイクル数を決め直すので、メモリと待ちを戻したあとに呼ぶ。
func (c *cpu) setState(s cpuState) {
	c.r = s.R
	// レジスタの実体も一緒に戻すので、setCPSR がモードごとのレジスタを入れ替えないように、先に bank を合わせる
	c.bank = bankOf(s.CPSR&psrMode | modeUser)
	c.setCPSR(s.CPSR)
	copy(c.spLR[:], s.SPLR)
	c.userHi, c.fiqHi = s.UserHi, s.FIQHi
	copy(c.spsr[:], s.SPSR)
	c.pipe, c.jumped = s.Pipe, false
	c.halted, c.fetchN, c.prefetched, c.biosLatch = s.Halted, s.FetchN, s.Prefetched, s.BIOSLatch
	c.code, c.codeBase = c.bus.codeWindow(c.r[regPC])
	c.updateCodeWait(c.r[regPC])
}

// busState は、時刻と、バスが持つメモリと小さい部品（割り込み・ボタン・待ちなど）の状態。
type busState struct {
	Now     int64    `json:"now"`
	Stopped bool     `json:"stopped"`
	EWRAM   hexBytes `json:"ewram"`
	IWRAM   hexBytes `json:"iwram"`

	WAITCNT       uint16   `json:"waitcnt"`
	POSTFLG       uint16   `json:"postflg"`
	MemoryControl uint32   `json:"memory_control"`
	Serial        []uint16 `json:"serial"`

	InterruptEnable uint16 `json:"interrupt_enable"`
	InterruptFlag   uint16 `json:"interrupt_flag"`
	InterruptMaster uint16 `json:"interrupt_master"`

	KeyControl uint16 `json:"key_control"`
	KeyMatched bool   `json:"key_matched"`
}

// serialRegisters は、通信のレジスタに書いた値を返す。
func (b *bus) serialRegisters() []uint16 {
	return b.io.stored[regSerial/2 : regSerialEnd/2]
}

func (b *bus) state() busState {
	return busState{
		Now: b.clk.now, Stopped: b.stopped, EWRAM: b.ewram[:], IWRAM: b.iwram[:],
		WAITCNT: b.io.waitcnt, POSTFLG: b.io.postflg, MemoryControl: b.io.memoryControl, Serial: b.serialRegisters(),
		InterruptEnable: b.intr.enable, InterruptFlag: b.intr.flag, InterruptMaster: b.intr.master,
		KeyControl: b.keys.control, KeyMatched: b.keys.wasMatched,
	}
}

// stateTimeMax は、時刻（サイクル数）の上限。電源を入れたまま 1000 年より長いので、越えるのは壊れた値だけ。足し算であふれないようにするため。
const stateTimeMax = 1 << 60

func (s *busState) validate() error {
	return errors.Join(
		checkStateRange("bus.now", s.Now, 0, stateTimeMax),
		checkStateSize("bus.ewram", len(s.EWRAM), ewramSize),
		checkStateSize("bus.iwram", len(s.IWRAM), iwramSize),
		checkStateSize("bus.serial", len(s.Serial), (regSerialEnd-regSerial)/2),
	)
}

func (b *bus) setState(s busState) {
	b.clk.now, b.stopped = s.Now, s.Stopped
	copy(b.ewram[:], s.EWRAM)
	copy(b.iwram[:], s.IWRAM)
	b.io.waitcnt, b.io.postflg, b.io.memoryControl = s.WAITCNT, s.POSTFLG, s.MemoryControl
	b.wait.setWAITCNT(s.WAITCNT)
	b.wait.setEWRAMControl(s.MemoryControl)
	copy(b.serialRegisters(), s.Serial)
	b.intr = interrupts{enable: s.InterruptEnable, flag: s.InterruptFlag, master: s.InterruptMaster}
	b.keys.control, b.keys.wasMatched = s.KeyControl, s.KeyMatched
}

// timerState はタイマー 1 本の状態。
type timerState struct {
	Reload  uint16 `json:"reload"`
	Control uint16 `json:"control"`
	Count   uint16 `json:"count"`
	Since   int64  `json:"since"`
}

func (ts *timers) state() [timerCount]timerState {
	var rows [timerCount]timerState
	for i, t := range ts {
		rows[i] = timerState{Reload: t.reload, Control: t.control, Count: t.count, Since: t.since}
	}
	return rows
}

func (s *timerState) timer() timer {
	t := timer{reload: s.Reload, control: s.Control, count: s.Count, since: s.Since}
	t.schedule()
	return t
}

func validateTimers(rows [timerCount]timerState, now int64) error {
	errs := make([]error, 0, 2*timerCount)
	for i, r := range rows {
		key := fmt.Sprintf("timers[%d].since", i)
		errs = append(errs, checkStateRange(key, r.Since, 0, now))
		// RunFrame の合間なので、あふれる時刻はどれもまだ来ていない
		if r.timer().overflowAt <= now {
			errs = append(errs, fmt.Errorf("failed to validate GBA state, timer has already overflowed; key: %v, value: %v, now: %v", key, r.Since, now))
		}
	}
	return errors.Join(errs...)
}

// dmaState は DMA の状態。
type dmaState struct {
	Active   uint8                     `json:"active"`
	Channels [dmaCount]dmaChannelState `json:"channels"`
}

// dmaChannelState は DMA 1 本の状態。
type dmaChannelState struct {
	Source  uint32 `json:"source"`
	Dest    uint32 `json:"dest"`
	Length  uint16 `json:"length"`
	Control uint16 `json:"control"`
	Src     uint32 `json:"src"`
	Dst     uint32 `json:"dst"`
	Left    uint32 `json:"left"`
	Started bool   `json:"started"`
}

func (d *dmaController) state() dmaState {
	s := dmaState{Active: d.active}
	for i, c := range d.ch {
		s.Channels[i] = dmaChannelState{
			Source: c.source, Dest: c.dest, Length: c.length, Control: c.control,
			Src: c.src, Dst: c.dst, Left: c.left, Started: c.started,
		}
	}
	return s
}

func (s *dmaState) validate() error {
	errs := []error{checkStateRange("dma.active", int64(s.Active), 0, 1<<dmaCount-1)}
	for i, c := range s.Channels {
		least := int64(0)
		if s.Active>>i&1 != 0 {
			least = 1 // 写している最中なら、残りがある
		}
		errs = append(errs, checkStateRange(fmt.Sprintf("dma.channels[%d].left", i), int64(c.Left), least, dmaLengthMax))
	}
	return errors.Join(errs...)
}

func (d *dmaController) setState(s dmaState) {
	d.active = s.Active
	for i, c := range s.Channels {
		d.ch[i] = dmaChannel{
			source: c.Source, dest: c.Dest, length: c.Length, control: c.Control,
			src: c.Src, dst: c.Dst, left: c.Left, started: c.Started,
		}
	}
}

func (g *gba) state() gbaState {
	b := g.bus
	return gbaState{
		Version: stateVersion,
		CPU:     b.cpu.state(), Bus: b.state(), PPU: b.ppuState(), APU: b.apu.state(),
		Timers: b.timers.state(), DMA: b.dma.state(), Cartridge: b.cart.state(),
	}
}

func (s *gbaState) validate(cart *cartridge) error {
	return errors.Join(
		s.CPU.validate(), s.Bus.validate(), s.PPU.validate(s.Bus.Now), s.APU.validate(s.Bus.Now),
		validateTimers(s.Timers, s.Bus.Now), s.DMA.validate(), s.Cartridge.validate(cart),
	)
}

// SaveState はいまの状態を JSON にする。RunFrame の合間に呼ぶ。
// RunFrame は VBlank に入ったところか STOP で止まっているときに返るので、読み込んだあとの次の RunFrame の入力から続きを再生できる。
func (g *gba) SaveState() ([]byte, error) {
	data, err := json.MarshalIndent(g.state(), "", "  ")
	if err != nil {
		return nil, fmt.Errorf("failed to encode GBA state: %w", err)
	}
	return data, nil
}

// LoadState は SaveState が作った JSON から状態を戻す。失敗したときは状態を変えない。
func (g *gba) LoadState(data []byte) error {
	var v struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return fmt.Errorf("failed to load GBA state: %w: %w", errStateFormat, err)
	}
	if v.Version < 1 {
		return fmt.Errorf("failed to load GBA state, version is missing or invalid; version: %v: %w", v.Version, errStateFormat)
	}
	if v.Version > stateVersion {
		return fmt.Errorf("failed to load GBA state, version is newer; version: %v, supported: %v: %w", v.Version, stateVersion, errStateVersion)
	}
	// 電源を入れた直後の値を初期値にする（セーブも、何も書いていない値）
	s := newGBA(g.bus.cart.powerOnCopy(), 0).state() // 0 は音のサンプリングレート（鳴らさない）
	if err := json.Unmarshal(data, &s); err != nil {
		return fmt.Errorf("failed to load GBA state: %w: %w", errStateFormat, err)
	}
	if err := s.validate(g.bus.cart); err != nil {
		return fmt.Errorf("failed to load GBA state: %w: %w", errStateFormat, err)
	}

	// ここから先は失敗しない
	b := g.bus
	b.setState(s.Bus)
	b.setPPUState(s.PPU)
	b.apu.setState(s.APU)
	for i := range s.Timers {
		b.timers[i] = s.Timers[i].timer()
	}
	b.dma.setState(s.DMA)
	b.cart.setState(s.Cartridge)
	b.cpu.setState(s.CPU)
	b.cpu.irqLine = b.intr.requested()
	b.processEvents() // 時刻が来たものは無いので、次に何かが起きる時刻を決めるだけ
	return nil
}

// checkStateRange は状態の値が least〜most に入っているかを確かめる。
func checkStateRange(key string, v, least, most int64) error {
	if v < least || v > most {
		return fmt.Errorf("failed to validate GBA state, value is out of range; key: %v, value: %v, min: %v, max: %v", key, v, least, most)
	}
	return nil
}

// checkStateSize は状態のバイト列（や並び）の長さ n が size かを確かめる。
func checkStateSize(key string, n, size int) error {
	if n != size {
		return fmt.Errorf("failed to validate GBA state, size mismatch; key: %v, want: %v, got: %v", key, size, n)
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
