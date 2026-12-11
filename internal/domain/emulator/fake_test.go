package emulator

import (
	"errors"
	"image"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// errFakeState は fakeMachine の状態が壊れているときのエラー。
var errFakeState = errors.New("broken fake state")

// fakeMachine はテスト用のハード。RunFrame の回数と最後の入力を覚え、状態は回数を JSON の数にしたもの。
type fakeMachine struct {
	frames  int
	lastIn  machine.Input
	saveErr error
}

func (f *fakeMachine) RunFrame(in machine.Input) machine.Output {
	f.frames++
	f.lastIn = in
	return machine.Output{Frame: image.NewRGBA(image.Rect(0, 0, 2, 2))}
}

func (f *fakeMachine) Info() machine.Info { return machine.Info{System: "fake", FPS: 60} }

func (f *fakeMachine) SaveState() ([]byte, error) {
	if f.saveErr != nil {
		return nil, f.saveErr
	}
	return []byte{byte('0' + f.frames)}, nil
}

func (f *fakeMachine) LoadState(data []byte) error {
	if len(data) != 1 || data[0] < '0' || data[0] > '9' {
		return errFakeState
	}
	f.frames = int(data[0] - '0')
	return nil
}

// fakeFactory は名前が ext で終わる ROM を自分のものと判定する。newErr があれば New で返す。
type fakeFactory struct {
	system machine.System
	ext    string
	newErr error
}

func (f fakeFactory) System() machine.System { return f.system }

func (f fakeFactory) Detect(name string, _ []byte) bool {
	return len(name) >= len(f.ext) && name[len(name)-len(f.ext):] == f.ext
}

func (f fakeFactory) New([]byte, machine.Options) (machine.Machine, error) {
	if f.newErr != nil {
		return nil, f.newErr
	}
	return &fakeMachine{}, nil
}
