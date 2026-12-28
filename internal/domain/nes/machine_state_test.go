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

// stateSkipFields は状態に入れないフィールド（nes からのパス）と、その理由。
var stateSkipFields = map[string]string{
	"nes.audio":                     "RunFrame が返す音の置き場所",
	"nes.cpu.trace":                 "実行ログ",
	"nes.cpu.cycles":                "命令の中で数えるサイクル数。状態は命令の切れ目で保存する",
	"nes.cpu.dmaCycles":             "命令の中で数えるサイクル数。状態は命令の切れ目で保存する",
	"nes.cpu.lastReadHalted":        "命令の中で、書き込みの直前の読み出しを見るだけ。次の読み出しで決め直す",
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
	"nes.ppu.hidden":                "画面を使わないフレームか。RunFrame のたびに入れ直す",
	"nes.ppu.deferredDots":          "先送りしているドット数。状態は先送りした分を計算してから保存する",
	"nes.ppu.deferLimit":            "先送りしてよいドット数。状態を戻すと 0 にして決め直す",
	"nes.apu.mixed":                 "混ぜた出力の使い回し。状態を戻すと混ぜ直す",
	"nes.apu.mixStale":              "混ぜた出力の使い回し。状態を戻すと混ぜ直す",
	"nes.cpu.operand":               "命令の中だけ使う置き場所",
	"nes.ppu.frame":                 "描いている画面。読み込んだ次のフレームで描き直される",
	"nes.apu.sampler":               "音を間引く途中経過。読み込んだあとも鳴らしている続きのまま使う",
	"nes.apu.pulse1.onesComplement": "矩形波 1 か 2 かで決まる定数",
	"nes.apu.pulse2.onesComplement": "矩形波 1 か 2 かで決まる定数",
	"nes.apu.dmc.timerReloaded":     "そのサイクルの書き込みだけが見る。次のサイクルの初めに下りる",
	"nes.bus.dmaCycles":             "命令の中だけ数える。step から戻るときは 0",
	"nes.bus.quietCycles":           "数えるだけにしてよいサイクル数。状態を戻すと 0 にして決め直す",
	"nes.bus.skippedCycles":         "数えるだけにしたサイクル数。状態は PPU・APU の時間を進めてから保存する（RunFrame の終わり）",
	"nes.bus.timeApplied":           "待ちループの検出で、変わったかだけを見る回数",
	"nes.bus.memoryWrites":          "待ちループの検出で、2 つの時点の差だけを見る回数",
	"nes.idleLoop":                  "待ちループの検出で覚えた様子。フレームをまたいで比べない",
	"nes.apu.deferredCycles":        "先送りしているサイクル数。状態は先送りした分を計算してから保存する",
	"nes.apu.deferLimit":            "先送りしてよいサイクル数。状態を戻すと決め直す",
	"nes.bus.cart.header":           "ROM の中身",
	"nes.bus.cart.prgROM":           "ROM の中身",
	"nes.bus.cart.chrWritable":      "ROM の中身",
	"nes.bus.cart.banks":            "マッパーの layout() の写し。状態を戻したあとに写し直す",
	"nes.bus.cart.mapper.banks":     "ROM の中身（NROM のバンクの配置は固定）",
	"nes.bus.cart.mapper.prgBanks":  "ROM の中身",
	"nes.bus.cart.mapper.chrBanks":  "ROM の中身",
	"nes.bus.pads[0].pressed":       "読み込んだ次の RunFrame で入れ直す",
	"nes.bus.pads[1].pressed":       "読み込んだ次の RunFrame で入れ直す",
}

// walkState は v の中の値を、stateSkipFields とバス・interface（カートリッジのマッパーは除く）を除いて 1 つずつ visit に渡す。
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
	case reflect.Interface:
		// マッパーは中身をたどる。ほかは部品どうしのつながり
		if path == "nes.bus.cart.mapper" && !v.IsNil() {
			walkState(t, v.Elem(), path, visit)
		}
	case reflect.Func, reflect.Map, reflect.Chan:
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

	tests := []struct {
		name string
		rom  func(t *testing.T) []byte
	}{
		{name: "when mapper is 0 (NROM), restore all fields", rom: func(t *testing.T) []byte { t.Helper(); return buildROM(t, 2, 0, 0, 0) }},
		{name: "when mapper is 1 (MMC1), restore all fields including mapper registers", rom: func(t *testing.T) []byte { t.Helper(); return buildMMC1ROM(t, 32, 0, 0) }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			newTestNES := func() *nes {
				cart, err := newCartridge(tt.rom(t))
				if err != nil {
					t.Fatalf("failed to create cartridge: %v", err)
				}
				return newNES(cart, 0)
			}
			// 部品にフィールドを足して状態に入れ忘れると、読み込んだあとにその値が戻らずここで失敗する。
			// 状態に入れないフィールドは stateSkipFields に理由と一緒に書く
			src := newTestNES()
			fillState(t, src, 1)
			data, err := src.SaveState()
			if err != nil {
				t.Fatalf("failed to save state: %v", err)
			}
			// 読み込む側は別の値で埋めておき、電源を入れた直後の値がたまたま 1 のフィールドも入れ忘れを見つけられるようにする
			dst := newTestNES()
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
			// バンクの配置も、戻したマッパーの状態から写し直されている
			checkEqual(t, "banks", fmt.Sprint(src.bus.cart.mapper.layout()), fmt.Sprint(dst.bus.cart.banks))
		})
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
			data: `{"version":2}`,
			want: func(*nes) {},
		},
		{
			name: "when unknown keys are given, ignore them",
			data: `{"version":2,"unknown":1,"cpu":{"unknown":2,"registers":{"a":5}}}`,
			want: func(n *nes) { n.cpu.a = 5 },
		},
		{
			name: "when part of keys are given, others become power-on values",
			data: `{"version":2,"ppu":{"dot":10},"bus":{"pad_strobe":true}}`,
			want: func(n *nes) {
				n.ppu.dot = 10
				n.bus.padStrobe = true
			},
		},
		{
			name: "when keys of circuits in progress are given, load them",
			data: `{"version":2,"cpu":{"interrupt_poll":{"nmi":true,"irq":true},"jammed":true},"bus":{"open_bus":64,"internal_bus":65,"oam_dma_pending":true,"oam_dma_page":2},"ppu":{"ignore_writes":true,"io_latch_decay":[1,2,3,4,5,1,2,3],"sprite_evaluation":{"secondary_oam":"` + strings.Repeat("11", secondaryOAMSize) + `","buffer":34,"secondary_oam_address":5,"secondary_oam_full":true,"step":2,"ninth_found":true,"oamaddr_wrapped":true,"sprite_zero_found":true,"reset_delay":2},"sprite_fetch":{"y":1,"tile":2,"attribute":3},"sprite_zero_hit_pending":true,"address_bus":{"address":4660,"octal_latch":86},"data_access":{"read":64,"write":8,"value":7,"v_update_delay":3},"mask_delay":{"mask":24,"dots":2},"oam_corruption":{"pending":true,"row":5}}}`,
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
				n.bus.internalBus = 0x41
				n.bus.oamDMAPending, n.bus.oamDMAPage = true, 0x02
			},
		},
		{
			// カートリッジの RAM も電源を入れた直後（0）に戻る
			name:   "when CHR-RAM and PRG-RAM are not given, they become zero",
			data:   `{"version":2}`,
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
			tt.want(want)
			checkEqual(t, "state", stateJSON(t, want), stateJSON(t, n))
		})
	}
}

func TestNESSaveStateAllKeys(t *testing.T) {
	t.Parallel()

	// 値が 0 でも、どのキーも省かずに書く（読み込むときは、無いキーを電源を入れた直後の値にする）
	tests := []struct {
		name     string
		wantKeys []string
	}{
		{
			name:     "when state is power-on, save every key",
			wantKeys: []string{"cpu.interrupt_poll", "cpu.jammed", "bus.pad_output", "bus.open_bus", "bus.internal_bus", "bus.oam_dma_pending", "bus.oam_dma_page", "ppu.ignore_writes", "ppu.io_latch_decay", "ppu.sprite_evaluation", "ppu.sprite_fetch", "ppu.sprite_zero_hit_pending", "ppu.address_bus", "ppu.data_access", "ppu.mask_delay", "ppu.oam_corruption"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			n := newTestNESInternal(t)
			data, err := n.SaveState()
			if err != nil {
				t.Fatalf("failed to save state: %v", err)
			}
			var s map[string]json.RawMessage
			if err := json.Unmarshal(data, &s); err != nil {
				t.Fatalf("failed to parse state: %v", err)
			}
			for _, key := range tt.wantKeys {
				part, name, _ := strings.Cut(key, ".")
				var fields map[string]json.RawMessage
				if err := json.Unmarshal(s[part], &fields); err != nil {
					t.Fatalf("failed to parse state; key: %v: %v", part, err)
				}
				_, got := fields[name]
				checkEqual(t, key, true, got)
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
		mmc1    bool // マッパー1（MMC1）のカートリッジで読み込むか
		wantErr error
		wantMsg string // エラーの文言に含まれるキー
	}{
		{name: "when data is not JSON, fail", data: "not json", wantErr: errStateFormat},
		{name: "when data is empty, fail", data: "", wantErr: errStateFormat},
		{name: "when version is missing, fail", data: `{"cpu":{}}`, wantErr: errStateFormat, wantMsg: "version"},
		{name: "when version is newer, fail", data: `{"version":3}`, wantErr: errStateVersion},
		{name: "when version is older (including nes-go state), fail before reading other keys", data: `{"version":1,"ppu":{"background":{"attribute_shift_high":65535}}}`, wantErr: machine.ErrStateTooOld},
		{name: "when value has wrong type, fail", data: `{"version":2,"cpu":{"registers":{"a":"x"}}}`, wantErr: errStateFormat},
		{name: "when bytes are not hex, fail", data: `{"version":2,"bus":{"wram":"zz"}}`, wantErr: errStateFormat},
		{name: "when dot is out of range, fail", data: `{"version":2,"ppu":{"dot":341}}`, wantErr: errStateFormat, wantMsg: "ppu.dot"},
		{name: "when scanline is out of range, fail", data: `{"version":2,"ppu":{"scanline":262}}`, wantErr: errStateFormat, wantMsg: "ppu.scanline"},
		{name: "when fine X is out of range, fail", data: `{"version":2,"ppu":{"internal_registers":{"x":8}}}`, wantErr: errStateFormat, wantMsg: "internal_registers.x"},
		{name: "when OAM has wrong size, fail", data: `{"version":2,"ppu":{"sprite":{"oam":"00"}}}`, wantErr: errStateFormat, wantMsg: "ppu.sprite.oam"},
		{name: "when too many line sprites, fail", data: `{"version":2,"ppu":{"sprite":{"line_sprites":[{},{},{},{},{},{},{},{},{}]}}}`, wantErr: errStateFormat, wantMsg: "line_sprites"},
		{name: "when pulse duty is out of range, fail", data: `{"version":2,"apu":{"pulse1":{"duty":4}}}`, wantErr: errStateFormat, wantMsg: "apu.pulse1.duty"},
		{name: "when envelope volume is out of range, fail", data: `{"version":2,"apu":{"noise":{"envelope":{"volume":16}}}}`, wantErr: errStateFormat, wantMsg: "apu.noise.envelope.volume"},
		{name: "when length counters are missing one, fail", data: `{"version":2,"apu":{"length_counters":[{},{},{}]}}`, wantErr: errStateFormat, wantMsg: "length_counters"},
		{name: "when frame counter cycle is out of range, fail", data: `{"version":2,"apu":{"frame_counter":{"cycle":37283}}}`, wantErr: errStateFormat, wantMsg: "frame_counter.cycle"},
		{name: "when RAM has wrong size, fail", data: `{"version":2,"bus":{"wram":"00"}}`, wantErr: errStateFormat, wantMsg: "bus.wram"},
		{name: "when name tables are 2, fail", data: `{"version":2,"bus":{"name_tables":["",""]}}`, wantErr: errStateFormat, wantMsg: "name_tables"},
		{name: "when pad read count is out of range, fail", data: `{"version":2,"bus":{"pad_read_counts":[9,0]}}`, wantErr: errStateFormat, wantMsg: "pad_read_counts[0]"},
		{name: "when I/O latch decay does not have 8 counters, fail", data: `{"version":2,"ppu":{"io_latch_decay":[1,2]}}`, wantErr: errStateFormat, wantMsg: "ppu.io_latch_decay"},
		{name: "when I/O latch decay is out of range, fail", data: `{"version":2,"ppu":{"io_latch_decay":[1,2,3,4,5,6,1,2]}}`, wantErr: errStateFormat, wantMsg: "ppu.io_latch_decay[5]"},
		{name: "when secondary OAM has wrong size, fail", data: `{"version":2,"ppu":{"sprite_evaluation":{"secondary_oam":"00"}}}`, wantErr: errStateFormat, wantMsg: "ppu.sprite_evaluation.secondary_oam"},
		{name: "when secondary OAM address is out of range, fail", data: `{"version":2,"ppu":{"sprite_evaluation":{"secondary_oam":"` + strings.Repeat("FF", secondaryOAMSize) + `","secondary_oam_address":32}}}`, wantErr: errStateFormat, wantMsg: "secondary_oam_address"},
		{name: "when PPU address bus is out of range, fail", data: `{"version":2,"ppu":{"address_bus":{"address":16384,"octal_latch":0}}}`, wantErr: errStateFormat, wantMsg: "address_bus"},
		{name: "when PPUDATA access is out of range, fail", data: `{"version":2,"ppu":{"data_access":{"read":128,"write":0,"value":0,"v_update_delay":0}}}`, wantErr: errStateFormat, wantMsg: "data_access.read"},
		{name: "when v update delay is out of range, fail", data: `{"version":2,"ppu":{"data_access":{"read":0,"write":0,"value":0,"v_update_delay":5}}}`, wantErr: errStateFormat, wantMsg: "v_update_delay"},
		{name: "when PPUMASK delay is out of range, fail", data: `{"version":2,"ppu":{"mask_delay":{"mask":0,"dots":4}}}`, wantErr: errStateFormat, wantMsg: "mask_delay.dots"},
		{name: "when OAM corruption row is out of range, fail", data: `{"version":2,"ppu":{"oam_corruption":{"row":32}}}`, wantErr: errStateFormat, wantMsg: "oam_corruption.row"},
		{name: "when secondary OAM reset delay is out of range, fail", data: `{"version":2,"ppu":{"sprite_evaluation":{"secondary_oam":"` + strings.Repeat("FF", secondaryOAMSize) + `","reset_delay":3}}}`, wantErr: errStateFormat, wantMsg: "reset_delay"},
		{name: "when sprite evaluation step is out of range, fail", data: `{"version":2,"ppu":{"sprite_evaluation":{"secondary_oam":"` + strings.Repeat("FF", secondaryOAMSize) + `","step":4}}}`, wantErr: errStateFormat, wantMsg: "sprite_evaluation.step"},
		{name: "when PPU delay is out of range, fail", data: `{"version":2,"nes":{"ppu_delay_cycle":8}}`, wantErr: errStateFormat, wantMsg: "ppu_delay_cycle"},
		{name: "when CHR-ROM cartridge gets CHR-RAM, fail", data: `{"version":2,"bus":{"chr_ram":"00"}}`, wantErr: errStateFormat, wantMsg: "bus.chr_ram"},
		{name: "when bytes have odd length, fail", data: `{"version":2,"bus":{"wram":"0"}}`, wantErr: errStateFormat},
		{name: "when CPU cycles are negative, fail", data: `{"version":2,"nes":{"cpu_cycle":-1}}`, wantErr: errStateFormat, wantMsg: "nes.cpu_cycle"},
		{name: "when VRAM address is over 15 bits, fail", data: `{"version":2,"ppu":{"internal_registers":{"v":32768}}}`, wantErr: errStateFormat, wantMsg: "internal_registers.v"},
		{name: "when write toggle is over 1, fail", data: `{"version":2,"ppu":{"internal_registers":{"w":2}}}`, wantErr: errStateFormat, wantMsg: "internal_registers.w"},
		{name: "when next attribute is over 3, fail", data: `{"version":2,"ppu":{"background":{"next_attribute":4}}}`, wantErr: errStateFormat, wantMsg: "next_attribute"},
		{name: "when attribute latch is over 3, fail", data: `{"version":2,"ppu":{"background":{"attribute_latch":4}}}`, wantErr: errStateFormat, wantMsg: "attribute_latch"},
		{name: "when triangle step is over 31, fail", data: `{"version":2,"apu":{"triangle":{"step":32}}}`, wantErr: errStateFormat, wantMsg: "apu.triangle.step"},
		{name: "when pulse timer is over 11 bits, fail", data: `{"version":2,"apu":{"pulse2":{"timer_period":2048}}}`, wantErr: errStateFormat, wantMsg: "apu.pulse2.timer_period"},
		{name: "when DMC output level is over 127, fail", data: `{"version":2,"apu":{"dmc":{"output_level":128}}}`, wantErr: errStateFormat, wantMsg: "apu.dmc.output_level"},
		{name: "when DMC bits remaining is over 8, fail", data: `{"version":2,"apu":{"dmc":{"bits_remaining":9}}}`, wantErr: errStateFormat, wantMsg: "apu.dmc.bits_remaining"},
		{name: "when DMC load delay is over 2, fail", data: `{"version":2,"apu":{"dmc":{"load_delay":3}}}`, wantErr: errStateFormat, wantMsg: "apu.dmc.load_delay"},
		{name: "when DMC disable delay is over 5, fail", data: `{"version":2,"apu":{"dmc":{"disable_delay":6}}}`, wantErr: errStateFormat, wantMsg: "apu.dmc.disable_delay"},
		{name: "when noise shift is over 15 bits, fail", data: `{"version":2,"apu":{"noise":{"shift":32768}}}`, wantErr: errStateFormat, wantMsg: "apu.noise.shift"},
		{name: "when $4017 write delay is over 4, fail", data: `{"version":2,"apu":{"frame_counter":{"write_delay":5}}}`, wantErr: errStateFormat, wantMsg: "write_delay"},
		{name: "when name table has wrong size, fail", data: `{"version":2,"bus":{"name_tables":["","","",""]}}`, wantErr: errStateFormat, wantMsg: "name_tables[0]"},
		{name: "when palette has wrong size, fail", data: `{"version":2,"bus":{"palettes":"00"}}`, wantErr: errStateFormat, wantMsg: "bus.palettes"},
		{name: "when CHR-RAM has wrong size, fail", data: `{"version":2,"bus":{"chr_ram":"00"}}`, chrRAM: true, wantErr: errStateFormat, wantMsg: "bus.chr_ram"},
		{name: "when NROM cartridge gets MMC1 state, fail", data: `{"version":2,"mapper":{"mmc1":{}}}`, wantErr: errStateFormat, wantMsg: "mapper.mmc1"},
		{name: "when MMC1 state is null, fail", data: `{"version":2,"mapper":{"mmc1":null}}`, mmc1: true, wantErr: errStateFormat, wantMsg: "mapper.mmc1"},
		{name: "when MMC1 prg bank is over 5 bits, fail", data: `{"version":2,"mapper":{"mmc1":{"prg_bank":32}}}`, mmc1: true, wantErr: errStateFormat, wantMsg: "mapper.mmc1.prg_bank"},
		{name: "when MMC1 control is over 5 bits, fail", data: `{"version":2,"mapper":{"mmc1":{"control":32}}}`, mmc1: true, wantErr: errStateFormat, wantMsg: "mapper.mmc1.control"},
		{name: "when MMC1 shift count is 5, fail", data: `{"version":2,"mapper":{"mmc1":{"shift_count":5}}}`, mmc1: true, wantErr: errStateFormat, wantMsg: "mapper.mmc1.shift_count"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			n := newTestNESInternal(t)
			if tt.chrRAM {
				n = newStateTestNES(t)
			}
			if tt.mmc1 {
				cart, err := newCartridge(buildMMC1ROM(t, 32, 0, 0))
				if err != nil {
					t.Fatalf("failed to create cartridge: %v", err)
				}
				n = newNES(cart, 0)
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
	checkEqual(t, "keys", "[apu bus cpu mapper nes ppu version]", fmt.Sprint(keys))
	// 外側の format・rom_sha256 はエミュレータの機能が付ける。
	// 部品の中のキーがすべて読み書きされることは TestNESStateAllFields、形はここで一部を確かめる
	tests := []struct {
		name string
		key  string
		want string
	}{
		{name: "when saved, version is 2", key: "version", want: "2"},
		{name: "when saved after power-on, PPU delay is 7", key: "nes", want: `{"ppu_delay_cycle":7,"frame_ended":false,"cpu_cycle":0}`},
		{name: "when saved after power-on, CPU waits reset", key: "cpu", want: `{"registers":{"a":0,"x":0,"y":0,"s":253,"p":36,"pc":0},"reset_pending":true,"nmi_pending":false,"irq_line":false,"nmi_line":false,"jammed":false,"interrupt_poll":{"nmi":false,"irq":false}}`},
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
