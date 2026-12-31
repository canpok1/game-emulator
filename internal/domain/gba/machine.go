// Package gba は GBA（ゲームボーイアドバンス）のハード。
//
// CPU（cpu*.go）は、次に何かが起きる時刻（clock.next）までまとめて命令を実行する。画面・タイマー・DMA は
// bus がその時刻ごとに進める（processEvents・runDMA）。サイクルごとに全部品を進めないのは、CPU が速く、毎サイクル
// 進めると遅くなりすぎるため。
package gba

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// 仕様: docs/spec/gba/README.md

const (
	// clockHz は CPU のクロックの周波数
	clockHz = 1 << 24
	// fps は 1 秒あたりのフレーム数（約 59.73）
	fps = float64(clockHz) / cyclesPerFrame
)

// errStateUnsupported は、ステートを使おうとしたときのエラー。
var errStateUnsupported = errors.New("GBA state is not supported yet")

// Factory は GBA を作る。machine.Factory を満たす。
type Factory struct{}

var (
	_ machine.Factory      = Factory{}
	_ machine.Machine      = (*gba)(nil)
	_ machine.MemoryReader = (*gba)(nil)
)

// System は GBA を返す。
func (Factory) System() machine.System {
	return machine.SystemGBA
}

// Extensions は GBA の ROM の拡張子を返す。
func (Factory) Extensions() []string {
	return []string{".gba"}
}

// Detect は、拡張子が GBA のもので、ヘッダがあるだけの長さがあれば GBA の ROM と判定する。
func (f Factory) Detect(name string, rom []byte) bool {
	return slices.Contains(f.Extensions(), strings.ToLower(filepath.Ext(name))) && len(rom) >= headerSize
}

// New は ROM の中身から電源を入れた直後の GBA を作る。BIOS の起動の画面は出さず、カートリッジから始める。
func (Factory) New(rom []byte, opts machine.Options) (machine.Machine, error) {
	cart, err := newCartridge(rom)
	if err != nil {
		return nil, fmt.Errorf("failed to create GBA: %w", err)
	}
	return newGBA(cart, opts.SampleRate), nil
}

// gba は電源が入った GBA。
type gba struct {
	bus *bus

	// sampleRate は音のサンプルレート。0 以下なら音を返さない
	sampleRate int
	// audioRest は、前のフレームまでに返しきれなかった音の端数（1 / clockHz サンプル単位）
	audioRest int64
	audio     []machine.StereoSample
}

func newGBA(cart *cartridge, sampleRate int) *gba {
	b := newBus(cart)
	b.setButtons(0)
	b.boot()
	return &gba{bus: b, sampleRate: sampleRate}
}

// RunFrame は machine.Machine を満たす。VBlank に入るまで進める。
func (g *gba) RunFrame(in machine.Input) machine.Output {
	b := g.bus
	b.ppu.skip = in.SkipFrame
	b.ppu.frameDone = false
	b.setButtons(in.Pads[0])
	for !b.ppu.frameDone && !b.stopped {
		switch {
		case b.dma.active != 0:
			b.runDMA()
		case b.cpu.halted:
			b.clk.now = max(b.clk.now, b.clk.next)
		default:
			b.cpu.run()
		}
		b.processEvents()
	}
	out := machine.Output{Audio: g.silence()}
	if !in.SkipFrame {
		out.Frame = b.ppu.frame
	}
	return out
}

// silence は 1 フレームぶんの無音を返す。音はまだ作っていないが、ウィンドウ版は音のサンプルの数で速さを合わせるので、数だけはそろえる。
// 返すスライスは次のフレームでも使い回す。
func (g *gba) silence() []machine.StereoSample {
	if g.sampleRate <= 0 {
		return nil
	}
	total := g.audioRest + int64(g.sampleRate)*cyclesPerFrame
	g.audioRest = total % clockHz
	n := int(total / clockHz)
	if cap(g.audio) < n {
		g.audio = make([]machine.StereoSample, n)
	}
	return g.audio[:n]
}

// processEvents は、時刻が来た画面とタイマーの処理をして、次に何かが起きる時刻を決める。
func (b *bus) processEvents() {
	for {
		b.clk.next = min(b.ppu.nextAt, b.timers.next())
		if b.clk.next > b.clk.now {
			return
		}
		if b.ppu.nextAt <= b.clk.now {
			b.stepPPU()
		}
		b.overflowTimers()
	}
}

// Info は machine.Machine を満たす。
func (*gba) Info() machine.Info {
	return machine.Info{System: machine.SystemGBA, FPS: fps}
}

// SaveState は machine.Machine を満たす。まだ使えない。
func (*gba) SaveState() ([]byte, error) {
	return nil, errStateUnsupported
}

// LoadState は machine.Machine を満たす。まだ使えない。
func (*gba) LoadState([]byte) error {
	return errStateUnsupported
}

// ReadMemory は machine.MemoryReader を満たす。
func (g *gba) ReadMemory(addr uint32) byte {
	return byte(g.bus.read8(addr))
}
