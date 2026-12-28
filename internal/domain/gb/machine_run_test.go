package gb

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"math/rand/v2"
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// runTestSampleRate は、まとめて進めた結果を比べるテストの音のサンプルレート。
const runTestSampleRate = 48000

// exactBus は、何も起きないと数えた M サイクル数を毎回捨てて（bus.changed）、毎 M サイクル bus.tick で進めさせる cpuBus。まとめて進めた結果と比べる基準にする。
type exactBus struct {
	*gb
}

func (e exactBus) read(addr uint16) byte {
	v := e.gb.read(addr)
	e.bus.changed()
	return v
}

func (e exactBus) write(addr uint16, data byte) {
	e.gb.write(addr, data)
	e.bus.changed()
}

func (e exactBus) idle() {
	e.gb.idle()
	e.bus.changed()
}

// checkSameState は、2 つの GB の状態が同じかを確かめる。
func checkSameState(t *testing.T, step int, want, got *gb) {
	t.Helper()

	got.bus.catchUp()
	got.bus.apu.catchUp()
	if reflect.DeepEqual(want.state(), got.state()) {
		return
	}
	gotState := collectState(t, got)
	for path, w := range collectState(t, want) {
		if g := gotState[path]; g != w {
			t.Errorf("wrong state; step: %d, path: %v\nwant:%v\ngot :%v", step, path, w, g)
		}
	}
	t.FailNow()
}

// checkSameFrame は、2 つの画面が同じかを確かめる。
func checkSameFrame(t *testing.T, step int, want, got *image.RGBA) {
	t.Helper()

	for i := 0; i < len(want.Pix); i += 4 {
		if w, g := want.Pix[i:i+4], got.Pix[i:i+4]; !bytes.Equal(w, g) {
			t.Fatalf("wrong frame; step: %d, x: %d, y: %d\nwant:%v\ngot :%v", step, i%want.Stride/4, i/want.Stride, w, g)
		}
	}
}

// TestGBSkippedCyclesROM は、テスト ROM を動かし、まとめて進めた画面・音・状態が、1 M サイクルずつ進めた結果と同じになるかを確かめる。
func TestGBSkippedCyclesROM(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		rom  string
	}{
		{name: "when dmg-acid2 runs, match cycle by cycle", rom: "dmg-acid2/dmg-acid2.gb"},
		{name: "when cgb-acid2 runs, match cycle by cycle", rom: "cgb-acid2/cgb-acid2.gbc"},
		{name: "when registers change with sprites in mode 3, match cycle by cycle", rom: "mealybug-tearoom-tests/m3_bgp_change_sprites.gb"},
		{name: "when window position changes in mode 3, match cycle by cycle", rom: "mealybug-tearoom-tests/m3_wx_5_change.gb"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rom, err := os.ReadFile("../../../test/roms/" + tt.rom)
			if err != nil {
				t.Fatalf("failed to read ROM; path: %v: %v", tt.rom, err)
			}
			want, got := newStateTestGB(t, rom, runTestSampleRate), newStateTestGB(t, rom, runTestSampleRate)
			want.cpu.bus = exactBus{want}

			for frame := range 60 {
				wantOut, gotOut := want.RunFrame(machine.Input{}), got.RunFrame(machine.Input{})
				checkSameFrame(t, frame, wantOut.Frame, gotOut.Frame)
				if !slices.Equal(wantOut.Audio, gotOut.Audio) {
					t.Fatalf("wrong audio; frame: %d\nwant:%v\ngot :%v", frame, wantOut.Audio, gotOut.Audio)
				}
				checkSameState(t, frame, want, got)
			}
		})
	}
}

// randomAccess は、CPU の読み書きを 1 つ乱数で決める。レジスタ・VRAM・OAM・カートリッジを混ぜる。
func randomAccess(r *rand.Rand) (addr uint16, data byte) {
	data = byte(r.Uint32())
	switch r.IntN(9) {
	case 0:
		return vramStart + uint16(r.IntN(vramBankSize)), data
	case 1:
		return oamStart + uint16(r.IntN(ioStart-oamStart)), data
	case 2:
		// カートリッジのレジスタ。外部 RAM を使えるようにする値と、時計をラッチする値を多めに書く
		return uint16(r.IntN(romOnlySize)), [...]byte{0x00, 0x01, ramEnableValue, data & 0x0F}[r.IntN(4)]
	case 3:
		return extRAMStart + uint16(r.IntN(extRAMBankSize)), data
	case 4:
		return lcdcAddr, data | lcdcEnable
	case 5:
		return ieAddr, data
	case 6:
		// STAT 割り込みの条件と、LY が特別に進むラインの前後
		if data&1 != 0 {
			return statAddr, [...]byte{statLYC, statMode0, statMode2, byte(r.Uint32())}[r.IntN(4)]
		}
		return lycAddr, [...]byte{0, 1, screenHeight, lastLine, linesPerFrame, data}[r.IntN(6)]
	default:
		return ioStart + uint16(r.IntN(hramStart-ioStart)), data
	}
}

// TestGBSkippedCyclesRandom は、乱数で読み書きと待ちを混ぜ、まとめて進めた結果が 1 M サイクルずつ進めた結果と同じになるかを確かめる。
// テスト ROM が使わない組み合わせ（HDMA・倍速・タイマー・シリアル・時計・STAT 割り込みなど）も通す。
func TestGBSkippedCyclesRandom(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		cgbFlag byte
	}{
		{name: "when DMG is accessed at random, match cycle by cycle"},
		{name: "when CGB is accessed at random, match cycle by cycle", cgbFlag: cgbOnly},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rom := stateTestROM(t, cartridgeMBC3TimerRAMBattery, 0x03)
			rom[headerCGBFlag] = tt.cgbFlag
			rom[headerChecksum] = headerChecksumOf(rom)
			for seed := range uint64(8) {
				r := rand.New(rand.NewPCG(seed, 0))
				want, got := newStateTestGB(t, rom, runTestSampleRate), newStateTestGB(t, rom, runTestSampleRate)
				for i := 0; i < len(want.bus.ppu.vram); i += 8 {
					binary.LittleEndian.PutUint64(want.bus.ppu.vram[i:], r.Uint64())
				}
				got.bus.ppu.vram = want.bus.ppu.vram
				runRandom(t, r, want, got)
			}
		})
	}
}

// runRandom は、want を 1 M サイクルずつ、got をまとめて、同じ読み書きと待ちで進めて比べる。
func runRandom(t *testing.T, r *rand.Rand, want, got *gb) {
	t.Helper()

	exact := exactBus{want}
	skipped := 0
	for step := range 4000 {
		addr, data := randomAccess(r)
		switch op := r.IntN(100); {
		case op < 40:
			exact.write(addr, data)
			got.write(addr, data)
		case op < 60:
			if w, g := exact.read(addr), got.read(addr); w != g {
				t.Fatalf("wrong value; step: %d, addr: %#04x\nwant:%#02x\ngot :%#02x", step, addr, w, g)
			}
		case op == 60:
			// 倍速の切り替えか STOP。ボタンを押すと STOP から戻る
			for _, g := range []*gb{want, got} {
				g.stop(false)
				g.bus.joypad.setButtons(machine.Buttons(data))
			}
		case op == 61:
			// 時計が次の秒に進むところを何度も通す
			got.bus.catchUp()
			sub := rtcCyclesPerSecond - 1 - r.IntN(200)
			want.bus.cart.(*mbc3).clock.sub, got.bus.cart.(*mbc3).clock.sub = sub, sub
		default:
			// 短い待ちと、フレームをまたぐ長い待ち
			for range r.IntN(1 << r.IntN(12)) {
				if n := got.bus.quiet; op < 80 && n > 0 {
					// HALT と同じく一度に進める
					got.bus.skipQuiet()
					skipped += n
					for range n {
						exact.idle()
					}
				}
				exact.idle()
				got.idle()
				if w, g := want.pendingInterrupts(), got.pendingInterrupts(); w != g {
					t.Fatalf("wrong interrupts; step: %d\nwant:%#02x\ngot :%#02x", step, w, g)
				}
				if w, g := want.bus.ppu.frameReady, got.bus.ppu.frameReady; w != g {
					t.Fatalf("wrong frame ready; step: %d\nwant:%v\ngot :%v", step, w, g)
				}
				want.bus.ppu.frameReady, got.bus.ppu.frameReady = false, false
				if want.bus.frameDots >= dotsPerFrame {
					got.bus.catchUp()
					want.bus.frameDots, got.bus.frameDots = 0, 0
					got.bus.changed()
				}
				if op < 80 && skipped > step*200 {
					break // 長く進めすぎない
				}
			}
		}
		if step%10 == 0 {
			checkSameState(t, step, want, got)
			checkSameFrame(t, step, want.bus.ppu.frame, got.bus.ppu.frame)
			if w, g := want.bus.apu.sampler.take(), got.bus.apu.sampler.take(); !slices.Equal(w, g) {
				t.Fatalf("wrong audio; step: %d\nwant:%v\ngot :%v", step, w, g)
			}
		}
	}
	if skipped == 0 {
		t.Errorf("wrong skipped cycles\nwant:>0\ngot :0")
	}
}

// TestGBSkippedCyclesSTAT は、STAT 割り込みの条件ごとに、まとめて進めても割り込みの要求が同じ M サイクルに立つかを確かめる。
func TestGBSkippedCyclesSTAT(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		stat byte
		lyc  byte
	}{
		{name: "when no condition is selected, match cycle by cycle"},
		{name: "when mode 0 is selected, match cycle by cycle", stat: statMode0},
		{name: "when mode 1 is selected, match cycle by cycle", stat: statMode1},
		{name: "when mode 2 is selected, match cycle by cycle", stat: statMode2},
		{name: "when LYC is 0, match cycle by cycle", stat: statLYC, lyc: 0},
		{name: "when LYC is 1, match cycle by cycle", stat: statLYC, lyc: 1},
		{name: "when LYC is line 144, match cycle by cycle", stat: statLYC, lyc: screenHeight},
		{name: "when LYC is last line, match cycle by cycle", stat: statLYC, lyc: lastLine},
		{name: "when LYC is beyond last line, match cycle by cycle", stat: statLYC, lyc: linesPerFrame},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rom := stateTestROM(t, cartridgeROMOnly, 0x00)
			want, got := newStateTestGB(t, rom, 0), newStateTestGB(t, rom, 0)
			exact := exactBus{want}
			for _, bus := range []cpuBus{exact, got} {
				bus.write(statAddr, tt.stat)
				bus.write(lycAddr, tt.lyc)
			}
			for cycle := range 2 * mCyclesPerFrame {
				exact.idle()
				got.idle()
				if w, g := want.bus.intr.flag, got.bus.intr.flag; w != g {
					t.Fatalf("wrong IF; cycle: %d\nwant:%#02x\ngot :%#02x", cycle, w, g)
				}
				want.bus.intr.flag, got.bus.intr.flag = 0, 0
			}
		})
	}
}

// TestGBSkippedCyclesRead は、先送りしているあいだに部品の値を読んでも、1 M サイクルずつ進めたときと同じ値を読めるかを確かめる。
func TestGBSkippedCyclesRead(t *testing.T) {
	t.Parallel()

	type write struct {
		addr uint16
		data byte
	}
	tests := []struct {
		name   string
		writes []write // 読む前に書くもの
		latch  bool    // 読む直前に時計をラッチする
		addr   uint16
	}{
		{name: "when PCM12 is read, return current output", writes: []write{{nr22Addr, 0xF0}, {nr23Addr, 0xF0}, {nr24Addr, 0x87}}, addr: pcm12Addr},
		{name: "when PCM34 is read, return current output", writes: []write{{nr42Addr, 0xF0}, {nr43Addr, 0x00}, {nr44Addr, 0x80}}, addr: pcm34Addr},
		{name: "when LY is read, return current line", addr: lyAddr},
		{name: "when STAT is read, return current mode", addr: statAddr},
		{name: "when DIV is read, return current counter", addr: divAddr},
		{name: "when TIMA is read, return current counter", writes: []write{{tacAddr, tacEnable | 1}}, addr: timaAddr},
		{name: "when clock is latched, return current seconds", writes: []write{{0x0000, ramEnableValue}, {0x4000, rtcSeconds}, {0x6000, 0}}, latch: true, addr: extRAMStart},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rom := stateTestROM(t, cartridgeMBC3TimerRAMBattery, 0x03)
			rom[headerCGBFlag] = cgbOnly
			rom[headerChecksum] = headerChecksumOf(rom)
			want, got := newStateTestGB(t, rom, 0), newStateTestGB(t, rom, 0)
			exact := exactBus{want}
			for _, bus := range []cpuBus{exact, got} {
				for _, w := range tt.writes {
					bus.write(w.addr, w.data)
				}
				bus.idle()
			}
			for _, g := range []*gb{want, got} {
				// 先送りのあいだに時計が次の秒に進むようにする
				g.bus.catchUp()
				g.bus.cart.(*mbc3).clock.sub = rtcCyclesPerSecond - 50
			}
			for i := range 300 {
				for range i % 7 {
					exact.idle()
					got.idle()
				}
				if tt.latch {
					exact.write(0x6000, 1)
					got.write(0x6000, 1)
				}
				if w, g := exact.read(tt.addr), got.read(tt.addr); w != g {
					t.Fatalf("wrong value; read: %d, addr: %#04x\nwant:%#02x\ngot :%#02x", i, tt.addr, w, g)
				}
			}
		})
	}
}

// TestGBSkippedCyclesLoadState は、描いている途中などの状態を読み込んでも、続きが 1 M サイクルずつ進めた結果と同じになるかを確かめる。
// 検査を通る範囲で値を乱数にするので、ふつうの動作ではならない状態（壊れたステート）も通す。
func TestGBSkippedCyclesLoadState(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		cgbFlag byte
	}{
		{name: "when DMG loads random state, match cycle by cycle"},
		{name: "when CGB loads random state, match cycle by cycle", cgbFlag: cgbOnly},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rom := stateTestROM(t, cartridgeMBC5RAMBattery, 0x03)
			rom[headerCGBFlag] = tt.cgbFlag
			rom[headerChecksum] = headerChecksumOf(rom)
			for seed := range uint64(150) {
				r := rand.New(rand.NewPCG(seed, 0))
				want, got := newStateTestGB(t, rom, 0), newStateTestGB(t, rom, 0)
				exact := exactBus{want}
				s := randomState(r, want.state())
				data, err := json.Marshal(s)
				if err != nil {
					t.Fatalf("failed to encode state; seed: %d: %v", seed, err)
				}
				got.idle() // 読み込む前の、何も起きない M サイクル数を持たせておく
				for _, g := range []*gb{want, got} {
					if err := g.LoadState(data); err != nil {
						t.Fatalf("failed to load state; seed: %d: %v", seed, err)
					}
				}
				for range 1500 {
					exact.idle()
					got.idle()
					if w, g := want.bus.intr.flag, got.bus.intr.flag; w != g {
						t.Fatalf("wrong IF; seed: %d\nwant:%#02x\ngot :%#02x", seed, w, g)
					}
				}
				checkSameState(t, int(seed), want, got)
				checkSameFrame(t, int(seed), want.bus.ppu.frame, got.bus.ppu.frame)
			}
		})
	}
}

// randomState は、s の画面・タイマー・音の途中の値を、読み込むときの検査を通る範囲で乱数にした状態を返す。
func randomState(r *rand.Rand, s gbState) gbState {
	p := &s.PPU
	for i := range p.VRAM {
		p.VRAM[i] = byte(r.Uint32())
	}
	for i := range cramSize {
		p.BGPalette.RAM[i], p.OBJPalette.RAM[i] = byte(r.Uint32()), byte(r.Uint32())
	}
	p.LCDC, p.STAT, p.SCX, p.WX = byte(r.Uint32())|lcdcEnable, byte(r.Uint32())&statSelect, byte(r.Uint32()), byte(r.Uint32())
	p.Line, p.Dot, p.Mode = r.IntN(linesPerFrame), r.IntN(dotsPerLine), byte(r.IntN(modeDraw+1))
	p.WindowY = r.IntN(2) == 0
	p.X, p.Discard, p.Stall = r.IntN(screenWidth+1), r.IntN(tileWidth), r.IntN(20)
	p.BGHead, p.BGLen = r.IntN(bgFIFOSize), r.IntN(bgFIFOSize+1)
	p.Fetcher.Step, p.Fetcher.Dots, p.Fetcher.TileX = r.IntN(fetchPush+1), r.IntN(fetchStepDots), r.IntN(tileMapWidth)
	for range r.IntN(objsPerLine) {
		p.Objs = append(p.Objs, lineObjState{X: byte(r.Uint32()), Y: byte(p.Line + objYOffset), Tile: byte(r.Uint32())})
	}
	t := &s.Bus.Timer
	t.Counter, t.TIMA, t.TAC = uint16(r.IntN(systemCounterMask+1)), byte(0xFC+r.IntN(4)), byte(r.IntN(8))
	a := &s.APU
	a.CH1.Timer, a.CH3.Timer, a.CH4.Timer = uint16(r.IntN(4)), uint16(r.IntN(4)), uint32(r.IntN(4))
	a.CH3.Active, a.CH4.Active = true, true
	return s
}
