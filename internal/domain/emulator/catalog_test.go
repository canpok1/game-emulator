package emulator

import (
	"errors"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

func TestCatalogOpen(t *testing.T) {
	t.Parallel()

	errBroken := errors.New("broken ROM")
	catalog := NewCatalog(
		fakeFactory{system: "first", ext: ".a"},
		fakeFactory{system: "second", ext: ".b", newErr: errBroken},
		fakeFactory{system: "third", ext: ".a"},
	)

	tests := []struct {
		name       string
		file       string
		wantSystem machine.System
		wantErr    error
	}{
		{name: "when a system detects ROM, open it with that system", file: "game.a", wantSystem: "first"},
		{name: "when the system fails to create, return its error", file: "game.b", wantErr: errBroken},
		{name: "when no system detects ROM, fail", file: "game.c", wantErr: errUnknownROM},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m, system, err := catalog.Open(tt.file, nil, machine.Options{})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
			if system != tt.wantSystem {
				t.Errorf("wrong system\nwant:%v\ngot :%v", tt.wantSystem, system)
			}
			if (m != nil) != (tt.wantErr == nil) {
				t.Errorf("wrong machine\nwant:machine only when no error\ngot :%v", m)
			}
		})
	}
}

func TestCatalogIsROMName(t *testing.T) {
	t.Parallel()

	catalog := NewCatalog(fakeFactory{system: "first", ext: ".a"}, fakeFactory{system: "second", ext: ".b"})
	tests := []struct {
		name string
		file string
		want bool
	}{
		{name: "when extension is of first system, true", file: "game.a", want: true},
		{name: "when extension is of second system, true", file: "game.b", want: true},
		{name: "when extension is upper case, true", file: "GAME.B", want: true},
		{name: "when extension is of no system, false", file: "game.c", want: false},
		{name: "when there is no extension, false", file: "game", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := catalog.IsROMName(tt.file); got != tt.want {
				t.Errorf("wrong result\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

func TestCatalogCheck(t *testing.T) {
	t.Parallel()

	errBroken := errors.New("broken ROM")
	catalog := NewCatalog(fakeFactory{system: "first", ext: ".a"}, fakeFactory{system: "second", ext: ".b", newErr: errBroken})
	tests := []struct {
		name        string
		file        string
		wantSystem  machine.System
		wantErr     error
		wantUnknown bool
	}{
		{name: "when ROM can be opened, return its system", file: "game.a", wantSystem: "first"},
		{name: "when system fails to create, return its error", file: "game.b", wantErr: errBroken},
		{name: "when no system detects ROM, return unknown ROM error", file: "game.c", wantErr: errUnknownROM, wantUnknown: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			system, err := catalog.Check(tt.file, []byte("rom"))
			if !errors.Is(err, tt.wantErr) || (tt.wantErr == nil && err != nil) {
				t.Fatalf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
			if system != tt.wantSystem {
				t.Errorf("wrong system\nwant:%q\ngot :%q", tt.wantSystem, system)
			}
			if got := IsUnknownROM(err); got != tt.wantUnknown {
				t.Errorf("wrong unknown ROM\nwant:%v\ngot :%v", tt.wantUnknown, got)
			}
		})
	}
}
