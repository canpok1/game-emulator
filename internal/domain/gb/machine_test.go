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
