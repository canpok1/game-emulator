package emulator

import (
	"bytes"
	"errors"
	"image"
	"strconv"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// itemTexts は v の項目を、設定の値があれば「文言: 値」にして返す。
func itemTexts(v MenuView) []string {
	var texts []string
	for i, s := range v.Items {
		if v.Values[i] != "" {
			s += ": " + v.Values[i]
		}
		texts = append(texts, s)
	}
	return texts
}

// errFakeState は fakeMachine の状態が壊れているときのエラー。
var errFakeState = errors.New("broken fake state")

// fakeMachine はテスト用のハード。RunFrame の回数と最後の入力を覚え、状態は回数を JSON の数にしたもの。
type fakeMachine struct {
	system   machine.System // 空なら nes
	frames   int
	lastIn   machine.Input
	pads     []machine.Buttons // RunFrame ごとの 1P のボタン
	saveErr  error
	loadData []byte          // 最後に LoadState に渡されたもの
	visible  image.Rectangle // Info で返すウィンドウに出す範囲
	drawn    []int           // 画面を描いた（SkipFrame でない）のが何フレーム目か
	numbered bool            // 画面の最初の画素を、何フレーム目かにするか
}

func (f *fakeMachine) RunFrame(in machine.Input) machine.Output {
	f.frames++
	f.lastIn = in
	f.pads = append(f.pads, in.Pads[0])
	if in.SkipFrame {
		return machine.Output{}
	}
	f.drawn = append(f.drawn, f.frames)
	// 画素ごとに違う値にして、どこを切り出したか分かるようにする
	frame := image.NewRGBA(image.Rect(0, 0, 2, 2))
	for i := range frame.Pix {
		frame.Pix[i] = byte(i)
	}
	if f.numbered {
		frame.Pix[0] = byte(f.frames)
	}
	return machine.Output{Frame: frame}
}

func (f *fakeMachine) Info() machine.Info {
	system := f.system
	if system == "" {
		system = machine.SystemNES
	}
	return machine.Info{System: system, FPS: 60, Visible: f.visible}
}

func (f *fakeMachine) SaveState() ([]byte, error) {
	if f.saveErr != nil {
		return nil, f.saveErr
	}
	return []byte(strconv.Itoa(f.frames)), nil
}

func (f *fakeMachine) LoadState(data []byte) error {
	f.loadData = bytes.Clone(data)
	frames, err := strconv.Atoi(string(data))
	if err != nil {
		return errFakeState
	}
	f.frames = frames
	return nil
}

// fakeFactory は名前が ext で終わる ROM を自分のものと判定する。newErr があれば New で返す。
type fakeFactory struct {
	system machine.System
	ext    string
	newErr error
}

func (f fakeFactory) System() machine.System { return f.system }

func (f fakeFactory) Extensions() []string { return []string{f.ext} }

func (f fakeFactory) Detect(name string, _ []byte) bool {
	return len(name) >= len(f.ext) && name[len(name)-len(f.ext):] == f.ext
}

func (f fakeFactory) New([]byte, machine.Options) (machine.Machine, error) {
	if f.newErr != nil {
		return nil, f.newErr
	}
	return &fakeMachine{}, nil
}
