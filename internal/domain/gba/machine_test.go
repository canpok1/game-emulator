package gba

import (
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// TestFactoryDetect は、ROM の判定を確かめる。
func TestFactoryDetect(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		file string
		size int
		want bool
	}{
		{"when .gba with header, true", "game.gba", headerSize, true},
		{"when upper case extension, true", "GAME.GBA", headerSize, true},
		{"when shorter than header, false", "game.gba", headerSize - 1, false},
		{"when other extension, false", "game.gb", headerSize, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := (Factory{}).Detect(tt.file, make([]byte, tt.size)); got != tt.want {
				t.Errorf("wrong result\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

// TestFactoryNew は、ROM の大きさの確認を確かめる。
func TestFactoryNew(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		size    int
		wantErr string
	}{
		{"when header only, succeed", headerSize, ""},
		{"when size is not a multiple of 4, succeed", headerSize + 1, ""},
		{"when too short, fail", headerSize - 1, "failed to create GBA: failed to read GBA ROM, too short; size: 191, required: 192"},
		{"when over 32MB, fail", romWindow + 1, "failed to create GBA: failed to read GBA ROM, too large; size: 33554433, limit: 33554432"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := Factory{}.New(make([]byte, tt.size), machine.Options{})
			got := ""
			if err != nil {
				got = err.Error()
			}
			if got != tt.wantErr {
				t.Errorf("wrong error\nwant:%v\ngot :%v", tt.wantErr, got)
			}
		})
	}
}

// TestBoot は、カートリッジへ飛んだ直後のレジスタを確かめる。
func TestBoot(t *testing.T) {
	t.Parallel()

	type state struct{ pc, sp, spIRQ, spSupervisor, postflg uint32 }
	b := newTestBus()
	c := b.cpu
	got := state{c.r[regPC], c.r[regSP], c.spLR[bankIRQ][0], c.spLR[bankSupervisor][0], b.read8(0x04000300)}
	// 実行中の PC は、ARM では命令の 2 つ先
	want := state{romStart + 8, 0x03007F00, 0x03007FA0, 0x03007FE0, 1}
	if got != want {
		t.Errorf("wrong state\nwant:%#x\ngot :%#x", want, got)
	}
}

// TestRunFrameOutput は、返す画面と音のサンプルの数を確かめる。
func TestRunFrameOutput(t *testing.T) {
	t.Parallel()

	const frames = 600
	g := newGBA(&cartridge{rom: newTestROM()}, 48000)
	samples := 0
	for i := range frames {
		out := g.RunFrame(machine.Input{SkipFrame: i%2 == 1})
		if got, want := out.Frame != nil, i%2 == 0; got != want {
			t.Fatalf("wrong frame existence; frame: %d\nwant:%v\ngot :%v", i, want, got)
		}
		samples += len(out.Audio)
	}
	// (600 フレーム × 280896 サイクル − 1 フレーム目に無い VBlank の 68 ライン × 1232 サイクル) ÷ 16777216 Hz × 48000 Hz
	if want := 481950; samples != want {
		t.Errorf("wrong number of samples\nwant:%d\ngot :%d", want, samples)
	}
	if got, want := g.bus.clk.now/cyclesPerFrame, int64(frames-1); got != want {
		t.Errorf("wrong elapsed frames\nwant:%d\ngot :%d", want, got)
	}
}

// TestVBlankIntrWait は、BIOS の VBlankIntrWait が、割り込みの処理（IWRAM に置いたもの）を通って戻ることを確かめる。
// 割り込みの受け付け・代替の BIOS の割り込み処理・HALT をまとめて確かめる。
func TestVBlankIntrWait(t *testing.T) {
	t.Parallel()

	g := newTestGBA(
		0xEF050000, // SWI $05（VBlankIntrWait）
		0xE2855001, // ADD R5,R5,#1
		0xEAFFFFFC, // B（SWI へ戻る）
	)
	b := g.bus
	const handler = 0x03000000
	for i, op := range []uint32{
		0xE3A01001, // MOV R1,#1
		0xE2800C02, // ADD R0,R0,#$200
		0xE1C010B2, // STRH R1,[R0,#2]（IF を消す）
		0xE59F2004, // LDR R2,[PC,#4]
		0xE1C210B0, // STRH R1,[R2]（BIOS に知らせる）
		0xE12FFF1E, // BX LR
		0x03007FF8,
	} {
		b.write32(handler+uint32(i)*4, op)
	}
	// $03007FFC は割り込みの処理のアドレス、$03007FF8（上の最後の値）は BIOS が見る、済んだ割り込みのビット
	b.write32(0x03007FFC, handler)
	b.write16(0x04000004, statVBlankIRQ)
	b.write16(0x04000200, intVBlank)
	b.write16(0x04000208, 1)

	const frames = 10
	for range frames {
		g.RunFrame(machine.Input{})
	}
	// 1 フレーム目の VBlank の割り込みは、RunFrame から戻ったあとに受け付ける
	if got, want := b.cpu.r[5], uint32(frames-1); got != want {
		t.Errorf("wrong number of waits\nwant:%d\ngot :%d", want, got)
	}
}

// TestStop は、STOP で止まっているあいだは時刻が進まず、KEYCNT で選んだボタンで動きだすことを確かめる。
func TestStop(t *testing.T) {
	t.Parallel()

	g := newGBA(&cartridge{rom: newTestROM()}, 48000)
	b := g.bus
	b.write16(0x04000200, intKeypad)
	b.write16(0x04000132, keyIRQEnable|1)
	b.write8(0x04000301, 0x80)
	before := b.clk.now
	out := g.RunFrame(machine.Input{})
	// ウィンドウ版は音のサンプルの数で速さを合わせるので、止まっていても 1 フレームぶん（48000 ÷ 約 59.73）を返す
	if got, want := len(out.Audio), 803; got != want {
		t.Errorf("wrong number of samples while stopped\nwant:%d\ngot :%d", want, got)
	}
	if i := slices.IndexFunc(out.Audio, func(s machine.StereoSample) bool { return s != machine.StereoSample{} }); i >= 0 {
		t.Errorf("wrong sample %d while stopped\nwant:0\ngot :%v", i, out.Audio[i])
	}
	if got := b.clk.now; got != before {
		t.Errorf("wrong time while stopped\nwant:%d\ngot :%d", before, got)
	}
	in := machine.Input{}
	in.Pads[0] = in.Pads[0].With(machine.ButtonA)
	g.RunFrame(in)
	if got := b.clk.now; got <= before {
		t.Errorf("wrong time after wake up\nwant:more than %d\ngot :%d", before, got)
	}
}

// TestStopSound は、フレームの途中で STOP に入ると、それまでの音のあとに無音が続くことを確かめる。
func TestStopSound(t *testing.T) {
	t.Parallel()

	b := newTestSound(memoryWrite{0x04000068, 0xF000}, memoryWrite{0x0400006C, soundTrigger})
	b.advance(2 * testSampleCycles)
	b.write8(0x04000301, 0x80)
	got := levels((&gba{bus: b}).RunFrame(machine.Input{}).Audio)
	if want := []int{120, 120, 0, 0}; !slices.Equal(got[:len(want)], want) {
		t.Errorf("wrong sound\nwant:%v\ngot :%v", want, got[:len(want)])
	}
}

// TestInfo は、ハードの種類と速さを確かめる。
func TestInfo(t *testing.T) {
	t.Parallel()

	want := machine.Info{System: machine.SystemGBA, FPS: 59.7275}
	got := newTestGBA().Info()
	if got.System != want.System || math.Abs(got.FPS-want.FPS) > 0.0001 {
		t.Errorf("wrong info\nwant:%+v\ngot :%+v", want, got)
	}
}

// TestStateUnsupported は、ステートがまだ使えないことをエラーで知らせるのを確かめる。
func TestStateUnsupported(t *testing.T) {
	t.Parallel()

	g := newTestGBA()
	if _, err := g.SaveState(); !errors.Is(err, errStateUnsupported) {
		t.Errorf("wrong save error\nwant:%v\ngot :%v", errStateUnsupported, err)
	}
	if err := g.LoadState(nil); !errors.Is(err, errStateUnsupported) {
		t.Errorf("wrong load error\nwant:%v\ngot :%v", errStateUnsupported, err)
	}
}
