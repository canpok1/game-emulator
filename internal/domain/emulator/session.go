package emulator

import (
	"fmt"
	"image"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// Session は 1 台のハードを回す。headless は全速で Step を呼び、ウィンドウ版は ebiten の Update ごとに、Pacer が決めた回数（等速なら 0〜2 回）呼ぶ。
// ステートの保存・読み込みや自動操作スクリプトの再生は、Step の合間に呼ぶ（同じ goroutine で順に起きる）。
type Session struct {
	m   machine.Machine
	rom []byte

	frames int // 電源投入（またはステートの読み込み）から Step を呼んだ回数

	// poweredOn は電源を入れてから Step もステートの読み込みもしていないか。
	// このとき自動操作スクリプトの再生を 1 Step 遅らせる（PlayScript）
	poweredOn bool

	script      *Script // 再生中の自動操作スクリプト。nil なら再生していない
	scriptFrame int     // 次の Step で使うスクリプトのフレーム番号
	scriptDelay int     // スクリプトを使い始めるまでに手の入力で進める Step の数
	// scriptButtons は、最後の Step でスクリプトが入れたボタン。スクリプトの入力を使わなかった Step のあとと、
	// 再生を始めた・止めたときは 0。最後のフレームで再生を終えたあとは残るが、Playing が false なので使わない
	scriptButtons machine.Buttons

	// program は再生中のプログラムの自動操作スクリプト（Lua）。nil なら再生していない。script と同時には再生しない
	program ScriptProgram
	// programButtons は、program が次の Step で入れるボタン（最後の Step のあとに Next で聞いておく）
	programButtons machine.Buttons
	// screen は最後に画面を出した Step の画面（Info.Visible の範囲）。電源を入れた直後とステートを読み込んだ直後は nil
	screen image.Image
	// waiting は、最後の Step が通信の相手を待って、フレームの途中で返ったか（machine.Output.Waiting）。次の Step はそのフレームの続きを進める
	waiting bool
	// waitingScript・waitingProgram・waitingUsed は、いま進めているフレームにスクリプトが入れたボタン（nil なら手の入力を使う）と、
	// それがプログラム（Lua）のものか、このフレームの画面を Session が使うか（nextFrameUsed）。途中で返っても、続きを同じ条件で進めるために覚える
	waitingScript  *machine.Buttons
	waitingProgram bool
	waitingUsed    bool
	// scriptEnd は最後に終わった自動操作スクリプトの終わった理由。再生中か、まだ何も再生していなければ nil
	scriptEnd *ScriptEnd
}

// NewSession は電源を入れた直後の m を回す Session を作る。rom はステートのファイルの印に使う ROM ファイルの中身。
func NewSession(m machine.Machine, rom []byte) *Session {
	return &Session{m: m, rom: rom, poweredOn: true}
}

// Step は 1 フレーム進める。通信ケーブルを差していて相手を待ったときは、フレームの途中で返る（Output.Waiting）。そのときはもう一度呼ぶと続きを進める。
// 続きには、スクリプトのボタンは途中までと同じものを、手の入力はそのとき渡された hand を入れる。
// 自動操作スクリプトを再生中ならスクリプトの入力を、そうでなければ hand を 1P に入れる。
// スクリプトを最後まで使うと再生を終え、次の Step からは hand に戻る。プログラムの自動操作スクリプトには、
// フレームを出し終えたところで画面を渡して次のフレームのボタンを聞く。
func (s *Session) Step(hand machine.Buttons) machine.Output {
	return s.step(hand, true)
}

// step は Step の中身。needsFrame が false なら、このフレームの画面を呼ぶ側が使わないので、Session も使わなければハードに省かせる（Output.Frame が nil になる）。
func (s *Session) step(hand machine.Buttons, needsFrame bool) machine.Output {
	if !s.waiting {
		s.waitingUsed = s.nextFrameUsed() // スクリプトを進める前に見る
		s.waitingScript, s.waitingProgram = s.takeScriptButtons()
		s.frames++
		s.poweredOn = false
	}
	in := machine.Input{SkipFrame: !needsFrame && !s.waitingUsed}
	in.Pads[0] = hand
	if s.waitingScript != nil {
		in.Pads[0] = *s.waitingScript
	}
	out := s.m.RunFrame(in)
	s.waiting = out.Waiting
	if s.waiting {
		return out
	}
	if out.Frame != nil {
		s.screen = visibleFrame(out.Frame, s.m.Info().Visible)
	}
	if s.script != nil && s.scriptFrame >= s.script.TotalFrames() {
		// 最後のフレームを終えてから、再生を終える（途中で返ったときに、先に終わったことにしない）
		s.script = nil
		s.scriptEnd = &ScriptEnd{Kind: ScriptFinished}
	}
	if s.waitingProgram && s.program != nil {
		// 次のフレームのボタンを、いま出した画面を見て決めておく。終わったなら、この Step のあとは Playing が false になる
		s.nextProgramButtons()
	}
	return out
}

// takeScriptButtons は、これから進めるフレームに再生中の自動操作スクリプトが入れるボタンを取り出し、スクリプトを 1 フレームぶん進める。
// 手の入力を使うなら nil を返す。program は、プログラムの自動操作スクリプト（Lua）のボタンか。
func (s *Session) takeScriptButtons() (buttons *machine.Buttons, program bool) {
	s.scriptButtons = 0
	switch {
	case s.scriptDelay > 0:
		s.scriptDelay--
	case s.script != nil:
		if b, ok := s.script.ButtonsAt(s.scriptFrame); ok {
			buttons = &b
			s.scriptButtons = b
		}
		s.scriptFrame++
	case s.program != nil:
		b := s.programButtons
		buttons = &b
		s.scriptButtons = b
		s.scriptFrame++
		program = true
	}
	return buttons, program
}

// nextFrameUsed は、次の Step の画面を Session かその利用者が使うか。プログラムの自動操作スクリプトは毎フレームの画面を見る。
// テキストの自動操作スクリプトは、終わったときの画面を AI が見る（Remote.Screenshot）。
func (s *Session) nextFrameUsed() bool {
	return s.program != nil || s.ScriptStepsLeft() == 1
}

// nextProgramButtons は再生中のプログラムに、いまの画面から次のフレームのボタンを聞く。終わっていれば再生をやめる。
func (s *Session) nextProgramButtons() {
	b, end := s.program.Next(s.screen)
	if end != nil {
		s.program.Close()
		s.program = nil
		s.programButtons = 0
		s.scriptEnd = end
		return
	}
	s.programButtons = b
}

// PlayScript は次の Step から自動操作スクリプトを頭から再生する。
//
// スクリプトの k フレーム目（0 から数える）は、k 回あとの Step の入力になる。ただし電源を入れた直後（Step も
// ステートの読み込みもしていないとき）は、k+1 回あとの Step の入力にする。ハードは前のフレームを描き終えたところで
// 入力を読むので、電源投入の最初のフレームでは入力を読まない（NES。nes-go も電源投入の最初のフレームを描いたあとに
// スクリプトの 0 フレーム目を読む）。こうすると nes-go の入力スクリプト（同じ書式）は、電源投入からでもステートの読み込み直後からでも
// nes-go と同じに効く。
func (s *Session) PlayScript(script *Script) {
	s.stopPlaying()
	s.scriptEnd = nil
	s.script = script
	s.scriptButtons = 0
	s.scriptFrame = 0
	s.scriptDelay = 0
	if s.poweredOn {
		s.scriptDelay = 1
	}
	if script.TotalFrames() == 0 {
		s.script = nil
		s.scriptEnd = &ScriptEnd{Kind: ScriptFinished}
	}
}

// PlayProgram は次の Step からプログラムの自動操作スクリプト（Lua）を頭から再生する。いつの Step から入力に使うかは PlayScript と同じ
// （電源を入れた直後なら 2 回あとの Step から）。最初のフレームのボタンは、いまの画面（電源を入れた直後とステートを読み込んだ直後は無い）を見てここで決める。
// 再生中は ScriptProgress の frame が、プログラムのボタンを使った Step の数になる。
// 再生が終わるか止めると program を Close する。
func (s *Session) PlayProgram(program ScriptProgram) {
	s.stopPlaying()
	s.scriptEnd = nil
	s.program = program
	s.scriptButtons = 0
	s.scriptFrame = 0
	s.scriptDelay = 0
	if s.poweredOn {
		s.scriptDelay = 1
	}
	s.nextProgramButtons()
}

// StopScript は自動操作スクリプトの再生をやめる。次の Step からは hand を使う。再生中だったなら、終わった理由は ScriptCanceled になる。
func (s *Session) StopScript() {
	s.stopPlaying()
}

// stopPlaying は再生中の自動操作スクリプトをやめ、プログラムなら Close する。
func (s *Session) stopPlaying() {
	if s.Playing() {
		s.scriptEnd = &ScriptEnd{Kind: ScriptCanceled}
	}
	if s.program != nil {
		s.program.Close()
	}
	s.script = nil
	s.program = nil
	s.programButtons = 0
	s.scriptButtons = 0
	s.scriptDelay = 0
	s.waitingProgram = false // 途中のフレームを終えても、次に再生するプログラムのボタンを余分に聞かない
}

// ScriptButtons は、最後の Step で自動操作スクリプトが入れたボタンを返す（画面に出すため）。スクリプトを使わなかったなら 0。
func (s *Session) ScriptButtons() machine.Buttons {
	return s.scriptButtons
}

// Playing は自動操作スクリプトを再生中かを返す。
func (s *Session) Playing() bool {
	return s.script != nil || s.program != nil
}

// ScriptEnd は、最後に終わった自動操作スクリプトの終わった理由を返す。再生中か、まだ何も再生していなければ nil。
func (s *Session) ScriptEnd() *ScriptEnd {
	return s.scriptEnd
}

// ScriptProgress は自動操作スクリプトを再生中か、再生中なら何フレーム目まで使ったかと、全体のフレーム数を返す。
// プログラムの自動操作スクリプトは全体の長さが分からないので、total は 0。
func (s *Session) ScriptProgress() (playing bool, frame, total int) {
	switch {
	case s.script != nil:
		return true, s.scriptFrame, s.script.TotalFrames()
	case s.program != nil:
		return true, s.scriptFrame, 0
	default:
		return false, 0, 0
	}
}

// ScriptStepsLeft は、再生中の自動操作スクリプトを最後のフレームまで使い切るのに要る Step の回数を返す。
// 電源を入れた直後に PlayScript したときは、最初の Step では入力を読まない（PlayScript）ので、スクリプトの長さ + 1 になる。
// ステートの読み込み直後ならスクリプトの長さ。Step したぶんだけ減り、再生中でない（使い切った・中身が無い）なら 0。
// プログラムの自動操作スクリプトは長さが分からないので 0。
func (s *Session) ScriptStepsLeft() int {
	if s.script == nil {
		return 0
	}
	return s.scriptDelay + s.script.TotalFrames() - s.scriptFrame
}

// Frames は電源投入（またはステートの読み込み）から Step を呼んだ回数を返す。
func (s *Session) Frames() int {
	return s.frames
}

// Machine は回しているハードを返す。任意の機能（machine.MemoryReader など）を型アサーションで使うため。
func (s *Session) Machine() machine.Machine {
	return s.m
}

// SaveState はいまの状態をステートのファイルの中身にする。
func (s *Session) SaveState() ([]byte, error) {
	data, err := SaveState(s.m, s.rom)
	if err != nil {
		return nil, fmt.Errorf("failed to save session state: %w", err)
	}
	return data, nil
}

// LoadState はステートのファイルの中身から状態を戻す。成功したら Step の回数を 0 から数え直す。
// 再生中の自動操作スクリプトは止めない（読み込んでから PlayScript してもよい）。
func (s *Session) LoadState(data []byte) error {
	if err := LoadState(s.m, s.rom, data); err != nil {
		return fmt.Errorf("failed to load session state: %w", err)
	}
	s.frames = 0
	s.poweredOn = false
	s.waiting = false // 途中のフレームは、読み込んだ状態には無い
	// 読み込んだ状態の画面はまだ描いていない。前の画面を残すと、画面を見る自動操作スクリプトの結果が読み込む前の様子で変わる
	s.screen = nil
	return nil
}
