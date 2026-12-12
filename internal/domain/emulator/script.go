package emulator

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// errScriptFormat は自動操作スクリプトの書式が正しくないときのエラー。
var errScriptFormat = errors.New("invalid autoplay script")

// scriptButtons は自動操作スクリプトに書けるボタンの名前（大文字小文字は問わない）。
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

// maxScriptStepFrames は自動操作スクリプトの 1 行に書けるフレーム数の上限（60 fps で 1 年より長い）。
// 合計が int からあふれないようにする。
const maxScriptStepFrames = 1 << 31

// Script は自動操作スクリプト。フレームごとに 1P のボタンを決める。
type Script struct {
	steps []scriptStep
	ends  []int // steps[i] の最後のフレームの次（電源投入や読み込みから数えたフレーム番号）
}

// scriptStep は自動操作スクリプトの 1 行。frames フレームのあいだ buttons を押す。
type scriptStep struct {
	frames  int
	buttons machine.Buttons
}

// ParseScript は自動操作スクリプトを読む。書式は nes-go の入力スクリプトに X・Y・L・R を足したもので、
// nes-go のスクリプトはそのまま読める。
//
// 1 行に「フレーム数 ボタン...」を書く。ボタンは A B X Y L R SELECT START UP DOWN LEFT RIGHT（大文字小文字は問わない）。
// 何も押さないときはボタンの代わりに「-」だけを書く（ほかのボタンと並べると誤り）。「#」以降はコメント。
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
		if err != nil || frames < 0 || frames > maxScriptStepFrames {
			return nil, fmt.Errorf("failed to parse script, frames is invalid; line: %v, value: %q: %w", lineNo, fields[0], errScriptFormat)
		}
		step := scriptStep{frames: frames}
		if len(fields) == 1 {
			return nil, fmt.Errorf("failed to parse script, buttons are missing, write - to press nothing; line: %v: %w", lineNo, errScriptFormat)
		}
		names := fields[1:]
		if len(names) == 1 && names[0] == "-" {
			names = nil
		}
		for _, f := range names {
			b, ok := scriptButtons[strings.ToUpper(f)]
			if !ok {
				return nil, fmt.Errorf("failed to parse script, button is unknown; line: %v, value: %q: %w", lineNo, f, errScriptFormat)
			}
			step.buttons = step.buttons.With(b)
		}
		s.ends = append(s.ends, s.TotalFrames()+frames)
		s.steps = append(s.steps, step)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("failed to read script: %w", err)
	}
	return s, nil
}

// TotalFrames はスクリプト全体のフレーム数を返す。
func (s *Script) TotalFrames() int {
	if len(s.ends) == 0 {
		return 0
	}
	return s.ends[len(s.ends)-1]
}

// Lines は操作の行（コメントと空行を除いた行）の数を返す。
func (s *Script) Lines() int {
	return len(s.steps)
}

// ButtonsAt は frame フレーム目（0 から数える）に押すボタンを返す。スクリプトの外なら ok が false。
func (s *Script) ButtonsAt(frame int) (machine.Buttons, bool) {
	if frame < 0 {
		return 0, false
	}
	// frame より後ろで終わる最初の行（0 フレームの行は飛ばされる）
	i := sort.SearchInts(s.ends, frame+1)
	if i == len(s.ends) {
		return 0, false
	}
	return s.steps[i].buttons, true
}
