package main

import (
	"flag"
	"fmt"
	"slices"
	"strings"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
)

// 設定のページ（メニューの「設定...」）の項目は、同じ意味の起動オプションでも指定できる。
// 起動オプションの値はその起動のあいだだけ効き、設定のファイルには書かない（設定のページで「保存する」を選んだときだけ書く）。
// 設定のページに項目を足すときは、ここにも起動オプションを足す（docs/development/coding-rules.md。ボタンの割り当ては例外で作らない）。

// settingsFlags は設定を上書きする起動オプションの値。
type settingsFlags struct {
	scale         *int
	fullscreen    *bool
	showFPS       *bool
	infoPanel     *bool
	alwaysRecord  *bool
	alwaysMinutes *int
	alwaysKeep    *int
}

// settingsOverride は起動オプションで上書きする設定。
type settingsOverride struct {
	display emulator.DisplayOverride
	always  emulator.AlwaysRecordOverride
}

// addSettingsFlags は設定の起動オプションを fs に足す。
func addSettingsFlags(fs *flag.FlagSet) settingsFlags {
	minutes := make([]string, len(emulator.AlwaysRecordMinutesChoices))
	for i, m := range emulator.AlwaysRecordMinutesChoices {
		minutes[i] = fmt.Sprint(m)
	}
	return settingsFlags{
		scale:         fs.Int("window-scale", 0, fmt.Sprintf("ウィンドウの大きさを、ハードの画面の何倍にするか（1〜%d。省略すると設定のファイルの値）", emulator.MaxWindowScale)),
		fullscreen:    fs.Bool("fullscreen", false, "フルスクリーンで表示する（-fullscreen=false でしない。省略すると設定のファイルの値）"),
		showFPS:       fs.Bool("show-fps", false, "FPS を出す（-show-fps=false で出さない。省略すると設定のファイルの値）"),
		infoPanel:     fs.Bool("info-panel", false, "FPS・録画中などをゲームの画面に重ねずに出す情報パネルを、画面の下に足す（-info-panel=false で足さない。省略すると設定のファイルの値。-mcp-listen-addr を付けたときは常に足す）"),
		alwaysRecord:  fs.Bool("always-record", false, "常時録画をする（-always-record=false でしない。省略すると設定のファイルの値）"),
		alwaysMinutes: fs.Int("always-record-minutes", 0, fmt.Sprintf("常時録画の 1 ファイルの長さ（分。%s のどれか。省略すると設定のファイルの値）", strings.Join(minutes, "・"))),
		alwaysKeep:    fs.Int("always-record-keep", 0, fmt.Sprintf("常時録画の動画を新しいものからいくつ残すか（1〜%d。省略すると設定のファイルの値）", emulator.MaxAlwaysRecordKeep)),
	}
}

// override は、fs で指定された起動オプションだけを上書きする値にする。指定されなかった項目は nil のまま（設定のファイルの値を使う）。
// 範囲の外の値なら errWindowArgs を包んだエラーを返す。fs.Parse のあとで呼ぶ。
func (f settingsFlags) override(fs *flag.FlagSet) (settingsOverride, error) {
	var o settingsOverride
	var err error
	fs.Visit(func(fl *flag.Flag) {
		switch fl.Name {
		case "window-scale":
			if *f.scale < 1 || *f.scale > emulator.MaxWindowScale {
				err = fmt.Errorf("failed to parse args, -window-scale must be 1 to %d; value: %d: %w", emulator.MaxWindowScale, *f.scale, errWindowArgs)
				return
			}
			o.display.Scale = f.scale
		case "fullscreen":
			o.display.Fullscreen = f.fullscreen
		case "show-fps":
			o.display.ShowFPS = f.showFPS
		case "info-panel":
			o.display.InfoPanel = f.infoPanel
		case "always-record":
			o.always.On = f.alwaysRecord
		case "always-record-minutes":
			if !slices.Contains(emulator.AlwaysRecordMinutesChoices, *f.alwaysMinutes) {
				err = fmt.Errorf("failed to parse args, -always-record-minutes must be one of %v; value: %d: %w", emulator.AlwaysRecordMinutesChoices, *f.alwaysMinutes, errWindowArgs)
				return
			}
			o.always.Minutes = f.alwaysMinutes
		case "always-record-keep":
			if *f.alwaysKeep < 1 || *f.alwaysKeep > emulator.MaxAlwaysRecordKeep {
				err = fmt.Errorf("failed to parse args, -always-record-keep must be 1 to %d; value: %d: %w", emulator.MaxAlwaysRecordKeep, *f.alwaysKeep, errWindowArgs)
				return
			}
			o.always.Keep = f.alwaysKeep
		}
	})
	return o, err
}
