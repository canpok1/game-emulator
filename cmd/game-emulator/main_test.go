package main

import (
	"bytes"
	"testing"
)

// ウィンドウを開く場合（引数なし）は画面が要るので、ここでは確かめない。
func TestRun(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
	}{
		{
			name:       "when headless, print hello message",
			args:       []string{"headless"},
			wantCode:   0,
			wantStdout: "Hello, World!\n",
		},
		{
			name:       "when -version, print version",
			args:       []string{"-version"},
			wantCode:   0,
			wantStdout: "dev\n",
		},
		{
			name:       "when -h, print usage and succeed",
			args:       []string{"-h"},
			wantCode:   0,
			wantStdout: "",
		},
		{
			name:       "when -version has extra arg, fail",
			args:       []string{"-version", "extra"},
			wantCode:   1,
			wantStdout: "",
		},
		{
			name:       "when headless -h, print usage and succeed",
			args:       []string{"headless", "-h"},
			wantCode:   0,
			wantStdout: "",
		},
		{
			name:       "when headless has unknown flag, fail with usage error",
			args:       []string{"headless", "-unknown"},
			wantCode:   2,
			wantStdout: "",
		},
		{
			name:       "when unknown subcommand, fail",
			args:       []string{"unknown"},
			wantCode:   1,
			wantStdout: "",
		},
		{
			name:       "when headless has extra arg, fail",
			args:       []string{"headless", "extra"},
			wantCode:   1,
			wantStdout: "",
		},
		{
			name:       "when unknown flag, fail with usage error",
			args:       []string{"-unknown"},
			wantCode:   2,
			wantStdout: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var stdout, stderr bytes.Buffer
			got := run(tt.args, &stdout, &stderr)
			if got != tt.wantCode {
				t.Errorf("wrong exit code\nwant:%d\ngot :%d\nstderr:%s", tt.wantCode, got, stderr.String())
			}
			if stdout.String() != tt.wantStdout {
				t.Errorf("wrong stdout\nwant:%q\ngot :%q", tt.wantStdout, stdout.String())
			}
		})
	}
}
