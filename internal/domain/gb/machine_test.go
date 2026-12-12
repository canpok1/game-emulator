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
		name    string
		rom     []byte
		wantErr error
	}{
		{name: "when ROM only, create GB", rom: buildROM(t, 0x8000, cartridgeROMOnly, 0x00, 0x00)},
		{name: "when CGB only, return error", rom: buildROM(t, 0x8000, cartridgeROMOnly, 0x00, cgbOnly), wantErr: errCGBOnly},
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
		})
	}
}

func TestRunFrame(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		sampleRate int
		frames     int
		wantTotal  int // frames 回ぶんのサンプル数の合計
	}{
		{name: "when sample rate is 0, return no audio", sampleRate: 0, frames: 3, wantTotal: 0},
		// 48000 × 70224 ÷ 4194304 = 803.6... なので、余りを繰り越して 5 フレームで 48000 × 70224 × 5 ÷ 4194304 = 4018 サンプル
		{name: "when sample rate is 48000, carry remainder over frames", sampleRate: 48000, frames: 5, wantTotal: 4018},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m, err := Factory{}.New(buildROM(t, 0x8000, cartridgeROMOnly, 0x00, 0x00), machine.Options{SampleRate: tt.sampleRate})
			if err != nil {
				t.Fatalf("failed to create GB: %v", err)
			}
			total := 0
			var out machine.Output
			for range tt.frames {
				out = m.RunFrame(machine.Input{})
				for _, s := range out.Audio {
					if s != (machine.StereoSample{}) {
						t.Fatalf("wrong sample, want silence\ngot :%#v", s)
					}
				}
				total += len(out.Audio)
			}
			if total != tt.wantTotal {
				t.Errorf("wrong number of samples\nwant:%d\ngot :%d", tt.wantTotal, total)
			}
			if got := out.Frame.Bounds().Size(); got.X != screenWidth || got.Y != screenHeight {
				t.Errorf("wrong frame size\nwant:%dx%d\ngot :%dx%d", screenWidth, screenHeight, got.X, got.Y)
			}
			for y := range screenHeight {
				for x := range screenWidth {
					if got := out.Frame.RGBAAt(x, y); got != shade0 {
						t.Fatalf("wrong color; x: %d, y: %d\nwant:%#v\ngot :%#v", x, y, shade0, got)
					}
				}
			}
		})
	}
}

func TestState(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		run  func(m machine.Machine) error
	}{
		{name: "when saving state, return not supported", run: func(m machine.Machine) error {
			_, err := m.SaveState()
			return err
		}},
		{name: "when loading state, return not supported", run: func(m machine.Machine) error {
			return m.LoadState([]byte("{}"))
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m, err := Factory{}.New(buildROM(t, 0x8000, cartridgeROMOnly, 0x00, 0x00), machine.Options{})
			if err != nil {
				t.Fatalf("failed to create GB: %v", err)
			}
			if err := tt.run(m); !errors.Is(err, errStateNotSupported) {
				t.Errorf("wrong error\nwant:%v\ngot :%v", errStateNotSupported, err)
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

func TestRunFrameRunsCPU(t *testing.T) {
	t.Parallel()

	// $0100 から、LD [$C000],SP（5 M サイクル）と JR で $0100 へ戻る（3 M サイクル）を繰り返す。1 周 8 M サイクル
	loop := []byte{0x08, 0x00, 0xC0, 0x18, 0xFB}

	tests := []struct {
		name      string
		frames    int
		wantPC    uint16
		wantCarry int // 次のフレームに繰り越した M サイクル数
	}{
		// 17556 = 8 × 2194 + 4 なので、2195 周目の LD（17552〜17557 M サイクル）の途中でフレームが終わる。LD を終えてから返し、1 M サイクルを繰り越す
		{name: "when frame ends in the middle of instruction, finish it and carry the rest", frames: 1, wantPC: 0x0103, wantCarry: 1},
		// 2 フレームで 35112 = 8 × 4389 なので、ちょうど周の切れ目で終わる
		{name: "when carried cycles complete the loop, end at loop start", frames: 2, wantPC: 0x0100, wantCarry: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rom := buildROM(t, 0x8000, cartridgeROMOnly, 0x00, 0x00)
			copy(rom[0x0100:], loop)
			m, err := Factory{}.New(rom, machine.Options{})
			if err != nil {
				t.Fatalf("failed to create GB: %v", err)
			}
			for range tt.frames {
				m.RunFrame(machine.Input{})
			}
			g := m.(*gb)
			if g.cpu.pc != tt.wantPC {
				t.Errorf("wrong PC\nwant:%#04x\ngot :%#04x", tt.wantPC, g.cpu.pc)
			}
			if g.frameCycles != tt.wantCarry {
				t.Errorf("wrong carried cycles\nwant:%d\ngot :%d", tt.wantCarry, g.frameCycles)
			}
		})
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
