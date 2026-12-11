package nes

import (
	"bytes"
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

// testProgramROMHash は buildProgramROM の PRG-ROM と CHR-ROM をつなげたものの SHA-256（nes-go の rom_sha256 の決め方）。
const testProgramROMHash = "91d1dfa47dc13b0b1de95d872fdbe872521048b5d2ebea82f5e7200d8ffa484f"

// stateSkipFields は状態に入れないフィールド（nes からのパス）と、その理由。
var stateSkipFields = map[string]string{
	"nes.audio":                     "RunFrame が返す音の置き場所",
	"nes.cpu.trace":                 "実行ログ",
	"nes.cpu.cycles":                "命令の中で数えるサイクル数。状態は命令の切れ目で保存する",
	"nes.cpu.pollPrev":              "命令の中の割り込みの判定。命令の終わりで pending にまとめる",
	"nes.cpu.pollCur":               "命令の中の割り込みの判定。命令の終わりで pending にまとめる",
	"nes.cpu.pollFirst":             "命令の中の割り込みの判定。命令の終わりで pending にまとめる",
	"nes.cpu.branchPoll":            "命令の中の割り込みの判定。命令の終わりで pending にまとめる",
	"nes.ppuSkipEnd":                "命令の中だけ立つ。命令の切れ目では読み書きのあとのドットまで進めている",
	"nes.cpu.nmiLevel":              "命令の切れ目では nmi_line と同じ",
	"nes.ppu.vblankSuppressed":      "$2002 を読んだ同じ CPU サイクルの中で次のドットに使って下ろす",
	"nes.ppu.busALE":                "ドットの初めに決めて、そのドットの中だけ使う",
	"nes.ppu.busRead":               "ドットの初めに決めて、そのドットの中だけ使う",
	"nes.frameReady":                "命令の中だけ立つ。step から戻るときは frameEnded に移している",
	"nes.cpu.resetPC":               "nestest の自動実行用",
	"nes.cpu.hasResetPC":            "nestest の自動実行用",
	"nes.ppu.frame":                 "描いている画面。読み込んだ次のフレームで描き直される",
	"nes.apu.sampler":               "音を間引く途中経過。読み込んだあとも鳴らしている続きのまま使う",
	"nes.apu.pulse1.onesComplement": "矩形波 1 か 2 かで決まる定数",
	"nes.apu.pulse2.onesComplement": "矩形波 1 か 2 かで決まる定数",
	"nes.apu.dmc.timerReloaded":     "そのサイクルの書き込みだけが見る。次のサイクルの初めに下りる",
	"nes.bus.dmaCycles":             "命令の中だけ数える。step から戻るときは 0",
	"nes.bus.lastCycleRead":         "DMA で止まったあいだだけ使う。命令の切れ目では常に false",
	"nes.bus.lastReadAddr":          "DMA で止まったあいだだけ使う。命令の切れ目では意味を持たない",
	"nes.bus.cart.header":           "ROM の中身",
	"nes.bus.cart.prgROM":           "ROM の中身",
	"nes.bus.cart.chrWritable":      "ROM の中身",
	"nes.bus.cart.hash":             "ROM の中身",
	"nes.bus.pads[0].pressed":       "読み込んだ次の RunFrame で入れ直す",
	"nes.bus.pads[1].pressed":       "読み込んだ次の RunFrame で入れ直す",
}

// walkState は v の中の値を、stateSkipFields とバス・interface を除いて 1 つずつ visit に渡す。
// ポインタはたどる。バイトのスライスと配列は 1 つの値として渡す。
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
	case reflect.Interface, reflect.Func, reflect.Map, reflect.Chan:
		// 部品どうしのつながり
	default:
		visit(path, v)
	}
}

// fillState は状態に入るすべての値を value（bool は true、バイト列は全バイト value）にする。
// 1 はどのキーでも範囲に入る。
func fillState(t *testing.T, n *nes, value int) {
	t.Helper()

	walkState(t, reflect.ValueOf(n), "nes", func(_ string, v reflect.Value) {
		w := reflect.NewAt(v.Type(), unsafe.Pointer(v.UnsafeAddr())).Elem() // 非公開のフィールドに書くため
		switch w.Kind() {
		case reflect.Bool:
			w.SetBool(true)
		case reflect.Int, reflect.Int64:
			w.SetInt(int64(value))
		case reflect.Uint8, reflect.Uint16, reflect.Uint64:
			w.SetUint(uint64(value))
		case reflect.Array, reflect.Slice:
			for i := range w.Len() {
				w.Index(i).SetUint(uint64(value))
			}
		default:
			t.Fatalf("failed to fill state, unknown kind; kind: %v", w.Kind())
		}
	})
}

// collectState は状態に入る値をパスごとの文字列にする。
func collectState(t *testing.T, n *nes) map[string]string {
	t.Helper()

	values := map[string]string{}
	walkState(t, reflect.ValueOf(n), "nes", func(path string, v reflect.Value) {
		values[path] = fmt.Sprint(v)
	})
	return values
}

// newStateTestNES は CHR-RAM のカートリッジ（chr_ram を状態に入れる）を差した NES を作る。
func newStateTestNES(t *testing.T) *nes {
	t.Helper()

	cart, err := newCartridge(buildROM(t, 2, 0, 0, 0))
	if err != nil {
		t.Fatalf("failed to create cartridge: %v", err)
	}
	return newNES(cart, 0)
}

func TestNESStateAllFields(t *testing.T) {
	t.Parallel()

	// 部品にフィールドを足して状態に入れ忘れると、読み込んだあとにその値が戻らずここで失敗する。
	// 状態に入れないフィールドは stateSkipFields に理由と一緒に書く
	src := newStateTestNES(t)
	fillState(t, src, 1)
	data, err := src.SaveState()
	if err != nil {
		t.Fatalf("failed to save state: %v", err)
	}
	// 読み込む側は別の値で埋めておき、電源を入れた直後の値がたまたま 1 のフィールドも入れ忘れを見つけられるようにする
	dst := newStateTestNES(t)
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
}

func TestNESStateContinue(t *testing.T) {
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

			src := newTestNES(t, tt.sampleRate)
			for i := range tt.saveAfter {
				src.RunFrame(machine.Input{Pads: [4]machine.Buttons{inputs[i]}})
			}
			data, err := src.SaveState()
			if err != nil {
				t.Fatalf("failed to save state: %v", err)
			}
			dst := newTestNES(t, tt.sampleRate)
			dst.RunFrame(machine.Input{}) // 読み込む前の状態が残らないことも確かめる
			if err := dst.LoadState(data); err != nil {
				t.Fatalf("failed to load state: %v", err)
			}

			for i := tt.saveAfter; i < len(inputs); i++ {
				in := machine.Input{Pads: [4]machine.Buttons{inputs[i]}}
				want := src.RunFrame(in).Frame.Pix
				got := dst.RunFrame(in).Frame.Pix
				if !reflect.DeepEqual(want, got) {
					t.Fatalf("wrong frame after load; frame: %v", i)
				}
				wantState, _ := src.SaveState()
				gotState, _ := dst.SaveState()
				checkEqual(t, fmt.Sprintf("state after frame %v", i), string(wantState), string(gotState))
			}
		})
	}
}

func TestNESLoadStatePartial(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		data   string
		chrRAM bool         // CHR-RAM のカートリッジで読み込むか
		want   func(n *nes) // 電源を入れた直後の NES を、読み込んだあとに期待する状態にする
	}{
		{
			name: "when only version is given, become power-on state",
			data: `{"version":1}`,
			want: func(*nes) {},
		},
		{
			name: "when unknown keys are given, ignore them",
			data: `{"version":1,"unknown":1,"cpu":{"unknown":2,"registers":{"a":5}}}`,
			want: func(n *nes) { n.cpu.a = 5 },
		},
		{
			name: "when part of keys are given, others become power-on values",
			data: `{"version":1,"ppu":{"dot":10},"bus":{"pad_strobe":true}}`,
			want: func(n *nes) {
				n.ppu.dot = 10
				n.bus.padStrobe = true
			},
		},
		{
			// nes-go の状態のファイルには無い、省略できるキー
			name: "when optional keys are given, load them",
			data: `{"version":1,"cpu":{"interrupt_poll":{"nmi":true,"irq":true},"jammed":true},"bus":{"open_bus":64,"oam_dma_pending":true,"oam_dma_page":2},"ppu":{"ignore_writes":true,"io_latch_decay":[1,2,3,4,5,1,2,3],"sprite_evaluation":{"secondary_oam":"` + strings.Repeat("11", secondaryOAMSize) + `","buffer":34,"secondary_oam_address":5,"secondary_oam_full":true,"step":2,"ninth_found":true,"oamaddr_wrapped":true,"sprite_zero_found":true,"reset_delay":2},"sprite_fetch":{"y":1,"tile":2,"attribute":3},"sprite_zero_hit_pending":true,"address_bus":{"address":4660,"octal_latch":86},"data_access":{"read":64,"write":8,"value":7,"v_update_delay":3},"mask_delay":{"mask":24,"dots":2},"oam_corruption":{"row":5}}}`,
			want: func(n *nes) {
				for i := range n.ppu.eval.secondary {
					n.ppu.eval.secondary[i] = 0x11
				}
				n.ppu.eval.buffer, n.ppu.eval.addr, n.ppu.eval.full, n.ppu.eval.step = 0x22, 5, true, 2
				n.ppu.eval.ninthFound, n.ppu.eval.wrapped, n.ppu.eval.zeroFound = true, true, true
				n.ppu.eval.resetDelay = 2
				n.ppu.sprites.fetchY, n.ppu.sprites.fetchTile, n.ppu.sprites.fetchAttribute = 1, 2, 3
				n.ppu.spriteZeroHitPending = true
				n.ppu.addressBus, n.ppu.octalLatch = 0x1234, 0x56
				n.ppu.data = ppuDataAccess{read: 0x40, write: 0x08, value: 7}
				n.ppu.vUpdateDelay = 3
				n.ppu.maskPending, n.ppu.maskDelay = 0x18, 2
				n.ppu.oamCorruption = oamCorruption{pending: true, row: 5}
				n.ppu.ignoreWrites = true
				n.ppu.ioLatchDecay = [8]uint8{1, 2, 3, 4, 5, 1, 2, 3}
				n.cpu.pending = interruptPoll{nmi: true, irq: true}
				n.cpu.jammed = true
				n.bus.openBus = 0x40
				n.bus.oamDMAPending, n.bus.oamDMAPage = true, 0x02
			},
		},
		{
			// 前の版の状態のファイル：interrupt_poll が無ければ、読み込んだ時点の線と I（irq_poll_i があればその I）で決める
			name: "when interrupt_poll is missing, decide pending interrupts from lines and irq_poll_i",
			data: `{"version":1,"cpu":{"registers":{"p":36},"nmi_pending":true,"irq_line":true,"irq_poll_i":0}}`,
			want: func(n *nes) {
				n.cpu.p = 0x24
				n.cpu.shouldNMI, n.cpu.irqLine = true, true
				n.cpu.pending = interruptPoll{nmi: true, irq: true}
			},
		},
		{
			name: "when interrupt_poll and irq_poll_i are missing, mask IRQ with I",
			data: `{"version":1,"cpu":{"registers":{"p":36},"irq_line":true}}`,
			want: func(n *nes) {
				n.cpu.p = 0x24
				n.cpu.irqLine = true
			},
		},
		{
			// nes-go の状態のファイルの rom_sha256 が buildProgramROM の PRG-ROM と CHR-ROM の SHA-256 と同じなら読める
			name: "when nes-go rom_sha256 matches cartridge, load it",
			data: `{"version":1,"rom_sha256":"` + testProgramROMHash + `"}`,
			want: func(*nes) {},
		},
		{
			// カートリッジの RAM も電源を入れた直後（0）に戻る
			name:   "when CHR-RAM and PRG-RAM are not given, they become zero",
			data:   `{"version":1}`,
			chrRAM: true,
			want:   func(*nes) {},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			newNES := newTestNESInternal
			if tt.chrRAM {
				newNES = newStateTestNES
			}
			n := newNES(t)
			n.RunFrame(machine.Input{})
			n.RunFrame(machine.Input{})
			n.bus.cart.chr[0] ^= 0xFF // CHR-ROM なら書き換えても状態に入らない
			n.bus.cart.prgRAM[0] = 0x12
			if err := n.LoadState([]byte(tt.data)); err != nil {
				t.Fatalf("failed to load state: %v", err)
			}
			want := newNES(t)
			// ignore_writes が無ければ、PPU は電源投入直後の書き込みを無視する期間を過ぎたものとする
			want.ppu.ignoreWrites = false
			// io_latch_decay が無ければ、I/O ラッチの全ビットを入れ直した直後とする
			want.ppu.ioLatchDecay = fullIOLatchDecay()
			// sprite_evaluation が無ければ、スプライト評価を始める前とする
			want.ppu.eval = initialSpriteEvaluation()
			tt.want(want)
			checkEqual(t, "state", stateJSON(t, want), stateJSON(t, n))
		})
	}
}

func TestNESSaveStateOptionalKeys(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		setup    func(n *nes)
		wantKeys map[string]bool // キー（cpu.jammed など）があるか
	}{
		{
			name: "when optional values are zero, omit their keys",
			setup: func(n *nes) {
				n.ppu.ignoreWrites = false
				// I/O ラッチの全ビットを入れ直した直後（キーが無いときに読み込む値）
				n.ppu.ioLatchDecay = fullIOLatchDecay()
			},
			wantKeys: map[string]bool{"cpu.irq_poll_i": false, "cpu.interrupt_poll": false, "cpu.jammed": false, "bus.open_bus": false, "bus.oam_dma_pending": false, "bus.oam_dma_page": false, "ppu.ignore_writes": false, "ppu.io_latch_decay": false, "ppu.sprite_evaluation": false, "ppu.sprite_fetch": false, "ppu.sprite_zero_hit_pending": false, "ppu.address_bus": false, "ppu.data_access": false, "ppu.mask_delay": false, "ppu.oam_corruption": false},
		},
		{
			name: "when optional values are set, save their keys",
			setup: func(n *nes) {
				// IRQ の線が立っていて I が 0 でも、命令の中で判定していなければ受け付けない（前の版の判定と違うので書く）
				n.cpu.p, n.cpu.irqLine = flagR, true
				n.cpu.jammed = true
				n.bus.openBus = 0x40
				n.bus.oamDMAPending, n.bus.oamDMAPage = true, 0x02
				n.ppu.ioLatchDecay[0] = 1
				n.ppu.eval.buffer = 1
				n.ppu.sprites.fetchTile = 1
				n.ppu.spriteZeroHitPending = true
				n.ppu.vUpdateDelay = 1
				// 描画していないときに求め直すと 0 になるので、0 でなければ書く
				n.ppu.addressBus = 0x1234
				n.ppu.maskDelay = 1
				n.ppu.oamCorruption.pending = true
			},
			// 電源投入直後なので ignore_writes も入る
			wantKeys: map[string]bool{"cpu.irq_poll_i": false, "cpu.interrupt_poll": true, "cpu.jammed": true, "bus.open_bus": true, "bus.oam_dma_pending": true, "bus.oam_dma_page": true, "ppu.ignore_writes": true, "ppu.io_latch_decay": true, "ppu.sprite_evaluation": true, "ppu.sprite_fetch": true, "ppu.sprite_zero_hit_pending": true, "ppu.address_bus": true, "ppu.data_access": true, "ppu.mask_delay": true, "ppu.oam_corruption": true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			n := newTestNESInternal(t)
			tt.setup(n)
			data, err := n.SaveState()
			if err != nil {
				t.Fatalf("failed to save state: %v", err)
			}
			var s map[string]json.RawMessage
			if err := json.Unmarshal(data, &s); err != nil {
				t.Fatalf("failed to parse state: %v", err)
			}
			for key, want := range tt.wantKeys {
				part, name, _ := strings.Cut(key, ".")
				var fields map[string]json.RawMessage
				if err := json.Unmarshal(s[part], &fields); err != nil {
					t.Fatalf("failed to parse state; key: %v: %v", part, err)
				}
				_, got := fields[name]
				checkEqual(t, key, want, got)
			}
		})
	}
}

func TestNESStateSpriteZeroSlot(t *testing.T) {
	t.Parallel()

	// 先頭の枠がすべて 0 でもスプライト0なら、枠を書いて読み込み直すとスプライト0のまま戻る
	src := newTestNESInternal(t)
	src.ppu.sprites.zero = true
	data, err := src.SaveState()
	if err != nil {
		t.Fatalf("failed to save state: %v", err)
	}
	dst := newTestNESInternal(t)
	if err := dst.LoadState(data); err != nil {
		t.Fatalf("failed to load state: %v", err)
	}
	checkEqual(t, "sprite zero", true, dst.ppu.sprites.zero)
	checkEqual(t, "line sprites", src.ppu.sprites.lines, dst.ppu.sprites.lines)
}

func TestNESLoadStateError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		data    string
		chrRAM  bool // CHR-RAM のカートリッジで読み込むか
		wantErr error
		wantMsg string // エラーの文言に含まれるキー
	}{
		{name: "when data is not JSON, fail", data: "not json", wantErr: errStateFormat},
		{name: "when data is empty, fail", data: "", wantErr: errStateFormat},
		{name: "when version is missing, fail", data: `{"cpu":{}}`, wantErr: errStateFormat, wantMsg: "version"},
		{name: "when version is newer, fail", data: `{"version":2}`, wantErr: errStateVersion},
		{name: "when value has wrong type, fail", data: `{"version":1,"cpu":{"registers":{"a":"x"}}}`, wantErr: errStateFormat},
		{name: "when bytes are not hex, fail", data: `{"version":1,"bus":{"wram":"zz"}}`, wantErr: errStateFormat},
		{name: "when dot is out of range, fail", data: `{"version":1,"ppu":{"dot":341}}`, wantErr: errStateFormat, wantMsg: "ppu.dot"},
		{name: "when scanline is out of range, fail", data: `{"version":1,"ppu":{"scanline":262}}`, wantErr: errStateFormat, wantMsg: "ppu.scanline"},
		{name: "when fine X is out of range, fail", data: `{"version":1,"ppu":{"internal_registers":{"x":8}}}`, wantErr: errStateFormat, wantMsg: "internal_registers.x"},
		{name: "when OAM has wrong size, fail", data: `{"version":1,"ppu":{"sprite":{"oam":"00"}}}`, wantErr: errStateFormat, wantMsg: "ppu.sprite.oam"},
		{name: "when too many line sprites, fail", data: `{"version":1,"ppu":{"sprite":{"line_sprites":[{},{},{},{},{},{},{},{},{}]}}}`, wantErr: errStateFormat, wantMsg: "line_sprites"},
		{name: "when pulse duty is out of range, fail", data: `{"version":1,"apu":{"pulse1":{"duty":4}}}`, wantErr: errStateFormat, wantMsg: "apu.pulse1.duty"},
		{name: "when envelope volume is out of range, fail", data: `{"version":1,"apu":{"noise":{"envelope":{"volume":16}}}}`, wantErr: errStateFormat, wantMsg: "apu.noise.envelope.volume"},
		{name: "when length counters are missing one, fail", data: `{"version":1,"apu":{"length_counters":[{},{},{}]}}`, wantErr: errStateFormat, wantMsg: "length_counters"},
		{name: "when frame counter cycle is out of range, fail", data: `{"version":1,"apu":{"frame_counter":{"cycle":37283}}}`, wantErr: errStateFormat, wantMsg: "frame_counter.cycle"},
		{name: "when RAM has wrong size, fail", data: `{"version":1,"bus":{"wram":"00"}}`, wantErr: errStateFormat, wantMsg: "bus.wram"},
		{name: "when name tables are 2, fail", data: `{"version":1,"bus":{"name_tables":["",""]}}`, wantErr: errStateFormat, wantMsg: "name_tables"},
		{name: "when pad read count is out of range, fail", data: `{"version":1,"bus":{"pad_read_counts":[9,0]}}`, wantErr: errStateFormat, wantMsg: "pad_read_counts[0]"},
		{name: "when stall cycles are out of range, fail", data: `{"version":1,"bus":{"stall_cycles":1025}}`, wantErr: errStateFormat, wantMsg: "stall_cycles"},
		{name: "when I/O latch decay does not have 8 counters, fail", data: `{"version":1,"ppu":{"io_latch_decay":[1,2]}}`, wantErr: errStateFormat, wantMsg: "ppu.io_latch_decay"},
		{name: "when I/O latch decay is out of range, fail", data: `{"version":1,"ppu":{"io_latch_decay":[1,2,3,4,5,6,1,2]}}`, wantErr: errStateFormat, wantMsg: "ppu.io_latch_decay[5]"},
		{name: "when secondary OAM has wrong size, fail", data: `{"version":1,"ppu":{"sprite_evaluation":{"secondary_oam":"00"}}}`, wantErr: errStateFormat, wantMsg: "ppu.sprite_evaluation.secondary_oam"},
		{name: "when secondary OAM address is out of range, fail", data: `{"version":1,"ppu":{"sprite_evaluation":{"secondary_oam":"` + strings.Repeat("FF", secondaryOAMSize) + `","secondary_oam_address":32}}}`, wantErr: errStateFormat, wantMsg: "secondary_oam_address"},
		{name: "when PPU address bus is out of range, fail", data: `{"version":1,"ppu":{"address_bus":{"address":16384,"octal_latch":0}}}`, wantErr: errStateFormat, wantMsg: "address_bus"},
		{name: "when PPUDATA access is out of range, fail", data: `{"version":1,"ppu":{"data_access":{"read":128,"write":0,"value":0,"v_update_delay":0}}}`, wantErr: errStateFormat, wantMsg: "data_access.read"},
		{name: "when v update delay is out of range, fail", data: `{"version":1,"ppu":{"data_access":{"read":0,"write":0,"value":0,"v_update_delay":5}}}`, wantErr: errStateFormat, wantMsg: "v_update_delay"},
		{name: "when PPUMASK delay is out of range, fail", data: `{"version":1,"ppu":{"mask_delay":{"mask":0,"dots":4}}}`, wantErr: errStateFormat, wantMsg: "mask_delay.dots"},
		{name: "when OAM corruption row is out of range, fail", data: `{"version":1,"ppu":{"oam_corruption":{"row":32}}}`, wantErr: errStateFormat, wantMsg: "oam_corruption.row"},
		{name: "when secondary OAM reset delay is out of range, fail", data: `{"version":1,"ppu":{"sprite_evaluation":{"secondary_oam":"` + strings.Repeat("FF", secondaryOAMSize) + `","reset_delay":3}}}`, wantErr: errStateFormat, wantMsg: "reset_delay"},
		{name: "when sprite evaluation step is out of range, fail", data: `{"version":1,"ppu":{"sprite_evaluation":{"secondary_oam":"` + strings.Repeat("FF", secondaryOAMSize) + `","step":4}}}`, wantErr: errStateFormat, wantMsg: "sprite_evaluation.step"},
		{name: "when PPU delay is out of range, fail", data: `{"version":1,"nes":{"ppu_delay_cycle":8}}`, wantErr: errStateFormat, wantMsg: "ppu_delay_cycle"},
		{name: "when CPU cycles before is negative, fail", data: `{"version":1,"nes":{"cpu_before_cycle":-1}}`, wantErr: errStateFormat, wantMsg: "cpu_before_cycle"},
		{name: "when CHR-ROM cartridge gets CHR-RAM, fail", data: `{"version":1,"bus":{"chr_ram":"00"}}`, wantErr: errStateFormat, wantMsg: "bus.chr_ram"},
		{name: "when nes-go rom_sha256 is for another ROM, fail", data: `{"version":1,"rom_sha256":"00"}`, wantErr: machine.ErrStateForAnotherROM, wantMsg: "rom_sha256"},
		{name: "when bytes have odd length, fail", data: `{"version":1,"bus":{"wram":"0"}}`, wantErr: errStateFormat},
		{name: "when CPU cycles are negative, fail", data: `{"version":1,"nes":{"cpu_cycle":-1}}`, wantErr: errStateFormat, wantMsg: "nes.cpu_cycle"},
		{name: "when VRAM address is over 15 bits, fail", data: `{"version":1,"ppu":{"internal_registers":{"v":32768}}}`, wantErr: errStateFormat, wantMsg: "internal_registers.v"},
		{name: "when write toggle is over 1, fail", data: `{"version":1,"ppu":{"internal_registers":{"w":2}}}`, wantErr: errStateFormat, wantMsg: "internal_registers.w"},
		{name: "when next attribute is over 3, fail", data: `{"version":1,"ppu":{"background":{"next_attribute":4}}}`, wantErr: errStateFormat, wantMsg: "next_attribute"},
		{name: "when triangle step is over 31, fail", data: `{"version":1,"apu":{"triangle":{"step":32}}}`, wantErr: errStateFormat, wantMsg: "apu.triangle.step"},
		{name: "when pulse timer is over 11 bits, fail", data: `{"version":1,"apu":{"pulse2":{"timer_period":2048}}}`, wantErr: errStateFormat, wantMsg: "apu.pulse2.timer_period"},
		{name: "when DMC output level is over 127, fail", data: `{"version":1,"apu":{"dmc":{"output_level":128}}}`, wantErr: errStateFormat, wantMsg: "apu.dmc.output_level"},
		{name: "when DMC bits remaining is over 8, fail", data: `{"version":1,"apu":{"dmc":{"bits_remaining":9}}}`, wantErr: errStateFormat, wantMsg: "apu.dmc.bits_remaining"},
		{name: "when noise shift is over 15 bits, fail", data: `{"version":1,"apu":{"noise":{"shift":32768}}}`, wantErr: errStateFormat, wantMsg: "apu.noise.shift"},
		{name: "when $4017 write delay is over 4, fail", data: `{"version":1,"apu":{"frame_counter":{"write_delay":5}}}`, wantErr: errStateFormat, wantMsg: "write_delay"},
		{name: "when name table has wrong size, fail", data: `{"version":1,"bus":{"name_tables":["","","",""]}}`, wantErr: errStateFormat, wantMsg: "name_tables[0]"},
		{name: "when palette has wrong size, fail", data: `{"version":1,"bus":{"palettes":"00"}}`, wantErr: errStateFormat, wantMsg: "bus.palettes"},
		{name: "when CHR-RAM has wrong size, fail", data: `{"version":1,"bus":{"chr_ram":"00"}}`, chrRAM: true, wantErr: errStateFormat, wantMsg: "bus.chr_ram"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			n := newTestNESInternal(t)
			if tt.chrRAM {
				n = newStateTestNES(t)
			}
			n.RunFrame(machine.Input{})
			before := stateJSON(t, n)

			err := n.LoadState([]byte(tt.data))
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
			if !strings.Contains(err.Error(), tt.wantMsg) {
				t.Errorf("wrong error message\nwant:contains %#v\ngot :%v", tt.wantMsg, err)
			}
			// 失敗したときは状態を変えない
			checkEqual(t, "state", before, stateJSON(t, n))
		})
	}
}

func TestNESSaveStateFormat(t *testing.T) {
	t.Parallel()

	data, err := newStateTestNES(t).SaveState()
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
	checkEqual(t, "keys", "[apu bus cpu nes ppu version]", fmt.Sprint(keys))
	// キーは nes-go の状態のファイルと同じ（外側の format・rom_sha256 はエミュレータの機能が付ける）。
	// 部品の中のキーがすべて読み書きされることは TestNESStateAllFields、nes-go の中身と同じ形かはここで一部を確かめる
	tests := []struct {
		name string
		key  string
		want string
	}{
		{name: "when saved, version is 1", key: "version", want: "1"},
		{name: "when saved after power-on, PPU delay is 7", key: "nes", want: `{"ppu_delay_cycle":7,"cpu_before_cycle":0,"frame_ended":false,"cpu_cycle":0}`},
		{name: "when saved after power-on, CPU waits reset", key: "cpu", want: `{"registers":{"a":0,"x":0,"y":0,"s":253,"p":36,"pc":0},"reset_pending":true,"nmi_pending":false,"irq_line":false,"nmi_line":false}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var compact bytes.Buffer
			if err := json.Compact(&compact, got[tt.key]); err != nil {
				t.Fatalf("failed to compact %v: %v", tt.key, err)
			}
			checkEqual(t, tt.key, tt.want, compact.String())
		})
	}
}

func stateJSON(t *testing.T, n *nes) string {
	t.Helper()

	data, err := n.SaveState()
	if err != nil {
		t.Fatalf("failed to save state: %v", err)
	}
	return string(data)
}
