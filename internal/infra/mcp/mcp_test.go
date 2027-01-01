package mcp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// errFake は fakeController が返すエラー。
var errFake = errors.New("fake error")

// fakeController は呼ばれた操作を覚える Controller。
type fakeController struct {
	status  emulator.WindowStatus
	calls   []string
	err     error // あれば操作で返す
	waitErr error // あれば WaitScript で返す
	snapErr error // あれば StartSnapshots で返す
}

func (f *fakeController) record(call string) error {
	f.calls = append(f.calls, call)
	return f.err
}

func (f *fakeController) Status(context.Context) (emulator.WindowStatus, error) {
	return f.status, nil
}

func (f *fakeController) Screenshot() *image.RGBA { return image.NewRGBA(image.Rect(0, 0, 2, 2)) }

func (f *fakeController) Hold(_ context.Context, bs machine.Buttons) error {
	return f.record("hold " + strings.Join(emulator.ButtonNames(bs), " "))
}

func (f *fakeController) Press(_ context.Context, bs machine.Buttons, d time.Duration) error {
	return f.record("press " + strings.Join(emulator.ButtonNames(bs), " ") + " " + d.String())
}

func (f *fakeController) SetThought(thought string) { _ = f.record("thought " + thought) }

func (f *fakeController) Pause(context.Context) error  { return f.record("pause") }
func (f *fakeController) Resume(context.Context) error { return f.record("resume") }
func (f *fakeController) SetSpeed(_ context.Context, speed int) error {
	return f.record(fmt.Sprintf("speed %d", speed))
}

func (f *fakeController) PlugCable(context.Context) error   { return f.record("plug cable") }
func (f *fakeController) UnplugCable(context.Context) error { return f.record("unplug cable") }

func (f *fakeController) StartRecording(context.Context) (string, error) {
	return "/r/a-1.mp4", f.record("start recording")
}

func (f *fakeController) StopRecording(context.Context) (string, time.Duration, error) {
	return "/r/a-1.mp4", 12500 * time.Millisecond, f.record("stop recording")
}

func (f *fakeController) OpenPath(_ context.Context, path string) error {
	return f.record("open " + path)
}

func (f *fakeController) ListROMs(context.Context) (emulator.ROMList, error) {
	return emulator.ROMList{Recent: []string{"/r/a.nes"}, Folder: "/g", FolderROMs: []string{"/g/b.nes"}}, f.record("list roms")
}

func (f *fakeController) PowerCycle(context.Context) error { return f.record("power cycle") }
func (f *fakeController) PlayScript(_ context.Context, path string, opts emulator.PlayScriptOptions) error {
	return f.record("play " + path + optionsText(opts))
}
func (f *fakeController) PlayScriptText(_ context.Context, text string, lua bool, opts emulator.PlayScriptOptions) error {
	if lua {
		text = "(lua) " + text
	}
	return f.record("play text " + text + optionsText(opts))
}

// optionsText は再生のしかた opts のうち、頼まれたものを、覚える操作の後ろに付ける文にする。
func optionsText(opts emulator.PlayScriptOptions) string {
	var s string
	if opts.FromPowerOn {
		s += " from power-on"
	}
	if opts.PauseAfter {
		s += " and pause after"
	}
	return s
}

func (f *fakeController) WaitScript(context.Context) error {
	if err := f.record("wait script"); err != nil {
		return err
	}
	return f.waitErr
}
func (f *fakeController) StopScript(context.Context) error { return f.record("stop script") }
func (f *fakeController) SaveState(context.Context) (string, error) {
	return "/r/a-1.state", f.record("save state")
}

func (f *fakeController) ListStates(context.Context) ([]string, error) {
	return []string{"/r/a-2.state", "/r/a-1.state"}, f.record("list states")
}

func (f *fakeController) LoadState(_ context.Context, path, scriptPath string) error {
	return f.record("load " + path + " " + scriptPath)
}

// StartSnapshots は呼ばれたことを覚え、snapErr を返す（err は操作の失敗を確かめるのに使うので返さない）。
func (f *fakeController) StartSnapshots(_ context.Context, interval time.Duration) error {
	f.calls = append(f.calls, "start snapshots "+interval.String())
	return f.snapErr
}

// TakeSnapshots は 30・60 フレーム目に撮った 2x2 の画面を返す。
func (f *fakeController) TakeSnapshots() []emulator.Snapshot {
	_ = f.record("take snapshots")
	return []emulator.Snapshot{
		{Frame: 30, Image: image.NewRGBA(image.Rect(0, 0, 2, 2))},
		{Frame: 60, Image: image.NewRGBA(image.Rect(0, 0, 2, 2))},
	}
}

// connect は c を操作するサーバーに、メモリの上でつないだクライアントのセッションを返す。
func connect(t *testing.T, c Controller) *sdk.ClientSession {
	t.Helper()
	ct, st := sdk.NewInMemoryTransports()
	if _, err := NewServer(c, "test").Connect(t.Context(), st, nil); err != nil {
		t.Fatalf("failed to connect server: %v", err)
	}
	cs, err := sdk.NewClient(&sdk.Implementation{Name: "test"}, nil).Connect(t.Context(), ct, nil)
	if err != nil {
		t.Fatalf("failed to connect client: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

// resultText は結果の文の部分をつなげ、画像の数を返す。
func resultText(res *sdk.CallToolResult) (text string, images int) {
	var parts []string
	for _, c := range res.Content {
		switch c := c.(type) {
		case *sdk.TextContent:
			parts = append(parts, c.Text)
		case *sdk.ImageContent:
			images++
		}
	}
	return strings.Join(parts, "\n"), images
}

// imageSizes は結果の画像それぞれの大きさを返す。
func imageSizes(t *testing.T, res *sdk.CallToolResult) []image.Point {
	t.Helper()
	var sizes []image.Point
	for _, c := range res.Content {
		if c, ok := c.(*sdk.ImageContent); ok {
			img, err := png.Decode(bytes.NewReader(c.Data))
			if err != nil {
				t.Fatalf("failed to decode image: %v", err)
			}
			sizes = append(sizes, img.Bounds().Size())
		}
	}
	return sizes
}

func TestTools(t *testing.T) {
	t.Parallel()

	running := emulator.WindowStatus{Running: true, ROM: "/r/a.nes"}
	tests := []struct {
		name       string
		tool       string
		args       map[string]any
		status     emulator.WindowStatus
		err        error
		waitErr    error
		snapErr    error
		wantCalls  []string
		wantText   string
		wantImages int
		wantSizes  []image.Point // nil でなければ、画像それぞれの大きさも確かめる（fakeController の画面は 2x2）
		wantError  bool
	}{
		{
			name:       "when screenshot while running, return screen and status",
			tool:       "screenshot",
			status:     running,
			wantText:   "ROM: /r/a.nes\ngame: running",
			wantImages: 1,
		},
		{
			name:       "when screenshot with scale 1, return screen as it is",
			tool:       "screenshot",
			args:       map[string]any{"scale": 1},
			status:     running,
			wantText:   "ROM: /r/a.nes\ngame: running",
			wantImages: 1,
			wantSizes:  []image.Point{{2, 2}},
		},
		{
			name:       "when screenshot with scale, return larger screen",
			tool:       "screenshot",
			args:       map[string]any{"scale": 3},
			status:     running,
			wantText:   "ROM: /r/a.nes\ngame: running",
			wantImages: 1,
			wantSizes:  []image.Point{{6, 6}},
		},
		{
			name:      "when screenshot with scale over 3, return error",
			tool:      "screenshot",
			args:      map[string]any{"scale": 4},
			status:    running,
			wantError: true,
		},
		{
			name:      "when screenshot with negative scale, return error",
			tool:      "screenshot",
			args:      map[string]any{"scale": -1},
			status:    running,
			wantError: true,
		},
		{
			name:     "when screenshot without ROM, return status only",
			tool:     "screenshot",
			wantText: "ROM: none (no ROM is running)",
		},
		{
			name:       "when press_buttons, press for milliseconds and return screen",
			tool:       "press_buttons",
			args:       map[string]any{"buttons": []string{"a", "RIGHT"}, "duration_ms": 500, "no_thought": true},
			status:     running,
			wantCalls:  []string{"press RIGHT A 500ms"},
			wantText:   "ROM: /r/a.nes\ngame: running",
			wantImages: 1,
		},
		{
			name:       "when press_buttons has thought, show it before pressing",
			tool:       "press_buttons",
			args:       map[string]any{"buttons": []string{"A"}, "duration_ms": 500, "thought": "穴を飛び越える"},
			status:     running,
			wantCalls:  []string{"thought 穴を飛び越える", "press A 500ms"},
			wantText:   "ROM: /r/a.nes\ngame: running",
			wantImages: 1,
		},
		{
			name:       "when press_buttons has snapshot interval, return screens while pressing",
			tool:       "press_buttons",
			args:       map[string]any{"buttons": []string{"A"}, "duration_ms": 500, "snapshot_interval_ms": 500, "no_thought": true},
			status:     running,
			wantCalls:  []string{"start snapshots 500ms", "press A 500ms", "take snapshots"},
			wantText:   "ROM: /r/a.nes\ngame: running\nscreens while operating (the image above, 4 per row, left to right then top to bottom), frames since start: 30, 60",
			wantImages: 2,
		},
		{
			name:       "when press_buttons has scale and snapshot interval, enlarge only screen after releasing",
			tool:       "press_buttons",
			args:       map[string]any{"buttons": []string{"A"}, "duration_ms": 500, "snapshot_interval_ms": 500, "scale": 2, "no_thought": true},
			status:     running,
			wantCalls:  []string{"start snapshots 500ms", "press A 500ms", "take snapshots"},
			wantText:   "ROM: /r/a.nes\ngame: running\nscreens while operating (the image above, 4 per row, left to right then top to bottom), frames since start: 30, 60",
			wantImages: 2,
			wantSizes:  []image.Point{{4, 4}, {2*2 + snapshotGap, 2}}, // 並べた画面は 1 倍のまま（幅 2 の画面 2 枚とあいだ）
		},
		{
			name:      "when press_buttons has scale out of range, fail without pressing",
			tool:      "press_buttons",
			args:      map[string]any{"buttons": []string{"A"}, "duration_ms": 500, "thought": "進む", "scale": 4},
			status:    running,
			wantError: true,
		},
		{
			name:      "when press_buttons has snapshot interval and is refused, stop snapshots and return error",
			tool:      "press_buttons",
			args:      map[string]any{"buttons": []string{"A"}, "duration_ms": 500, "snapshot_interval_ms": 500, "no_thought": true},
			err:       errFake,
			wantCalls: []string{"start snapshots 500ms", "press A 500ms", "take snapshots"},
			wantError: true,
		},
		{
			name:      "when press_buttons cannot start snapshots, fail without pressing",
			tool:      "press_buttons",
			args:      map[string]any{"buttons": []string{"A"}, "duration_ms": 500, "snapshot_interval_ms": 10, "no_thought": true},
			snapErr:   errFake,
			wantCalls: []string{"start snapshots 10ms"},
			wantError: true,
		},
		{
			name:      "when press_buttons has unknown button, fail without pressing",
			tool:      "press_buttons",
			args:      map[string]any{"buttons": []string{"TURBO"}, "duration_ms": 500, "no_thought": true},
			wantError: true,
		},
		{
			name:      "when press_buttons is refused, return error",
			tool:      "press_buttons",
			args:      map[string]any{"buttons": []string{"A"}, "duration_ms": 500, "no_thought": true},
			err:       errFake,
			wantCalls: []string{"press A 500ms"},
			wantError: true,
		},
		{
			name:      "when press_buttons has neither thought nor no_thought, fail without pressing",
			tool:      "press_buttons",
			args:      map[string]any{"buttons": []string{"A"}, "duration_ms": 500},
			status:    running,
			wantError: true,
		},
		{
			name:      "when press_buttons has only spaces as thought, fail without pressing",
			tool:      "press_buttons",
			args:      map[string]any{"buttons": []string{"A"}, "duration_ms": 500, "thought": "  "},
			status:    running,
			wantError: true,
		},
		{
			name:      "when press_buttons has both thought and no_thought, fail without pressing",
			tool:      "press_buttons",
			args:      map[string]any{"buttons": []string{"A"}, "duration_ms": 500, "thought": "進む", "no_thought": true},
			status:    running,
			wantError: true,
		},
		{
			name:      "when hold_buttons has neither thought nor no_thought, fail without holding",
			tool:      "hold_buttons",
			args:      map[string]any{"buttons": []string{"RIGHT"}},
			wantError: true,
		},
		{
			name:      "when hold_buttons has only spaces as thought, fail without holding",
			tool:      "hold_buttons",
			args:      map[string]any{"buttons": []string{"RIGHT"}, "thought": "  "},
			wantError: true,
		},
		{
			name:      "when hold_buttons has both thought and no_thought, fail without holding",
			tool:      "hold_buttons",
			args:      map[string]any{"buttons": []string{"RIGHT"}, "thought": "右へ進む", "no_thought": true},
			wantError: true,
		},
		{
			name:      "when hold_buttons, hold them",
			tool:      "hold_buttons",
			args:      map[string]any{"buttons": []string{"B", "LEFT"}, "no_thought": true},
			wantCalls: []string{"hold LEFT B"},
			wantText:  "holding: LEFT B",
		},
		{
			name:      "when hold_buttons has thought, show it before holding",
			tool:      "hold_buttons",
			args:      map[string]any{"buttons": []string{"RIGHT"}, "thought": "右へ進む"},
			wantCalls: []string{"thought 右へ進む", "hold RIGHT"},
			wantText:  "holding: RIGHT",
		},
		{
			name:      "when show_thought, show it",
			tool:      "show_thought",
			args:      map[string]any{"thought": "敵が来るのを待つ"},
			wantCalls: []string{"thought 敵が来るのを待つ"},
			wantText:  "showing the thought",
		},
		{
			name:      "when show_thought is empty, clear it",
			tool:      "show_thought",
			args:      map[string]any{"thought": ""},
			wantCalls: []string{"thought "},
			wantText:  "cleared the thought",
		},
		{
			name:      "when hold_buttons is empty, release all",
			tool:      "hold_buttons",
			args:      map[string]any{"buttons": []string{}, "no_thought": true},
			wantCalls: []string{"hold "},
			wantText:  "released all buttons",
		},
		{
			name:      "when hold_buttons is empty without thought, still release all",
			tool:      "hold_buttons",
			args:      map[string]any{"buttons": []string{}},
			wantCalls: []string{"hold "},
			wantText:  "released all buttons",
		},
		{
			name:      "when pause, pause",
			tool:      "pause",
			wantCalls: []string{"pause"},
			wantText:  "paused",
		},
		{
			name:      "when resume, resume",
			tool:      "resume",
			wantCalls: []string{"resume"},
			wantText:  "resumed",
		},
		{
			name:      "when set_speed, change speed",
			tool:      "set_speed",
			args:      map[string]any{"speed": 2},
			wantCalls: []string{"speed 2"},
			wantText:  "speed: 2x",
		},
		{
			name:      "when set_speed fails, return error",
			tool:      "set_speed",
			args:      map[string]any{"speed": 3},
			err:       errFake,
			wantCalls: []string{"speed 3"},
			wantError: true,
		},
		{
			name:      "when plug_link_cable, plug in",
			tool:      "plug_link_cable",
			wantCalls: []string{"plug cable"},
			wantText:  "plugged in the link cable. it connects when the other window also plugs in; check link cable in the status",
		},
		{
			name:      "when plug_link_cable fails, return error",
			tool:      "plug_link_cable",
			err:       errFake,
			wantCalls: []string{"plug cable"},
			wantError: true,
		},
		{
			name:      "when unplug_link_cable, unplug",
			tool:      "unplug_link_cable",
			wantCalls: []string{"unplug cable"},
			wantText:  "unplugged the link cable",
		},
		{
			name:      "when unplug_link_cable fails, return error",
			tool:      "unplug_link_cable",
			err:       errFake,
			wantCalls: []string{"unplug cable"},
			wantError: true,
		},
		{
			name:      "when start_recording, return path",
			tool:      "start_recording",
			wantCalls: []string{"start recording"},
			wantText:  "recording: /r/a-1.mp4",
		},
		{
			name:      "when start_recording fails, return error",
			tool:      "start_recording",
			err:       errFake,
			wantCalls: []string{"start recording"},
			wantError: true,
		},
		{
			name:      "when stop_recording, return saved path and length",
			tool:      "stop_recording",
			wantCalls: []string{"stop recording"},
			wantText:  "saved: /r/a-1.mp4 (12.5 seconds)",
		},
		{
			name:      "when stop_recording fails, return error",
			tool:      "stop_recording",
			err:       errFake,
			wantCalls: []string{"stop recording"},
			wantError: true,
		},
		{
			name:      "when open_rom, open path",
			tool:      "open_rom",
			args:      map[string]any{"path": "/r/a.nes"},
			wantCalls: []string{"open /r/a.nes"},
			wantText:  "opened: /r/a.nes",
		},
		{
			name:      "when list_roms, list recent and folder",
			tool:      "list_roms",
			wantCalls: []string{"list roms"},
			wantText:  "recent ROMs:\n  - /r/a.nes\nROM folder: /g\n  - /g/b.nes",
		},
		{
			name:      "when power_cycle, power cycle",
			tool:      "power_cycle",
			wantCalls: []string{"power cycle"},
			wantText:  "power cycled",
		},
		{
			name:      "when play_script from power-on, play from power-on",
			tool:      "play_script",
			args:      map[string]any{"path": "/r/a.txt", "from_power_on": true},
			wantCalls: []string{"play /r/a.txt from power-on"},
			wantText:  "playing: /r/a.txt",
		},
		{
			name:      "when play_script with script text, play it",
			tool:      "play_script",
			args:      map[string]any{"script": "2 A\n8 -"},
			wantCalls: []string{"play text 2 A\n8 -"},
			wantText:  "playing the script",
		},
		{
			name:       "when play_script with wait, wait until it ends and return screen",
			tool:       "play_script",
			args:       map[string]any{"script": "2 A", "wait": true},
			status:     running,
			wantCalls:  []string{"play text 2 A", "wait script"},
			wantText:   "ROM: /r/a.nes\ngame: running",
			wantImages: 1,
		},
		{
			name:       "when play_script with path and wait, wait until it ends and return screen",
			tool:       "play_script",
			args:       map[string]any{"path": "/r/a.txt", "wait": true},
			status:     running,
			wantCalls:  []string{"play /r/a.txt", "wait script"},
			wantText:   "ROM: /r/a.nes\ngame: running",
			wantImages: 1,
		},
		{
			name:       "when play_script with wait and snapshot interval, return screens while playing too",
			tool:       "play_script",
			args:       map[string]any{"script": "2 A", "wait": true, "snapshot_interval_ms": 500},
			status:     running,
			wantCalls:  []string{"start snapshots 500ms", "play text 2 A", "wait script", "take snapshots"},
			wantText:   "ROM: /r/a.nes\ngame: running\nscreens while operating (the image above, 4 per row, left to right then top to bottom), frames since start: 30, 60",
			wantImages: 2,
		},
		{
			name:       "when play_script with wait and scale, return larger screen",
			tool:       "play_script",
			args:       map[string]any{"script": "2 A", "wait": true, "scale": 2},
			status:     running,
			wantCalls:  []string{"play text 2 A", "wait script"},
			wantText:   "ROM: /r/a.nes\ngame: running",
			wantImages: 1,
			wantSizes:  []image.Point{{4, 4}},
		},
		{
			name:      "when play_script with pause_after without wait, play and pause after it",
			tool:      "play_script",
			args:      map[string]any{"path": "/r/a.txt", "pause_after": true},
			wantCalls: []string{"play /r/a.txt and pause after"},
			wantText:  "playing: /r/a.txt",
		},
		{
			name:       "when play_script with script text, pause_after and wait, wait until it ends and return screen",
			tool:       "play_script",
			args:       map[string]any{"script": "2 A", "pause_after": true, "wait": true},
			status:     running,
			wantCalls:  []string{"play text 2 A and pause after", "wait script"},
			wantText:   "ROM: /r/a.nes\ngame: running",
			wantImages: 1,
		},
		{
			name:      "when play_script has scale without wait, fail without playing",
			tool:      "play_script",
			args:      map[string]any{"script": "2 A", "scale": 2},
			wantError: true,
		},
		{
			name:      "when play_script has scale out of range, fail without playing",
			tool:      "play_script",
			args:      map[string]any{"script": "2 A", "wait": true, "scale": 4},
			wantError: true,
		},
		{
			name:      "when play_script has snapshot interval without wait, fail without playing",
			tool:      "play_script",
			args:      map[string]any{"script": "2 A", "snapshot_interval_ms": 500},
			wantError: true,
		},
		{
			name:      "when play_script wait fails with snapshot interval, stop taking snapshots and return error",
			tool:      "play_script",
			args:      map[string]any{"script": "2 A", "wait": true, "snapshot_interval_ms": 500},
			waitErr:   errFake,
			wantCalls: []string{"start snapshots 500ms", "play text 2 A", "wait script", "take snapshots"},
			wantError: true,
		},
		{
			name:      "when play_script fails to play with snapshot interval, stop taking snapshots and return error",
			tool:      "play_script",
			args:      map[string]any{"script": "2 A", "wait": true, "snapshot_interval_ms": 500},
			err:       errFake,
			wantCalls: []string{"start snapshots 500ms", "play text 2 A", "take snapshots"},
			wantError: true,
		},
		{
			name:      "when play_script cannot start snapshots, fail without playing",
			tool:      "play_script",
			args:      map[string]any{"script": "2 A", "wait": true, "snapshot_interval_ms": 10},
			snapErr:   errFake,
			wantCalls: []string{"start snapshots 10ms"},
			wantError: true,
		},
		{
			name:      "when play_script wait fails, return error",
			tool:      "play_script",
			args:      map[string]any{"script": "2 A", "wait": true},
			waitErr:   errFake,
			wantCalls: []string{"play text 2 A", "wait script"},
			wantError: true,
		},
		{
			name:      "when play_script has both path and script, fail without playing",
			tool:      "play_script",
			args:      map[string]any{"path": "/r/a.txt", "script": "2 A"},
			wantError: true,
		},
		{
			name:      "when play_script with lua script text, play it as lua",
			tool:      "play_script",
			args:      map[string]any{"script": "press('A', 2)", "lua": true},
			wantCalls: []string{"play text (lua) press('A', 2)"},
			wantText:  "playing the script",
		},
		{
			name:      "when play_script has lua with path, fail without playing",
			tool:      "play_script",
			args:      map[string]any{"path": "/r/a.lua", "lua": true},
			wantError: true,
		},
		{
			name:      "when play_script has neither path nor script, fail",
			tool:      "play_script",
			args:      map[string]any{},
			wantError: true,
		},
		{
			name:      "when stop_script, stop",
			tool:      "stop_script",
			wantCalls: []string{"stop script"},
			wantText:  "stopped the autoplay script",
		},
		{
			name:      "when save_state, return path",
			tool:      "save_state",
			wantCalls: []string{"save state"},
			wantText:  "saved: /r/a-1.state",
		},
		{
			name:      "when list_states, list paths",
			tool:      "list_states",
			wantCalls: []string{"list states"},
			wantText:  "state files:\n  - /r/a-2.state\n  - /r/a-1.state",
		},
		{
			name:      "when load_state with script, load and play",
			tool:      "load_state",
			args:      map[string]any{"path": "/r/a-1.state", "script_path": "/r/a.txt"},
			wantCalls: []string{"load /r/a-1.state /r/a.txt"},
			wantText:  "loaded: /r/a-1.state, playing: /r/a.txt",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := &fakeController{status: tt.status, err: tt.err, waitErr: tt.waitErr, snapErr: tt.snapErr}
			cs := connect(t, c)
			res, err := cs.CallTool(t.Context(), &sdk.CallToolParams{Name: tt.tool, Arguments: tt.args})
			if err != nil {
				t.Fatalf("failed to call tool: %v", err)
			}
			if res.IsError != tt.wantError {
				t.Fatalf("wrong error result\nwant:%v\ngot :%v (%#v)", tt.wantError, res.IsError, res.Content)
			}
			if !reflect.DeepEqual(c.calls, tt.wantCalls) {
				t.Errorf("wrong calls\nwant:%#v\ngot :%#v", tt.wantCalls, c.calls)
			}
			if tt.wantError {
				return
			}
			text, images := resultText(res)
			if text != tt.wantText || images != tt.wantImages {
				t.Errorf("wrong result\nwant:%q (%v images)\ngot :%q (%v images)", tt.wantText, tt.wantImages, text, images)
			}
			if tt.wantSizes != nil {
				if got := imageSizes(t, res); !reflect.DeepEqual(got, tt.wantSizes) {
					t.Errorf("wrong image sizes\nwant:%v\ngot :%v", tt.wantSizes, got)
				}
			}
		})
	}
}

func TestFormatStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		status emulator.WindowStatus
		want   string
	}{
		{
			name: "when paused with menu and message, show them",
			status: emulator.WindowStatus{
				Running: true, ROM: "/r/a.nes", Paused: true, MenuVisible: true,
				MenuTitle: "メニュー - a.nes", MenuItems: []string{"ゲームに戻る", "終了する"}, Message: "保存しました",
			},
			want: "ROM: /r/a.nes\ngame: paused (menu is open)\nmenu: メニュー - a.nes\n  - ゲームに戻る\n  - 終了する\nmessage: 保存しました",
		},
		{
			name:   "when paused without menu, show only that it is paused",
			status: emulator.WindowStatus{Running: true, ROM: "/r/a.nes", Paused: true},
			want:   "ROM: /r/a.nes\ngame: paused",
		},
		{
			name:   "when person opened menu, tell to wait",
			status: emulator.WindowStatus{Running: true, ROM: "/r/a.nes", Paused: true, PausedByPerson: true, MenuVisible: true, MenuTitle: "メニュー - a.nes"},
			want:   "ROM: /r/a.nes\ngame: paused (the person watching opened the menu; wait until they close it, you cannot close it)\nmenu: メニュー - a.nes",
		},
		{
			name:   "when speed is not normal, show it",
			status: emulator.WindowStatus{Running: true, ROM: "/r/a.nes", Speed: 4},
			want:   "ROM: /r/a.nes\ngame: running\nspeed: 4x",
		},
		{
			name:   "when link cable waits for the other window, show it",
			status: emulator.WindowStatus{Running: true, ROM: "/r/a.gb", Cable: emulator.CableWaiting},
			want:   "ROM: /r/a.gb\ngame: running\nlink cable: plugged in, waiting for the other window to plug in",
		},
		{
			name:   "when link cable is connected and the other window is paused, show both",
			status: emulator.WindowStatus{Running: true, ROM: "/r/a.gb", Cable: emulator.CableConnected, CableStalled: true},
			want:   "ROM: /r/a.gb\ngame: running\nlink cable: connected\nlink cable: this game is waiting because the other window is paused or not running",
		},
		{
			name:   "when recording, show length",
			status: emulator.WindowStatus{Running: true, ROM: "/r/a.nes", Recording: true, RecordingTime: 1500 * time.Millisecond},
			want:   "ROM: /r/a.nes\ngame: running\nrecording: 1.5 seconds so far",
		},
		{
			name:   "when person started recording, tell it cannot be stopped",
			status: emulator.WindowStatus{Running: true, ROM: "/r/a.nes", Recording: true, RecordingByPerson: true},
			want:   "ROM: /r/a.nes\ngame: running\nrecording: 0.0 seconds so far (started by the person watching, you cannot stop it)",
		},
		{
			name:   "when autoplay script is playing, show progress",
			status: emulator.WindowStatus{Running: true, ROM: "/r/a.nes", Script: true, ScriptFrame: 10, ScriptTotal: 100},
			want:   "ROM: /r/a.nes\ngame: running\nautoplay script: playing (10/100 frames)",
		},
		{
			name:   "when lua script is playing, show frames so far and logs",
			status: emulator.WindowStatus{Running: true, ROM: "/r/a.nes", Script: true, ScriptFrame: 10, ScriptLogs: []string{"battle 1", "battle 2"}},
			want:   "ROM: /r/a.nes\ngame: running\nautoplay script: playing (10 frames so far)\nautoplay script log:\n  battle 1\n  battle 2",
		},
		{
			name:   "when autoplay script has ended, show why",
			status: emulator.WindowStatus{Running: true, ROM: "/r/a.nes", ScriptEnd: "stopped: HP low (play.lua:3)"},
			want:   "ROM: /r/a.nes\ngame: running\nautoplay script: stopped: HP low (play.lua:3)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := FormatStatus(tt.status); got != tt.want {
				t.Errorf("wrong status\nwant:%q\ngot :%q", tt.want, got)
			}
		})
	}
}

func TestToolList(t *testing.T) {
	t.Parallel()

	cs := connect(t, &fakeController{})
	res, err := cs.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatalf("failed to list tools: %v", err)
	}
	var got []string
	for _, tool := range res.Tools {
		got = append(got, tool.Name)
	}
	// 人にできない操作（メモリを読む・1 フレームずつ進める）とウィンドウを閉じる操作は出さない
	want := []string{"hold_buttons", "list_roms", "list_states", "load_state", "open_rom", "pause", "play_script", "plug_link_cable", "power_cycle", "press_buttons", "resume", "save_state", "screenshot", "set_speed", "show_thought", "start_recording", "stop_recording", "stop_script", "unplug_link_cable"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("wrong tools\nwant:%#v\ngot :%#v", want, got)
	}
}

// TestHandler は、Handler が Streamable HTTP でツールを受け付けるかを確かめる。
func TestHandler(t *testing.T) {
	t.Parallel()

	c := &fakeController{}
	srv := httptest.NewServer(Handler(NewServer(c, "test")))
	defer srv.Close()
	cs, err := sdk.NewClient(&sdk.Implementation{Name: "test"}, nil).Connect(t.Context(), &sdk.StreamableClientTransport{Endpoint: srv.URL}, nil)
	if err != nil {
		t.Fatalf("failed to connect: %v", err)
	}
	defer func() { _ = cs.Close() }()
	if _, err := cs.CallTool(t.Context(), &sdk.CallToolParams{Name: "pause"}); err != nil {
		t.Fatalf("failed to call tool: %v", err)
	}
	if want := []string{"pause"}; !reflect.DeepEqual(c.calls, want) {
		t.Errorf("wrong calls\nwant:%#v\ngot :%#v", want, c.calls)
	}
}

// rgbaFilled は w×h の、c で塗った画面を作る。
func rgbaFilled(w, h int, c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func TestSnapshotSheet(t *testing.T) {
	t.Parallel()

	red := color.RGBA{R: 0xFF, A: 0xFF}
	white := color.RGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}
	black := color.RGBA{A: 0xFF}
	shotsOf := func(sizes ...int) []emulator.Snapshot {
		shots := make([]emulator.Snapshot, len(sizes))
		for i, n := range sizes {
			shots[i] = emulator.Snapshot{Frame: i + 1, Image: rgbaFilled(n, n, red)}
		}
		return shots
	}
	tests := []struct {
		name   string
		shots  []emulator.Snapshot
		want   image.Rectangle
		pixels map[image.Point]color.RGBA
	}{
		{
			name:   "when one screen, return it without gap",
			shots:  shotsOf(4),
			want:   image.Rect(0, 0, 4, 4),
			pixels: map[image.Point]color.RGBA{{0, 0}: red, {3, 3}: red},
		},
		{
			name:  "when five screens, wrap after four with white gap",
			shots: shotsOf(4, 4, 4, 4, 4),
			want:  image.Rect(0, 0, 4*4+3*2, 4*2+2),
			pixels: map[image.Point]color.RGBA{
				{4, 0}: white, {6, 0}: red, // 1 枚目と 2 枚目のあいだ
				{0, 4}: white, {0, 6}: red, // 1 行目と 2 行目のあいだ
				{6, 6}: white, // 2 行目の空いたマス
			},
		},
		{
			name:   "when sizes differ, fit cells to largest and fill rest with black",
			shots:  shotsOf(4, 2),
			want:   image.Rect(0, 0, 4*2+2, 4),
			pixels: map[image.Point]color.RGBA{{6, 1}: red, {8, 3}: black},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			sheet := snapshotSheet(tt.shots)
			if sheet.Rect != tt.want {
				t.Fatalf("wrong size\nwant:%v\ngot :%v", tt.want, sheet.Rect)
			}
			for p, want := range tt.pixels {
				if got := sheet.RGBAAt(p.X, p.Y); got != want {
					t.Errorf("wrong pixel at %v\nwant:%v\ngot :%v", p, want, got)
				}
			}
		})
	}
}

func TestScaleImage(t *testing.T) {
	t.Parallel()

	red := color.RGBA{R: 0xFF, A: 0xFF}
	blue := color.RGBA{B: 0xFF, A: 0xFF}
	// 左が赤、右が青の 2x1 の画面
	twoDots := func() *image.RGBA {
		img := rgbaFilled(2, 1, red)
		img.SetRGBA(1, 0, blue)
		return img
	}
	// 3x1 の画面の右 2 ドット（左上が (0,0) でない画面）
	shifted := func() *image.RGBA {
		img := rgbaFilled(3, 1, red)
		img.SetRGBA(2, 0, blue)
		return img.SubImage(image.Rect(1, 0, 3, 1)).(*image.RGBA)
	}
	tests := []struct {
		name   string
		img    *image.RGBA
		n      int
		want   image.Rectangle
		pixels map[image.Point]color.RGBA
	}{
		{
			name:   "when scale is 1, return same size",
			img:    twoDots(),
			n:      1,
			want:   image.Rect(0, 0, 2, 1),
			pixels: map[image.Point]color.RGBA{{0, 0}: red, {1, 0}: blue},
		},
		{
			name: "when scale is 3, make each dot 3x3 without blurring",
			img:  twoDots(),
			n:    3,
			want: image.Rect(0, 0, 6, 3),
			pixels: map[image.Point]color.RGBA{
				{0, 0}: red, {2, 2}: red, // 左のドット
				{3, 0}: blue, {5, 2}: blue, // 右のドット
			},
		},
		{
			name:   "when image does not start at origin, scale its own dots",
			img:    shifted(),
			n:      2,
			want:   image.Rect(0, 0, 4, 2),
			pixels: map[image.Point]color.RGBA{{0, 0}: red, {1, 1}: red, {2, 0}: blue, {3, 1}: blue},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := scaleImage(tt.img, tt.n)
			if got.Bounds() != tt.want {
				t.Fatalf("wrong size\nwant:%v\ngot :%v", tt.want, got.Bounds())
			}
			for p, want := range tt.pixels {
				if c := got.RGBAAt(p.X, p.Y); c != want {
					t.Errorf("wrong pixel at %v\nwant:%v\ngot :%v", p, want, c)
				}
			}
		})
	}
}
