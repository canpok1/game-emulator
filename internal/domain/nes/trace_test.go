package nes

import (
	"bytes"
	"strings"
	"testing"
)

func TestNESTraceIOAccess(t *testing.T) {
	t.Parallel()

	// I/O レジスタ（$2000〜$401F）の読み書きだけを、読み書きした瞬間の PPU の位置つきで残す
	tests := []struct {
		name   string
		access func(n *nes)
		want   []ioAccess
	}{
		{name: "when PPU register is written, record write", access: func(n *nes) { n.bus.write(0x2001, 0x1E) }, want: []ioAccess{{write: true, addr: 0x2001, data: 0x1E}}},
		{name: "when controller is read, record read value", access: func(n *nes) { n.bus.read(0x4016) }, want: []ioAccess{{addr: 0x4016, data: 0x40}}},
		{name: "when dummy write is done, mark it", access: func(n *nes) { n.bus.dummyWrite(0x4000, 0x12) }, want: []ioAccess{{write: true, dummy: true, addr: 0x4000, data: 0x12}}},
		{name: "when RAM is written, record nothing", access: func(n *nes) { n.bus.write(0x0010, 0x01) }, want: nil},
		{name: "when cartridge is read, record nothing", access: func(n *nes) { n.bus.read(0x8000) }, want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			n := newTestNESInternal(t)
			n.SetTrace(&bytes.Buffer{})
			n.bus.openBus = 0x40
			// 読み書きの位置は、サイクルの初めから ppuDotsBeforeAccess ドット進んだところ
			n.ppuDelayCycles = 0
			n.ppu.scanline, n.ppu.dot = 100, 10
			tt.access(n)
			got := n.bus.ioTrace.accesses
			if len(got) != len(tt.want) {
				t.Fatalf("wrong accesses\nwant:%+v\ngot :%+v", tt.want, got)
			}
			for i, w := range tt.want {
				w.scanline, w.dot = 100, 10+ppuDotsBeforeAccess
				checkEqual(t, "access", w, got[i])
			}
		})
	}
}

func TestNESTraceOutput(t *testing.T) {
	t.Parallel()

	// 命令の行のあとに、その命令の I/O の行を書く。止めたら書かない
	tests := []struct {
		name      string
		stop      bool
		wantLines int
		wantIO    string
	}{
		{name: "when tracing, write instruction and I/O lines", wantLines: 2, wantIO: "      W $2001 = $1E  line 100 dot  12"},
		{name: "when stopped, write nothing", stop: true, wantLines: 0},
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
			n.ppuDelayCycles = 0
			n.ppu.scanline, n.ppu.dot = 100, 10
			n.bus.write(0x2001, 0x1E)
			if n.cpu.trace != nil {
				n.cpu.trace.begin(n.cpu)
			}
			n.writeTrace()
			lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
			if out.Len() == 0 {
				lines = nil
			}
			checkEqual(t, "lines", tt.wantLines, len(lines))
			if tt.wantIO != "" && len(lines) == 2 {
				checkEqual(t, "I/O line", tt.wantIO, lines[1])
			}
		})
	}
}
