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
