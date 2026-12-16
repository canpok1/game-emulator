package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
	"github.com/canpok1/game-emulator/internal/domain/machine"
	"github.com/canpok1/game-emulator/internal/infra/ffmpeg"
	"github.com/canpok1/game-emulator/internal/infra/headless"
	"github.com/canpok1/game-emulator/internal/infra/lua"
)

// errHeadlessArgs は headless の引数の組み合わせが正しくないときのエラー。
var errHeadlessArgs = errors.New("invalid headless args")

// runHeadless は画面を出さずに ROM を動かす。
//
//	game-emulator headless [フラグ] <ROM>
func runHeadless(st emulator.Storage, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("game-emulator headless", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		_, _ = fmt.Fprintln(fs.Output(), "使い方: game-emulator headless [フラグ] <ROM>")
		fs.PrintDefaults()
	}
	stopFrame := fs.Int("stop-frame", 0, "このフレームまで動かして止める（0 なら自動操作スクリプトを使い終えたフレーム＝電源投入からは長さ + 1、-load-state からは長さ。.lua はスクリプトが終わったフレーム。指定すれば .lua でもそのフレームまで動かす。-autoplay が無く -save-state があれば、動かさずに保存する）")
	autoplay := fs.String("autoplay", "", "自動操作スクリプトのパス（.txt か .lua。書き方は docs/usage/autoplay-script.md）。-load-state があれば読み込んだ直後のフレームから効く")
	loadSav := fs.String("load-battery-sav", "", "電池付き RAM をこのファイル（ROM名.sav）から読む（読むだけで書かない。省略すると .sav を読まない）")
	loadState := fs.String("load-state", "", "電源を入れる代わりに、この状態のファイル（.state）から始める")
	saveState := fs.String("save-state", "", "状態のファイルの保存先。-save-state-frame のフレームのあとに保存する")
	saveFrame := fs.Int("save-state-frame", 0, "-save-state で保存するフレーム番号（0 なら最後のフレーム）")
	shots := fs.String("screenshot-frames", "", "PNG を保存するフレーム番号（カンマ区切り）")
	shotEvery := fs.Int("screenshot-every", 0, "このフレーム数ごとに PNG を保存する（0 なら保存しない）")
	out := fs.String("screenshot-dir", ".", "PNG の保存先ディレクトリ")
	traceFile := fs.String("trace-file", "", "デバッグ用の実行ログの保存先。書くものは -trace-instructions・-trace-memory-access で選ぶ（どちらかが要る）。大きくなるので -trace-start-frame・-trace-stop-frame で範囲をしぼる。いまは NES のみ")
	traceInstructions := fs.Bool("trace-instructions", false, "-trace-file に CPU の命令ごとに 1 行を書く")
	traceAccess := fs.String("trace-memory-access", "", "-trace-file に、CPU がこの範囲のアドレスを読み書きしたら 1 回 1 行を、そのときの時刻の位置（NES は PPU のドットとライン）つきで書く（16進、範囲は「-」、カンマ区切り。例: 0x2000-0x401F,0x0770）")
	traceStart := fs.Int("trace-start-frame", 0, "-trace-file に書き始めるフレーム番号（0 なら最初のフレームから）")
	traceStop := fs.Int("trace-stop-frame", 0, "-trace-file に書くのをこのフレームで終える（0 なら最後のフレームまで）")
	videoFile := fs.String("video-file", "", "動かしたフレームすべての画面と音を MP4（H.264・AAC）で保存するパス（動かすフレームが要る）。ffmpeg が要る")
	videoScale := fs.Int("video-scale", 3, "-video-file の画面を何倍に拡大するか（1 以上）")
	watch := fs.String("print-memory", "", "PNG を保存するときと最後に値を表示する CPU のアドレス（16進、カンマ区切り。例: 0x0770,0x075F）")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("%w: %w", errParseFlags, err)
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("failed to parse headless args, want one ROM; args: %q: %w", fs.Args(), errHeadlessArgs)
	}
	romPath := fs.Arg(0)

	opts := headless.Options{
		ShotEvery:       *shotEvery,
		OutDir:          *out,
		SaveStatePath:   *saveState,
		SaveStateFrame:  *saveFrame,
		Log:             stdout,
		TracePath:       *traceFile,
		TraceStartFrame: *traceStart,
		TraceStopFrame:  *traceStop,
		VideoPath:       *videoFile,
		VideoScale:      *videoScale,
		Video:           ffmpeg.Encoder{},
	}
	opts.Trace.Instructions = *traceInstructions
	var err error
	if opts.ShotFrames, err = parseFrameSet(*shots); err != nil {
		return err
	}
	if opts.Watch, err = parseAddrList(*watch); err != nil {
		return err
	}
	if opts.Trace.MemoryAccess, err = parseAddrRanges(*traceAccess); err != nil {
		return err
	}

	// 音のサンプルは動画に入れるときだけ作る
	mo := machine.Options{}
	if opts.VideoPath != "" {
		mo.SampleRate = headless.VideoSampleRate
	}
	session, err := openSession(st, romPath, mo)
	if err != nil {
		return err
	}

	if *loadSav != "" {
		if err := loadBatteryFile(st, session, *loadSav); err != nil {
			return err
		}
	}

	if *loadState != "" {
		data, err := st.ReadFile(*loadState)
		if err != nil {
			return fmt.Errorf("failed to read state: %w", err)
		}
		if err := session.LoadState(data); err != nil {
			return fmt.Errorf("failed to load state; path: %v: %w", *loadState, err)
		}
	}

	opts.Frames = *stopFrame
	if *autoplay != "" && isLuaScript(*autoplay) {
		program, err := readLuaScript(st, *autoplay, func(msg string) {
			_, _ = fmt.Fprintf(stdout, "frame %v: log: %v\n", session.Frames(), msg)
		})
		if err != nil {
			return err
		}
		session.PlayProgram(program)
		if opts.Frames == 0 {
			// 長さは動かすまで分からないので、スクリプトが終わったフレームで止める
			opts.Frames = maxLuaFrames
			opts.StopWhenScriptEnds = true
		}
	} else if *autoplay != "" {
		script, err := readScript(st, *autoplay)
		if err != nil {
			return err
		}
		session.PlayScript(script)
		if opts.Frames == 0 {
			// スクリプトの最後のフレームを使い終えたところで止める。電源投入からなら長さ + 1、ステートの読み込みからなら長さ
			// （電源投入の最初のフレームでは入力を読まないため。Session.PlayScript）。こうすると、止めたところで保存したステートから
			// 続きのスクリプトを再生すれば、2 つをつないだスクリプトを電源投入から再生したのと同じになる。
			// 中身の無いスクリプト（コメントだけなど）は 0 になるが、Frames の 0 は「動かさずに保存」の意味なので 1 フレーム動かす
			opts.Frames = max(session.ScriptStepsLeft(), 1)
		}
	}
	if err := opts.Validate(); err != nil {
		return fmt.Errorf("failed to parse headless args, check -stop-frame, -autoplay, -save-state, -save-state-frame, -screenshot-frames, -screenshot-dir, -trace-file, -trace-instructions, -trace-memory-access, -trace-start-frame, -trace-stop-frame, -video-file and -video-scale: %w: %w", errHeadlessArgs, err)
	}

	if err := headless.Run(session, opts); err != nil {
		return fmt.Errorf("failed to run headless; rom: %v: %w", romPath, err)
	}
	return nil
}

// maxLuaFrames は、-stop-frame を省いて Lua の自動操作スクリプトを再生するときに動かすフレーム数の上限（60 fps で 1 年より長い）。
// 実際にはスクリプトが終わったところで止める。
const maxLuaFrames = 1<<31 - 1

// isLuaScript は path が Lua の自動操作スクリプト（.lua）かを返す。
func isLuaScript(path string) bool {
	return strings.EqualFold(filepath.Ext(path), ".lua")
}

// readLuaScript は path の Lua の自動操作スクリプトを読み込む。スクリプトの log と print は logf に渡し、照合に使う画像（match）は
// スクリプトと同じフォルダから読む。
func readLuaScript(st emulator.Storage, path string, logf func(msg string)) (*lua.Program, error) {
	data, err := st.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read autoplay script: %w", err)
	}
	dir := filepath.Dir(path)
	readFile := func(name string) ([]byte, error) {
		p := filepath.Join(dir, filepath.FromSlash(name))
		data, err := st.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("failed to read file for autoplay script; path: %v: %w", p, err)
		}
		return data, nil
	}
	program, err := lua.Load(data, lua.Options{Name: filepath.Base(path), Log: logf, ReadFile: readFile})
	if err != nil {
		return nil, fmt.Errorf("failed to load lua autoplay script; path: %v: %w", path, err)
	}
	return program, nil
}

func readScript(st emulator.Storage, path string) (*emulator.Script, error) {
	data, err := st.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read autoplay script: %w", err)
	}
	script, err := emulator.ParseScript(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("failed to parse autoplay script; path: %v: %w", path, err)
	}
	return script, nil
}

// parseFrameSet は「1,30,600」をフレーム番号の集合にする。
func parseFrameSet(s string) (map[int]bool, error) {
	set := map[int]bool{}
	for _, f := range splitList(s) {
		n, err := strconv.Atoi(f)
		if err != nil || n < 1 {
			return nil, fmt.Errorf("failed to parse shots, frame is invalid; value: %q: %w", f, errHeadlessArgs)
		}
		set[n] = true
	}
	return set, nil
}

// parseAddrList は「0x0770,075F」をアドレスの並びにする（16 進、0x は付けても付けなくてもよい）。
// いまのハード（NES・GB）の CPU のアドレスは 16 ビットなので、それを超える値は誤りにする。
func parseAddrList(s string) ([]uint32, error) {
	var addrs []uint32
	for _, f := range splitList(s) {
		n, err := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(f), "0x"), 16, 16)
		if err != nil {
			return nil, fmt.Errorf("failed to parse watch, address is invalid; value: %q: %w", f, errHeadlessArgs)
		}
		addrs = append(addrs, uint32(n))
	}
	return addrs, nil
}

// parseAddrRanges は「0x2000-0x401F,0x0770」をアドレスの範囲の並びにする（範囲でないものは 1 アドレスの範囲）。
func parseAddrRanges(s string) ([]machine.AddressRange, error) {
	var ranges []machine.AddressRange
	for _, f := range splitList(s) {
		first, last, isRange := strings.Cut(f, "-")
		if !isRange {
			last = first
		}
		a, errA := parseAddr(first)
		b, errB := parseAddr(last)
		if errA != nil || errB != nil || a > b {
			return nil, fmt.Errorf("failed to parse trace memory access, range is invalid; value: %q: %w", f, errHeadlessArgs)
		}
		ranges = append(ranges, machine.AddressRange{First: a, Last: b})
	}
	return ranges, nil
}

// parseAddr は 16 進のアドレス（0x はあってもなくてもよい。CPU のアドレスは 16 ビット）を読む。
func parseAddr(s string) (uint32, error) {
	n, err := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s)), "0x"), 16, 16)
	if err != nil {
		return 0, fmt.Errorf("failed to parse address; value: %q: %w", s, err)
	}
	return uint32(n), nil
}

func splitList(s string) []string {
	var out []string
	for _, f := range strings.Split(s, ",") {
		if f = strings.TrimSpace(f); f != "" {
			out = append(out, f)
		}
	}
	return out
}

// loadBatteryFile は path の .sav を、session のハードの電池付き RAM に読む。
func loadBatteryFile(st emulator.Storage, session *emulator.Session, path string) error {
	data, err := st.ReadFile(path)
	if err != nil {
		return fmt.Errorf("failed to read battery sav; path: %v: %w", path, err)
	}
	if err := emulator.LoadBattery(session, data); err != nil {
		return fmt.Errorf("failed to load battery sav; path: %v: %w", path, err)
	}
	return nil
}
