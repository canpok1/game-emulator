package nes

import (
	"reflect"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// strobePads は $4016 に 1 を書いてから 0 を書く。ストローブは put サイクルの頭で移るので、書いたあとに 2 サイクルずつ置く。
func strobePads(b *bus) {
	b.write(0x4016, 1)
	b.idle()
	b.idle()
	b.write(0x4016, 0)
	b.idle()
	b.idle()
}

func TestBusControllerPorts(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		buttons machine.Buttons
		act     func(b *bus) []byte
		want    []byte
	}{
		{
			name:    "when strobe goes 1 then 0, read 8 buttons in order and then 1",
			buttons: machine.Buttons(machine.ButtonA | machine.ButtonStart | machine.ButtonRight),
			act: func(b *bus) []byte {
				strobePads(b)
				got := make([]byte, 10)
				for i := range got {
					got[i] = b.read(0x4016)
				}
				return got
			},
			want: []byte{1, 0, 0, 1, 0, 0, 0, 1, 1, 1},
		},
		{
			name:    "when strobe stays 1, keep returning A",
			buttons: machine.Buttons(machine.ButtonA),
			act: func(b *bus) []byte {
				b.write(0x4016, 1)
				return []byte{b.read(0x4016), b.read(0x4016), b.read(0x4016)}
			},
			want: []byte{1, 1, 1},
		},
		{
			name:    "when only the first controller is pressed, the second reads 0 then 1",
			buttons: machine.Buttons(machine.ButtonB),
			act: func(b *bus) []byte {
				strobePads(b)
				got := make([]byte, 9)
				for i := range got {
					got[i] = b.read(0x4017)
				}
				return got
			},
			want: []byte{0, 0, 0, 0, 0, 0, 0, 0, 1},
		},
		{
			name:    "when buttons are logical X and L, NES ignores them",
			buttons: machine.Buttons(machine.ButtonX | machine.ButtonL),
			act: func(b *bus) []byte {
				strobePads(b)
				got := make([]byte, 8)
				for i := range got {
					got[i] = b.read(0x4016)
				}
				return got
			},
			want: []byte{0, 0, 0, 0, 0, 0, 0, 0},
		},
		{
			name:    "when strobe rises again while reading, restart from A",
			buttons: machine.Buttons(machine.ButtonA | machine.ButtonSelect),
			act: func(b *bus) []byte {
				strobePads(b)
				got := []byte{b.read(0x4016), b.read(0x4016)}
				strobePads(b)
				return append(got, b.read(0x4016), b.read(0x4016), b.read(0x4016))
			},
			want: []byte{1, 0, 1, 0, 1},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b, _, _, _ := newDMATestBus(t, 0)
			b.pads[0].load(tt.buttons)
			if got := tt.act(b); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong bits\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}

func TestControllerRead(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		buttons machine.Buttons
		strobe  bool
		advance bool
		reads   int
		want    []byte
	}{
		{name: "when strobe is 1, keep returning A", buttons: machine.Buttons(machine.ButtonA), strobe: true, advance: true, reads: 3, want: []byte{1, 1, 1}},
		{name: "when not advancing, keep returning the same bit", buttons: machine.Buttons(machine.ButtonA), advance: false, reads: 3, want: []byte{1, 1, 1}},
		{name: "when advancing past 8 reads, return 1", buttons: 0, advance: true, reads: 10, want: []byte{0, 0, 0, 0, 0, 0, 0, 0, 1, 1}},
		{name: "when loaded with down and left, read them at 6th and 7th", buttons: machine.Buttons(machine.ButtonDown | machine.ButtonLeft), advance: true, reads: 8, want: []byte{0, 0, 0, 0, 0, 1, 1, 0}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var p controller
			p.load(tt.buttons)
			got := make([]byte, tt.reads)
			for i := range got {
				got[i] = p.read(tt.strobe, tt.advance)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong bits\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}

func TestBusPadStrobeLatch(t *testing.T) {
	t.Parallel()

	// $4016 に 1 を書いた次のサイクルで 0 を書く（1 サイクルだけのストローブ）。ストローブは get から put へ移るときにだけ移る
	tests := []struct {
		name      string
		apuCycles uint64 // 1 を書くサイクル（偶数なら get）
		wantReset bool   // コントローラの読み出し位置が A に戻るか
	}{
		{name: "when 1 is written on a get cycle, strobe the controllers on the next put cycle", apuCycles: 100, wantReset: true},
		{name: "when 1 is written on a put cycle and 0 on the next get cycle, do not strobe", apuCycles: 101, wantReset: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b, _, _, _ := newDMATestBus(t, tt.apuCycles)
			b.pads[0].readCount = 3
			b.write(0x4016, 1)
			b.write(0x4016, 0)
			b.idle()
			b.idle()
			checkEqual(t, "read position reset", tt.wantReset, b.pads[0].readCount == 0)
			checkEqual(t, "strobe", false, b.padStrobe)
		})
	}
}
