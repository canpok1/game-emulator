// Package mcp は MCP（Model Context Protocol）の SDK を包み、AI（Claude など）が、人がウィンドウを見てキーボードやメニューで
// するのと同じ操作を行うためのサーバーを作る（docs/development/architecture.md）。人にできない操作（メモリを読む・1 フレームずつ進める）と、
// ウィンドウを閉じる操作は出さない。それらは headless で行う。
// MCP の SDK を import してよいのはこのパッケージと cmd/ だけ。
package mcp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"net/http"
	"strings"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// Controller は MCP のツールから行う操作。emulator.Remote が満たす。
type Controller interface {
	Status(ctx context.Context) (emulator.WindowStatus, error)
	Screenshot() *image.RGBA
	Hold(ctx context.Context, bs machine.Buttons) error
	Press(ctx context.Context, bs machine.Buttons, d time.Duration) error
	Pause(ctx context.Context) error
	Resume(ctx context.Context) error
	SetSpeed(ctx context.Context, speed int) error
	StartRecording(ctx context.Context) (string, error)
	StopRecording(ctx context.Context) (string, time.Duration, error)
	PlugCable(ctx context.Context) error
	UnplugCable(ctx context.Context) error
	OpenPath(ctx context.Context, path string) error
	ListROMs(ctx context.Context) (emulator.ROMList, error)
	PowerCycle(ctx context.Context) error
	PlayScript(ctx context.Context, path string, opts emulator.PlayScriptOptions) error
	PlayScriptText(ctx context.Context, text string, lua bool, opts emulator.PlayScriptOptions) error
	WaitScript(ctx context.Context) error
	StopScript(ctx context.Context) error
	SaveState(ctx context.Context) (string, error)
	ListStates(ctx context.Context) ([]string, error)
	LoadState(ctx context.Context, path, scriptPath string) error
	SetThought(thought string)
	StartSnapshots(ctx context.Context, interval time.Duration) error
	TakeSnapshots() []emulator.Snapshot
}

// buttonsSchema はボタンの引数の説明。
const buttonsSchema = "button names: UP, DOWN, LEFT, RIGHT, A, B, X, Y, L, R, START, SELECT (buttons the console does not have are ignored; NES has A, B, START, SELECT and the d-pad)"

// noInput は引数の無いツールの引数。
type noInput struct{}

// screenshotInput は screenshot の引数。
type screenshotInput struct {
	Scale int `json:"scale,omitempty" jsonschema:"optional: make the returned screen this many times larger without blurring (1 to 3; omit for 1). 2 makes small text such as Japanese kana easier to read"`
}

// pressInput は press_buttons の引数。
type pressInput struct {
	Buttons            []string `json:"buttons" jsonschema:"buttons to press together. button names: UP, DOWN, LEFT, RIGHT, A, B, X, Y, L, R, START, SELECT"`
	Duration           int      `json:"duration_ms" jsonschema:"how long to keep the buttons pressed in milliseconds (1 to 10000)"`
	Thought            string   `json:"thought,omitempty" jsonschema:"required unless no_thought is true: a short note on what you are thinking, shown to the person watching below the game screen for up to 30 seconds or until the next thought"`
	NoThought          bool     `json:"no_thought,omitempty" jsonschema:"true to press without a thought, keeping the current one. use it only when there is nothing new to tell; omit thought then"`
	SnapshotIntervalMs int      `json:"snapshot_interval_ms,omitempty" jsonschema:"optional: also return the screens while pressing, taken every this many milliseconds (50 to 10000; 500 is a good start), as one image. omit for only the screen after releasing"`
	Scale              int      `json:"scale,omitempty" jsonschema:"optional: make the returned screen this many times larger without blurring (1 to 3; omit for 1). 2 makes small text such as Japanese kana easier to read. only the screen after releasing gets larger; the screens while pressing stay 1"`
}

// holdInput は hold_buttons の引数。
type holdInput struct {
	Buttons   []string `json:"buttons" jsonschema:"buttons to keep pressed. an empty list releases all buttons"`
	Thought   string   `json:"thought,omitempty" jsonschema:"required unless no_thought is true (not required when releasing all): a short note on what you are thinking, shown to the person watching below the game screen for up to 30 seconds or until the next thought"`
	NoThought bool     `json:"no_thought,omitempty" jsonschema:"true to hold or release without a thought, keeping the current one. use it only when there is nothing new to tell; omit thought then"`
}

// thoughtInput は show_thought の引数。
type thoughtInput struct {
	Thought string `json:"thought" jsonschema:"what you are thinking, in one or two short sentences in the language the person uses. an empty string clears it"`
}

// speedInput は set_speed の引数。
type speedInput struct {
	Speed int `json:"speed" jsonschema:"how many times faster than the real console: 1 (normal), 2, 4, 8 or 20"`
}

// pathInput は open_rom の引数。
type pathInput struct {
	Path string `json:"path" jsonschema:"path of a ROM file or a folder of ROMs on this computer"`
}

// scriptInput は play_script の引数。
type scriptInput struct {
	Path               string `json:"path,omitempty" jsonschema:"path of the autoplay script on this computer: .txt (text) or .lua (Lua). give either path or script"`
	Script             string `json:"script,omitempty" jsonschema:"the autoplay script itself. text (default): one line per step, 'FRAMES BUTTON...' or 'FRAMES -' for no button (for example the lines '2 A', '20 -', '2 DOWN' separated by newlines), at most 600 seconds. Lua (with lua true): a Lua 5.1 program that can use press(buttons, frames), idle(frames), rgb(x, y), is_color(x, y, '#RRGGBB', tolerance), color_ratio(x, y, w, h, '#RRGGBB', tolerance), match('image.png', x, y, tolerance) (compares with a PNG cut from screenshot at scale 1; transparent points are skipped; the PNG is read relative to the ROM folder), wait_until(cond, max_frames, action), wait_until_stable(cond, frames, max_frames, action) (waits until cond holds for that many frames in a row), capture(x, y, w, h) (remembers the screen or a rect of it; omit the rect for the whole screen), diff(captured, [tolerance], [dx, dy]) (returns the number of points that changed since capture and their ratio 0-1; with dx, dy it compares as if the captured points moved right by dx and down by dy (points moved off the screen are skipped and not counted in the ratio), so a scroll by walking gives a much smaller count than without the shift while an animation in place such as waves does not; capture every frame and diff the previous one), watch(fn), stop(reason), log(...) and frame_count(); coordinates are those of screenshot at scale 1. at most 1000 lines including comments and 100 KB. give either path or script"`
	Lua                bool   `json:"lua,omitempty" jsonschema:"optional, only with script: true if script is Lua, false (default) if it is text"`
	FromPowerOn        bool   `json:"from_power_on,omitempty" jsonschema:"true to turn the ROM off and on and play from power-on, false to play from the current game"`
	Wait               bool   `json:"wait,omitempty" jsonschema:"true to wait until the script ends or is stopped (at most about 10 minutes) and return the screen after it, false to return right after it starts"`
	PauseAfter         bool   `json:"pause_after,omitempty" jsonschema:"optional, with or without wait: true to pause the game (same as pause) at the very frame the script ends, whether it finished, stopped by itself, failed or was stopped with stop_script, so that the game does not go on while you think. not paused when it ends by the person stopping it, a power cycle or loading a state. the next play_script resumes the game by itself; call resume before press_buttons. false (default) to keep the game running"`
	SnapshotIntervalMs int    `json:"snapshot_interval_ms,omitempty" jsonschema:"optional, only with wait: also return the screens while playing, taken every this many milliseconds (50 to 10000; 500 is a good start), as one image. omit for only the screen after it"`
	Scale              int    `json:"scale,omitempty" jsonschema:"optional, only with wait: make the returned screen this many times larger without blurring (1 to 3; omit for 1). 2 makes small text such as Japanese kana easier to read. only the screen after it gets larger; the screens while playing stay 1"`
}

// loadStateInput は load_state の引数。
type loadStateInput struct {
	Path       string `json:"path" jsonschema:"path of the state file (.state) on this computer"`
	ScriptPath string `json:"script_path,omitempty" jsonschema:"optional autoplay script (.txt or .lua) to play right after loading"`
}

// NewServer は c を操作する MCP サーバーを作る。version はアプリの版。
func NewServer(c Controller, version string) *sdk.Server {
	s := sdk.NewServer(&sdk.Implementation{Name: "game-emulator", Version: version}, &sdk.ServerOptions{
		Instructions: "game-emulator is a game console emulator window that a person is watching. " +
			"These tools do only what a person can do with the window: look at the screen, press controller buttons, and use the menu. " +
			"The game keeps running in real time while you think (2, 4, 8 or 20 times faster after set_speed); use pause to stop it. " +
			"When the person watching opens the menu, wait until they close it: you cannot close it, and tools that would close it fail. " +
			"The person cannot see your reasoning, so tell them what you are thinking with the thought argument (required by press_buttons and hold_buttons unless you pass no_thought true) or show_thought. " + buttonsSchema + ".",
	})
	h := &handlers{c: c}
	sdk.AddTool(s, &sdk.Tool{Name: "screenshot", Description: "Look at the window: the current game screen (PNG; with scale, made larger) and what the window shows (ROM, paused or not, menu items, message, autoplay script progress)."}, h.screenshot)
	sdk.AddTool(s, &sdk.Tool{Name: "press_buttons", Description: "Press controller buttons together for a while, then release them. The duration is converted to frames of the console (about 16.7 ms per frame on NES; at least 1 frame) and the buttons are pressed for exactly that many frames. Shows what you are thinking (thought, required unless no_thought is true) before pressing. Returns the screen after releasing (with scale, made larger); with snapshot_interval_ms, also the screens while pressing. Fails while the game is paused or an autoplay script is playing."}, h.press)
	sdk.AddTool(s, &sdk.Tool{Name: "hold_buttons", Description: "Keep controller buttons pressed until the next hold_buttons or press_buttons. An empty list releases all buttons (thought is not required to release). Shows what you are thinking (thought, required unless no_thought is true, except when releasing all)."}, h.hold)
	sdk.AddTool(s, &sdk.Tool{Name: "show_thought", Description: "Show what you are thinking to the person watching, below the game screen, without pressing buttons. It stays for up to 30 seconds or until the next thought. press_buttons and hold_buttons can also show a thought."}, h.showThought)
	sdk.AddTool(s, &sdk.Tool{Name: "pause", Description: "Pause the game. The game screen stays visible and the menu is not opened. Does nothing when the game is already paused."}, h.pause)
	sdk.AddTool(s, &sdk.Tool{Name: "resume", Description: "Resume the paused game. Also closes the ROM list opened by open_rom. Fails when the person watching opened the menu (wait until they close it)."}, h.resume)
	sdk.AddTool(s, &sdk.Tool{Name: "set_speed", Description: "Change the game speed (same as the speed item in the menu): 1 is the real console speed, 2, 4, 8 and 20 are faster and play no sound (a computer that cannot keep up runs as fast as it can). Good for long walks, level grinding, long messages and scripts. Durations in milliseconds of the other tools stay in game time, so inputs work the same and only the real time gets shorter. The game also runs faster while you think, so set it back to 1 (or pause) where standing still is dangerous, such as action games. It stays until changed, and the person can change it too; the status shows it when it is not 1. Fails when the person watching opened the menu."}, h.setSpeed)
	sdk.AddTool(s, &sdk.Tool{Name: "start_recording", Description: "Start recording the game to a video file (MP4 with sound) next to the ROM (same as pressing F9). Returns the path. The video plays at the real console speed even if the game runs faster with set_speed, but recording makes fast speeds slower, so record only the scenes worth keeping. The status shows it while recording. Recording also stops and is saved when another ROM is opened. Fails when already recording, when ffmpeg is not installed, and when the person watching opened the menu."}, h.startRecording)
	sdk.AddTool(s, &sdk.Tool{Name: "stop_recording", Description: "Stop the recording started with start_recording, wait until the video is saved, and return its path and length. If nothing was recorded or the video cannot be saved, it fails but the recording is stopped. Fails when not recording (if your recording has already ended, tells why), when the person watching started the recording (only they can stop it), and when they opened the menu."}, h.stopRecording)
	sdk.AddTool(s, &sdk.Tool{Name: "plug_link_cable", Description: "Plug in the link cable to trade or battle with another game-emulator window on this computer (same as the menu). Do the same in the other window; they connect when both are plugged in (see link cable in the status). While connected, the two games advance together: when one is paused, the other waits, so keep both running, and at the same speed. Saving and loading states is not available while connected. Turning the power off or opening another ROM unplugs the cable. Fails when the console or this window does not support it (Game Boy and Game Boy Color do)."}, h.plugCable)
	sdk.AddTool(s, &sdk.Tool{Name: "unplug_link_cable", Description: "Unplug the link cable. Do it only after both games have finished communicating and saving."}, h.unplugCable)
	sdk.AddTool(s, &sdk.Tool{Name: "open_rom", Description: "Open a ROM file and run it from power-on, or open a folder of ROMs (same as dropping it on the window)."}, h.openROM)
	sdk.AddTool(s, &sdk.Tool{Name: "list_roms", Description: "List the recently used ROMs and the ROMs in the ROM folder, as the menu shows them."}, h.listROMs)
	sdk.AddTool(s, &sdk.Tool{Name: "power_cycle", Description: "Turn the running ROM off and on again."}, h.powerCycle)
	sdk.AddTool(s, &sdk.Tool{Name: "play_script", Description: "Play an autoplay script from a file (path) or given as text (script), for a series of inputs such as menu selections in one call. A Lua script (.lua, or script with lua) can look at screen colors to wait, repeat and stop by itself, for example to keep fighting until a party member falls; the status after it says why it ended (finished, stopped: reason, failed: error) and shows its log lines. With wait, returns the screen after it (with scale, made larger). With wait and snapshot_interval_ms, also returns the screens while playing, to see what happened on the way (a battle that started, a wall that stopped you, messages that are gone). After it ends, the controller goes back to manual input and the game keeps running; with pause_after, the game is paused right there instead."}, h.playScript)
	sdk.AddTool(s, &sdk.Tool{Name: "stop_script", Description: "Stop playing the autoplay script."}, h.stopScript)
	sdk.AddTool(s, &sdk.Tool{Name: "save_state", Description: "Save the game state to a file next to the ROM. Returns the path."}, h.saveState)
	sdk.AddTool(s, &sdk.Tool{Name: "list_states", Description: "List the state files (.state) in the folder of the running ROM: first the ones saved for this ROM, newest first, then the others (named by hand or for another ROM) by name."}, h.listStates)
	sdk.AddTool(s, &sdk.Tool{Name: "load_state", Description: "Load a state file and continue the game, optionally playing an autoplay script right after loading."}, h.loadState)
	return s
}

// Handler は s を HTTP（Streamable HTTP）で受け付ける http.Handler を返す。
func Handler(s *sdk.Server) http.Handler {
	return sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return s }, nil)
}

type handlers struct {
	c Controller
}

// screenResult はいまの画面を scale 倍にしたものと、ウィンドウの様子を返す。
func (h *handlers) screenResult(ctx context.Context, scale int) (*sdk.CallToolResult, error) {
	st, err := h.c.Status(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get window status: %w", err)
	}
	res := &sdk.CallToolResult{}
	if st.Running {
		if img := h.c.Screenshot(); img != nil {
			var buf bytes.Buffer
			if err := png.Encode(&buf, scaleImage(img, scale)); err != nil {
				return nil, fmt.Errorf("failed to encode screenshot: %w", err)
			}
			res.Content = append(res.Content, &sdk.ImageContent{Data: buf.Bytes(), MIMEType: "image/png"})
		}
	}
	res.Content = append(res.Content, &sdk.TextContent{Text: FormatStatus(st)})
	return res, nil
}

// FormatStatus はウィンドウを見て分かることを文にする。
func FormatStatus(st emulator.WindowStatus) string {
	var sb strings.Builder
	if st.Running {
		fmt.Fprintf(&sb, "ROM: %v\n", st.ROM)
		switch {
		case st.PausedByPerson:
			sb.WriteString("game: paused (the person watching opened the menu; wait until they close it, you cannot close it)\n")
		case st.Paused && st.MenuVisible:
			sb.WriteString("game: paused (menu is open)\n")
		case st.Paused:
			sb.WriteString("game: paused\n")
		default:
			sb.WriteString("game: running\n")
		}
		if st.Speed > 1 {
			fmt.Fprintf(&sb, "speed: %vx\n", st.Speed)
		}
		switch st.Cable {
		case emulator.CableWaiting:
			sb.WriteString("link cable: plugged in, waiting for the other window to plug in\n")
		case emulator.CableConnected:
			sb.WriteString("link cable: connected\n")
		}
		if st.CableStalled {
			sb.WriteString("link cable: this game is waiting because the other window is paused or not running\n")
		}
		if st.Recording {
			fmt.Fprintf(&sb, "recording: %.1f seconds so far", st.RecordingTime.Seconds())
			if st.RecordingByPerson {
				sb.WriteString(" (started by the person watching, you cannot stop it)")
			}
			sb.WriteString("\n")
		}
	} else {
		sb.WriteString("ROM: none (no ROM is running)\n")
	}
	switch {
	case st.Script && st.ScriptTotal == 0: // Lua のスクリプトは長さが分からないので 0（テキストは 1 フレーム以上ある）
		fmt.Fprintf(&sb, "autoplay script: playing (%v frames so far)\n", st.ScriptFrame)
	case st.Script:
		fmt.Fprintf(&sb, "autoplay script: playing (%v/%v frames)\n", st.ScriptFrame, st.ScriptTotal)
	case st.ScriptEnd != "":
		fmt.Fprintf(&sb, "autoplay script: %v\n", st.ScriptEnd)
	}
	if len(st.ScriptLogs) > 0 {
		sb.WriteString("autoplay script log:\n")
		for _, l := range st.ScriptLogs {
			fmt.Fprintf(&sb, "  %v\n", l)
		}
	}
	if st.MenuVisible {
		fmt.Fprintf(&sb, "menu: %v\n", st.MenuTitle)
		for _, it := range st.MenuItems {
			fmt.Fprintf(&sb, "  - %v\n", it)
		}
	}
	if st.Message != "" {
		fmt.Fprintf(&sb, "message: %v\n", st.Message)
	}
	return strings.TrimRight(sb.String(), "\n")
}

func textResult(format string, args ...any) *sdk.CallToolResult {
	return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: fmt.Sprintf(format, args...)}}}
}

func (h *handlers) screenshot(ctx context.Context, _ *sdk.CallToolRequest, in screenshotInput) (*sdk.CallToolResult, any, error) {
	scale, err := screenScale(in.Scale)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to run tool; tool: screenshot: %w", err)
	}
	res, err := h.screenResult(ctx, scale)
	return res, nil, err
}

func (h *handlers) press(ctx context.Context, _ *sdk.CallToolRequest, in pressInput) (*sdk.CallToolResult, any, error) {
	bs, err := emulator.ParseButtons(in.Buttons)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to run tool; tool: press_buttons: %w", err)
	}
	scale, err := screenScale(in.Scale)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to run tool; tool: press_buttons: %w", err)
	}
	if err := checkThought(in.Thought, in.NoThought); err != nil {
		return nil, nil, fmt.Errorf("failed to run tool; tool: press_buttons: %w", err)
	}
	h.showIfGiven(in.Thought)
	if err := h.startSnapshots(ctx, in.SnapshotIntervalMs); err != nil {
		return nil, nil, fmt.Errorf("failed to run tool; tool: press_buttons: %w", err)
	}
	if err := h.c.Press(ctx, bs, time.Duration(in.Duration)*time.Millisecond); err != nil {
		h.stopSnapshots(in.SnapshotIntervalMs)
		return nil, nil, fmt.Errorf("failed to run tool; tool: press_buttons: %w", err)
	}
	return h.resultWithSnapshots(ctx, in.SnapshotIntervalMs, scale)
}

// errSnapshotWithoutWait は play_script に wait を付けずに snapshot_interval_ms を渡したときのエラー。
var errSnapshotWithoutWait = errors.New("snapshot_interval_ms needs wait")

// errScaleWithoutWait は play_script に wait を付けずに scale を渡したときのエラー。
var errScaleWithoutWait = errors.New("scale needs wait")

// snapshotColumns は操作のあいだに撮った画面を並べる 1 行の枚数。
const snapshotColumns = 4

// snapshotGap は並べた画面のあいだの幅（ドット）。
const snapshotGap = 2

// startSnapshots は interval（ミリ秒、snapshot_interval_ms）が 0 でなければ、操作のあいだの画面を撮り始める。
// 0 は「撮らない」（引数を省いたとき）。stopSnapshots・resultWithSnapshots も同じ interval を受け取り、0 なら何もしない。
func (h *handlers) startSnapshots(ctx context.Context, interval int) error {
	if interval == 0 {
		return nil
	}
	if err := h.c.StartSnapshots(ctx, time.Duration(interval)*time.Millisecond); err != nil {
		return fmt.Errorf("failed to start snapshots: %w", err)
	}
	return nil
}

// stopSnapshots は、操作が失敗したときに、interval（ミリ秒）が 0 でなければ撮るのをやめる（撮った画面は捨てる）。
func (h *handlers) stopSnapshots(interval int) {
	if interval != 0 {
		h.c.TakeSnapshots()
	}
}

// resultWithSnapshots は、終わったあとの画面（scale 倍）とウィンドウの様子に、interval が 0 でなければ操作のあいだに撮った画面を
// 並べた 1 枚と、それぞれが何フレーム目かを足して返す。並べた画面は、画像が重くなりすぎないよう scale にかかわらず 1 倍のまま。
func (h *handlers) resultWithSnapshots(ctx context.Context, interval, scale int) (*sdk.CallToolResult, any, error) {
	var shots []emulator.Snapshot
	if interval != 0 {
		shots = h.c.TakeSnapshots()
	}
	res, err := h.screenResult(ctx, scale)
	if err != nil || len(shots) == 0 {
		return res, nil, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, snapshotSheet(shots)); err != nil {
		return nil, nil, fmt.Errorf("failed to encode snapshots: %w", err)
	}
	frames := make([]string, len(shots))
	for i, sh := range shots {
		frames[i] = fmt.Sprint(sh.Frame)
	}
	res.Content = append(res.Content,
		&sdk.ImageContent{Data: buf.Bytes(), MIMEType: "image/png"},
		&sdk.TextContent{Text: fmt.Sprintf("screens while operating (the image above, %v per row, left to right then top to bottom), frames since start: %v",
			snapshotColumns, strings.Join(frames, ", "))})
	return res, nil, nil
}

// snapshotSheet は shots の画面を、1 行に snapshotColumns 枚ずつ、あいだを snapshotGap ドットあけて並べた 1 枚にする。
// マスの大きさはいちばん大きい画面に合わせる（途中で別のハードの ROM を開いたときのため）。
func snapshotSheet(shots []emulator.Snapshot) *image.RGBA {
	cw, ch := 0, 0
	for _, sh := range shots {
		cw = max(cw, sh.Image.Rect.Dx())
		ch = max(ch, sh.Image.Rect.Dy())
	}
	cols := min(snapshotColumns, len(shots))
	rows := (len(shots) + snapshotColumns - 1) / snapshotColumns
	sheet := image.NewRGBA(image.Rect(0, 0, cols*cw+(cols-1)*snapshotGap, rows*ch+(rows-1)*snapshotGap))
	for i := range sheet.Pix {
		sheet.Pix[i] = 0xFF // あいだは白
	}
	for i, sh := range shots {
		x, y := (i%snapshotColumns)*(cw+snapshotGap), (i/snapshotColumns)*(ch+snapshotGap)
		draw.Draw(sheet, image.Rect(x, y, x+cw, y+ch), image.Black, image.Point{}, draw.Src)
		draw.Draw(sheet, sh.Image.Rect.Add(image.Pt(x, y)), sh.Image, sh.Image.Rect.Min, draw.Src)
	}
	return sheet
}

func (h *handlers) hold(ctx context.Context, _ *sdk.CallToolRequest, in holdInput) (*sdk.CallToolResult, any, error) {
	bs, err := emulator.ParseButtons(in.Buttons)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to run tool; tool: hold_buttons: %w", err)
	}
	// 全部離すのは考えが無くても断らない（渡し忘れで押したままになり、ゲームが進んでしまうのを防ぐため）
	if bs != 0 {
		if err := checkThought(in.Thought, in.NoThought); err != nil {
			return nil, nil, fmt.Errorf("failed to run tool; tool: hold_buttons: %w", err)
		}
	}
	h.showIfGiven(in.Thought)
	if err := h.c.Hold(ctx, bs); err != nil {
		return nil, nil, fmt.Errorf("failed to run tool; tool: hold_buttons: %w", err)
	}
	if bs == 0 {
		return textResult("released all buttons"), nil, nil
	}
	return textResult("holding: %v", strings.Join(emulator.ButtonNames(bs), " ")), nil, nil
}

// errNoThought は press_buttons・hold_buttons（全部離すときを除く）に thought も no_thought も無いときのエラー。
// 見ている人に考えを伝え忘れないよう、考えを出さないときは no_thought で明示させる。
var errNoThought = errors.New("thought is required: tell the person watching what you are thinking, or pass no_thought true to go on without one")

// errThoughtWithNoThought は thought と no_thought を両方渡したときのエラー。
var errThoughtWithNoThought = errors.New("thought and no_thought cannot be given together")

// checkThought は press_buttons・hold_buttons の thought と no_thought の組み合わせを確かめる。
// thought は必須で、出さないときだけ no_thought を true にする。空白だけの thought は無いのと同じに扱う。
// jsonschema の必須には入れず（no_thought のときは省くため）、ここで確かめる。
func checkThought(thought string, noThought bool) error {
	given := strings.TrimSpace(thought) != ""
	switch {
	case given && noThought:
		return errThoughtWithNoThought
	case !given && !noThought:
		return errNoThought
	}
	return nil
}

// showIfGiven は press_buttons・hold_buttons に考え thought が渡されていたら出す。押す前に出して、押しているあいだ見えるようにする。
// 渡されていなければ（no_thought で空か空白だけなら）前の考えを残す。show_thought と違い、空で消さない。押すのを断られても出した考えは残す。
func (h *handlers) showIfGiven(thought string) {
	if strings.TrimSpace(thought) != "" {
		h.c.SetThought(thought)
	}
}

func (h *handlers) showThought(_ context.Context, _ *sdk.CallToolRequest, in thoughtInput) (*sdk.CallToolResult, any, error) {
	h.c.SetThought(in.Thought)
	if in.Thought == "" {
		return textResult("cleared the thought"), nil, nil
	}
	return textResult("showing the thought"), nil, nil
}

func (h *handlers) pause(ctx context.Context, _ *sdk.CallToolRequest, _ noInput) (*sdk.CallToolResult, any, error) {
	if err := h.c.Pause(ctx); err != nil {
		return nil, nil, fmt.Errorf("failed to run tool; tool: pause: %w", err)
	}
	return textResult("paused"), nil, nil
}

func (h *handlers) resume(ctx context.Context, _ *sdk.CallToolRequest, _ noInput) (*sdk.CallToolResult, any, error) {
	if err := h.c.Resume(ctx); err != nil {
		return nil, nil, fmt.Errorf("failed to run tool; tool: resume: %w", err)
	}
	return textResult("resumed"), nil, nil
}

func (h *handlers) setSpeed(ctx context.Context, _ *sdk.CallToolRequest, in speedInput) (*sdk.CallToolResult, any, error) {
	if err := h.c.SetSpeed(ctx, in.Speed); err != nil {
		return nil, nil, fmt.Errorf("failed to run tool; tool: set_speed: %w", err)
	}
	return textResult("speed: %vx", in.Speed), nil, nil
}

func (h *handlers) plugCable(ctx context.Context, _ *sdk.CallToolRequest, _ noInput) (*sdk.CallToolResult, any, error) {
	if err := h.c.PlugCable(ctx); err != nil {
		return nil, nil, fmt.Errorf("failed to run tool; tool: plug_link_cable: %w", err)
	}
	return textResult("plugged in the link cable. it connects when the other window also plugs in; check link cable in the status"), nil, nil
}

func (h *handlers) unplugCable(ctx context.Context, _ *sdk.CallToolRequest, _ noInput) (*sdk.CallToolResult, any, error) {
	if err := h.c.UnplugCable(ctx); err != nil {
		return nil, nil, fmt.Errorf("failed to run tool; tool: unplug_link_cable: %w", err)
	}
	return textResult("unplugged the link cable"), nil, nil
}

func (h *handlers) startRecording(ctx context.Context, _ *sdk.CallToolRequest, _ noInput) (*sdk.CallToolResult, any, error) {
	path, err := h.c.StartRecording(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to run tool; tool: start_recording: %w", err)
	}
	return textResult("recording: %v", path), nil, nil
}

func (h *handlers) stopRecording(ctx context.Context, _ *sdk.CallToolRequest, _ noInput) (*sdk.CallToolResult, any, error) {
	path, length, err := h.c.StopRecording(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to run tool; tool: stop_recording: %w", err)
	}
	return textResult("saved: %v (%.1f seconds)", path, length.Seconds()), nil, nil
}

func (h *handlers) openROM(ctx context.Context, _ *sdk.CallToolRequest, in pathInput) (*sdk.CallToolResult, any, error) {
	if err := h.c.OpenPath(ctx, in.Path); err != nil {
		return nil, nil, fmt.Errorf("failed to run tool; tool: open_rom: %w", err)
	}
	return textResult("opened: %v", in.Path), nil, nil
}

func (h *handlers) listROMs(ctx context.Context, _ *sdk.CallToolRequest, _ noInput) (*sdk.CallToolResult, any, error) {
	list, err := h.c.ListROMs(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to run tool; tool: list_roms: %w", err)
	}
	var sb strings.Builder
	sb.WriteString("recent ROMs:\n")
	writeList(&sb, list.Recent)
	if list.Folder == "" {
		sb.WriteString("ROM folder: not set")
	} else {
		fmt.Fprintf(&sb, "ROM folder: %v\n", list.Folder)
		writeList(&sb, list.FolderROMs)
	}
	return textResult("%v", strings.TrimRight(sb.String(), "\n")), nil, nil
}

func writeList(sb *strings.Builder, items []string) {
	if len(items) == 0 {
		sb.WriteString("  (none)\n")
		return
	}
	for _, it := range items {
		fmt.Fprintf(sb, "  - %v\n", it)
	}
}

func (h *handlers) powerCycle(ctx context.Context, _ *sdk.CallToolRequest, _ noInput) (*sdk.CallToolResult, any, error) {
	if err := h.c.PowerCycle(ctx); err != nil {
		return nil, nil, fmt.Errorf("failed to run tool; tool: power_cycle: %w", err)
	}
	return textResult("power cycled"), nil, nil
}

// errScriptSource は play_script に path と script の両方を渡したか、どちらも渡さなかったときのエラー。
var errScriptSource = errors.New("give either path or script")

// errLuaWithoutScript は play_script に lua を script なしで渡したときのエラー（path は拡張子で見分ける）。
var errLuaWithoutScript = errors.New("lua is only for script; a path is read as Lua when it ends with .lua")

func (h *handlers) playScript(ctx context.Context, _ *sdk.CallToolRequest, in scriptInput) (*sdk.CallToolResult, any, error) {
	if (in.Path == "") == (in.Script == "") {
		return nil, nil, fmt.Errorf("failed to run tool; tool: play_script: %w", errScriptSource)
	}
	if in.Lua && in.Script == "" {
		return nil, nil, fmt.Errorf("failed to run tool; tool: play_script: %w", errLuaWithoutScript)
	}
	scale, err := screenScale(in.Scale)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to run tool; tool: play_script: %w", err)
	}
	if in.SnapshotIntervalMs != 0 && !in.Wait {
		return nil, nil, fmt.Errorf("failed to run tool; tool: play_script: %w", errSnapshotWithoutWait)
	}
	if in.Scale != 0 && !in.Wait {
		return nil, nil, fmt.Errorf("failed to run tool; tool: play_script: %w", errScaleWithoutWait)
	}
	if err := h.startSnapshots(ctx, in.SnapshotIntervalMs); err != nil {
		return nil, nil, fmt.Errorf("failed to run tool; tool: play_script: %w", err)
	}
	opts := emulator.PlayScriptOptions{FromPowerOn: in.FromPowerOn, PauseAfter: in.PauseAfter}
	if in.Script != "" {
		err = h.c.PlayScriptText(ctx, in.Script, in.Lua, opts)
	} else {
		err = h.c.PlayScript(ctx, in.Path, opts)
	}
	if err != nil {
		h.stopSnapshots(in.SnapshotIntervalMs)
		return nil, nil, fmt.Errorf("failed to run tool; tool: play_script: %w", err)
	}
	if !in.Wait {
		if in.Script != "" {
			return textResult("playing the script"), nil, nil
		}
		return textResult("playing: %v", in.Path), nil, nil
	}
	if err := h.c.WaitScript(ctx); err != nil {
		h.stopSnapshots(in.SnapshotIntervalMs)
		return nil, nil, fmt.Errorf("failed to run tool; tool: play_script: %w", err)
	}
	return h.resultWithSnapshots(ctx, in.SnapshotIntervalMs, scale)
}

func (h *handlers) stopScript(ctx context.Context, _ *sdk.CallToolRequest, _ noInput) (*sdk.CallToolResult, any, error) {
	if err := h.c.StopScript(ctx); err != nil {
		return nil, nil, fmt.Errorf("failed to run tool; tool: stop_script: %w", err)
	}
	return textResult("stopped the autoplay script"), nil, nil
}

func (h *handlers) saveState(ctx context.Context, _ *sdk.CallToolRequest, _ noInput) (*sdk.CallToolResult, any, error) {
	path, err := h.c.SaveState(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to run tool; tool: save_state: %w", err)
	}
	return textResult("saved: %v", path), nil, nil
}

func (h *handlers) listStates(ctx context.Context, _ *sdk.CallToolRequest, _ noInput) (*sdk.CallToolResult, any, error) {
	paths, err := h.c.ListStates(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to run tool; tool: list_states: %w", err)
	}
	var sb strings.Builder
	sb.WriteString("state files:\n")
	writeList(&sb, paths)
	return textResult("%v", strings.TrimRight(sb.String(), "\n")), nil, nil
}

func (h *handlers) loadState(ctx context.Context, _ *sdk.CallToolRequest, in loadStateInput) (*sdk.CallToolResult, any, error) {
	if err := h.c.LoadState(ctx, in.Path, in.ScriptPath); err != nil {
		return nil, nil, fmt.Errorf("failed to run tool; tool: load_state: %w", err)
	}
	if in.ScriptPath != "" {
		return textResult("loaded: %v, playing: %v", in.Path, in.ScriptPath), nil, nil
	}
	return textResult("loaded: %v", in.Path), nil, nil
}

// maxScale は返す画面を大きくする倍率（scale）の上限。返す画像を重くしすぎないよう 3 倍（NES で 720 × 672、GB で 480 × 432）まで。
const maxScale = 3

// errScale は倍率（scale）が範囲の外のときのエラー。
var errScale = fmt.Errorf("scale must be 1 to %v", maxScale)

// screenScale は scale の引数を確かめて倍率にする（大きくするのは scaleImage）。省いたとき（0。JSON では省いたのと区別できない）は 1。
func screenScale(scale int) (int, error) {
	switch {
	case scale == 0:
		return 1, nil
	case scale < 1 || scale > maxScale:
		return 0, fmt.Errorf("%w; scale: %v", errScale, scale)
	}
	return scale, nil
}

// scaleImage は img の 1 ドットをそのまま n × n にして大きくする（ぼかさない）。n が 1 なら img をそのまま返す。
// 1 行ずつ、元の行の各ドット（4 バイト）を横に n 回並べた行を作り、それを下の n-1 行に写す。
func scaleImage(img *image.RGBA, n int) *image.RGBA {
	if n == 1 {
		return img
	}
	b := img.Rect
	out := image.NewRGBA(image.Rect(0, 0, b.Dx()*n, b.Dy()*n))
	for y := range b.Dy() {
		src := img.Pix[img.PixOffset(b.Min.X, b.Min.Y+y):][:b.Dx()*4]
		row := out.Pix[out.PixOffset(0, y*n):][:b.Dx()*n*4]
		for x := range b.Dx() {
			px := src[x*4 : x*4+4]
			for i := range n {
				copy(row[(x*n+i)*4:], px)
			}
		}
		for i := 1; i < n; i++ {
			copy(out.Pix[out.PixOffset(0, y*n+i):], row)
		}
	}
	return out
}
