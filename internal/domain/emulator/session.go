package emulator

import (
	"fmt"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// Session は 1 台のハードを回す。headless は全速で Step を呼び、ウィンドウ版は ebiten の Update ごとに、Pacer が決めた回数（0〜2 回）呼ぶ。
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
}

// NewSession は電源を入れた直後の m を回す Session を作る。rom はステートのファイルの印に使う ROM ファイルの中身。
func NewSession(m machine.Machine, rom []byte) *Session {
	return &Session{m: m, rom: rom, poweredOn: true}
}

// Step は 1 フレーム進める。自動操作スクリプトを再生中ならスクリプトの入力を、そうでなければ hand を 1P に入れる。
// スクリプトを最後まで使うと再生を終え、次の Step からは hand に戻る。
func (s *Session) Step(hand machine.Buttons) machine.Output {
	in := machine.Input{}
	in.Pads[0] = hand
	s.scriptButtons = 0
	if s.scriptDelay > 0 {
		s.scriptDelay--
	} else if s.script != nil {
		if b, ok := s.script.ButtonsAt(s.scriptFrame); ok {
			in.Pads[0] = b
			s.scriptButtons = b
		}
		s.scriptFrame++
		if s.scriptFrame >= s.script.TotalFrames() {
			s.script = nil
		}
	}
	s.frames++
	s.poweredOn = false
	return s.m.RunFrame(in)
}

// PlayScript は次の Step から自動操作スクリプトを頭から再生する。
//
// スクリプトの k フレーム目（0 から数える）は、k 回あとの Step の入力になる。ただし電源を入れた直後（Step も
// ステートの読み込みもしていないとき）は、k+1 回あとの Step の入力にする。ハードは前のフレームを描き終えたところで
// 入力を読むので、電源投入の最初のフレームでは入力を読まない（NES。nes-go も電源投入の最初のフレームを描いたあとに
// スクリプトの 0 フレーム目を読む）。こうすると nes-go の入力スクリプト（同じ書式）は、電源投入からでもステートの読み込み直後からでも
// nes-go と同じに効く。
func (s *Session) PlayScript(script *Script) {
	s.script = script
	s.scriptButtons = 0
	s.scriptFrame = 0
	s.scriptDelay = 0
	if s.poweredOn {
		s.scriptDelay = 1
	}
	if script.TotalFrames() == 0 {
		s.script = nil
	}
}

// StopScript は自動操作スクリプトの再生をやめる。次の Step からは hand を使う。
func (s *Session) StopScript() {
	s.script = nil
	s.scriptButtons = 0
	s.scriptDelay = 0
}

// ScriptButtons は、最後の Step で自動操作スクリプトが入れたボタンを返す（画面に出すため）。スクリプトを使わなかったなら 0。
func (s *Session) ScriptButtons() machine.Buttons {
	return s.scriptButtons
}

// Playing は自動操作スクリプトを再生中かを返す。
func (s *Session) Playing() bool {
	return s.script != nil
}

// ScriptProgress は自動操作スクリプトを再生中か、再生中なら何フレーム目まで使ったかと、全体のフレーム数を返す。
func (s *Session) ScriptProgress() (playing bool, frame, total int) {
	if s.script == nil {
		return false, 0, 0
	}
	return true, s.scriptFrame, s.script.TotalFrames()
}

// ScriptStepsLeft は、再生中の自動操作スクリプトを最後のフレームまで使い切るのに要る Step の回数を返す。
// 電源を入れた直後に PlayScript したときは、最初の Step では入力を読まない（PlayScript）ので、スクリプトの長さ + 1 になる。
// ステートの読み込み直後ならスクリプトの長さ。Step したぶんだけ減り、再生中でない（使い切った・中身が無い）なら 0。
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
	return nil
}
