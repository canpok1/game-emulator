package gb

import (
	"errors"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

func TestFactoryDetect(t *testing.T) {
	t.Parallel()

	rom := buildROM(t, 0x8000, cartridgeROMOnly, 0x00, 0x00)
	brokenChecksum := buildROM(t, 0x8000, cartridgeROMOnly, 0x00, 0x00)
	brokenChecksum[headerChecksum]++

	tests := []struct {
		name    string
		romName string
		rom     []byte
		want    bool
	}{
		{name: "when .gb with valid header, detect it", romName: "a.gb", rom: rom, want: true},
		{name: "when .gbc with valid header, detect it", romName: "a.gbc", rom: rom, want: true},
		{name: "when extension is upper case, detect it", romName: "A.GB", rom: rom, want: true},
		{name: "when extension is not GB, do not detect", romName: "a.nes", rom: rom, want: false},
		// ヘッダの誤りは判定では受け付け、New で理由のエラーにする（ROM の一覧に理由を出すため）
		{name: "when header checksum differs, detect it", romName: "a.gb", rom: brokenChecksum, want: true},
		{name: "when ROM is shorter than header, do not detect", romName: "a.gb", rom: make([]byte, headerEnd-1), want: false},
		{name: "when CGB only, detect it", romName: "a.gbc", rom: buildROM(t, 0x8000, cartridgeROMOnly, 0x00, cgbOnly), want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := (Factory{}).Detect(tt.romName, tt.rom); got != tt.want {
				t.Errorf("wrong result\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

func TestFactoryNew(t *testing.T) {
	t.Parallel()

	brokenChecksum := buildROM(t, 0x8000, cartridgeROMOnly, 0x00, 0x00)
	brokenChecksum[headerChecksum]++

	tests := []struct {
		name      string
		rom       []byte
		wantModel model
		wantErr   error
	}{
		{name: "when ROM only, create GB", rom: buildROM(t, 0x8000, cartridgeROMOnly, 0x00, 0x00), wantModel: modelDMG},
		{name: "when CGB only, create GBC", rom: buildROM(t, 0x8000, cartridgeROMOnly, 0x00, cgbOnly), wantModel: modelCGB},
		// 白黒でも動くソフトは、GBC の画面ができるまで白黒の GB で動かす（modelOf）
		{name: "when CGB flag is $80, create GBC", rom: buildROM(t, 0x8000, cartridgeROMOnly, 0x00, 0x80), wantModel: modelCGB},
		{name: "when header checksum differs, return error", rom: brokenChecksum, wantErr: errHeaderChecksum},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m, err := Factory{}.New(tt.rom, machine.Options{})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
			if err != nil {
				return
			}
			// 4194304 ÷ 70224 ≒ 59.7275
			want := machine.Info{System: machine.SystemGB, FPS: 4194304.0 / 70224.0}
			if got := m.Info(); got != want {
				t.Errorf("wrong info\nwant:%#v\ngot :%#v", want, got)
			}
			if got := m.(*gb).model; got != tt.wantModel {
				t.Errorf("wrong model\nwant:%v\ngot :%v", tt.wantModel, got)
			}
		})
	}
}

func TestModelOf(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		cgbFlag byte
		want    model
	}{
		{name: "when flag is $00, run as DMG", cgbFlag: 0x00, want: modelDMG},
		{name: "when flag is $C0 (CGB only), run as CGB", cgbFlag: 0xC0, want: modelCGB},
		// 白黒でも動くソフトは、GBC の画面ができるまで白黒の GB で動かす（実機は bit 7 が 1 なら CGB モード）
		{name: "when flag is $80 (works on both), run as CGB", cgbFlag: 0x80, want: modelCGB},
		{name: "when flag is $C1, run as CGB by bit 7", cgbFlag: 0xC1, want: modelCGB},
		{name: "when flag is $40, run as DMG", cgbFlag: 0x40, want: modelDMG},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := modelOf(tt.cgbFlag); got != tt.want {
				t.Errorf("wrong model\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

func TestRunFrame(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		frames int
		// 最後のフレームの音のサンプル数の範囲（48000 Hz で 1 フレームは約 803.6 サンプル。最初のフレームは電源投入時の画面の位置から）
		minAudio, maxAudio int
	}{
		{name: "when first frame runs, it ends just after entering VBlank", frames: 1, minAudio: 1, maxAudio: 805},
		{name: "when second frame runs, it also ends just after entering VBlank", frames: 2, minAudio: 803, maxAudio: 805},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// $0100 で JR -2 を繰り返す
			rom := buildROM(t, 0x8000, cartridgeROMOnly, 0x00, 0x00)
			copy(rom[0x0100:], []byte{0x18, 0xFE})
			m, err := Factory{}.New(rom, machine.Options{SampleRate: 48000})
			if err != nil {
				t.Fatalf("failed to create GB: %v", err)
			}
			var out machine.Output
			for range tt.frames {
				out = m.RunFrame(machine.Input{})
			}
			p := m.(*gb).bus.ppu
			// VBlank に入ったら（ライン 144 の初めで）、その命令を終えて返す。命令は長くても 6 M サイクル = 24 ドット
			if p.line != screenHeight || p.dot > 24 {
				t.Errorf("wrong PPU position, want just after entering VBlank\nwant:line %d, dot <= 24\ngot :line %d, dot %d", screenHeight, p.line, p.dot)
			}
			if got := out.Frame.Bounds().Size(); got.X != screenWidth || got.Y != screenHeight {
				t.Errorf("wrong frame size\nwant:%dx%d\ngot :%dx%d", screenWidth, screenHeight, got.X, got.Y)
			}
			if n := len(out.Audio); n < tt.minAudio || n > tt.maxAudio {
				t.Errorf("wrong number of samples\nwant:%d to %d\ngot :%d", tt.minAudio, tt.maxAudio, n)
			}
			for _, s := range out.Audio {
				if s.L < -1 || s.L > 1 || s.R < -1 || s.R > 1 {
					t.Fatalf("wrong sample, want -1.0 to 1.0\ngot :%#v", s)
				}
			}
		})
	}
}

func TestAudioSampleCount(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		sampleRate int
		frames     int
		wantTotal  int // 1 フレーム（17556 M サイクル）ずつ frames 回呼んだサンプル数の合計
	}{
		{name: "when sample rate is 0, return no audio", sampleRate: 0, frames: 3, wantTotal: 0},
		// 48000 × 70224 ÷ 4194304 = 803.6... なので、余りを繰り越して 5 フレームで 48000 × 70224 × 5 ÷ 4194304 = 4018 サンプル
		{name: "when sample rate is 48000, carry remainder over frames", sampleRate: 48000, frames: 5, wantTotal: 4018},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newBus(&fakeCartridge{}, tt.sampleRate, modelDMG)
			total := 0
			for range tt.frames {
				for range mCyclesPerFrame {
					b.tick()
				}
				if b.apu.sampler != nil {
					total += len(b.apu.sampler.take())
				}
			}
			if total != tt.wantTotal {
				t.Errorf("wrong number of samples\nwant:%d\ngot :%d", tt.wantTotal, total)
			}
		})
	}
}

func TestReadMemory(t *testing.T) {
	t.Parallel()

	rom := buildROM(t, 0x8000, cartridgeROMOnly, 0x00, 0x00)
	rom[0x0100] = 0x00
	rom[0x0101] = 0xC3
	m, err := Factory{}.New(rom, machine.Options{})
	if err != nil {
		t.Fatalf("failed to create GB: %v", err)
	}
	mem, ok := m.(machine.MemoryReader)
	if !ok {
		t.Fatal("GB does not implement machine.MemoryReader")
	}

	tests := []struct {
		name string
		addr uint32
		want byte
	}{
		{name: "when reading ROM, return it", addr: 0x0101, want: 0xC3},
		{name: "when address exceeds 16 bits, return open bus", addr: 0x10000, want: openBus},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := mem.ReadMemory(tt.addr); got != tt.want {
				t.Errorf("wrong value; addr: %#x\nwant:%#02x\ngot :%#02x", tt.addr, tt.want, got)
			}
		})
	}
}

func TestRunFrameLCDOff(t *testing.T) {
	t.Parallel()

	// $0100 から、LD [$C000],SP（5 M サイクル）と JR で $0100 へ戻る（3 M サイクル）を繰り返す。1 周 8 M サイクル
	rom := buildROM(t, 0x8000, cartridgeROMOnly, 0x00, 0x00)
	copy(rom[0x0100:], []byte{0x08, 0x00, 0xC0, 0x18, 0xFB})
	m, err := Factory{}.New(rom, machine.Options{})
	if err != nil {
		t.Fatalf("failed to create GB: %v", err)
	}
	g := m.(*gb)
	g.bus.ppu.writeLCDC(0x00)
	m.RunFrame(machine.Input{})
	// LCD を切っていると 17556 M サイクルで 1 フレーム。17556 = 8 × 2194 + 4 なので、2195 周目の LD の途中で越え、LD を終えて返す
	if g.cpu.pc != 0x0103 {
		t.Errorf("wrong PC\nwant:0x0103\ngot :%#04x", g.cpu.pc)
	}
}

func TestFactoryNewPowerOnFlags(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		title byte // $0134 に入れる値。ヘッダのチェックサムが変わる
		wantF byte
	}{
		// $0134〜$014C がすべて 0 だとチェックサムは $E7
		{name: "when header checksum is not $00, start with H and C set", title: 0x00, wantF: flagZ | flagH | flagC},
		// $0134 を $E7 にするとチェックサムは $E7 − $E7 = $00
		{name: "when header checksum is $00, start with H and C clear", title: 0xE7, wantF: flagZ},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rom := buildROM(t, 0x8000, cartridgeROMOnly, 0x00, 0x00)
			rom[headerTitleStart] = tt.title
			rom[headerChecksum] = headerChecksumOf(rom)
			m, err := Factory{}.New(rom, machine.Options{})
			if err != nil {
				t.Fatalf("failed to create GB: %v", err)
			}
			if got := m.(*gb).cpu.f; got != tt.wantF {
				t.Errorf("wrong F; checksum: %#02x\nwant:%#02x\ngot :%#02x", rom[headerChecksum], tt.wantF, got)
			}
		})
	}
}
