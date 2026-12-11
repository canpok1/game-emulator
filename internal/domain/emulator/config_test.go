package emulator

import (
	"errors"
	"reflect"
	"strconv"
	"testing"
)

func TestLoadConfig(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		files   map[string]string
		readErr error
		want    *Config
		wantErr bool
	}{
		{
			name:    "when read fails, return empty config and error",
			readErr: errors.New("permission denied"),
			want:    &Config{},
			wantErr: true,
		},
		{
			name:  "when config does not exist, return empty config",
			files: nil,
			want:  &Config{},
		},
		{
			name:  "when config exists, return it",
			files: map[string]string{"/conf/config.json": `{"recent_roms":["/r/a.nes","/r/b.nes"],"rom_dir":"/r","unknown":1}`},
			want:  &Config{RecentROMs: []string{"/r/a.nes", "/r/b.nes"}, ROMDir: "/r"},
		},
		{
			name:    "when config is broken, return empty config and error",
			files:   map[string]string{"/conf/config.json": `{"recent_roms":`},
			want:    &Config{},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			st := newFakeStorage(tt.files)
			st.readErr = tt.readErr
			got, err := LoadConfig(st, "/conf/config.json")
			if (err != nil) != tt.wantErr {
				t.Fatalf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong config\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}

func TestSaveConfig(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		writeErr error
		wantErr  bool
	}{
		{
			name: "when saved, load returns same config",
		},
		{
			name:     "when write fails, return error",
			writeErr: errors.New("disk full"),
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			st := newFakeStorage(nil)
			st.writeErr = tt.writeErr
			c := &Config{RecentROMs: []string{"/r/a.nes"}, ROMDir: "/r"}
			err := SaveConfig(st, "/conf/config.json", c)
			if (err != nil) != tt.wantErr {
				t.Fatalf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
			if tt.wantErr {
				return
			}
			got, err := LoadConfig(st, "/conf/config.json")
			if err != nil {
				t.Fatalf("failed to load config: %v", err)
			}
			if !reflect.DeepEqual(got, c) {
				t.Errorf("wrong config\nwant:%#v\ngot :%#v", c, got)
			}
		})
	}
}

func TestSaveConfigOmitsEmpty(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		config Config
		want   string
	}{
		{name: "when config is empty, write empty object", config: Config{}, want: "{}\n"},
		{
			name:   "when only display is set, omit recent ROMs and ROM dir",
			config: Config{WindowScale: 3, ShowFPS: true},
			want:   "{\n  \"window_scale\": 3,\n  \"show_fps\": true\n}\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			st := newFakeStorage(nil)
			if err := SaveConfig(st, "/conf/config.json", &tt.config); err != nil {
				t.Fatalf("failed to save config: %v", err)
			}
			if got := string(st.files["/conf/config.json"]); got != tt.want {
				t.Errorf("wrong config file\nwant:%q\ngot :%q", tt.want, got)
			}
		})
	}
}

func TestConfigAddRecentROM(t *testing.T) {
	t.Parallel()

	many := func(n int) []string {
		var out []string
		for i := range n {
			out = append(out, "/r/"+strconv.Itoa(i)+".nes")
		}
		return out
	}
	tests := []struct {
		name   string
		recent []string
		add    string
		want   []string
	}{
		{
			name:   "when list is empty, add path",
			recent: nil,
			add:    "/r/a.nes",
			want:   []string{"/r/a.nes"},
		},
		{
			name:   "when path is new, put it first",
			recent: []string{"/r/a.nes", "/r/b.nes"},
			add:    "/r/c.nes",
			want:   []string{"/r/c.nes", "/r/a.nes", "/r/b.nes"},
		},
		{
			name:   "when path is already listed, move it first",
			recent: []string{"/r/a.nes", "/r/b.nes", "/r/c.nes"},
			add:    "/r/b.nes",
			want:   []string{"/r/b.nes", "/r/a.nes", "/r/c.nes"},
		},
		{
			name:   "when list is full, drop oldest",
			recent: many(MaxRecentROMs),
			add:    "/r/new.nes",
			want:   append([]string{"/r/new.nes"}, many(MaxRecentROMs-1)...),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := &Config{RecentROMs: tt.recent}
			c.AddRecentROM(tt.add)
			if !reflect.DeepEqual(c.RecentROMs, tt.want) {
				t.Errorf("wrong recent ROMs\nwant:%#v\ngot :%#v", tt.want, c.RecentROMs)
			}
		})
	}
}

func TestUpdateConfig(t *testing.T) {
	t.Parallel()

	const configPath = "/conf/config.json"
	tests := []struct {
		name       string
		files      map[string]string
		writeErr   error
		wantErr    bool
		wantConfig string // 呼んだあとの設定のファイルの中身
	}{
		{
			name:       "when config does not exist, save ROM as recent",
			files:      nil,
			wantConfig: "{\n  \"recent_roms\": [\n    \"/r/a.nes\"\n  ]\n}\n",
		},
		{
			name:       "when ROM is already listed, move it first and keep ROM dir",
			files:      map[string]string{configPath: `{"recent_roms":["/r/b.nes","/r/a.nes"],"rom_dir":"/r"}`},
			wantConfig: "{\n  \"recent_roms\": [\n    \"/r/a.nes\",\n    \"/r/b.nes\"\n  ],\n  \"rom_dir\": \"/r\"\n}\n",
		},
		{
			name:       "when config is broken, return error and do not overwrite it",
			files:      map[string]string{configPath: `{"recent_roms":`},
			wantErr:    true,
			wantConfig: `{"recent_roms":`,
		},
		{
			name:     "when write fails, return error",
			files:    nil,
			writeErr: errors.New("disk full"),
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			st := newFakeStorage(tt.files)
			st.writeErr = tt.writeErr
			err := UpdateConfig(st, configPath, func(c *Config) { c.AddRecentROM("/r/a.nes") })
			if (err != nil) != tt.wantErr {
				t.Fatalf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
			if got := string(st.files[configPath]); got != tt.wantConfig {
				t.Errorf("wrong config file\nwant:%q\ngot :%q", tt.wantConfig, got)
			}
		})
	}
}
