package nes

import (
	"reflect"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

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
				b.write(0x4016, 1)
				b.write(0x4016, 0)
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
				b.write(0x4016, 1)
				b.write(0x4016, 0)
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
				b.write(0x4016, 1)
				b.write(0x4016, 0)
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
				b.write(0x4016, 1)
				b.write(0x4016, 0)
				got := []byte{b.read(0x4016), b.read(0x4016)}
				b.write(0x4016, 1)
				b.write(0x4016, 0)
				return append(got, b.read(0x4016), b.read(0x4016), b.read(0x4016))
			},
			want: []byte{1, 0, 1, 0, 1},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b, _, _ := newTestBus(t, 0)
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
