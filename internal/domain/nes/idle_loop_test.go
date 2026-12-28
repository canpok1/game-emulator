package nes

import (
	"bytes"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// newIdleLoopNES は、NMI を有効にして $8040 の loop を回り続ける NES を作る。NMI のたびに $0020 を 1 増やし、$0030 を 1 増やす（loop が待つ値。loop を抜けると 0 に戻す）。
func newIdleLoopNES(t *testing.T, loop []byte) *nes {
	t.Helper()

	rom := buildROM(t, 2, 1, 0, 0)
	prg := rom[16:]
	copy(prg, []byte{
		0x2C, 0x02, 0x20, // $8000 BIT $2002
		0x10, 0xFB, // BPL $8000（電源投入直後は $2000 への書き込みが無視されるので、VBlank を 2 回待つ）
		0x2C, 0x02, 0x20, // $8005 BIT $2002
		0x10, 0xFB, // BPL $8005
		0xA9, 0x80, // LDA #$80
		0x8D, 0x00, 0x20, // STA $2000
		0xA2, 0x01, // LDX #$01
		0xA9, 0x00, // LDA #$00
		0x4C, 0x40, 0x80, // JMP $8040
	})
	copy(prg[0x0040:], loop)
	copy(prg[0x0040+len(loop):], []byte{0xE6, 0x31, 0xA9, 0x00, 0x85, 0x30, 0x4C, 0x40, 0x80}) // ループを抜けたら INC $31; LDA #$00; STA $30; JMP $8040
	copy(prg[0x0100:], []byte{0xE6, 0x20, 0xE6, 0x30, 0x40})                                   // INC $20; INC $30; RTI
	copy(prg[0x7FFA:], []byte{0x00, 0x81, 0x00, 0x80, 0x00, 0x81})
	cart, err := newCartridge(rom)
	if err != nil {
		t.Fatalf("failed to create cartridge: %v", err)
	}
	return newNES(cart, testSampleRate)
}

// TestNESIdleLoop は、待ちループをまとめて進めた結果が毎サイクル進めた結果と同じになり、まとめてよいループだけをまとめるかを確かめる。
func TestNESIdleLoop(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		loop     []byte
		wantSkip bool // まとめて進めるか
	}{
		{name: "when loop only jumps to itself, skip laps", loop: []byte{0x4C, 0x40, 0x80}, wantSkip: true},
		{name: "when loop waits for memory, skip laps", loop: []byte{0xA5, 0x30, 0xF0, 0xFC}, wantSkip: true}, // LDA $30; BEQ
		{
			name:     "when loop counts in RAM while waiting, skip laps and add count",
			loop:     []byte{0xEA, 0xE6, 0x12, 0xAD, 0x30, 0x00, 0xF0, 0xF8}, // NOP; INC $12; LDA $0030; BEQ
			wantSkip: true,
		},
		{
			name:     "when loop counts at two addresses, skip laps and add both",
			loop:     []byte{0xE6, 0x12, 0xEE, 0x13, 0x01, 0xA5, 0x30, 0xF0, 0xF7}, // INC $12; INC $0113; LDA $30; BEQ
			wantSkip: true,
		},
		{
			name: "when loop reads its counter through mirror, do not skip",
			loop: []byte{0xE6, 0x12, 0xAD, 0x12, 0x08, 0xA5, 0x30, 0xF0, 0xF7}, // INC $12; LDA $0812; LDA $30; BEQ
		},
		{
			name: "when loop reads its counter with index, do not skip",
			loop: []byte{0xE6, 0x13, 0xB5, 0x12, 0xA5, 0x30, 0xF0, 0xF8}, // INC $13; LDA $12,X（X は 1）; LDA $30; BEQ
		},
		{
			name: "when loop counts in PRG RAM, do not skip",
			loop: []byte{0xEE, 0x00, 0x60, 0xA5, 0x30, 0xF0, 0xF9}, // INC $6000; LDA $30; BEQ
		},
		{
			name: "when counting loop is too long, do not skip",
			loop: append(append([]byte{0xE6, 0x12}, bytes.Repeat([]byte{0xEA}, idleLoopMaxBytes)...), 0xA5, 0x30, 0xF0, 0xE2), // INC $12; NOP…; LDA $30; BEQ
		},
		{
			name: "when counting loop is in RAM, do not skip",
			// $0300 に INC $12; LDA $30; BEQ $0300; JMP $805B を書いて飛ぶ。$805B は loop の次
			loop: []byte{
				0xA2, 0x08, // $8040 LDX #$08
				0xBD, 0x52, 0x80, // $8042 LDA $8052,X
				0x9D, 0x00, 0x03, // STA $0300,X
				0xCA,       // DEX
				0x10, 0xF7, // BPL $8042
				0xA2, 0x01, // LDX #$01
				0x4C, 0x00, 0x03, // JMP $0300
				0xEA, 0xEA, // $8050
				0xE6, 0x12, 0xA5, 0x30, 0xF0, 0xFA, 0x4C, 0x5B, 0x80, // $8052 ここを写す
			},
		},
		{
			name: "when loop branches on result of count, do not skip",
			loop: []byte{0xA5, 0x30, 0xE6, 0x12, 0xD0, 0xFA}, // LDA $30; INC $12; BNE
		},
		{
			name: "when loop counts same address twice, do not skip",
			loop: []byte{0xE6, 0x12, 0xE6, 0x12, 0xA5, 0x30, 0xF0, 0xF8}, // INC $12; INC $12; LDA $30; BEQ
		},
		{
			name: "when loop writes memory other than count, do not skip",
			loop: []byte{0x86, 0x12, 0xA5, 0x30, 0xF0, 0xFA}, // STX $12; LDA $30; BEQ
		},
		{
			name: "when loop changes register, do not skip",
			loop: []byte{0xE8, 0xA5, 0x30, 0xF0, 0xFB}, // INX; LDA $30; BEQ
		},
		{
			name: "when loop polls PPU status, do not skip",
			loop: []byte{0xAD, 0x02, 0x20, 0xA5, 0x30, 0xF0, 0xF9}, // LDA $2002; LDA $30; BEQ
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			want, got := newIdleLoopNES(t, tt.loop), newIdleLoopNES(t, tt.loop)
			disableQuietCycles(want)

			skipped := false
			for frame := range 20 {
				want.RunFrame(machine.Input{})
				for {
					before := got.cycles + got.bus.skippedCycles
					done := got.step(machine.Input{})
					// 1 命令は、OAMDMA と DMC の DMA が無ければ 8 サイクルまで
					skipped = skipped || got.cycles+got.bus.skippedCycles-before > 8
					if done {
						break
					}
				}
				got.bus.applySkippedCycles()
				got.takeAudio()

				if want.cycles != got.cycles {
					t.Fatalf("wrong cycles; frame: %d\nwant:%v\ngot :%v", frame, want.cycles, got.cycles)
				}
				if w, g := stateJSON(t, want), stateJSON(t, got); w != g {
					t.Fatalf("wrong state; frame: %d\nwant:%v\ngot :%v", frame, w, g)
				}
			}
			if got.bus.ram[0x20] == 0 {
				t.Errorf("wrong NMI count\nwant:>0\ngot :0")
			}
			if skipped != tt.wantSkip {
				t.Errorf("wrong skipped\nwant:%v\ngot :%v", tt.wantSkip, skipped)
			}
		})
	}
}
