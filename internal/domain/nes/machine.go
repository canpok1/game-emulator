package nes

import (
	"errors"
	"fmt"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

const (
	// fps は NTSC の 1 秒あたりのフレーム数（CPU 1,789,773 Hz ÷ 29,780.5 サイクル）。
	fps = 60.0988
	// powerOnPPUDelayCycles は電源投入直後に PPU を止めておく CPU サイクル数（nes-go と同じ）。
	powerOnPPUDelayCycles = 7
)

// errStateNotSupported はステートの保存・読み込みにまだ対応していないときのエラー。
var errStateNotSupported = errors.New("save state is not supported yet")

// Factory は NES を作る。machine.Factory を満たす。
type Factory struct{}

var (
	_ machine.Factory      = Factory{}
	_ machine.Machine      = (*nes)(nil)
	_ machine.MemoryReader = (*nes)(nil)
)

// System は NES を返す。
func (Factory) System() machine.System {
	return machine.SystemNES
}

// Detect は ROM が iNES 形式かを中身で判定する。ファイル名は見ない。
func (Factory) Detect(_ string, rom []byte) bool {
	return isINES(rom)
}

// New は ROM の中身から電源を入れた直後の NES を作る。
func (Factory) New(rom []byte, opts machine.Options) (machine.Machine, error) {
	cart, err := newCartridge(rom)
	if err != nil {
		return nil, fmt.Errorf("failed to create NES: %w", err)
	}
	return newNES(cart, opts.SampleRate), nil
}

// nes は電源が入った NES。CPU・PPU・APU をバスでつなぎ、CPU 1 命令ずつ進める。
type nes struct {
	bus *bus
	cpu *cpu
	ppu *ppu
	apu *apu

	ppuDelayCycles  int // PPU を止めておく残りの CPU サイクル数
	cpuBeforeCycles int // 前の命令のサイクル数。PPU・APU はこのぶんだけ進めてから次の命令を実行する
	cycles          int // 電源投入から実行した命令のサイクル数の合計（実行ログ用）

	// frameEnded は画面を描き終えたところで RunFrame から返したか。次の RunFrame は続き（入力・APU・CPU）から始める
	frameEnded bool

	audio []machine.StereoSample
}

// newNES は cart を差して電源を入れた NES を作る。sampleRate が 0 なら音のサンプルを作らない。
func newNES(cart *cartridge, sampleRate int) *nes {
	b := newBus(cart)
	n := &nes{bus: b, ppuDelayCycles: powerOnPPUDelayCycles}
	// 部品を作った順にバスへつなぐ。PPU・APU は作るときにバス経由で CPU へ割り込みを送ることがある
	n.cpu = newCPU(b)
	b.cpu = n.cpu
	n.ppu = newPPU(b)
	b.ppu = n.ppu
	n.apu = newAPU(b, sampleRate)
	b.apu = n.apu
	return n
}

// RunFrame は画面を 1 枚描き終えるまで進める。
//
// 入力は、前のフレームを描き終えた直後（この RunFrame の頭）にコントローラへ入れる。
// 電源を入れて最初の RunFrame は、前のフレームが無いので入力を使わない（nes-go と同じ）。
func (n *nes) RunFrame(in machine.Input) machine.Output {
	for !n.step(in) {
	}
	return machine.Output{Frame: n.ppu.frame, Audio: n.takeAudio()}
}

// step は CPU を 1 命令ぶん進める。その前に、前の命令のサイクル数だけ PPU・APU を進める。
// PPU が画面を描き終えたら、APU・CPU を進めずに true を返す（続きは次の step から）。
func (n *nes) step(in machine.Input) bool {
	switch {
	case n.frameEnded:
		n.frameEnded = false
		n.bus.pads[0].load(in.Pads[0])
		n.bus.pads[1].load(in.Pads[1])
	case n.ppuDelayCycles <= 0:
		if n.ppu.run(n.cpuBeforeCycles * 3) {
			n.frameEnded = true
			return true
		}
	default:
		n.ppuDelayCycles -= n.cpuBeforeCycles
	}

	// APU は CPU のクロックで進む。PPU と同じく、前の命令のサイクル数だけ進める
	n.apu.run(n.cpuBeforeCycles)
	n.cycles += n.cpuBeforeCycles
	if t := n.cpu.trace; t != nil {
		// 命令を実行する前の PPU の位置と、それまでのサイクル数を実行ログに残す（nes-go の Recorder と同じ）
		t.dot = n.ppu.dot
		t.scanline = n.ppu.scanline
		t.cycle = n.cycles
	}
	n.cpuBeforeCycles = n.cpu.step()
	return false
}

// takeAudio は APU が作ったサンプルを左右同じ値の StereoSample にする。
func (n *nes) takeAudio() []machine.StereoSample {
	samples := n.apu.takeAudio()
	n.audio = n.audio[:0]
	for _, v := range samples {
		n.audio = append(n.audio, machine.StereoSample{L: v, R: v})
	}
	return n.audio
}

// Info は NES の情報を返す。
func (n *nes) Info() machine.Info {
	return machine.Info{System: machine.SystemNES, FPS: fps}
}

// SaveState はまだ対応していない。
func (n *nes) SaveState() ([]byte, error) {
	return nil, errStateNotSupported
}

// LoadState はまだ対応していない。
func (n *nes) LoadState([]byte) error {
	return errStateNotSupported
}

// ReadMemory は CPU のアドレス addr の値を、読み出しの副作用なしで返す（machine.MemoryReader）。
// PPU のレジスタ（$2000〜$3FFF）は 0、APU・I/O のレジスタは最後に書いた値を返す（bus.peek と同じ）。
// CPU のアドレス空間（$0000〜$FFFF）の外は 0 を返す。
func (n *nes) ReadMemory(addr uint32) byte {
	if addr > 0xFFFF {
		return 0
	}
	return n.bus.peek(uint16(addr))
}
