package dialog

import (
	"slices"
	"testing"
)

func TestFilterExtensions(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		exts []string
		want []string
	}{
		{name: "when extensions are given, return both cases without dot in same order", exts: []string{".nes", ".gb"}, want: []string{"nes", "NES", "gb", "GB"}},
		{name: "when no extension, return nothing", want: []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := filterExtensions(tt.exts); !slices.Equal(got, tt.want) {
				t.Errorf("wrong extensions\nwant:%q\ngot :%q", tt.want, got)
			}
		})
	}
}
