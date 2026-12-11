package it_test

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
	"github.com/canpok1/game-emulator/internal/domain/machine"
	"github.com/canpok1/game-emulator/internal/domain/nes"
)

// accuracyCoinInput は AccuracyCoin の i 回目（0 から数える）の RunFrame の入力。
func accuracyCoinInput(i int) machine.Input {
	var in machine.Input
	if i >= accuracyCoinStartFrom && i < accuracyCoinStartTo {
		in.Pads[0] = machine.Buttons(machine.ButtonStart)
	}
	return in
}

// TestStateContinue は、AccuracyCoin で全項目を実行している途中で状態を保存し、新しい NES に読み込むと、
// そのあとの画面と状態が保存した NES と同じになるかを確かめる。CPU・PPU・APU（DMC を含む）がすべて動いている状態で確かめるため。
func TestStateContinue(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		saveAfter int // この回数だけ RunFrame してから保存する
		frames    int // 保存したあとに比べる RunFrame の回数
	}{
		{name: "when saved before START, continue the same", saveAfter: 100, frames: 60},
		{name: "when saved while running tests, continue the same", saveAfter: 1500, frames: 120},
	}

	rom, err := os.ReadFile(accuracyCoinROMPath)
	if err != nil {
		t.Fatalf("failed to read ROM; path: %v: %v", accuracyCoinROMPath, err)
	}
	newNES := func(t *testing.T) machine.Machine {
		t.Helper()
		m, err := nes.Factory{}.New(rom, machine.Options{SampleRate: 48000})
		if err != nil {
			t.Fatalf("failed to create NES; path: %v: %v", accuracyCoinROMPath, err)
		}
		return m
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			src := newNES(t)
			for i := range tt.saveAfter {
				src.RunFrame(accuracyCoinInput(i))
			}
			state, err := src.SaveState()
			if err != nil {
				t.Fatalf("failed to save state: %v", err)
			}
			dst := newNES(t)
			if err := dst.LoadState(state); err != nil {
				t.Fatalf("failed to load state: %v", err)
			}

			for i := tt.saveAfter; i < tt.saveAfter+tt.frames; i++ {
				want := src.RunFrame(accuracyCoinInput(i)).Frame.Pix
				got := dst.RunFrame(accuracyCoinInput(i)).Frame.Pix
				if !bytes.Equal(want, got) {
					t.Fatalf("wrong frame after load\nwant:same as saved NES\ngot :different at RunFrame %v", i)
				}
			}
			wantState, err := src.SaveState()
			if err != nil {
				t.Fatalf("failed to save state: %v", err)
			}
			gotState, err := dst.SaveState()
			if err != nil {
				t.Fatalf("failed to save state: %v", err)
			}
			if !bytes.Equal(wantState, gotState) {
				t.Errorf("wrong state after %v frames\nwant:same as saved NES\ngot :different", tt.frames)
			}
		})
	}
}

// scriptTimingFrames は TestSessionScriptTiming で動かすフレーム数（RunFrame の回数）。
const scriptTimingFrames = 1500

// parseState は状態の JSON を比べられる形にする。
func parseState(t *testing.T, data []byte) map[string]any {
	t.Helper()

	var s map[string]any
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatalf("failed to parse state: %v", err)
	}
	return s
}

// TestSessionScriptTiming は、nes-go の入力スクリプトを電源投入から emulator.Session で再生すると、
// nes-go と同じく入力を RunFrame に渡したとき（k フレーム目の入力を k+1 回目に渡す）と同じ状態になるかを確かめる。
func TestSessionScriptTiming(t *testing.T) {
	t.Parallel()

	rom, err := os.ReadFile(accuracyCoinROMPath)
	if err != nil {
		t.Fatalf("failed to read ROM; path: %v: %v", accuracyCoinROMPath, err)
	}
	run := func(t *testing.T, prepare func(m machine.Machine)) []byte {
		t.Helper()
		m, err := nes.Factory{}.New(rom, machine.Options{})
		if err != nil {
			t.Fatalf("failed to create NES; path: %v: %v", accuracyCoinROMPath, err)
		}
		prepare(m)
		data, err := m.SaveState()
		if err != nil {
			t.Fatalf("failed to save state: %v", err)
		}
		return data
	}

	want := run(t, func(m machine.Machine) {
		for i := range scriptTimingFrames {
			m.RunFrame(accuracyCoinInput(i))
		}
	})
	got := run(t, func(m machine.Machine) {
		script, err := emulator.ParseScript(strings.NewReader("120 -\n5 START\n3875 -\n"))
		if err != nil {
			t.Fatalf("failed to parse script: %v", err)
		}
		s := emulator.NewSession(m, rom)
		s.PlayScript(script)
		for range scriptTimingFrames {
			s.Step(0)
		}
	})
	wantState, gotState := parseState(t, want), parseState(t, got)
	for key, w := range wantState {
		if !reflect.DeepEqual(w, gotState[key]) {
			t.Errorf("wrong state; key: %v\nwant:same as RunFrame with the script input\ngot :different", key)
		}
	}
}
