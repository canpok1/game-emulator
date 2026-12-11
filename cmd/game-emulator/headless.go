package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
	"github.com/canpok1/game-emulator/internal/domain/machine"
	"github.com/canpok1/game-emulator/internal/infra/headless"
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
	stopFrame := fs.Int("stop-frame", 0, "このフレームまで動かして止める（0 なら自動操作スクリプトの長さ + 1。-autoplay が無く -save-state があれば、動かさずに保存する）")
	autoplay := fs.String("autoplay", "", "自動操作スクリプトのパス（書式は README）。-load-state があれば読み込んだ直後のフレームから効く")
	loadSav := fs.String("load-battery-sav", "", "電池付き RAM をこのファイル（ROM名.sav）から読む（読むだけで書かない。省略すると .sav を読まない）")
	loadState := fs.String("load-state", "", "電源を入れる代わりに、この状態のファイル（.state、または nes-go の状態のファイル）から始める")
	saveState := fs.String("save-state", "", "状態のファイルの保存先。-save-state-frame のフレームのあとに保存する")
	saveFrame := fs.Int("save-state-frame", 0, "-save-state で保存するフレーム番号（0 なら最後のフレーム）")
	shots := fs.String("screenshot-frames", "", "PNG を保存するフレーム番号（カンマ区切り）")
	shotEvery := fs.Int("screenshot-every", 0, "このフレーム数ごとに PNG を保存する（0 なら保存しない）")
	out := fs.String("screenshot-dir", ".", "PNG の保存先ディレクトリ")
	traceFile := fs.String("trace-file", "", "実行ログ（CPU の命令ごとの 1 行と、その命令の I/O レジスタ $2000〜$401F の読み書きを PPU の位置つきで 1 回 1 行）の保存先。とても大きくなるので -trace-start-frame・-trace-stop-frame で範囲をしぼる。いまは NES のみ")
	traceStart := fs.Int("trace-start-frame", 0, "-trace-file に書き始めるフレーム番号（0 なら最初のフレームから）")
	traceStop := fs.Int("trace-stop-frame", 0, "-trace-file に書くのをこのフレームで終える（0 なら最後のフレームまで）")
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
	}
	var err error
	if opts.ShotFrames, err = parseFrameSet(*shots); err != nil {
		return err
	}
	if opts.Watch, err = parseAddrList(*watch); err != nil {
		return err
	}

	session, err := openSession(st, romPath, machine.Options{})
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
	if *autoplay != "" {
		script, err := readScript(st, *autoplay)
		if err != nil {
			return err
		}
		session.PlayScript(script)
		if opts.Frames == 0 {
			opts.Frames = script.TotalFrames() + 1
		}
	}
	if err := opts.Validate(); err != nil {
		return fmt.Errorf("failed to parse headless args, check -stop-frame, -autoplay, -save-state, -save-state-frame, -screenshot-frames, -screenshot-dir, -trace-file, -trace-start-frame and -trace-stop-frame: %w: %w", errHeadlessArgs, err)
	}

	if err := headless.Run(session, opts); err != nil {
		return fmt.Errorf("failed to run headless; rom: %v: %w", romPath, err)
	}
	return nil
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
