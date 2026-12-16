package emulator

import (
	"errors"
	"fmt"
	"image"
	"path/filepath"
	"strings"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// ScriptProgram は、プログラム（Lua）で書いた自動操作スクリプト（ポート。internal/infra/lua が実装する）。
// テキストの自動操作スクリプト（Script）と違い、全体の長さは動かすまで分からない。画面を見てボタンを決められる。
//
// Session が 1 フレームごとに Next を呼ぶ。Next は Session の goroutine からだけ呼ぶ。
type ScriptProgram interface {
	// Next は次のフレームに入れるボタンを返す。screen はいま見えている画面（ハードの Info.Visible の範囲。座標は Bounds の Min から数える）。
	// 電源を入れた直後やステートを読み込んだ直後など、まだ画面が無いときは nil。
	// スクリプトが終わったら end を返し（このときボタンは使わない）、以後は呼ばない。
	Next(screen image.Image) (buttons machine.Buttons, end *ScriptEnd)
	// Close は後片付けをする。終わったあとも、途中で止めるときも呼ぶ。2 回目以降は何もしない。
	Close()
}

// ScriptProgramLoader はプログラムの自動操作スクリプトを読み込む（ポート。internal/infra/lua が実装する）。
// name はファイル名（エラーの場所に使う）、src は中身、env はスクリプトの記録の受け取り先と画像の読み方。構文の誤りはここでエラーにする。
type ScriptProgramLoader func(name string, src []byte, env ScriptEnv) (ScriptProgram, error)

// ScriptEnv はプログラムの自動操作スクリプトに渡すもの。
type ScriptEnv struct {
	// Log はスクリプトが記録に残す文（Lua の log）を受け取る。
	Log func(msg string)
	// ReadFile はスクリプトが照合に使う画像（Lua の match）を読む。name はスクリプトのフォルダからの相対パス（区切りは「/」）。
	// nil なら読めない。ScriptFolderReader で作る。
	ReadFile func(name string) ([]byte, error)
}

// errOutsideScriptFolder は、スクリプトがフォルダの外のファイルを読もうとしたときのエラー。
var errOutsideScriptFolder = errors.New("file is outside the script folder")

// ScriptFolderReader は、フォルダ dir の中のファイルだけを st から読む ScriptEnv.ReadFile を作る。
// name はフォルダからの相対パス（区切りは「/」）で、フォルダの外（.. や絶対パス）を指すものは読まずにエラーにする。
func ScriptFolderReader(st Storage, dir string) func(name string) ([]byte, error) {
	return func(name string) ([]byte, error) {
		local, err := filepath.Localize(name)
		if err != nil || !filepath.IsLocal(local) {
			return nil, fmt.Errorf("failed to read file for autoplay script; name: %v: %w", name, errOutsideScriptFolder)
		}
		path := filepath.Join(dir, local)
		b, err := st.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("failed to read file for autoplay script; path: %v: %w", path, err)
		}
		return b, nil
	}
}

// ScriptEndKind は自動操作スクリプトが終わった理由の種類。
type ScriptEndKind int

// 自動操作スクリプトが終わった理由。
const (
	// ScriptFinished は最後まで再生した。
	ScriptFinished ScriptEndKind = iota
	// ScriptStopped はスクリプトが自分で止めた（Lua の stop）。
	ScriptStopped
	// ScriptFailed はスクリプトの誤り（書き間違い・フレームを進めないループなど）で止まった。
	ScriptFailed
	// ScriptCanceled は人か AI が止めた（StopScript）。
	ScriptCanceled
)

// ScriptEnd は自動操作スクリプトが終わった理由。
type ScriptEnd struct {
	Kind ScriptEndKind
	// Reason は ScriptStopped のときの、スクリプトが書いた理由。
	Reason string
	// Where は ScriptStopped のときの、stop を呼んだ場所（「play.lua:12」）。分からなければ空。
	// ScriptFailed の場所は Err の文に入っている
	Where string
	// Err は ScriptFailed のときのエラー。
	Err error
}

// String は終わった理由を 1 行の文にする（ログと画面に出すため）。
func (e ScriptEnd) String() string {
	var b strings.Builder
	switch e.Kind {
	case ScriptFinished:
		b.WriteString("finished")
	case ScriptStopped:
		b.WriteString("stopped: " + e.Reason)
	case ScriptFailed:
		b.WriteString("failed")
		if e.Err != nil {
			b.WriteString(": " + e.Err.Error())
		}
	case ScriptCanceled:
		b.WriteString("canceled")
	}
	if e.Where != "" {
		b.WriteString(" (" + e.Where + ")")
	}
	return b.String()
}

// ButtonByName は自動操作スクリプトに書くボタンの名前（大文字小文字は問わない）からボタンを返す。
// テキストのスクリプトと Lua のスクリプトで同じ名前を使うため。
func ButtonByName(name string) (machine.Button, bool) {
	b, ok := scriptButtons[strings.ToUpper(name)]
	return b, ok
}
