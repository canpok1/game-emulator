package emulator

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// 自動操作スクリプトのファイルの拡張子。
const (
	scriptExt    = ".txt" // テキスト
	luaScriptExt = ".lua" // Lua
)

// errEmptyScript は自動操作スクリプトに操作が 1 フレームも無いときのエラー。
var errEmptyScript = errors.New("autoplay script has no frame")

// errLuaUnsupported は、Lua の自動操作スクリプトを読み込むもの（AppOptions.LoadScriptProgram）が無いときのエラー。
var errLuaUnsupported = errors.New("lua autoplay script is not supported")

// maxScriptLogs は、自動操作スクリプトが記録に残した文（Lua の log）を覚えておく数。古いものから捨てる。
const maxScriptLogs = 20

// autoplay は読み込んだ自動操作スクリプト。テキストかプログラム（Lua）のどちらか一方。
type autoplay struct {
	text    *Script
	program ScriptProgram
}

// close はプログラムを読み込んだまま再生しなかったときに後片付けをする。
func (p autoplay) close() {
	if p.program != nil {
		p.program.Close()
	}
}

// isLuaScriptPath は path が Lua の自動操作スクリプト（.lua）かを返す。
func isLuaScriptPath(path string) bool {
	return strings.EqualFold(filepath.Ext(path), luaScriptExt)
}

// readScriptFile は path の自動操作スクリプトを読む。.lua は Lua のスクリプトとして読み込む。
func (a *App) readScriptFile(path string) (autoplay, error) {
	data, err := a.st.ReadFile(path)
	if err != nil {
		return autoplay{}, fmt.Errorf("failed to read autoplay script; path: %v: %w", path, err)
	}
	if isLuaScriptPath(path) {
		return a.loadLuaScript(filepath.Base(path), filepath.Dir(path), data)
	}
	return parseTextScript(path, data)
}

// parseTextScript はテキストの自動操作スクリプトを読む。name はエラーに添える名前。
func parseTextScript(name string, data []byte) (autoplay, error) {
	script, err := ParseScript(bytes.NewReader(data))
	if err != nil {
		return autoplay{}, fmt.Errorf("failed to parse autoplay script; name: %v: %w", name, err)
	}
	if script.TotalFrames() == 0 {
		return autoplay{}, fmt.Errorf("failed to play autoplay script; name: %v: %w", name, errEmptyScript)
	}
	return autoplay{text: script}, nil
}

// loadLuaScript は Lua の自動操作スクリプトを読み込む。スクリプトの log は scriptLogs に残し、照合に使う画像（match）は
// フォルダ dir から読む。
func (a *App) loadLuaScript(name, dir string, data []byte) (autoplay, error) {
	if a.opts.LoadScriptProgram == nil {
		return autoplay{}, fmt.Errorf("failed to load autoplay script; name: %v: %w", name, errLuaUnsupported)
	}
	env := ScriptEnv{Log: a.addScriptLog, ReadFile: ScriptFolderReader(a.st, dir)}
	program, err := a.opts.LoadScriptProgram(name, data, env)
	if err != nil {
		return autoplay{}, fmt.Errorf("failed to load lua autoplay script; name: %v: %w: %w", name, errScriptFormat, err)
	}
	return autoplay{program: program}, nil
}

// addScriptLog は自動操作スクリプトが記録に残した文を覚える（MCP の screenshot などで見せる）。
func (a *App) addScriptLog(msg string) {
	if len(a.scriptLogs) >= maxScriptLogs {
		a.scriptLogs = slices.Delete(a.scriptLogs, 0, len(a.scriptLogs)-maxScriptLogs+1)
	}
	a.scriptLogs = append(a.scriptLogs, msg)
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
// a.session が nil でないこと（ROM を開いていること）を呼ぶ側で確かめておく。失敗したときはプログラムを閉じる。
func (a *App) playScript(script autoplay, fromPowerOn bool) error {
	if fromPowerOn {
		if err := a.PowerCycle(); err != nil {
			script.close()
			return fmt.Errorf("failed to power cycle: %w", err)
		}
	}
	a.startScript(script)
	// 人が始めた再生とする。AI が始めたときは、呼んだ側（Remote）が始めたあとで true にする
	a.scriptByRemote = false
	a.remoteScriptName = ""
	// 外から押したままのボタンは再生中はゲームに届かず、再生が終わったときに残っていると思わぬ入力になるので離す
	a.remote.release()
	a.menu.close()
	return nil
}

// startScript は読み込んだ自動操作スクリプトを、次の Step から再生する。前の再生の終わった理由と記録は消す
// （再生を始められなかったときは、続いている前の再生の記録を残すため、読み込むときではなくここで消す）。
func (a *App) startScript(script autoplay) {
	a.reportedEnd = nil
	a.scriptLogs = nil
	if script.program != nil {
		a.session.PlayProgram(script.program)
		// 読み込んだだけで終わった（最初の Next で誤りが出た）ときも、終わった理由を知らせる
		a.reportScriptEnd()
		return
	}
	a.session.PlayScript(script.text)
}

// reportScriptEnd は、自動操作スクリプトが止まった（stop・誤り）ときに、その理由を知らせる（tell。ゲームの画面とメニューの下）。
// 最後まで再生したときと、人や AI が止めたときは出さない。1 度の再生で 1 回だけ出す。
func (a *App) reportScriptEnd() {
	end := a.session.ScriptEnd()
	if end == nil || end == a.reportedEnd {
		return
	}
	a.reportedEnd = end
	switch end.Kind {
	case ScriptStopped:
		msg := "自動操作スクリプトが止めました: " + end.Reason
		if end.Where != "" {
			msg += "（" + end.Where + "）"
		}
		a.tell(msg)
	case ScriptFailed:
		a.tell("自動操作スクリプトの誤りで止まりました: " + end.Err.Error())
		a.addErr(fmt.Errorf("failed to play autoplay script: %w", end.Err))
	case ScriptFinished, ScriptCanceled:
		// 最後まで動いたときと、人や AI が止めたときは、見れば分かるので知らせない
	}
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

// StepRemoteButtons は、最後の Step で AI（MCP）が入れたボタンを返す（画面に出すため）。外から押していたボタンと、
// AI が始めた自動操作スクリプトが入れたボタンを合わせる。RemoteButtons と違い、その Step のあとで離したボタンも含む
// （1 フレームだけの押下も画面に出せるように、Step のたびに呼ぶ）。
func (a *App) StepRemoteButtons() machine.Buttons {
	bs := a.steppedRemote
	if a.PlayingRemoteScript() {
		bs |= a.session.ScriptButtons()
	}
	return bs
}

// RemoteScriptStatus は、AI（MCP）が始めた自動操作スクリプトの再生の様子（AI の帯に出すため）。
type RemoteScriptStatus struct {
	Name    string        // スクリプトのファイル名。AI が文字列で渡したスクリプトなら空
	Elapsed time.Duration // 再生を始めてから進めたゲームの時間
	Total   time.Duration // スクリプト全体の長さ。長さの決まっていないもの（Lua）なら 0
}

// RemoteScript は、AI（MCP）が始めた自動操作スクリプトを再生していれば、その様子と true を返す。再生していなければ false。
// 時間は、使ったフレームの数をハードの FPS で割って求める。
func (a *App) RemoteScript() (RemoteScriptStatus, bool) {
	if !a.PlayingRemoteScript() {
		return RemoteScriptStatus{}, false
	}
	_, frame, total := a.session.ScriptProgress()
	fps := a.session.Machine().Info().FPS
	return RemoteScriptStatus{Name: a.remoteScriptName, Elapsed: framesToDuration(frame, fps), Total: framesToDuration(total, fps)}, true
}

// framesToDuration は n フレームのゲームの時間を返す（durationToFrames の逆）。fps が 0 以下なら 0。
func framesToDuration(n int, fps float64) time.Duration {
	if fps <= 0 {
		return 0
	}
	return time.Duration(float64(n) / fps * float64(time.Second))
}

// scripts は開いている ROM のフォルダの自動操作スクリプト（.txt・.lua）のファイル名を、名前の順に返す。
func (a *App) scripts() ([]string, error) {
	entries, err := a.st.ReadDir(filepath.Dir(a.romPath))
	if err != nil {
		return nil, fmt.Errorf("failed to list autoplay scripts: %w", err)
	}
	var names []string
	for _, e := range entries {
		if ext := filepath.Ext(e.Name); !e.IsDir && (strings.EqualFold(ext, scriptExt) || strings.EqualFold(ext, luaScriptExt)) {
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
			p.add("ROM と同じフォルダに .txt・.lua がありません", nil)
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
	case errors.Is(err, errLuaUnsupported):
		return "Lua のスクリプトは再生できません"
	default:
		return fileErrorReason(err)
	}
}
