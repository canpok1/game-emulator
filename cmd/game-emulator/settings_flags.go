package main

import (
	"flag"
	"fmt"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
)

// 設定のページ（メニューの「設定...」）の項目は、同じ意味の起動オプションでも指定できる。
// 起動オプションの値はその起動のあいだだけ効き、設定のファイルには書かない（設定のページで「保存する」を選んだときだけ書く）。
// 設定のページに項目を足すときは、ここにも起動オプションを足す（docs/development/coding-rules.md）。

// displayFlags は表示の設定を上書きする起動オプションの値。
type displayFlags struct {
	scale      *int
	fullscreen *bool
	showFPS    *bool
}

// addDisplayFlags は表示の設定の起動オプションを fs に足す。
func addDisplayFlags(fs *flag.FlagSet) displayFlags {
	return displayFlags{
		scale:      fs.Int("window-scale", 0, fmt.Sprintf("ウィンドウの大きさを、ハードの画面の何倍にするか（1〜%d。省略すると設定のファイルの値）", emulator.MaxWindowScale)),
		fullscreen: fs.Bool("fullscreen", false, "フルスクリーンで表示する（-fullscreen=false でしない。省略すると設定のファイルの値）"),
		showFPS:    fs.Bool("show-fps", false, "画面の右上に FPS を出す（-show-fps=false で出さない。省略すると設定のファイルの値）"),
	}
}

// override は、fs で指定された起動オプションだけを上書きする値にする。指定されなかった項目は nil のまま（設定のファイルの値を使う）。
// 範囲の外の値なら errWindowArgs を包んだエラーを返す。fs.Parse のあとで呼ぶ。
func (f displayFlags) override(fs *flag.FlagSet) (emulator.DisplayOverride, error) {
	var o emulator.DisplayOverride
	var err error
	fs.Visit(func(fl *flag.Flag) {
		switch fl.Name {
		case "window-scale":
			if *f.scale < 1 || *f.scale > emulator.MaxWindowScale {
				err = fmt.Errorf("failed to parse args, -window-scale must be 1 to %d; value: %d: %w", emulator.MaxWindowScale, *f.scale, errWindowArgs)
				return
			}
			o.Scale = f.scale
		case "fullscreen":
			o.Fullscreen = f.fullscreen
		case "show-fps":
			o.ShowFPS = f.showFPS
		}
	})
	return o, err
}
