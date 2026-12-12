package emulator

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// scriptExt は自動操作スクリプトのファイルの拡張子。
const scriptExt = ".txt"

// errEmptyScript は自動操作スクリプトに操作が 1 フレームも無いときのエラー。
var errEmptyScript = errors.New("autoplay script has no frame")

// readScriptFile は path の自動操作スクリプトを読む。
func (a *App) readScriptFile(path string) (*Script, error) {
	data, err := a.st.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read autoplay script; path: %v: %w", path, err)
	}
	script, err := ParseScript(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("failed to parse autoplay script; path: %v: %w", path, err)
	}
	if script.TotalFrames() == 0 {
		return nil, fmt.Errorf("failed to play autoplay script; path: %v: %w", path, errEmptyScript)
	}
	return script, nil
}

// PlayScript は path の自動操作スクリプトを再生し、メニューを閉じる。fromPowerOn なら電源を入れ直してから再生する。
// 再生が終わると手で操作できるように戻る。失敗したときは状態を変えない。ROM を開いていなければ何もしない。
func (a *App) PlayScript(path string, fromPowerOn bool) error {
	if a.session == nil {
		return nil
	}
	script, err := a.readScriptFile(path)
	if err != nil {
		return err
	}
	if err := a.playScript(script, fromPowerOn); err != nil {
		return fmt.Errorf("failed to play autoplay script; path: %v: %w", path, err)
	}
	return nil
}

// playScript は読み込んだ自動操作スクリプト script を再生し、メニューを閉じる（ファイルを読まない PlayScript）。
// a.session が nil でないこと（ROM を開いていること）を呼ぶ側で確かめておく。
func (a *App) playScript(script *Script, fromPowerOn bool) error {
	if fromPowerOn {
		if err := a.PowerCycle(); err != nil {
			return fmt.Errorf("failed to power cycle: %w", err)
		}
	}
	a.session.PlayScript(script)
	// 人が始めた再生とする。AI が始めたときは、呼んだ側（Remote）が始めたあとで true にする
	a.scriptByRemote = false
	// 外から押したままのボタンは再生中はゲームに届かず、再生が終わったときに残っていると思わぬ入力になるので離す
	a.remote.release()
	a.menu.close()
	return nil
}

// PlayingRemoteScript は、AI（MCP）が始めた自動操作スクリプトを再生しているかを返す。
// このあいだは、画面の下に「再生中」の案内を出さず、AI の帯にスクリプトが入れているボタンを出す。
func (a *App) PlayingRemoteScript() bool {
	return a.session != nil && a.session.Playing() && a.scriptByRemote
}

// RemoteButtons は AI（MCP）がいま入れているボタンを返す（画面に出すため）。外から押しているボタンと、
// AI が始めた自動操作スクリプトが最後のフレームで入れたボタンを合わせる。
func (a *App) RemoteButtons() machine.Buttons {
	bs := a.remote.Buttons()
	if a.PlayingRemoteScript() {
		bs |= a.session.ScriptButtons()
	}
	return bs
}

// scripts は開いている ROM のフォルダの自動操作スクリプト（.txt）のファイル名を、名前の順に返す。
func (a *App) scripts() ([]string, error) {
	entries, err := a.st.ReadDir(filepath.Dir(a.romPath))
	if err != nil {
		return nil, fmt.Errorf("failed to list autoplay scripts: %w", err)
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir && strings.EqualFold(filepath.Ext(e.Name), scriptExt) {
			names = append(names, e.Name)
		}
	}
	slices.Sort(names)
	return names, nil
}

// scriptsPage は ROM と同じフォルダの自動操作スクリプトの一覧。選ぶと、どこから再生するかを選ぶ。
func (a *App) scriptsPage() *menuPage {
	// ページの項目は選ぶたびに作り直すので、一覧はページを開いたときに 1 度だけ読む（エラーを何度もログに出さない）
	names, err := a.scripts()
	if err != nil {
		a.addErr(err)
	}
	return &menuPage{title: "自動操作スクリプトを再生", build: func(p *menuPage) {
		switch {
		case err != nil:
			p.add("フォルダを開けません", nil)
		case len(names) == 0:
			p.add("ROM と同じフォルダに .txt がありません", nil)
		}
		dir := filepath.Dir(a.romPath)
		for _, name := range names {
			path := filepath.Join(dir, name)
			p.add(name, func() { a.menu.push(a.scriptStartPage(path)) })
		}
		p.add("戻る", a.menu.back)
	}}
}

// scriptStartPage は path の自動操作スクリプトを、電源を入れてから再生するか、いまから再生するかを選ぶページ。
func (a *App) scriptStartPage(path string) *menuPage {
	play := func(fromPowerOn bool) func() {
		return func() {
			if err := a.PlayScript(path, fromPowerOn); err != nil {
				a.message = filepath.Base(path) + " を再生できません: " + scriptErrorReason(err)
				a.addErr(err)
			}
		}
	}
	return &menuPage{title: "再生: " + filepath.Base(path), build: func(p *menuPage) {
		p.add("電源を入れてから再生する", play(true))
		p.add("いまから再生する", play(false))
		p.add("やめる", a.menu.back)
	}}
}

// scriptErrorReason は自動操作スクリプトを再生できない理由を、画面に出す文にする。
func scriptErrorReason(err error) string {
	switch {
	case errors.Is(err, errScriptFormat):
		return "書き方が正しくありません"
	case errors.Is(err, errEmptyScript):
		return "操作が書かれていません"
	default:
		return fileErrorReason(err)
	}
}
