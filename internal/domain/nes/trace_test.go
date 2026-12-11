package nes

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

func TestNESTraceIOAccess(t *testing.T) {
	t.Parallel()

	// I/O レジスタ（$2000〜$401F）の読み書きだけを、読み書きした瞬間の PPU の位置つきで残す
	tests := []struct {
		name   string
		access func(n *nes)
		want   []ioAccess // scanline は 100、dot は 0 なら 10 + ppuDotsBeforeAccess（サイクルの初めから進んだ読み書きの位置）
	}{
		{name: "when PPU register is written, record write", access: func(n *nes) { n.bus.write(0x2001, 0x1E) }, want: []ioAccess{{kind: ioWrite, addr: 0x2001, data: 0x1E}}},
		{name: "when controller is read, record read value", access: func(n *nes) { n.bus.read(0x4016) }, want: []ioAccess{{kind: ioRead, addr: 0x4016, data: 0x40}}},
		{name: "when dummy write is done, mark it", access: func(n *nes) { n.bus.dummyWrite(0x4000, 0x12) }, want: []ioAccess{{kind: ioDummyWrite, addr: 0x4000, data: 0x12}}},
		{name: "when halted CPU reads again, mark it", access: func(n *nes) { n.bus.repeatHaltedRead(0x4016, true) }, want: []ioAccess{{kind: ioHaltedRead, addr: 0x4016, data: 0x40, dot: 10}}}, // 止まったサイクルの読み直しは時間を進めない
		{name: "when last I/O register is written, record write", access: func(n *nes) { n.bus.write(0x401F, 0x01) }, want: []ioAccess{{kind: ioWrite, addr: 0x401F, data: 0x01}}},
		{name: "when address after I/O registers is written, record nothing", access: func(n *nes) { n.bus.write(0x4020, 0x01) }, want: nil},
		{name: "when RAM mirror before PPU is written, record nothing", access: func(n *nes) { n.bus.write(0x1FFF, 0x01) }, want: nil},
		{name: "when cartridge is read, record nothing", access: func(n *nes) { n.bus.read(0x8000) }, want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			n := newTestNESInternal(t)
			n.SetTrace(&bytes.Buffer{})
			n.bus.openBus = 0x40
			n.ppuDelayCycles = 0
			n.ppu.scanline, n.ppu.dot = 100, 10
			tt.access(n)
			got := n.bus.ioTrace.accesses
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

func TestIOAccessString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		kind ioAccessKind
		want string
	}{
		{name: "when read, write R", kind: ioRead, want: "      R $2002 = $80  PPU: 41,241"},
		{name: "when halted read, write R(halted)", kind: ioHaltedRead, want: "      R(halted) $2002 = $80  PPU: 41,241"},
		{name: "when write, write W", kind: ioWrite, want: "      W $2002 = $80  PPU: 41,241"},
		{name: "when dummy write, write W(dummy)", kind: ioDummyWrite, want: "      W(dummy) $2002 = $80  PPU: 41,241"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := ioAccess{kind: tt.kind, addr: 0x2002, data: 0x80, scanline: 241, dot: 41}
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

	// 命令ごとに命令の行を書き、その命令の I/O の行を続ける（次の命令に持ち越さない）。止めたら書かない。
	// テスト用のプログラムは LDA #$80 → STA $2000 → LDA #$01 → STA $4016。電源投入直後の 1 回目はリセットの処理で、命令の行は無い
	tests := []struct {
		name        string
		stop        bool
		wantPrefix  []string // 各行の頭
		wantStopped bool
	}{
		{
			name:       "when tracing, write instruction lines followed by their I/O lines",
			wantPrefix: []string{"8000  A9 80", "8002  8D 00 20", "      W $2000 = $80", "8005  A9 01", "8007  8D 16 40", "      W $4016 = $01"},
		},
		{name: "when stopped, write nothing", stop: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			n := newTestNESInternal(t)
			var out bytes.Buffer
			n.SetTrace(&out)
			if tt.stop {
				n.SetTrace(nil)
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
			n.SetTrace(failWriter{})
			// 1 回目はリセットの処理で書かないので、2 回目（LDA #$80）で書けずに止まる
			n.step(machine.Input{})
			n.step(machine.Input{})
			checkEqual(t, "tracing", false, n.traceOut != nil || n.cpu.trace != nil || n.bus.ioTrace != nil)
			pc := n.cpu.pc
			n.step(machine.Input{})
			if n.cpu.pc == pc {
				t.Errorf("wrong PC after trace error\nwant:advanced from %#04x\ngot :%#04x", pc, n.cpu.pc)
			}
		})
	}
}
