package nes

import (
	"fmt"
	"testing"
)

func TestAPULengthCounter(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		operate func(l *apuLengthCounter)
		want    byte
	}{
		{
			name: "when enabled and load index 0x01, value is 254",
			operate: func(l *apuLengthCounter) {
				l.setEnabled(true)
				l.load(0x01)
			},
			want: 254,
		},
		{
			name: "when enabled and load index 0x1F, value is 30",
			operate: func(l *apuLengthCounter) {
				l.setEnabled(true)
				l.load(0x1F)
			},
			want: 30,
		},
		{
			name: "when disabled and load, value stays 0",
			operate: func(l *apuLengthCounter) {
				l.load(0x01)
			},
			want: 0,
		},
		{
			name: "when disabled after load, value becomes 0",
			operate: func(l *apuLengthCounter) {
				l.setEnabled(true)
				l.load(0x01)
				l.setEnabled(false)
			},
			want: 0,
		},
		{
			name: "when clocked twice, value decreases by 2",
			operate: func(l *apuLengthCounter) {
				l.setEnabled(true)
				l.load(0x00)
				l.clock()
				l.clock()
			},
			want: 8,
		},
		{
			name: "when halted and clocked, value does not change",
			operate: func(l *apuLengthCounter) {
				l.setEnabled(true)
				l.load(0x00)
				l.setHalt(true)
				l.clock()
			},
			want: 10,
		},
		{
			name: "when value is 0 and clocked, value stays 0",
			operate: func(l *apuLengthCounter) {
				l.setEnabled(true)
				l.load(0x03)
				l.clock()
				l.clock()
				l.clock()
			},
			want: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			l := newAPULengthCounter()
			tt.operate(l)
			if got := l.value(); got != tt.want {
				t.Errorf("wrong value\nwant:%v\ngot :%v", tt.want, got)
			}
			if got := l.isActive(); got != (tt.want > 0) {
				t.Errorf("wrong active\nwant:%v\ngot :%v", tt.want > 0, got)
			}
		})
	}
}

func TestAPULengthCounterTable(t *testing.T) {
	t.Parallel()

	// docs/spec/nes/apu.md の「長さカウンタ」の表（番号 $00〜$1F の順）
	want := [32]byte{
		10, 254, 20, 2, 40, 4, 80, 6, 160, 8, 60, 10, 14, 12, 26, 14,
		12, 16, 24, 18, 48, 20, 96, 22, 192, 24, 72, 26, 16, 28, 32, 30,
	}

	for index, w := range want {
		t.Run(fmt.Sprintf("when index is $%02X, load %d", index, w), func(t *testing.T) {
			t.Parallel()

			l := newAPULengthCounter()
			l.setEnabled(true)
			l.load(byte(index))
			if got := l.value(); got != w {
				t.Errorf("wrong value\nwant:%v\ngot :%v", w, got)
			}
		})
	}
}

func TestAPULengthCounterLoad(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		operate func(l *apuLengthCounter)
		want    byte
	}{
		{
			name: "when index has bits above 5, use only low 5 bits",
			operate: func(l *apuLengthCounter) {
				l.setEnabled(true)
				l.load(0x21)
			},
			want: 254,
		},
		{
			name: "when halted and loaded, load the value",
			operate: func(l *apuLengthCounter) {
				l.setEnabled(true)
				l.setHalt(true)
				l.load(0x01)
			},
			want: 254,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			l := newAPULengthCounter()
			tt.operate(l)
			if got := l.value(); got != tt.want {
				t.Errorf("wrong value\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}
