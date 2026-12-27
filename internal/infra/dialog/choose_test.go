package dialog

import (
	"slices"
	"testing"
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
