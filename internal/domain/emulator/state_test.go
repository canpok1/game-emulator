package emulator

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

var testROM = []byte("test rom")

// testROMHash は testROM の SHA-256。
const testROMHash = "e9b1d7433770e3b71e4a31a19547b9c909b87d3e0f09444d670d4cfe133b5125"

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
			want: `{"format":"game-emulator-state","version":1,"system":"nes","rom_sha256":"` + testROMHash + `","machine":3}`,
		},
		{name: "when machine fails to save, fail", m: &fakeMachine{saveErr: errSave}, wantErr: errSave},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			data, err := SaveState(tt.m, testROM)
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

	hash := testROMHash
	file := func(format string, version int, system machine.System, romHash, inner string) string {
		return fmt.Sprintf(`{"format":%q,"version":%v,"system":%q,"rom_sha256":%q,"machine":%v}`, format, version, system, romHash, inner)
	}

	const nesGoFile = `{"format":"nes-go-state","version":1,"rom_sha256":"00"}`

	tests := []struct {
		name         string
		system       machine.System
		data         string
		wantFrames   int // 読み込んだあとの fakeMachine の frames（失敗したときは元の 9 のまま）
		wantErr      error
		wantLoadData string // ハードの LoadState に渡ったもの。空なら確かめない
	}{
		{name: "when file is for this system and ROM, load machine part", system: machine.SystemNES, data: file(stateFormat, 1, machine.SystemNES, hash, "4"), wantFrames: 4, wantLoadData: "4"},
		{name: "when file is not JSON, fail", system: machine.SystemNES, data: "x", wantFrames: 9, wantErr: errStateFormat},
		{name: "when format is unknown, fail", system: machine.SystemNES, data: file("other", 1, machine.SystemNES, hash, "4"), wantFrames: 9, wantErr: errStateFormat},
		{name: "when version is missing, fail", system: machine.SystemNES, data: file(stateFormat, 0, machine.SystemNES, hash, "4"), wantFrames: 9, wantErr: errStateFormat},
		{name: "when version is newer, fail", system: machine.SystemNES, data: file(stateFormat, 2, machine.SystemNES, hash, "4"), wantFrames: 9, wantErr: errStateVersion},
		{name: "when system differs, fail", system: machine.SystemGB, data: file(stateFormat, 1, machine.SystemNES, hash, "4"), wantFrames: 9, wantErr: errStateForAnotherSystem},
		{name: "when ROM differs, fail", system: machine.SystemNES, data: file(stateFormat, 1, machine.SystemNES, "00", "4"), wantFrames: 9, wantErr: machine.ErrStateForAnotherROM},
		{name: "when machine is missing, fail", system: machine.SystemNES, data: `{"format":"game-emulator-state","version":1,"system":"nes","rom_sha256":"` + hash + `"}`, wantFrames: 9, wantErr: errStateFormat},
		{name: "when machine fails to load, fail", system: machine.SystemNES, data: file(stateFormat, 1, machine.SystemNES, hash, `"x"`), wantFrames: 9, wantErr: errFakeState},
		{
			// nes-go のファイルは全体をそのまま NES に渡す（fakeMachine は数しか受け付けないので壊れたものとして断る）
			name: "when nes-go state is loaded to NES, pass whole file to machine", system: machine.SystemNES,
			data: nesGoFile, wantFrames: 9, wantErr: errFakeState, wantLoadData: nesGoFile,
		},
		{name: "when nes-go state has no rom_sha256, fail", system: machine.SystemNES, data: `{"format":"nes-go-state","version":1}`, wantFrames: 9, wantErr: errStateFormat},
		{name: "when nes-go state is loaded to GB, fail", system: machine.SystemGB, data: nesGoFile, wantFrames: 9, wantErr: errStateForAnotherSystem},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := &fakeMachine{system: tt.system, frames: 9}
			err := LoadState(m, testROM, []byte(tt.data))
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
			if m.frames != tt.wantFrames {
				t.Errorf("wrong frames\nwant:%v\ngot :%v", tt.wantFrames, m.frames)
			}
			if tt.wantLoadData != "" && string(m.loadData) != tt.wantLoadData {
				t.Errorf("wrong data passed to machine\nwant:%v\ngot :%v", tt.wantLoadData, string(m.loadData))
			}
		})
	}
}

func TestStateRoundTrip(t *testing.T) {
	t.Parallel()

	data, err := SaveState(&fakeMachine{frames: 17}, testROM)
	if err != nil {
		t.Fatalf("failed to save state: %v", err)
	}
	m := &fakeMachine{}
	if err := LoadState(m, testROM, data); err != nil {
		t.Fatalf("failed to load state: %v", err)
	}
	if m.frames != 17 {
		t.Errorf("wrong frames\nwant:%v\ngot :%v", 17, m.frames)
	}
}
