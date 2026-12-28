package gb

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unsafe"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// stateSkipFields は状態に入れないフィールド（gb からのパス）と、その理由。
var stateSkipFields = map[string]string{
	"gb.bus.frameDots":             "RunFrame の中だけ数える。RunFrame から返るときは 0",
	"gb.bus.quiet":                 "計算を先送りできる M サイクル数。読み込むと 0 にして数え直す",
	"gb.bus.deferred":              "RunFrame から返るときは先送りを残さない",
	"gb.bus.apu.deferred":          "RunFrame から返るときは先送りを残さない",
	"gb.bus.ppu.bgPalette.colors":  "パレットのメモリから決まる",
	"gb.bus.ppu.objPalette.colors": "パレットのメモリから決まる",
	"gb.checksum":                  "ROM の中身",
	"gb.model":                     "ROM のヘッダ（GBC のフラグ）で決まる",
	"gb.bus.model":                 "ROM のヘッダ（GBC のフラグ）で決まる",
	"gb.bus.serial.cgb":            "ROM のヘッダ（GBC のフラグ）で決まる",
	"gb.bus.ppu.model":             "ROM のヘッダ（GBC のフラグ）で決まる",
	"gb.bus.ppu.frame":             "描いている画面。読み込んだ次のフレームで描き直される",
	"gb.bus.timer.doubleSpeed":     "bus の double_speed と同じ値にする",
	"gb.bus.ppu.hblankStarted":     "PPU を進めた同じ M サイクルのうちにバスが下ろす",
	"gb.bus.ppu.frameReady":        "RunFrame の中だけ立つ。RunFrame から返るときは下ろしている",
	"gb.bus.apu.sampler":           "音を間引く途中経過。読み込んだあとも鳴らしている続きのまま使う",
	"gb.bus.joypad.buttons":        "読み込んだ次の RunFrame で入れ直す",
	"gb.bus.joypad.dpad":           "読み込んだ次の RunFrame で入れ直す",
	"gb.bus.apu.ch1.length.max":    "チャンネルで決まる定数",
	"gb.bus.apu.ch2.length.max":    "チャンネルで決まる定数",
	"gb.bus.apu.ch3.length.max":    "チャンネルで決まる定数",
	"gb.bus.apu.ch4.length.max":    "チャンネルで決まる定数",
	"gb.bus.cart.rom":              "ROM の中身",
	"gb.bus.cart.romMask":          "ROM の大きさで決まる",
	"gb.bus.cart.rumble":           "カートリッジの種類で決まる",
	"gb.bus.cart.hasBattery":       "カートリッジの種類で決まる",
	"gb.bus.cart.ram.battery":      "カートリッジの種類で決まる",
	"gb.bus.cart.ram.dirty":        "読み込むと .sav に書き戻す印を付ける（TestGBStateBatteryDirty）",
	"gb.bus.cart.clockDirty":       "読み込むと .sav に書き戻す印を付ける（TestGBStateBatteryDirty）",
	"gb.bus.cart.now":              "いまの時刻を返す関数（外から渡す）",
	"gb.bus.ppu.objs":              "TestGBStateAllFields で長さを合わせて別に確かめる",
}

// walkState は v の中の値を、stateSkipFields と部品どうしのつながりを除いて 1 つずつ visit に渡す。
// ポインタはたどる。バイトのスライスと配列は 1 つの値として渡す。カートリッジは中身をたどる。
func walkState(t *testing.T, v reflect.Value, path string, visit func(path string, v reflect.Value)) {
	t.Helper()

	if _, ok := stateSkipFields[path]; ok {
		return
	}
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			walkState(t, v.Elem(), path, visit)
		}
	case reflect.Struct:
		for i := range v.NumField() {
			walkState(t, v.Field(i), path+"."+v.Type().Field(i).Name, visit)
		}
	case reflect.Array, reflect.Slice:
		if v.Type().Elem().Kind() == reflect.Uint8 {
			visit(path, v)
			return
		}
		for i := range v.Len() {
			walkState(t, v.Index(i), fmt.Sprintf("%v[%v]", path, i), visit)
		}
	case reflect.Interface:
		if path == "gb.bus.cart" && !v.IsNil() {
			walkState(t, v.Elem(), path, visit)
		}
	case reflect.Func, reflect.Map, reflect.Chan:
		// 部品どうしのつながり
	default:
		visit(path, v)
	}
}

// fillState は状態に入るすべての値を value（bool は true、バイト列は全バイト value）にする。1 と 2 はどのキーでも範囲に入る。
func fillState(t *testing.T, g *gb, value int) {
	t.Helper()

	walkState(t, reflect.ValueOf(g), "gb", func(path string, v reflect.Value) {
		w := reflect.NewAt(v.Type(), unsafe.Pointer(v.UnsafeAddr())).Elem() // 非公開のフィールドに書くため
		switch w.Kind() {
		case reflect.Bool:
			w.SetBool(true)
		case reflect.Int:
			w.SetInt(int64(value))
		case reflect.Uint8, reflect.Uint16, reflect.Uint32:
			w.SetUint(uint64(value))
		case reflect.Array, reflect.Slice:
			for i := range w.Len() {
				w.Index(i).SetUint(uint64(value))
			}
		default:
			t.Fatalf("failed to fill state, unknown kind; path: %v, kind: %v", path, w.Kind())
		}
	})
	// 書くときに使うビットだけを残すレジスタは、使うビットの中の値にする
	g.cpu.f = byte(value) << 4
	g.bus.ppu.stat = byte(value) << 3
	g.bus.joypad.sel = byte(value) << 4
	g.bus.timer.tac = byte(value)
	g.bus.serial.sc = byte(value) & scInternal
	g.bus.intr.flag = byte(value)
	g.bus.cgb.undocumented[ff75Addr-ff72Addr] = byte(value) << 4
	if g.model != modelCGB {
		// 白黒の GB では使わないバンク。状態に入れないので 0 のままにする
		clear(g.bus.wram[wramSizeDMG:])
		clear(g.bus.ppu.vram[vramSizeDMG:])
		g.bus.cgb.wbk, g.bus.ppu.vbk, g.bus.ppu.fetch.attr = 0, 0, 0
		g.bus.vdma.running, g.bus.vdma.hblank = false, false
		g.bus.cgb.doubleSpeed, g.bus.cgb.switchWait, g.bus.ppu.frozenAccess = false, 0, 0
	}
	g.bus.ppu.objs = []lineObj{{x: byte(value), y: byte(value), tile: byte(value), attr: byte(value), fetched: true}}
}

// collectState は状態に入る値をパスごとの文字列にする。
func collectState(t *testing.T, g *gb) map[string]string {
	t.Helper()

	values := map[string]string{}
	walkState(t, reflect.ValueOf(g), "gb", func(path string, v reflect.Value) {
		values[path] = fmt.Sprint(v)
	})
	values["gb.bus.ppu.objs"] = fmt.Sprint(g.bus.ppu.objs)
	return values
}

// stateTestROM はカートリッジの種類 cartType・外部 RAM の大きさ ramCode の 64KB の ROM を作る。
func stateTestROM(t *testing.T, cartType, ramCode byte) []byte {
	t.Helper()

	rom := buildROM(t, 0x10000, cartType, 0x01, 0x00)
	rom[headerRAMSize] = ramCode
	rom[headerChecksum] = headerChecksumOf(rom)
	return rom
}

func newStateTestGB(t *testing.T, rom []byte, sampleRate int) *gb {
	t.Helper()

	m, err := Factory{}.New(rom, machine.Options{SampleRate: sampleRate})
	if err != nil {
		t.Fatalf("failed to create GB: %v", err)
	}
	g, ok := m.(*gb)
	if !ok {
		t.Fatalf("wrong machine type: %T", m)
	}
	return g
}

func TestGBStateAllFields(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		cartType byte
		ramCode  byte
		cgbFlag  byte
	}{
		{name: "when ROM only, restore all fields", cartType: cartridgeROMOnly},
		{name: "when MBC1 with RAM, restore all fields including MBC registers", cartType: cartridgeMBC1RAMBattery, ramCode: 0x02},
		{name: "when MBC3 with clock, restore all fields including clock", cartType: cartridgeMBC3TimerRAMBattery, ramCode: 0x03},
		{name: "when MBC5 with RAM, restore all fields including MBC registers", cartType: cartridgeMBC5RAMBattery, ramCode: 0x03},
		{name: "when CGB only, restore all fields including CGB registers and banks", cartType: cartridgeMBC5RAMBattery, ramCode: 0x03, cgbFlag: cgbOnly},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rom := stateTestROM(t, tt.cartType, tt.ramCode)
			rom[headerCGBFlag] = tt.cgbFlag
			rom[headerChecksum] = headerChecksumOf(rom)
			// 部品にフィールドを足して状態に入れ忘れると、読み込んだあとにその値が戻らずここで失敗する。
			// 状態に入れないフィールドは stateSkipFields に理由と一緒に書く
			src := newStateTestGB(t, rom, 0)
			fillState(t, src, 1)
			data, err := src.SaveState()
			if err != nil {
				t.Fatalf("failed to save state: %v", err)
			}
			// 読み込む側は別の値で埋めておき、電源を入れた直後の値がたまたま 1 のフィールドも入れ忘れを見つけられるようにする
			dst := newStateTestGB(t, rom, 0)
			fillState(t, dst, 2)
			if err := dst.LoadState(data); err != nil {
				t.Fatalf("failed to load state: %v", err)
			}

			want, got := collectState(t, src), collectState(t, dst)
			for path, w := range want {
				if got[path] != w {
					t.Errorf("wrong value after load; path: %v\nwant:%v\ngot :%v", path, w, got[path])
				}
			}
		})
	}
}

// stateTestProgram は、画面・音・タイマー・外部 RAM・OAM DMA を動かしながら回り続けるプログラム（$0150 から）。
var stateTestProgram = []byte{
	0x3E, 0x0A, 0xEA, 0x00, 0x00, // LD A,$0A; LD [$0000],A（外部 RAM を使えるように）
	0x3E, 0x80, 0xE0, 0x26, // LD A,$80; LDH [NR52],A
	0x3E, 0xF0, 0xE0, 0x17, // LD A,$F0; LDH [NR22],A
	0x3E, 0x87, 0xE0, 0x19, // LD A,$87; LDH [NR24],A（CH2 を鳴らす）
	0x3E, 0x05, 0xE0, 0x07, // LD A,$05; LDH [TAC],A
	// loop:
	0xF0, 0x05, // LDH A,[TIMA]
	0xEA, 0x00, 0xA0, // LD [$A000],A
	0xE0, 0x42, // LDH [SCY],A
	0xF0, 0x00, // LDH A,[JOYP]
	0xEA, 0x01, 0xC0, // LD [$C001],A
	0x3E, 0x80, 0xE0, 0x46, // LD A,$80; LDH [DMA],A（VRAM から写すので、ROM を読むのとぶつからない）
	0x18, 0xF0, // JR loop
}

func TestGBStateContinue(t *testing.T) {
	t.Parallel()

	a := machine.Buttons(machine.ButtonA)
	inputs := []machine.Buttons{0, a, a, 0, a, 0, 0, a}

	tests := []struct {
		name       string
		saveAfter  int // この回数だけ RunFrame してから保存する
		sampleRate int
	}{
		{name: "when saved right after power-on, continue the same", saveAfter: 0},
		{name: "when saved after first frame, continue the same", saveAfter: 1},
		{name: "when saved after 3 frames, continue the same", saveAfter: 3, sampleRate: 48000},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rom := stateTestROM(t, cartridgeMBC5RAMBattery, 0x02)
			copy(rom[0x0100:], []byte{0x00, 0xC3, 0x50, 0x01}) // NOP; JP $0150
			copy(rom[0x0150:], stateTestProgram)
			rom[headerChecksum] = headerChecksumOf(rom)

			src := newStateTestGB(t, rom, tt.sampleRate)
			for i := range tt.saveAfter {
				src.RunFrame(machine.Input{Pads: [4]machine.Buttons{inputs[i]}})
			}
			data, err := src.SaveState()
			if err != nil {
				t.Fatalf("failed to save state: %v", err)
			}
			dst := newStateTestGB(t, rom, tt.sampleRate)
			dst.RunFrame(machine.Input{}) // 読み込む前の状態が残らないことも確かめる
			if err := dst.LoadState(data); err != nil {
				t.Fatalf("failed to load state: %v", err)
			}

			for i := tt.saveAfter; i < len(inputs); i++ {
				in := machine.Input{Pads: [4]machine.Buttons{inputs[i]}}
				want := src.RunFrame(in)
				got := dst.RunFrame(in)
				if !reflect.DeepEqual(want.Frame.Pix, got.Frame.Pix) {
					t.Fatalf("wrong frame after load; frame: %v", i)
				}
				// 音を間引く途中経過は保存しないので、サンプル数はフレームごとに 1 つずれることがある（比べない）
				wantState, _ := src.SaveState()
				gotState, _ := dst.SaveState()
				if string(wantState) != string(gotState) {
					t.Fatalf("wrong state after frame %v", i)
				}
			}
		})
	}
}

func TestGBLoadStatePartial(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		data string
		want func(t *testing.T, g *gb) // 電源を入れた直後の GB を、読み込んだあとに期待する状態にする
	}{
		{name: "when only version is given, become power-on state", data: `{"version":1}`, want: func(*testing.T, *gb) {}},
		{
			// 外部 RAM も電源を入れた直後（0）になり、読み込む前に書いた値は残らない
			name: "when cartridge RAM is omitted, it becomes zero",
			data: `{"version":1,"cartridge":{"ram_enabled":true}}`,
			want: func(t *testing.T, g *gb) {
				t.Helper()
				c, ok := g.bus.cart.(*mbc5)
				if !ok {
					t.Fatalf("wrong cartridge type: %T", g.bus.cart)
				}
				c.ram.enabled = true
			},
		},
		{
			name: "when unknown keys are given, ignore them",
			data: `{"version":1,"unknown":1,"cpu":{"unknown":2,"registers":{"a":5}}}`,
			want: func(_ *testing.T, g *gb) { g.cpu.a = 5 },
		},
		{
			name: "when part of keys are given, others become power-on values",
			data: `{"version":1,"ppu":{"scx":10},"apu":{"nr50":3},"cartridge":{"mbc5":{"rom_bank":4}}}`,
			want: func(t *testing.T, g *gb) {
				t.Helper()
				g.bus.ppu.scx = 10
				g.bus.apu.nr50 = 3
				c, ok := g.bus.cart.(*mbc5)
				if !ok {
					t.Fatalf("wrong cartridge type: %T", g.bus.cart)
				}
				c.romBank = 4
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rom := stateTestROM(t, cartridgeMBC5RAMBattery, 0x02)
			g := newStateTestGB(t, rom, 0)
			g.RunFrame(machine.Input{})
			g.bus.write(0x0000, 0x0A) // 外部 RAM に書いておき、読み込んだあとに残らないことを確かめる
			g.bus.write(0xA000, 0x55)
			if err := g.LoadState([]byte(tt.data)); err != nil {
				t.Fatalf("failed to load state: %v", err)
			}
			want := newStateTestGB(t, rom, 0)
			tt.want(t, want)
			wantState, _ := want.SaveState()
			gotState, _ := g.SaveState()
			if string(wantState) != string(gotState) {
				t.Errorf("wrong state after load\nwant:%s\ngot :%s", wantState, gotState)
			}
		})
	}
}

// TestGBLoadStatePartialCGB は、GBC で省いたキーが GBC の電源投入時の値になることを確かめる（白黒の GB の値にならない）。
func TestGBLoadStatePartialCGB(t *testing.T) {
	t.Parallel()

	rom := buildROM(t, 0x8000, cartridgeROMOnly, 0x00, cgbOnly)
	g := newStateTestGB(t, rom, 0)
	g.RunFrame(machine.Input{})
	if err := g.LoadState([]byte(`{"version":1}`)); err != nil {
		t.Fatalf("failed to load state: %v", err)
	}
	if g.cpu.a != 0x11 {
		t.Errorf("wrong A\nwant:%#02x\ngot :%#02x", 0x11, g.cpu.a)
	}
	for _, r := range []struct {
		addr uint16
		want byte
	}{{scAddr, 0x7F}, {vbkAddr, 0xFE}, {rpAddr, 0x3E}, {wbkAddr, 0xF8}} {
		if got := g.bus.read(r.addr); got != r.want {
			t.Errorf("wrong value of $%04X\nwant:%#02x\ngot :%#02x", r.addr, r.want, got)
		}
	}
}

// TestGBLoadStateCGBPixels は、GBC のステートの背景の FIFO にパレットと優先のビットがあっても読めること、
// パレットの番地のレジスタの使われないビット（bit 6）を落として読むことを確かめる。
func TestGBLoadStateCGBPixels(t *testing.T) {
	t.Parallel()

	g := newStateTestGB(t, buildROM(t, 0x8000, cartridgeROMOnly, 0x00, cgbOnly), 0)
	data := `{"version":1,"ppu":{"bg_fifo":"9f000000000000000000000000000000","bg_palette":{"ram":"` + strings.Repeat("00", cramSize) + `","index":255}}}`
	if err := g.LoadState([]byte(data)); err != nil {
		t.Fatalf("failed to load state: %v", err)
	}
	if got := g.bus.ppu.bg[0]; got != 0x9F {
		t.Errorf("wrong background FIFO pixel\nwant:%#02x\ngot :%#02x", 0x9F, got)
	}
	if got := g.bus.ppu.bgPalette.index; got != 0xBF {
		t.Errorf("wrong BGPI\nwant:%#02x\ngot :%#02x", 0xBF, got)
	}
}

func TestGBLoadStateError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		cartType byte
		cgbFlag  byte
		data     string
		wantErr  error
		wantMsg  string // エラーの文言に含まれる、どのキーかの手がかり
	}{
		{name: "when JSON is broken, fail", cartType: cartridgeMBC5RAMBattery, data: `{`, wantErr: errStateFormat},
		{name: "when version is missing, fail", cartType: cartridgeMBC5RAMBattery, data: `{}`, wantErr: errStateFormat},
		{name: "when version is 0, fail", cartType: cartridgeMBC5RAMBattery, data: `{"version":0}`, wantErr: errStateFormat},
		{name: "when version is newer, fail", cartType: cartridgeMBC5RAMBattery, data: `{"version":2}`, wantErr: errStateVersion},
		{name: "when hex string is broken, fail", cartType: cartridgeMBC5RAMBattery, data: `{"version":1,"bus":{"hram":"zz"}}`, wantErr: errStateFormat},
		{name: "when EI delay is out of range, fail", cartType: cartridgeMBC5RAMBattery, data: `{"version":1,"cpu":{"ei_delay":3}}`, wantErr: errStateFormat, wantMsg: "cpu.ei_delay"},
		{name: "when WRAM size is wrong, fail", cartType: cartridgeMBC5RAMBattery, data: `{"version":1,"bus":{"wram":"00"}}`, wantErr: errStateFormat, wantMsg: "bus.wram"},
		{name: "when DMG state has WRAM bank, fail", cartType: cartridgeMBC5RAMBattery, data: `{"version":1,"bus":{"wram_bank":1}}`, wantErr: errStateFormat, wantMsg: "bus.wram_bank"},
		{name: "when DMG state has VRAM bank, fail", cartType: cartridgeMBC5RAMBattery, data: `{"version":1,"ppu":{"vram_bank":1}}`, wantErr: errStateFormat, wantMsg: "ppu.vram_bank"},
		{name: "when GBC gets DMG-sized WRAM, fail", cartType: cartridgeMBC5RAMBattery, cgbFlag: cgbOnly, data: `{"version":1,"bus":{"wram":"` + strings.Repeat("00", wramSizeDMG) + `"}}`, wantErr: errStateFormat, wantMsg: "bus.wram"},
		{name: "when GBC gets DMG-sized VRAM, fail", cartType: cartridgeMBC5RAMBattery, cgbFlag: cgbOnly, data: `{"version":1,"ppu":{"vram":"` + strings.Repeat("00", vramSizeDMG) + `"}}`, wantErr: errStateFormat, wantMsg: "ppu.vram"},
		{name: "when GBC WRAM bank is out of range, fail", cartType: cartridgeMBC5RAMBattery, cgbFlag: cgbOnly, data: `{"version":1,"bus":{"wram_bank":8}}`, wantErr: errStateFormat, wantMsg: "bus.wram_bank"},
		{name: "when GBC VRAM bank is out of range, fail", cartType: cartridgeMBC5RAMBattery, cgbFlag: cgbOnly, data: `{"version":1,"ppu":{"vram_bank":2}}`, wantErr: errStateFormat, wantMsg: "ppu.vram_bank"},
		{name: "when background palette size is wrong, fail", cartType: cartridgeMBC5RAMBattery, cgbFlag: cgbOnly, data: `{"version":1,"ppu":{"bg_palette":{"ram":"00"}}}`, wantErr: errStateFormat, wantMsg: "ppu.bg_palette.ram"},
		{name: "when sprite palette size is wrong, fail", cartType: cartridgeMBC5RAMBattery, cgbFlag: cgbOnly, data: `{"version":1,"ppu":{"obj_palette":{"ram":"00"}}}`, wantErr: errStateFormat, wantMsg: "ppu.obj_palette.ram"},
		{name: "when DMG state has background attribute, fail", cartType: cartridgeMBC5RAMBattery, data: `{"version":1,"ppu":{"fetcher":{"attr":1}}}`, wantErr: errStateFormat, wantMsg: "ppu.fetcher.attr"},
		{name: "when DMG background FIFO has palette bits, fail", cartType: cartridgeMBC5RAMBattery, data: `{"version":1,"ppu":{"bg_fifo":"04000000000000000000000000000000"}}`, wantErr: errStateFormat, wantMsg: "ppu.bg_fifo[0]"},
		{name: "when GBC background FIFO has unused bits, fail", cartType: cartridgeMBC5RAMBattery, cgbFlag: cgbOnly, data: `{"version":1,"ppu":{"bg_fifo":"20000000000000000000000000000000"}}`, wantErr: errStateFormat, wantMsg: "ppu.bg_fifo[0]"},
		{name: "when GBC sprite palette number is out of range, fail", cartType: cartridgeMBC5RAMBattery, cgbFlag: cgbOnly, data: `{"version":1,"ppu":{"obj_fifo":[{"palette":8},{},{},{},{},{},{},{}]}}`, wantErr: errStateFormat, wantMsg: "ppu.obj_fifo[0].palette"},
		{name: "when sprite order is out of range, fail", cartType: cartridgeMBC5RAMBattery, data: `{"version":1,"ppu":{"obj_fifo":[{"order":10},{},{},{},{},{},{},{}]}}`, wantErr: errStateFormat, wantMsg: "ppu.obj_fifo[0].order"},
		{name: "when DMG state has VRAM DMA running, fail", cartType: cartridgeMBC5RAMBattery, data: `{"version":1,"bus":{"vdma":{"running":true}}}`, wantErr: errStateFormat, wantMsg: "bus.vdma.running"},
		{name: "when DMG state has HDMA, fail", cartType: cartridgeMBC5RAMBattery, data: `{"version":1,"bus":{"vdma":{"hblank":true}}}`, wantErr: errStateFormat, wantMsg: "bus.vdma.hblank"},
		{name: "when VRAM DMA is running with no blocks, fail", cartType: cartridgeMBC5RAMBattery, cgbFlag: cgbOnly, data: `{"version":1,"bus":{"vdma":{"running":true,"blocks":0}}}`, wantErr: errStateFormat, wantMsg: "bus.vdma.blocks"},
		{name: "when VRAM DMA blocks are out of range, fail", cartType: cartridgeMBC5RAMBattery, cgbFlag: cgbOnly, data: `{"version":1,"bus":{"vdma":{"blocks":129}}}`, wantErr: errStateFormat, wantMsg: "bus.vdma.blocks"},
		{name: "when DMG state is in double speed, fail", cartType: cartridgeMBC5RAMBattery, data: `{"version":1,"bus":{"double_speed":true}}`, wantErr: errStateFormat, wantMsg: "bus.double_speed"},
		{name: "when speed switch wait is out of range, fail", cartType: cartridgeMBC5RAMBattery, cgbFlag: cgbOnly, data: `{"version":1,"bus":{"speed_switch_wait":2051}}`, wantErr: errStateFormat, wantMsg: "bus.speed_switch_wait"},
		{name: "when DMG state freezes PPU access, fail", cartType: cartridgeMBC5RAMBattery, data: `{"version":1,"ppu":{"frozen_access":1}}`, wantErr: errStateFormat, wantMsg: "ppu.frozen_access"},
		{name: "when PPU frozen access is out of range, fail", cartType: cartridgeMBC5RAMBattery, cgbFlag: cgbOnly, data: `{"version":1,"ppu":{"frozen_access":3}}`, wantErr: errStateFormat, wantMsg: "ppu.frozen_access"},
		{name: "when undocumented registers size is wrong, fail", cartType: cartridgeMBC5RAMBattery, cgbFlag: cgbOnly, data: `{"version":1,"bus":{"undocumented":"00"}}`, wantErr: errStateFormat, wantMsg: "bus.undocumented"},
		{name: "when DMA index is past the end, fail", cartType: cartridgeMBC5RAMBattery, data: `{"version":1,"bus":{"dma":{"index":161}}}`, wantErr: errStateFormat, wantMsg: "bus.dma.index"},
		{name: "when PPU line is out of range, fail", cartType: cartridgeMBC5RAMBattery, data: `{"version":1,"ppu":{"line":154}}`, wantErr: errStateFormat, wantMsg: "ppu.line"},
		{name: "when too many sprites, fail", cartType: cartridgeMBC5RAMBattery, data: `{"version":1,"ppu":{"objs":[{},{},{},{},{},{},{},{},{},{},{}]}}`, wantErr: errStateFormat, wantMsg: "ppu.objs"},
		{name: "when duty is out of range, fail", cartType: cartridgeMBC5RAMBattery, data: `{"version":1,"apu":{"ch1":{"duty":4}}}`, wantErr: errStateFormat, wantMsg: "apu.ch1.duty"},
		{name: "when wave RAM size is wrong, fail", cartType: cartridgeMBC5RAMBattery, data: `{"version":1,"apu":{"ch3":{"ram":"00"}}}`, wantErr: errStateFormat, wantMsg: "apu.ch3.ram"},
		{name: "when cartridge RAM size is wrong, fail", cartType: cartridgeMBC5RAMBattery, data: `{"version":1,"cartridge":{"ram":"00"}}`, wantErr: errStateFormat, wantMsg: "cartridge.ram"},
		{name: "when state is for another MBC, fail", cartType: cartridgeMBC5RAMBattery, data: `{"version":1,"cartridge":{"mbc1":{}}}`, wantErr: errCartridgeState, wantMsg: "cartridge.mbc1"},
		{name: "when MBC registers are null, fail", cartType: cartridgeMBC5RAMBattery, data: `{"version":1,"cartridge":{"mbc5":null}}`, wantErr: errStateFormat, wantMsg: "cartridge.mbc5"},
		{name: "when MBC5 ROM bank is out of range, fail", cartType: cartridgeMBC5RAMBattery, data: `{"version":1,"cartridge":{"mbc5":{"rom_bank":512}}}`, wantErr: errStateFormat, wantMsg: "cartridge.mbc5.rom_bank"},
		{name: "when MBC1 bank1 is out of range, fail", cartType: cartridgeMBC1, data: `{"version":1,"cartridge":{"mbc1":{"bank1":32}}}`, wantErr: errStateFormat, wantMsg: "cartridge.mbc1.bank1"},
		{name: "when MBC3 ROM bank is 0, fail", cartType: cartridgeMBC3TimerBattery, data: `{"version":1,"cartridge":{"mbc3":{"rom_bank":0}}}`, wantErr: errStateFormat, wantMsg: "cartridge.mbc3.rom_bank"},
		{name: "when MBC3 clock is null though cartridge has clock, fail", cartType: cartridgeMBC3TimerBattery, data: `{"version":1,"cartridge":{"mbc3":{"clock":null}}}`, wantErr: errStateFormat, wantMsg: "cartridge.mbc3.clock"},
		{name: "when MBC3 state has clock though cartridge has none, fail", cartType: cartridgeMBC3, data: `{"version":1,"cartridge":{"mbc3":{"rom_bank":1,"clock":{}}}}`, wantErr: errCartridgeState, wantMsg: "cartridge.mbc3.clock"},
		{name: "when ROM-only cartridge gets MBC state, fail", cartType: cartridgeROMOnly, data: `{"version":1,"cartridge":{"mbc5":{}}}`, wantErr: errCartridgeState, wantMsg: "cartridge.mbc5"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rom := stateTestROM(t, tt.cartType, ramCodeOf(tt.cartType))
			rom[headerCGBFlag] = tt.cgbFlag
			rom[headerChecksum] = headerChecksumOf(rom)
			g := newStateTestGB(t, rom, 0)
			g.RunFrame(machine.Input{})
			before, _ := g.SaveState()
			err := g.LoadState([]byte(tt.data))
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
			if !strings.Contains(fmt.Sprint(err), tt.wantMsg) {
				t.Errorf("wrong error message, want it to contain %q\ngot:%v", tt.wantMsg, err)
			}
			// 失敗したときは状態を変えない
			if after, _ := g.SaveState(); string(before) != string(after) {
				t.Error("state changed after failed load")
			}
		})
	}
}

// ramCodeOf は TestGBLoadStateError で使う外部 RAM の大きさ（$0149）を返す。MBC5+RAM+電池だけ 8KB、ほかは RAM なし。
func ramCodeOf(cartType byte) byte {
	if cartType == cartridgeMBC5RAMBattery {
		return 0x02
	}
	return 0x00
}

func TestGBStateBatteryDirty(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		cartType byte
		ramCode  byte
	}{
		{name: "when MBC1 with battery is loaded, RAM is to be written to .sav", cartType: cartridgeMBC1RAMBattery, ramCode: 0x02},
		{name: "when MBC3 with clock is loaded, RAM and clock are to be written to .sav", cartType: cartridgeMBC3TimerRAMBattery, ramCode: 0x02},
		{name: "when MBC3 with RAM and battery but no clock is loaded, RAM is to be written to .sav", cartType: cartridgeMBC3RAMBattery, ramCode: 0x02},
		{name: "when MBC3 with clock but no RAM is loaded, clock is to be written to .sav", cartType: cartridgeMBC3TimerBattery, ramCode: 0x00},
		{name: "when MBC5 with battery is loaded, RAM is to be written to .sav", cartType: cartridgeMBC5RAMBattery, ramCode: 0x02},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newStateTestGB(t, stateTestROM(t, tt.cartType, tt.ramCode), 0)
			data, err := g.SaveState()
			if err != nil {
				t.Fatalf("failed to save state: %v", err)
			}
			b := g.bus.cart.battery()
			b.snapshot() // 書き換わった印を消す
			if err := g.LoadState(data); err != nil {
				t.Fatalf("failed to load state: %v", err)
			}
			if !b.changed() {
				t.Error("wrong battery changed, want true after loading state")
			}
		})
	}
}

func TestGBSaveStateFormat(t *testing.T) {
	t.Parallel()

	g := newStateTestGB(t, stateTestROM(t, cartridgeMBC5RAMBattery, 0x02), 0)
	data, err := g.SaveState()
	if err != nil {
		t.Fatalf("failed to save state: %v", err)
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("failed to parse state: %v", err)
	}
	keys := make([]string, 0, len(got))
	for k := range got {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	if want := []string{"apu", "bus", "cartridge", "cpu", "ppu", "version"}; !slices.Equal(keys, want) {
		t.Errorf("wrong top-level keys\nwant:%v\ngot :%v", want, keys)
	}
	if string(got["version"]) != "1" {
		t.Errorf("wrong version, want: 1, got: %s", got["version"])
	}
}
