package desktop

import "testing"

func TestFileManagerCommand(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		goos string
		want string
	}{
		{name: "when macOS, use open", goos: "darwin", want: "open"},
		{name: "when Windows, use explorer", goos: "windows", want: "explorer"},
		{name: "when Linux, use xdg-open", goos: "linux", want: "xdg-open"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := fileManagerCommand(tt.goos); got != tt.want {
				t.Errorf("wrong command\nwant:%q\ngot :%q", tt.want, got)
			}
		})
	}
}
