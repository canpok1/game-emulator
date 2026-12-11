package emulator

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

var testROM = []byte("test rom")

func TestSaveState(t *testing.T) {
	t.Parallel()

	errSave := errors.New("save failed")
	tests := []struct {
		name    string
		m       *fakeMachine
		want    string
		wantErr error
	}{
		{
			name: "when machine saves, wrap it with system and ROM hash",
			m:    &fakeMachine{frames: 3},
			// sha256("test rom")
			want: fmt.Sprintf(`{"format":"game-emulator-state","version":1,"system":"nes","rom_sha256":"%v","machine":3}`, romSHA256(testROM)),
		},
		{name: "when machine fails to save, fail", m: &fakeMachine{saveErr: errSave}, wantErr: errSave},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			data, err := SaveState(tt.m, machine.SystemNES, testROM)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
			if err != nil {
				return
			}
			var compact map[string]any
			if err := json.Unmarshal(data, &compact); err != nil {
				t.Fatalf("failed to parse state: %v", err)
			}
			got, err := json.Marshal(compact)
			if err != nil {
				t.Fatalf("failed to encode state: %v", err)
			}
			var want map[string]any
			if err := json.Unmarshal([]byte(tt.want), &want); err != nil {
				t.Fatalf("failed to parse want: %v", err)
			}
			wantJSON, _ := json.Marshal(want)
			if string(wantJSON) != string(got) {
				t.Errorf("wrong state\nwant:%v\ngot :%v", string(wantJSON), string(got))
			}
		})
	}
}

func TestLoadState(t *testing.T) {
	t.Parallel()

	hash := romSHA256(testROM)
	file := func(format string, version int, system machine.System, romHash, inner string) string {
		return fmt.Sprintf(`{"format":%q,"version":%v,"system":%q,"rom_sha256":%q,"machine":%v}`, format, version, system, romHash, inner)
	}

	tests := []struct {
		name       string
		system     machine.System
		data       string
		wantFrames int // 読み込んだあとの fakeMachine の frames（失敗したときは元の 9 のまま）
		wantErr    error
	}{
		{name: "when file is for this system and ROM, load it", system: machine.SystemNES, data: file(stateFormat, 1, machine.SystemNES, hash, "4"), wantFrames: 4},
		{name: "when file is not JSON, fail", system: machine.SystemNES, data: "x", wantFrames: 9, wantErr: errStateFormat},
		{name: "when format is unknown, fail", system: machine.SystemNES, data: file("other", 1, machine.SystemNES, hash, "4"), wantFrames: 9, wantErr: errStateFormat},
		{name: "when version is missing, fail", system: machine.SystemNES, data: file(stateFormat, 0, machine.SystemNES, hash, "4"), wantFrames: 9, wantErr: errStateFormat},
		{name: "when version is newer, fail", system: machine.SystemNES, data: file(stateFormat, 2, machine.SystemNES, hash, "4"), wantFrames: 9, wantErr: errStateVersion},
		{name: "when system differs, fail", system: machine.SystemGB, data: file(stateFormat, 1, machine.SystemNES, hash, "4"), wantFrames: 9, wantErr: errStateMismatch},
		{name: "when ROM differs, fail", system: machine.SystemNES, data: file(stateFormat, 1, machine.SystemNES, "00", "4"), wantFrames: 9, wantErr: errStateMismatch},
		{name: "when machine is missing, fail", system: machine.SystemNES, data: `{"format":"game-emulator-state","version":1,"system":"nes","rom_sha256":"` + hash + `"}`, wantFrames: 9, wantErr: errStateFormat},
		{name: "when machine fails to load, fail", system: machine.SystemNES, data: file(stateFormat, 1, machine.SystemNES, hash, `"x"`), wantFrames: 9, wantErr: errFakeState},
		{
			// nes-go のファイルは全体をそのまま NES に渡す（fakeMachine は 1 バイトしか受け付けないので壊れたものとして断る）
			name: "when nes-go state is loaded to NES, pass whole file to machine", system: machine.SystemNES,
			data: `{"format":"nes-go-state","version":1}`, wantFrames: 9, wantErr: errFakeState,
		},
		{name: "when nes-go state is loaded to GB, fail", system: machine.SystemGB, data: `{"format":"nes-go-state","version":1}`, wantFrames: 9, wantErr: errStateMismatch},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := &fakeMachine{frames: 9}
			err := LoadState(m, tt.system, testROM, []byte(tt.data))
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
			if m.frames != tt.wantFrames {
				t.Errorf("wrong frames\nwant:%v\ngot :%v", tt.wantFrames, m.frames)
			}
		})
	}
}

func TestStateRoundTrip(t *testing.T) {
	t.Parallel()

	data, err := SaveState(&fakeMachine{frames: 7}, machine.SystemNES, testROM)
	if err != nil {
		t.Fatalf("failed to save state: %v", err)
	}
	m := &fakeMachine{}
	if err := LoadState(m, machine.SystemNES, testROM, data); err != nil {
		t.Fatalf("failed to load state: %v", err)
	}
	if m.frames != 7 {
		t.Errorf("wrong frames\nwant:%v\ngot :%v", 7, m.frames)
	}
}
