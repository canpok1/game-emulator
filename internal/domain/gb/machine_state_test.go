package gb

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"unsafe"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// stateSkipFields は状態に入れないフィールド（gb からのパス）と、その理由。
var stateSkipFields = map[string]string{
	"gb.frameCycles":            "RunFrame の中だけ数える。RunFrame から返るときは 0",
	"gb.checksum":               "ROM の中身",
	"gb.bus.ppu.frame":          "描いている画面。読み込んだ次のフレームで描き直される",
	"gb.bus.ppu.frameReady":     "RunFrame の中だけ立つ。RunFrame から返るときは下ろしている",
	"gb.bus.apu.sampler":        "音を間引く途中経過。読み込んだあとも鳴らしている続きのまま使う",
	"gb.bus.joypad.buttons":     "読み込んだ次の RunFrame で入れ直す",
	"gb.bus.joypad.dpad":        "読み込んだ次の RunFrame で入れ直す",
	"gb.bus.apu.ch1.length.max": "チャンネルで決まる定数",
	"gb.bus.apu.ch2.length.max": "チャンネルで決まる定数",
	"gb.bus.apu.ch3.length.max": "チャンネルで決まる定数",
	"gb.bus.apu.ch4.length.max": "チャンネルで決まる定数",
	"gb.bus.cart.rom":           "ROM の中身",
	"gb.bus.cart.romMask":       "ROM の大きさで決まる",
	"gb.bus.cart.rumble":        "カートリッジの種類で決まる",
	"gb.bus.cart.hasBattery":    "カートリッジの種類で決まる",
	"gb.bus.cart.ram.battery":   "カートリッジの種類で決まる",
	"gb.bus.cart.ram.dirty":     "読み込むと .sav に書き戻す印を付ける（TestGBStateBatteryDirty）",
	"gb.bus.cart.clockDirty":    "読み込むと .sav に書き戻す印を付ける（TestGBStateBatteryDirty）",
	"gb.bus.cart.now":           "いまの時刻を返す関数（外から渡す）",
	"gb.bus.ppu.objs":           "TestGBStateAllFields で長さを合わせて別に確かめる",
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
	}{
		{name: "when ROM only, restore all fields", cartType: cartridgeROMOnly},
		{name: "when MBC1 with RAM, restore all fields including MBC registers", cartType: cartridgeMBC1RAMBattery, ramCode: 0x02},
		{name: "when MBC3 with clock, restore all fields including clock", cartType: cartridgeMBC3TimerRAMBattery, ramCode: 0x03},
		{name: "when MBC5 with RAM, restore all fields including MBC registers", cartType: cartridgeMBC5RAMBattery, ramCode: 0x03},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rom := stateTestROM(t, tt.cartType, tt.ramCode)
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

// stateTestProgram は、画面・音・タイマー・外部 RAM を動かしながら回り続けるプログラム（$0150 から）。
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
	0x18, 0xF4, // JR loop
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
		want func(g *gb) // 電源を入れた直後の GB を、読み込んだあとに期待する状態にする
	}{
		{name: "when only version is given, become power-on state", data: `{"version":1}`, want: func(*gb) {}},
		{
			name: "when unknown keys are given, ignore them",
			data: `{"version":1,"unknown":1,"cpu":{"unknown":2,"registers":{"a":5}}}`,
			want: func(g *gb) { g.cpu.a = 5 },
		},
		{
			name: "when part of keys are given, others become power-on values",
			data: `{"version":1,"ppu":{"scx":10},"apu":{"nr50":3},"cartridge":{"mbc5":{"rom_bank":4}}}`,
			want: func(g *gb) {
				g.bus.ppu.scx = 10
				g.bus.apu.nr50 = 3
				c, _ := g.bus.cart.(*mbc5)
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
			if err := g.LoadState([]byte(tt.data)); err != nil {
				t.Fatalf("failed to load state: %v", err)
			}
			want := newStateTestGB(t, rom, 0)
			tt.want(want)
			wantState, _ := want.SaveState()
			gotState, _ := g.SaveState()
			if string(wantState) != string(gotState) {
				t.Errorf("wrong state after load\nwant:%s\ngot :%s", wantState, gotState)
			}
		})
	}
}

func TestGBLoadStateError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		data    string
		wantErr error
		wantMsg string // エラーの文言に含まれる、どのキーかの手がかり
	}{
		{name: "when JSON is broken, fail", data: `{`, wantErr: errStateFormat},
		{name: "when version is missing, fail", data: `{}`, wantErr: errStateFormat},
		{name: "when version is newer, fail", data: `{"version":2}`, wantErr: errStateVersion},
		{name: "when WRAM size is wrong, fail", data: `{"version":1,"bus":{"wram":"00"}}`, wantErr: errStateFormat, wantMsg: "bus.wram"},
		{name: "when PPU line is out of range, fail", data: `{"version":1,"ppu":{"line":154}}`, wantErr: errStateFormat, wantMsg: "ppu.line"},
		{name: "when too many sprites, fail", data: `{"version":1,"ppu":{"objs":[{},{},{},{},{},{},{},{},{},{},{}]}}`, wantErr: errStateFormat, wantMsg: "ppu.objs"},
		{name: "when duty is out of range, fail", data: `{"version":1,"apu":{"ch1":{"duty":4}}}`, wantErr: errStateFormat, wantMsg: "apu.ch1.duty"},
		{name: "when wave RAM size is wrong, fail", data: `{"version":1,"apu":{"ch3":{"ram":"00"}}}`, wantErr: errStateFormat, wantMsg: "apu.ch3.ram"},
		{name: "when cartridge RAM size is wrong, fail", data: `{"version":1,"cartridge":{"ram":"00"}}`, wantErr: errStateFormat, wantMsg: "cartridge.ram"},
		{name: "when state is for another MBC, fail", data: `{"version":1,"cartridge":{"mbc1":{}}}`, wantErr: errCartridgeState},
		{name: "when MBC5 ROM bank is out of range, fail", data: `{"version":1,"cartridge":{"mbc5":{"rom_bank":512}}}`, wantErr: errStateFormat, wantMsg: "cartridge.mbc5.rom_bank"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newStateTestGB(t, stateTestROM(t, cartridgeMBC5RAMBattery, 0x02), 0)
			g.RunFrame(machine.Input{})
			before, _ := g.SaveState()
			err := g.LoadState([]byte(tt.data))
			if !errors.Is(err, tt.wantErr) || !strings.Contains(fmt.Sprint(err), tt.wantMsg) {
				t.Errorf("wrong error\nwant:%v (%v)\ngot :%v", tt.wantErr, tt.wantMsg, err)
			}
			// 失敗したときは状態を変えない
			if after, _ := g.SaveState(); string(before) != string(after) {
				t.Error("state changed after failed load")
			}
		})
	}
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
