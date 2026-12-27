package nes

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// ioRanges は I/O レジスタ（$2000〜$401F）の範囲。
var ioRanges = []machine.AddressRange{{First: 0x2000, Last: 0x401F}}

func TestNESTraceMemoryAccess(t *testing.T) {
	t.Parallel()

	// 範囲（ここでは I/O レジスタ $2000〜$401F）の読み書きだけを、読み書きした瞬間の PPU の位置つきで残す
	tests := []struct {
		name   string
		access func(n *nes)
		want   []memoryAccess // scanline は 100、dot は 0 なら 10 + ppuDotsBeforeAccess（サイクルの初めから進んだ読み書きの位置）
	}{
		{name: "when PPU register is written, record write", access: func(n *nes) { n.bus.write(0x2001, 0x1E) }, want: []memoryAccess{{kind: accessWrite, addr: 0x2001, data: 0x1E}}},
		{name: "when sprite zero hit rises at the end of PPUSTATUS read, record value at the end", access: func(n *nes) {
			// 読み出しの途中では重なっておらず、サイクルの最後のドット（dot 12）でスプライト0と BG が重なる
			n.ppu.mask = 0x1E
			n.ppu.bg.patternL = 0xFFFF
			n.ppu.sprites.zero = true
			n.ppu.sprites.lines[0] = lineSprite{counter: ppuDotsBeforeAccess, patternL: 0xFF}
			n.bus.read(0x2002)
		}, want: []memoryAccess{{kind: accessRead, addr: 0x2002, data: 0x40}}},
		{name: "when controller is read, record read value", access: func(n *nes) { n.bus.read(0x4016) }, want: []memoryAccess{{kind: accessRead, addr: 0x4016, data: 0x40}}},
		{name: "when dummy write is done, mark it", access: func(n *nes) { n.bus.dummyWrite(0x4000, 0x12) }, want: []memoryAccess{{kind: accessDummyWrite, addr: 0x4000, data: 0x12}}},
		{name: "when halted CPU reads again, mark it", access: func(n *nes) { n.bus.repeatHaltedRead(0x4016, true, false) }, want: []memoryAccess{{kind: accessHaltedRead, addr: 0x4016, data: 0x40, dot: 10}}}, // 止まったサイクルの読み直しは時間を進めない
		{name: "when last I/O register is written, record write", access: func(n *nes) { n.bus.write(0x401F, 0x01) }, want: []memoryAccess{{kind: accessWrite, addr: 0x401F, data: 0x01}}},
		{name: "when address after I/O registers is written, record nothing", access: func(n *nes) { n.bus.write(0x4020, 0x01) }, want: nil},
		{name: "when RAM mirror before PPU is written, record nothing", access: func(n *nes) { n.bus.write(0x1FFF, 0x01) }, want: nil},
		{name: "when cartridge is read, record nothing", access: func(n *nes) { n.bus.read(0x8000) }, want: nil},
		// OAMDMA は $4014 に書いたあとの読み出しのサイクルで行う。DMA の読み出し（$4000〜）は CPU の読み書きではないので残さない
		{name: "when OAM DMA reads traced range, record only CPU accesses", access: func(n *nes) {
			n.bus.write(0x4014, 0x40)
			n.bus.read(0x8000)
		}, want: []memoryAccess{{kind: accessWrite, addr: 0x4014, data: 0x40}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			n := newTestNESInternal(t)
			n.SetTrace(&bytes.Buffer{}, machine.TraceOptions{MemoryAccess: ioRanges})
			n.bus.openBus = 0x40
			n.ppuDelayCycles = 0
			movePPU(n.ppu, 100, 10)
			n.ppu.deferLimit = ppuDotsPerLine // 先送りしているあいだも、位置と値が正しいことを見る
			tt.access(n)
			got := n.bus.accessTrace.accesses
			if len(got) != len(tt.want) {
				t.Fatalf("wrong accesses\nwant:%+v\ngot :%+v", tt.want, got)
			}
			for i, w := range tt.want {
				w.scanline = 100
				if w.dot == 0 {
					w.dot = 10 + ppuDotsBeforeAccess
				}
				checkEqual(t, "access", w, got[i])
			}
		})
	}
}

func TestNESTraceInstructionPosition(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		steps int // リセットのあとに実行する命令の数。最後の命令の位置を見る
		want  uint16
	}{
		{name: "when first instruction is traced, record its start", steps: 1, want: 10},
		{name: "when PPU dots of previous instruction are deferred, record dot after them", steps: 2, want: 10 + 2*ppuDotsPerCPUCycle},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			n := newTestNESInternal(t)
			n.step(machine.Input{})
			movePPU(n.ppu, 100, 10)
			n.ppu.deferLimit = ppuDotsPerLine
			n.SetTrace(&bytes.Buffer{}, machine.TraceOptions{Instructions: true})
			for range tt.steps {
				n.step(machine.Input{})
			}
			checkEqual(t, "scanline", uint16(100), n.cpu.trace.scanline)
			checkEqual(t, "dot", tt.want, n.cpu.trace.dot)
		})
	}
}

// TestNESTraceStopsSkippingCycles は、命令の実行ログを取っているあいだ、サイクルを数えるだけにしないかを確かめる
// （数えるだけにすると、ログに残す $4015 などの値が古くなる）。
func TestNESTraceStopsSkippingCycles(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		opts machine.TraceOptions
	}{
		{name: "when instructions are traced, advance PPU and APU every cycle", opts: machine.TraceOptions{Instructions: true}},
		{name: "when memory accesses are traced, advance PPU and APU every cycle", opts: machine.TraceOptions{MemoryAccess: ioRanges}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			n := newTestNESInternal(t)
			n.SetTrace(&bytes.Buffer{}, tt.opts)
			skipped := 0
			n.bus.clockSkipped = func(cycles int) { skipped += cycles }
			n.RunFrame(machine.Input{})
			checkEqual(t, "skipped cycles", 0, skipped)
		})
	}
}

func TestMemoryAccessString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		kind accessKind
		want string
	}{
		{name: "when read, write R", kind: accessRead, want: "      R $2002 = $80  PPU: 41,241"},
		{name: "when halted read, write R(halted)", kind: accessHaltedRead, want: "      R(halted) $2002 = $80  PPU: 41,241"},
		{name: "when write, write W", kind: accessWrite, want: "      W $2002 = $80  PPU: 41,241"},
		{name: "when dummy write, write W(dummy)", kind: accessDummyWrite, want: "      W(dummy) $2002 = $80  PPU: 41,241"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := memoryAccess{kind: tt.kind, addr: 0x2002, data: 0x80, scanline: 241, dot: 41}
			checkEqual(t, "line", tt.want, a.String())
		})
	}
}

// failWriter は書くといつも失敗する。
type failWriter struct{}

var errWrite = errors.New("write failed")

func (failWriter) Write([]byte) (int, error) { return 0, errWrite }

func TestNESTraceOutput(t *testing.T) {
	t.Parallel()

	// 命令ごとに命令の行を書き、その命令の読み書きの行を続ける（次の命令に持ち越さない）。止めたら書かない。
	// テスト用のプログラムは LDA #$80 → STA $2000 → LDA #$01 → STA $4016。電源投入直後の 1 回目はリセットの処理で、命令の行は無い
	tests := []struct {
		name       string
		opts       machine.TraceOptions
		stop       bool
		wantPrefix []string // 各行の頭
	}{
		{
			name:       "when instructions and I/O access are traced, write instruction lines followed by their access lines",
			opts:       machine.TraceOptions{Instructions: true, MemoryAccess: ioRanges},
			wantPrefix: []string{"8000  A9 80", "8002  8D 00 20", "      W $2000 = $80", "8005  A9 01", "8007  8D 16 40", "      W $4016 = $01"},
		},
		{
			name:       "when only instructions are traced, write instruction lines",
			opts:       machine.TraceOptions{Instructions: true},
			wantPrefix: []string{"8000  A9 80", "8002  8D 00 20", "8005  A9 01", "8007  8D 16 40"},
		},
		{
			name:       "when only program reads are traced, write opcode and operand reads",
			opts:       machine.TraceOptions{MemoryAccess: []machine.AddressRange{{First: 0x8000, Last: 0x8001}}},
			wantPrefix: []string{"      R $8000 = $A9", "      R $8001 = $80"},
		},
		{
			name:       "when reset reads traced vector, write reset mark before its access lines",
			opts:       machine.TraceOptions{Instructions: true, MemoryAccess: []machine.AddressRange{{First: 0xFFFC, Last: 0xFFFD}}},
			wantPrefix: []string{"----  reset or interrupt", "      R $FFFC = $00", "      R $FFFD = $80", "8000  A9 80", "8002  8D 00 20", "8005  A9 01", "8007  8D 16 40"},
		},
		{name: "when stopped, write nothing", opts: machine.TraceOptions{Instructions: true}, stop: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			n := newTestNESInternal(t)
			var out bytes.Buffer
			n.SetTrace(&out, tt.opts)
			if tt.stop {
				n.stopTrace()
			}
			for range 5 {
				n.step(machine.Input{})
			}
			var lines []string
			if out.Len() > 0 {
				lines = strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
			}
			checkEqual(t, "lines", len(tt.wantPrefix), len(lines))
			for i, p := range tt.wantPrefix {
				if i < len(lines) && !strings.HasPrefix(lines[i], p) {
					t.Errorf("wrong line %v\nwant:%q...\ngot :%q", i, p, lines[i])
				}
			}
		})
	}
}

func TestNESTraceWriteError(t *testing.T) {
	t.Parallel()

	// 書けなければ実行ログを止め、エミュレーションは続ける
	tests := []struct {
		name string
	}{
		{name: "when writer fails, stop tracing and keep running"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			n := newTestNESInternal(t)
			n.SetTrace(failWriter{}, machine.TraceOptions{Instructions: true, MemoryAccess: ioRanges})
			// 1 回目はリセットの処理で書かないので、2 回目（LDA #$80）で書けずに止まる
			n.step(machine.Input{})
			n.step(machine.Input{})
			checkEqual(t, "tracing", false, n.traceOut != nil || n.cpu.trace != nil || n.bus.accessTrace != nil)
			pc := n.cpu.pc
			n.step(machine.Input{})
			if n.cpu.pc == pc {
				t.Errorf("wrong PC after trace error\nwant:advanced from %#04x\ngot :%#04x", pc, n.cpu.pc)
			}
		})
	}
}
