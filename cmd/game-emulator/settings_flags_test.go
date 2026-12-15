package main

import (
	"errors"
	"flag"
	"io"
	"testing"
)

func TestDisplayFlagsOverride(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		args           []string
		wantScale      int // 0 なら上書きしない（nil）
		wantFullscreen *bool
		wantShowFPS    *bool
		wantErr        bool
	}{
		{
			name: "when no flags, override nothing",
		},
		{
			name:      "when window scale is given, override scale only",
			args:      []string{"-window-scale", "3"},
			wantScale: 3,
		},
		{
			name:           "when bool flags are given, override them",
			args:           []string{"-fullscreen", "-show-fps=false"},
			wantFullscreen: ptr(true),
			wantShowFPS:    ptr(false),
		},
		{
			name:    "when window scale is over max, fail",
			args:    []string{"-window-scale", "5"},
			wantErr: true,
		},
		{
			name:    "when window scale is under 1, fail",
			args:    []string{"-window-scale", "0"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			fs := flag.NewFlagSet("test", flag.ContinueOnError)
			fs.SetOutput(io.Discard)
			df := addDisplayFlags(fs)
			if err := fs.Parse(tt.args); err != nil {
				t.Fatalf("failed to parse: %v", err)
			}
			got, err := df.override(fs)
			if tt.wantErr {
				if !errors.Is(err, errWindowArgs) {
					t.Errorf("want errWindowArgs, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if (got.Scale == nil) != (tt.wantScale == 0) || (got.Scale != nil && *got.Scale != tt.wantScale) {
				t.Errorf("wrong scale\nwant:%d\ngot :%v", tt.wantScale, got.Scale)
			}
			if !samePtr(got.Fullscreen, tt.wantFullscreen) {
				t.Errorf("wrong fullscreen\nwant:%v\ngot :%v", tt.wantFullscreen, got.Fullscreen)
			}
			if !samePtr(got.ShowFPS, tt.wantShowFPS) {
				t.Errorf("wrong show fps\nwant:%v\ngot :%v", tt.wantShowFPS, got.ShowFPS)
			}
		})
	}
}

func ptr(b bool) *bool { return &b }

// samePtr は、どちらも nil か、どちらも同じ値を指しているかを返す。
func samePtr(a, b *bool) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
