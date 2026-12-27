package dialog

import (
	"errors"
	"slices"
	"testing"

	"github.com/ncruces/zenity"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
)

func TestFilterPatterns(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		exts []string
		want []string
	}{
		{name: "when extensions are given, make patterns in same order", exts: []string{".nes", ".gb"}, want: []string{"*.nes", "*.gb"}},
		{name: "when no extension, return no pattern", want: []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := filterPatterns(tt.exts); !slices.Equal(got, tt.want) {
				t.Errorf("wrong patterns\nwant:%q\ngot :%q", tt.want, got)
			}
		})
	}
}

func TestChooseError(t *testing.T) {
	t.Parallel()

	errOther := errors.New("exit status 255")
	tests := []struct {
		name string
		err  error
		want error
	}{
		{name: "when file is chosen, return nil"},
		{name: "when canceled, return error of port", err: zenity.ErrCanceled, want: emulator.ErrChooseCanceled},
		{name: "when chooser fails, keep its error", err: errOther, want: errOther},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := chooseError("/g", tt.err); !errors.Is(got, tt.want) {
				t.Errorf("wrong error\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}
