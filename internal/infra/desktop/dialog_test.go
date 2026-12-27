package desktop

import (
	"slices"
	"testing"
)

func TestShowErrorArgs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		title   string
		message string
	}{
		{name: "when message has quotes and newline, pass it as is", title: "タイトル", message: "failed; path: \"a\\b\"\n2行目"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			args := showErrorArgs(tt.title, tt.message)
			want := []string{tt.title, tt.message}
			if got := args[len(args)-2:]; !slices.Equal(got, want) {
				t.Errorf("wrong text args\nwant:%q\ngot :%q", want, got)
			}
		})
	}
}
