package gba

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unsafe"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// stateSkipFields は状態に入れないフィールド（gba からのパス）と、その理由。
var stateSkipFields = map[string]string{
	"gba.bus.clk.next":          "画面とタイマーの時刻から決まる。読み込むと決め直す",
	"gba.bus.wait":              "WAITCNT と $04000800 の値から決まる",
	"gba.bus.bios":              "BIOS の中身",
	"gba.bus.cpu.bank":          "CPSR のモードから決まる",
	"gba.bus.cpu.jumped":        "命令を実行しているあいだだけ使う",
	"gba.bus.cpu.irqLine":       "割り込みのレジスタから決まる",
	"gba.bus.cpu.clk":           "bus の clk を指す",
	"gba.bus.cpu.wait":          "bus の wait を指す",
	"gba.bus.cpu.code":          "R15 から決まる",
	"gba.bus.cpu.codeBase":      "R15 から決まる",
	"gba.bus.cpu.codeN":         "R15 と待ちから決まる",
	"gba.bus.cpu.codeS":         "R15 と待ちから決まる",
	"gba.bus.cpu.codeROM":       "R15 から決まる",
	"gba.bus.cart.rom":          "ROM の中身",
	"gba.bus.cart.save.dirty":   "読み込むと .sav に書き戻す印を付ける（TestStateBatteryDirty）",
	"gba.bus.cart.eeprom.dirty": "読み込むと .sav に書き戻す印を付ける（TestStateBatteryDirty）",
	"gba.bus.keys.input":        "読み込んだ次の RunFrame で入れ直す",
	"gba.bus.io.stored":         "通信のレジスタのほかは、書いても読めず、効かない。通信のぶんは collectState で確かめる",
	"gba.bus.ppu.lines":         "ラインを描くあいだだけ使う",
	"gba.bus.ppu.frame":         "描いている画面。読み込んだ次のフレームで描き直される。STOP で止まっているあいだは状態に入れる（TestStateContinue）",
	"gba.bus.ppu.skip":          "RunFrame の初めに入れ直す",
	"gba.bus.ppu.frameDone":     "RunFrame の初めに入れ直す",
	"gba.bus.apu.sampler":       "サンプルを作っている途中経過。読み込んだあとも鳴らしている続きのまま使う",
	"gba.bus.timers.overflowAt": "カウンタの値と時刻から決まる",
}

// walkState は v の中の値を、stateSkipFields を除いて 1 つずつ visit に渡す。ポインタはたどる。バイトのスライスと配列は 1 つの値として渡す。
// 配列の番号と、埋め込んだ saveMemory の名前は、stateSkipFields と比べるパスには入れない。
func walkState(t *testing.T, v reflect.Value, path, key string, visit func(path string, v reflect.Value)) {
	t.Helper()

	if _, ok := stateSkipFields[key]; ok {
		return
	}
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			walkState(t, v.Elem(), path, key, visit)
		}
	case reflect.Interface:
		// CPU から見たメモリは bus 自身なので、たどらない
		if key == "gba.bus.cart.save" && !v.IsNil() {
			walkState(t, v.Elem(), path, key, visit)
		}
	case reflect.Struct:
		for i := range v.NumField() {
			f := v.Type().Field(i)
			if f.Anonymous {
				walkState(t, v.Field(i), path, key, visit)
				continue
			}
			walkState(t, v.Field(i), path+"."+f.Name, key+"."+f.Name, visit)
		}
	case reflect.Array, reflect.Slice:
		if v.Type().Elem().Kind() == reflect.Uint8 {
			visit(path, v)
			return
		}
		for i := range v.Len() {
			walkState(t, v.Index(i), fmt.Sprintf("%v[%v]", path, i), key, visit)
		}
	default:
		visit(path, v)
	}
}

// fillState は状態に入るすべての値を埋める。value は 1 か 2 で、どちらで埋めたかで、すべてのキーが違う値になる。
// 狭い範囲しか使えない型（int・uint8）は value、bool は true、ほかは、キーどうしの取り違えも見つけられるように、キーごとに違う値にする。
// 時刻と CPU のモードは、あとで使える値にする。
func fillState(t *testing.T, g *gba, value int) {
	t.Helper()

	b := g.bus
	if b.cart.eeprom != nil {
		b.cart.eeprom.request = make([]byte, value)
	}
	n := 1000 * (value - 1) // 周波数（0〜2047）に入るように、小さい値から順に使う
	walkState(t, reflect.ValueOf(g), "gba", "gba", func(path string, v reflect.Value) {
		n++
		w := reflect.NewAt(v.Type(), unsafe.Pointer(v.UnsafeAddr())).Elem() // 非公開のフィールドに書くため
		switch w.Kind() {
		case reflect.Bool:
			w.SetBool(true)
		case reflect.Int, reflect.Int64:
			w.SetInt(int64(value))
		case reflect.Int8:
			w.SetInt(int64(int8(n)))
		case reflect.Int32:
			w.SetInt(int64(n))
		case reflect.Uint8:
			w.SetUint(uint64(value))
		case reflect.Uint16, reflect.Uint32, reflect.Uint64:
			w.SetUint(uint64(n))
		case reflect.Array, reflect.Slice:
			for i := range w.Len() {
				w.Index(i).SetUint(uint64(uint8(n)))
			}
		default:
			t.Fatalf("failed to fill state, unknown kind; path: %v, kind: %v", path, w.Kind())
		}
	})
	if n > 1000*value {
		t.Fatalf("too many values to fill; count: %v", n)
	}
	now := int64(value) * 1000
	b.clk.now, b.apu.at, b.apu.nextStep, b.ppu.nextAt = now, now-int64(value), now+int64(value), now+int64(value)
	b.cpu.mode = []uint32{modeIRQ, modeFIQ}[value-1]
	b.cpu.bank = bankOf(b.cpu.mode)
	for i := range b.serialRegisters() {
		b.serialRegisters()[i] = uint16(value)
	}
	if f, ok := b.cart.save.(*flash); ok {
		f.bank = uint32(value - 1)
	}
}

// collectState は状態に入る値をパスごとの文字列にする。
func collectState(t *testing.T, g *gba) map[string]string {
	t.Helper()

	values := map[string]string{}
	walkState(t, reflect.ValueOf(g), "gba", "gba", func(path string, v reflect.Value) {
		values[path] = fmt.Sprint(v)
	})
	values["serial"] = fmt.Sprint(g.bus.serialRegisters())
	values["bank"] = fmt.Sprint(g.bus.cpu.bank)
	return values
}

// TestStateAllFields は、部品のフィールドがすべて状態に入っていることを確かめる。
// 部品にフィールドを足して状態に入れ忘れると、読み込んだあとにその値が戻らずここで失敗する。
func TestStateAllFields(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		id   string
	}{
		{"when no save, restore all fields", ""},
		{"when SRAM, restore all fields and save data", "SRAM_V113"},
		{"when FLASH, restore all fields and command state", "FLASH1M_V103"},
		{"when EEPROM, restore all fields and request", "EEPROM_V122"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			src := newSaveGBA(t, tt.id, testSaveROMSize)
			fillState(t, src, 2)
			data, err := src.SaveState()
			if err != nil {
				t.Fatalf("failed to save state: %v", err)
			}
			// 読み込む側は別の値で埋めておき、電源を入れた直後の値がたまたま同じフィールドも入れ忘れを見つけられるようにする
			dst := newSaveGBA(t, tt.id, testSaveROMSize)
			fillState(t, dst, 1)
			if err := dst.LoadState(data); err != nil {
				t.Fatalf("failed to load state: %v", err)
			}

			want, got := collectState(t, src), collectState(t, dst)
			for path, w := range want {
				if got[path] != w {
					t.Errorf("wrong value after load; path: %v\nwant:%.80v\ngot :%.80v", path, w, got[path])
				}
			}
		})
	}
}

// TestStateFlags は、真偽の値がどれも別々に戻ることを確かめる（TestStateAllFields では全部が真になる）。
func TestStateFlags(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		id   string
	}{
		{"when FLASH, restore each flag", "FLASH1M_V103"},
		{"when EEPROM, restore each flag", "EEPROM_V122"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			testStateFlags(t, tt.id)
		})
	}
}

func testStateFlags(t *testing.T, id string) {
	t.Helper()

	var paths []string
	walkState(t, reflect.ValueOf(newSaveGBA(t, id, testSaveROMSize)), "gba", "gba", func(path string, v reflect.Value) {
		if v.Kind() == reflect.Bool {
			paths = append(paths, path)
		}
	})
	for _, target := range paths {
		src := newSaveGBA(t, id, testSaveROMSize)
		fillState(t, src, 1)
		walkState(t, reflect.ValueOf(src), "gba", "gba", func(path string, v reflect.Value) {
			if v.Kind() == reflect.Bool {
				reflect.NewAt(v.Type(), unsafe.Pointer(v.UnsafeAddr())).Elem().SetBool(path == target)
			}
		})
		data, err := src.SaveState()
		if err != nil {
			t.Fatalf("failed to save state: %v", err)
		}
		dst := newSaveGBA(t, id, testSaveROMSize)
		if err := dst.LoadState(data); err != nil {
			t.Fatalf("failed to load state; path: %v: %v", target, err)
		}
		want, got := collectState(t, src), collectState(t, dst)
		for path, w := range want {
			if got[path] != w {
				t.Errorf("wrong value after load; only true: %v, path: %v\nwant:%.80v\ngot :%.80v", target, path, w, got[path])
			}
		}
	}
}

// stateTestWrites は、画面・音・タイマー・DMA を動かしておくための設定。
var stateTestWrites = []memoryWrite{
	{0x04000000, dispBG0}, {0x04000008, 16 << 8}, {0x05000002, testRed}, {testVRAM + 2, 0x1111},
	{0x04000084, testSoundOn}, {0x04000080, testVolumeMax}, {0x04000082, 2 | fifoLeft | fifoRight | 1<<2},
	{0x04000062, 0xF380}, {0x04000064, soundTrigger | 1024},
	{0x04000078, 0xF700}, {0x0400007C, soundTrigger | 3},
	{0x04000100, timerPeriod - 700}, {0x04000102, timerEnable | timerIRQ},
	{0x04000104, timerPeriod - 5}, {0x04000106, timerEnable | timerCascade},
}

// TestStateContinue は、読み込んだあとの画面・音・状態が、保存しないで続けたときと同じになることを確かめる。
func TestStateContinue(t *testing.T) {
	t.Parallel()

	const rate = 48000
	tests := []struct {
		name string
		rom  string // test/roms/gba-tests の ROM。空なら、画面・音・タイマー・DMA を動かす設定をした GBA
		// save は保存するまでのフレーム数、more は、そのあと比べるフレーム数
		save, more int
		// stop なら、保存する前に、フレームの途中で STOP で止める。A を押すと動きだす
		stop bool
	}{
		{"when saved right after power-on, continue the same", "", 0, 5, false},
		{"when picture, sound, timers and DMA are running, continue the same", "", 3, 20, false},
		{"when CPU test is running, continue the same", "arm.gba", 1, 10, false},
		{"when flash is being written, continue the same", "save/flash128.gba", 60, 200, false},
		{"when stopped in the middle of a frame, keep the picture and continue the same", "", 5, 10, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// 画面を動かすプログラム：BG0HOFS にタイマー 1 の値を書き続ける
			rom := newTestROM(
				0xE3A01404, // MOV R1,#$04000000
				0xE2812C01, // ADD R2,R1,#$100
				0xE1D230B4, // LDRH R3,[R2,#4]
				0xE1C131B0, // STRH R3,[R1,#$10]
				0xEAFFFFFC, // B（LDRH へ）
			)
			if tt.rom != "" {
				var err error
				if rom, err = os.ReadFile(filepath.Join(gbaTestsDir, tt.rom)); err != nil {
					t.Fatalf("failed to read ROM: %v", err)
				}
			}
			start := func() *gba {
				cart, err := newCartridge(rom)
				if err != nil {
					t.Fatalf("failed to create cartridge: %v", err)
				}
				return newGBA(cart, rate)
			}
			src := start()
			if tt.rom == "" {
				for i := range uint32(64) {
					src.bus.write8(testDMASource+i, i*4)
				}
				src.bus.writeAll(stateTestWrites)
				src.bus.setDMA(1, testDMASource, 0x040000A0, 0, dmaEnable|dmaRepeat|dmaSpecial<<12)
			}
			input := func(i int) machine.Input {
				var in machine.Input
				if i%3 == 0 {
					in.Pads[0] = in.Pads[0].With(machine.ButtonA)
				}
				return in
			}
			for i := range tt.save {
				src.RunFrame(input(i))
			}
			if tt.stop {
				for src.bus.ppu.line != screenHeight/2 {
					src.bus.cpu.run()
					src.bus.processEvents()
				}
				src.bus.writeAll([]memoryWrite{{0x04000132, keyIRQEnable | 1}, {0x04000200, intKeypad}})
				src.bus.halt(true)
			}
			data, err := src.SaveState()
			if err != nil {
				t.Fatalf("failed to save state: %v", err)
			}
			dst := start()
			dst.RunFrame(machine.Input{}) // 読み込む前の状態が残らないことも確かめる
			if err := dst.LoadState(data); err != nil {
				t.Fatalf("failed to load state: %v", err)
			}
			src.bus.apu.sampler.samples = nil         // フレームの途中で止めたときは、まだ渡していないサンプルがある
			dst.bus.apu.sampler = src.bus.apu.sampler // サンプルを作る途中経過は状態に入らないので、音を比べるためにそろえる

			for i := tt.save; i < tt.save+tt.more; i++ {
				want, got := src.RunFrame(input(i)), dst.RunFrame(input(i))
				if !slices.Equal(want.Frame.Pix, got.Frame.Pix) {
					t.Fatalf("wrong picture after load; frame: %v\nwant:same as without loading\ngot :different", i)
				}
				if !slices.Equal(want.Audio, got.Audio) {
					t.Fatalf("wrong sound after load; frame: %v\nwant:same as without loading\ngot :different", i)
				}
			}
			wantState, _ := src.SaveState()
			gotState, _ := dst.SaveState()
			if string(wantState) != string(gotState) {
				t.Errorf("wrong state after the last frame\nwant:same as without loading\ngot :different")
			}
		})
	}
}

// TestLoadStatePartial は、JSON に無いキーが、電源を入れた直後の値になることを確かめる。
func TestLoadStatePartial(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		data string
		want func(g *gba) // 電源を入れた直後の GBA を、読み込んだあとに期待する状態にする
	}{
		{"when only version is given, become power-on state", `{"version":1}`, func(*gba) {}},
		{"when unknown keys are given, ignore them", `{"version":1,"unknown":1,"cpu":{"unknown":2}}`, func(*gba) {}},
		{"when part of keys are given, others become power-on values", `{"version":1,"ppu":{"mosaic":10},"cartridge":{"flash":{"bank":1}}}`, func(g *gba) {
			g.bus.ppu.mosaic = 10
			if f, ok := g.bus.cart.save.(*flash); ok {
				f.bank = 1
			}
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newSaveGBA(t, "FLASH1M_V103", testSaveROMSize)
			g.RunFrame(machine.Input{})
			g.bus.flashPut(0x0E000000, 0x55) // 読み込んだあとに残らないことを確かめる
			if err := g.LoadState([]byte(tt.data)); err != nil {
				t.Fatalf("failed to load state: %v", err)
			}
			want := newSaveGBA(t, "FLASH1M_V103", testSaveROMSize)
			tt.want(want)
			wantState, _ := want.SaveState()
			gotState, _ := g.SaveState()
			if string(wantState) != string(gotState) {
				t.Errorf("wrong state after load\nwant:%.300s\ngot :%.300s", wantState, gotState)
			}
		})
	}
}

// TestLoadStateLimits は、範囲の端の値を読めることを確かめる。
func TestLoadStateLimits(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		id   string
		data string
	}{
		{"when CPU, picture and DMA are at limits, load", "", `{"version":1,"cpu":{"prefetched":1232},"ppu":{"line":227,"next_at":1232},` +
			`"dma":{"active":15,"channels":[{"left":65536},{"left":65536},{"left":1},{"left":65536}]}}`},
		{"when sound is at limits, load", "", `{"version":1,"apu":{"next_step":32768,"step":7,` +
			`"channel1":{"on":true,"left":1,"frequency":2047,"position":7,"envelope":{"volume":15}},"channel2":{"frequency":2047,"position":7},` +
			`"sweep":{"frequency":2047},"channel3":{"frequency":2047,"position":63},"channel4":{"envelope":{"volume":15}},` +
			`"fifo":[{"first":31,"count":32},{"first":31,"count":32}]}}`},
		{"when sound is one frame late, load", "", `{"version":1,"bus":{"now":1000000},"ppu":{"next_at":1000001},"apu":{"at":719104,"next_step":719105}}`},
		{"when FLASH is at limits, load", "FLASH1M_V103", `{"version":1,"cartridge":{"flash":{"state":4,"bank":1}}}`},
		{"when EEPROM is at limits, load", "EEPROM_V122", `{"version":1,"cartridge":{"eeprom":{"left":65536,"reply_left":68,"request":"` + strings.Repeat("00", dmaLengthMax) + `"}}}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if err := newSaveGBA(t, tt.id, testSaveROMSize).LoadState([]byte(tt.data)); err != nil {
				t.Errorf("wrong error\nwant:nil\ngot :%v", err)
			}
		})
	}
}

// TestLoadStateError は、使えない状態を断り、そのとき状態を変えないことを確かめる。
func TestLoadStateError(t *testing.T) {
	t.Parallel()

	const (
		flashID  = "FLASH1M_V103"
		eepromID = "EEPROM_V122"
	)
	tests := []struct {
		name    string
		id      string
		data    string
		wantErr error
		wantMsg string // エラーの文言に含まれる、どのキーかの手がかり
	}{
		{"when JSON is broken, fail", "", `{`, errStateFormat, ""},
		{"when version is missing, fail", "", `{}`, errStateFormat, "version"},
		{"when version is newer, fail", "", `{"version":2}`, errStateVersion, "version"},
		{"when hex string is broken, fail", "", `{"version":1,"bus":{"ewram":"zz"}}`, errStateFormat, ""},
		{"when EWRAM size is wrong, fail", "", `{"version":1,"bus":{"ewram":"00"}}`, errStateFormat, "bus.ewram"},
		{"when IWRAM size is wrong, fail", "", `{"version":1,"bus":{"iwram":"00"}}`, errStateFormat, "bus.iwram"},
		{"when serial size is wrong, fail", "", `{"version":1,"bus":{"serial":[1]}}`, errStateFormat, "bus.serial"},
		{"when time is negative, fail", "", `{"version":1,"bus":{"now":-1}}`, errStateFormat, "bus.now"},
		{"when time is far ahead of others, fail", "", `{"version":1,"bus":{"now":1000000000}}`, errStateFormat, "ppu.next_at"},
		{"when time is too large, fail", "", `{"version":1,"bus":{"now":9223372036854775807}}`, errStateFormat, "bus.now"},
		{"when banked registers are missing, fail", "", `{"version":1,"cpu":{"banked_sp_lr":[]}}`, errStateFormat, "cpu.banked_sp_lr"},
		{"when SPSR is missing, fail", "", `{"version":1,"cpu":{"spsr":[]}}`, errStateFormat, "cpu.spsr"},
		{"when prefetched cycles are negative, fail", "", `{"version":1,"cpu":{"prefetched":-1}}`, errStateFormat, "cpu.prefetched"},
		{"when prefetched cycles are too many, fail", "", `{"version":1,"cpu":{"prefetched":1233}}`, errStateFormat, "cpu.prefetched"},
		{"when frame size is wrong, fail", "", `{"version":1,"ppu":{"frame":"00"}}`, errStateFormat, "ppu.frame"},
		{"when palette size is wrong, fail", "", `{"version":1,"ppu":{"palette":"00"}}`, errStateFormat, "ppu.palette"},
		{"when VRAM size is wrong, fail", "", `{"version":1,"ppu":{"vram":"00"}}`, errStateFormat, "ppu.vram"},
		{"when OAM size is wrong, fail", "", `{"version":1,"ppu":{"oam":"00"}}`, errStateFormat, "ppu.oam"},
		{"when line is out of range, fail", "", `{"version":1,"ppu":{"line":228}}`, errStateFormat, "ppu.line"},
		{"when next event is in the past, fail", "", `{"version":1,"ppu":{"next_at":0}}`, errStateFormat, "ppu.next_at"},
		{"when timer starts in the future, fail", "", `{"version":1,"timers":[{"since":100000}]}`, errStateFormat, "timers[0].since"},
		{"when timer has already overflowed, fail", "", `{"version":1,"bus":{"now":1000},"ppu":{"next_at":1001},"timers":[{},{"control":128,"count":65535,"since":999}]}`, errStateFormat, "timers[1].since"},
		{"when active DMA is out of range, fail", "", `{"version":1,"dma":{"active":16}}`, errStateFormat, "dma.active"},
		{"when active DMA has nothing left, fail", "", `{"version":1,"dma":{"active":2}}`, errStateFormat, "dma.channels[1].left"},
		{"when DMA has too many left, fail", "", `{"version":1,"dma":{"channels":[{"left":65537}]}}`, errStateFormat, "dma.channels[0].left"},
		{"when sound time is in the future, fail", "", `{"version":1,"apu":{"at":100000}}`, errStateFormat, "apu.at"},
		{"when sound time is too old, fail", "", `{"version":1,"bus":{"now":1000000},"ppu":{"next_at":1000001},"apu":{"at":719103,"next_step":719104}}`, errStateFormat, "apu.at"},
		{"when sequencer is too far ahead, fail", "", `{"version":1,"apu":{"next_step":32769}}`, errStateFormat, "apu.next_step"},
		{"when sound registers are missing, fail", "", `{"version":1,"apu":{"registers":[]}}`, errStateFormat, "apu.registers"},
		{"when sequencer is in the past, fail", "", `{"version":1,"apu":{"next_step":0}}`, errStateFormat, "apu.next_step"},
		{"when sequencer step is out of range, fail", "", `{"version":1,"apu":{"step":8}}`, errStateFormat, "apu.step"},
		{"when channel 1 frequency is out of range, fail", "", `{"version":1,"apu":{"channel1":{"frequency":2048}}}`, errStateFormat, "apu.channel1.frequency"},
		{"when channel 2 volume is out of range, fail", "", `{"version":1,"apu":{"channel2":{"envelope":{"volume":16}}}}`, errStateFormat, "apu.channel2.envelope.volume"},
		{"when channel 2 position is out of range, fail", "", `{"version":1,"apu":{"channel2":{"position":8}}}`, errStateFormat, "apu.channel2.position"},
		{"when channel 1 plays and does not advance, fail", "", `{"version":1,"apu":{"channel1":{"on":true}}}`, errStateFormat, "apu.channel1.left"},
		{"when sweep frequency is out of range, fail", "", `{"version":1,"apu":{"sweep":{"frequency":2048}}}`, errStateFormat, "apu.sweep.frequency"},
		{"when channel 3 frequency is out of range, fail", "", `{"version":1,"apu":{"channel3":{"frequency":2048}}}`, errStateFormat, "apu.channel3.frequency"},
		{"when channel 3 position is out of range, fail", "", `{"version":1,"apu":{"channel3":{"position":64}}}`, errStateFormat, "apu.channel3.position"},
		{"when channel 3 plays and does not advance, fail", "", `{"version":1,"apu":{"channel3":{"on":true}}}`, errStateFormat, "apu.channel3.left"},
		{"when wave RAM has one bank, fail", "", `{"version":1,"apu":{"channel3":{"ram":["` + strings.Repeat("00", waveBankSize) + `"]}}}`, errStateFormat, "apu.channel3.ram,"},
		{"when wave RAM size is wrong, fail", "", `{"version":1,"apu":{"channel3":{"ram":["00","00"]}}}`, errStateFormat, "apu.channel3.ram[1]"},
		{"when channel 4 volume is out of range, fail", "", `{"version":1,"apu":{"channel4":{"envelope":{"volume":-1}}}}`, errStateFormat, "apu.channel4.envelope.volume"},
		{"when channel 4 plays and does not advance, fail", "", `{"version":1,"apu":{"channel4":{"on":true}}}`, errStateFormat, "apu.channel4.left"},
		{"when FIFO size is wrong, fail", "", `{"version":1,"apu":{"fifo":[{"data":[1]}]}}`, errStateFormat, "apu.fifo[0].data"},
		{"when FIFO position is out of range, fail", "", `{"version":1,"apu":{"fifo":[{"first":32}]}}`, errStateFormat, "apu.fifo[0].first"},
		{"when FIFO count is out of range, fail", "", `{"version":1,"apu":{"fifo":[{"count":33}]}}`, errStateFormat, "apu.fifo[0].count"},

		{"when no save and state has data, fail", "", `{"version":1,"cartridge":{"save":"00"}}`, errStateFormat, "cartridge.save"},
		{"when no save and state is for FLASH, fail", "", `{"version":1,"cartridge":{"flash":{}}}`, errCartridgeState, "cartridge.flash"},
		{"when no save and state is for EEPROM, fail", "", `{"version":1,"cartridge":{"eeprom":{}}}`, errCartridgeState, "cartridge.eeprom"},
		{"when FLASH is null, fail", flashID, `{"version":1,"cartridge":{"flash":null}}`, errCartridgeState, "cartridge.flash"},
		{"when FLASH size is wrong, fail", flashID, `{"version":1,"cartridge":{"save":"00"}}`, errStateFormat, "cartridge.save"},
		{"when FLASH command state is out of range, fail", flashID, `{"version":1,"cartridge":{"flash":{"state":5}}}`, errStateFormat, "cartridge.flash.state"},
		{"when FLASH bank is out of range, fail", flashID, `{"version":1,"cartridge":{"flash":{"bank":2}}}`, errStateFormat, "cartridge.flash.bank"},
		{"when EEPROM size is wrong, fail", eepromID, `{"version":1,"cartridge":{"save":"00","eeprom":{"sized":true}}}`, errStateFormat, "cartridge.save"},
		{"when EEPROM is 512 bytes and not sized, fail", eepromID, `{"version":1,"cartridge":{"save":"` + strings.Repeat("00", eepromSmall) + `"}}`, errStateFormat, "cartridge.save"},
		{"when EEPROM request is too long, fail", eepromID, `{"version":1,"cartridge":{"eeprom":{"request":"` + strings.Repeat("00", dmaLengthMax+1) + `"}}}`, errStateFormat, "cartridge.eeprom.request"},
		{"when EEPROM has too many bits to receive, fail", eepromID, `{"version":1,"cartridge":{"eeprom":{"left":65537}}}`, errStateFormat, "cartridge.eeprom.left"},
		{"when EEPROM reply is too long, fail", eepromID, `{"version":1,"cartridge":{"eeprom":{"reply_left":69}}}`, errStateFormat, "cartridge.eeprom.reply_left"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newSaveGBA(t, tt.id, testSaveROMSize)
			g.RunFrame(machine.Input{})
			before, _ := g.SaveState()
			err := g.LoadState([]byte(tt.data))
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
			if !strings.Contains(fmt.Sprint(err), tt.wantMsg) {
				t.Errorf("wrong error message\nwant:contains %q\ngot :%v", tt.wantMsg, err)
			}
			if after, _ := g.SaveState(); string(before) != string(after) {
				t.Errorf("wrong state after failed load\nwant:not changed\ngot :changed")
			}
		})
	}
}

// TestStateEEPROMSize は、512 バイトに決まった EEPROM の状態を、大きさの決まっていない EEPROM に戻せること、その逆もできることを確かめる。
func TestStateEEPROMSize(t *testing.T) {
	t.Parallel()

	small, large := newSaveGBA(t, "EEPROM_V122", testSaveROMSize), newSaveGBA(t, "EEPROM_V122", testSaveROMSize)
	small.bus.eepromPut(0x0D000000, 1, eepromSmallAddress, 0x1234)
	smallState, _ := small.SaveState()
	largeState, _ := large.SaveState()
	if err := large.LoadState(smallState); err != nil {
		t.Fatalf("failed to load 512 bytes: %v", err)
	}
	if got, want := large.bus.eepromGet(0x0D000000, 1, eepromSmallAddress), uint64(0x1234); got != want {
		t.Errorf("wrong value\nwant:%#x\ngot :%#x", want, got)
	}
	if err := small.LoadState(largeState); err != nil {
		t.Fatalf("failed to load 8KB: %v", err)
	}
	if got, want := len(small.BatteryRAM()), eepromLarge; got != want {
		t.Errorf("wrong size\nwant:%d\ngot :%d", want, got)
	}
}

// TestStateBatteryDirty は、読み込むと、セーブを .sav に書き戻す印が付くことを確かめる。
func TestStateBatteryDirty(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		id   string
		want bool
	}{
		{"when no save, not dirty", "", false},
		{"when SRAM, dirty", "SRAM_V113", true},
		{"when FLASH, dirty", "FLASH_V124", true},
		{"when EEPROM, dirty", "EEPROM_V122", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newSaveGBA(t, tt.id, testSaveROMSize)
			data, _ := g.SaveState()
			if err := g.LoadState(data); err != nil {
				t.Fatalf("failed to load state: %v", err)
			}
			checkDirty(t, g, "after load", tt.want)
		})
	}
}

// TestStateFormat は、いちばん外側のキーと版を確かめる。
func TestStateFormat(t *testing.T) {
	t.Parallel()

	data, err := newTestGBA().SaveState()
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
	if want := []string{"apu", "bus", "cartridge", "cpu", "dma", "ppu", "timers", "version"}; !slices.Equal(keys, want) {
		t.Errorf("wrong top-level keys\nwant:%v\ngot :%v", want, keys)
	}
	if got, want := string(got["version"]), "1"; got != want {
		t.Errorf("wrong version\nwant:%v\ngot :%v", want, got)
	}
}

// TestStateDerived は、状態に入れずに決め直す値（待ち・割り込みの線・命令を読む範囲・次に何かが起きる時刻）が、保存したときと同じになることを確かめる。
func TestStateDerived(t *testing.T) {
	t.Parallel()

	src := newTestGBA()
	b := src.bus
	b.write16(0x04000204, 0x4317)
	b.write32(0x04000800, 0x0E000020)
	b.write32(0x04000100, timerEnable<<16|(timerPeriod-500))
	b.cpu.irqOff = true // 要求が届いたまま止めておく
	b.writeAll([]memoryWrite{{0x04000200, intTimer0}, {0x04000208, 1}})
	b.request(intTimer0)
	b.cpu.jump(0x02000100)
	b.cpu.jumped = false
	b.processEvents()

	data, err := src.SaveState()
	if err != nil {
		t.Fatalf("failed to save state: %v", err)
	}
	dst := newTestGBA()
	if err := dst.LoadState(data); err != nil {
		t.Fatalf("failed to load state: %v", err)
	}
	type derived struct {
		wait                  waitStates
		irqLine, codeROM      bool
		codeBase              uint32
		codeSize              int
		codeN, codeS, nextRun int64
	}
	of := func(g *gba) derived {
		c := g.bus.cpu
		return derived{*g.bus.wait, c.irqLine, c.codeROM, c.codeBase, len(c.code), c.codeN, c.codeS, g.bus.clk.next}
	}
	if got, want := of(dst), of(src); got != want {
		t.Errorf("wrong derived values\nwant:%+v\ngot :%+v", want, got)
	}
}
