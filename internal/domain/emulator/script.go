package emulator

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// errScriptFormat は入力スクリプトの書式が正しくないときのエラー。
var errScriptFormat = errors.New("invalid input script")

// scriptButtons は入力スクリプトに書けるボタンの名前（大文字小文字は問わない）。
var scriptButtons = map[string]machine.Button{
	"A":      machine.ButtonA,
	"B":      machine.ButtonB,
	"X":      machine.ButtonX,
	"Y":      machine.ButtonY,
	"L":      machine.ButtonL,
	"R":      machine.ButtonR,
	"SELECT": machine.ButtonSelect,
	"START":  machine.ButtonStart,
	"UP":     machine.ButtonUp,
	"DOWN":   machine.ButtonDown,
	"LEFT":   machine.ButtonLeft,
	"RIGHT":  machine.ButtonRight,
}

// Script は入力スクリプト。フレームごとに 1P のボタンを決める。
type Script struct {
	steps []scriptStep
}

// scriptStep は入力スクリプトの 1 行。frames フレームのあいだ buttons を押す。
type scriptStep struct {
	frames  int
	buttons machine.Buttons
}

// ParseScript は入力スクリプトを読む。書式は nes-go の入力スクリプトに X・Y・L・R を足したもので、
// nes-go のスクリプトはそのまま読める。
//
// 1 行に「フレーム数 ボタン...」を書く。ボタンは A B X Y L R SELECT START UP DOWN LEFT RIGHT（大文字小文字は問わない）。
// 何も押さないときはボタンの代わりに「-」を書く。「#」以降はコメント。
//
//	120 -          # 120 フレーム何もしない
//	2   START      # 2 フレーム START を押す
//	60  RIGHT B    # 60 フレーム右と B を押す
func ParseScript(r io.Reader) (*Script, error) {
	s := &Script{}
	sc := bufio.NewScanner(r)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line, _, _ := strings.Cut(sc.Text(), "#")
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}

		frames, err := strconv.Atoi(fields[0])
		if err != nil || frames < 0 {
			return nil, fmt.Errorf("failed to parse script, frames is invalid; line: %v, value: %q: %w", lineNo, fields[0], errScriptFormat)
		}
		step := scriptStep{frames: frames}
		for _, f := range fields[1:] {
			if f == "-" {
				continue
			}
			b, ok := scriptButtons[strings.ToUpper(f)]
			if !ok {
				return nil, fmt.Errorf("failed to parse script, button is unknown; line: %v, value: %q: %w", lineNo, f, errScriptFormat)
			}
			step.buttons = step.buttons.With(b)
		}
		s.steps = append(s.steps, step)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("failed to read script: %w", err)
	}
	return s, nil
}

// TotalFrames はスクリプト全体のフレーム数を返す。
func (s *Script) TotalFrames() int {
	total := 0
	for _, step := range s.steps {
		total += step.frames
	}
	return total
}

// ButtonsAt は frame フレーム目（0 から数える）に押すボタンを返す。スクリプトの外なら ok が false。
func (s *Script) ButtonsAt(frame int) (machine.Buttons, bool) {
	if frame < 0 {
		return 0, false
	}
	for _, step := range s.steps {
		if frame < step.frames {
			return step.buttons, true
		}
		frame -= step.frames
	}
	return 0, false
}
