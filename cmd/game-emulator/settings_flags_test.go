package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"testing"
)

func TestSettingsFlagsOverride(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		args    []string
		want    string // describeOverride の結果。上書きしない項目は -
		wantErr bool
	}{
		{
			name: "when no flags, override nothing",
			want: "scale=- fullscreen=- fps=- panel=- always=- minutes=- keep=-",
		},
		{
			name: "when window scale is given, override scale only",
			args: []string{"-window-scale", "3"},
			want: "scale=3 fullscreen=- fps=- panel=- always=- minutes=- keep=-",
		},
		{
			name: "when bool flags are given, override them",
			args: []string{"-fullscreen", "-show-fps=false", "-info-panel", "-always-record"},
			want: "scale=- fullscreen=true fps=false panel=true always=true minutes=- keep=-",
		},
		{
			name: "when always record minutes and keep are given, override them",
			args: []string{"-always-record=false", "-always-record-minutes", "10", "-always-record-keep", "6"},
			want: "scale=- fullscreen=- fps=- panel=- always=false minutes=10 keep=6",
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
		{
			name:    "when always record minutes is not a choice, fail",
			args:    []string{"-always-record-minutes", "2"},
			wantErr: true,
		},
		{
			name:    "when always record keep is over max, fail",
			args:    []string{"-always-record-keep", "7"},
			wantErr: true,
		},
		{
			name:    "when always record keep is under 1, fail",
			args:    []string{"-always-record-keep", "0"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			fs := flag.NewFlagSet("test", flag.ContinueOnError)
			fs.SetOutput(io.Discard)
			sf := addSettingsFlags(fs)
			if err := fs.Parse(tt.args); err != nil {
				t.Fatalf("failed to parse: %v", err)
			}
			got, err := sf.override(fs)
			if tt.wantErr {
				if !errors.Is(err, errWindowArgs) {
					t.Errorf("want errWindowArgs, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if d := describeOverride(got); d != tt.want {
				t.Errorf("wrong override\nwant:%s\ngot :%s", tt.want, d)
			}
		})
	}
}

// describeOverride は上書きする値を、比べやすい 1 行の文にする。上書きしない項目は - にする。
func describeOverride(o settingsOverride) string {
	return fmt.Sprintf("scale=%s fullscreen=%s fps=%s panel=%s always=%s minutes=%s keep=%s",
		deref(o.display.Scale), deref(o.display.Fullscreen), deref(o.display.ShowFPS), deref(o.display.InfoPanel),
		deref(o.always.On), deref(o.always.Minutes), deref(o.always.Keep))
}

// deref は p の指す値を文にする。nil なら - にする。
func deref[T any](p *T) string {
	if p == nil {
		return "-"
	}
	return fmt.Sprint(*p)
}
