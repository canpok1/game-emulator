package nes

import (
	"fmt"
	"image"
	"io"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

const (
	// fps は NTSC の 1 秒あたりのフレーム数（CPU 1,789,773 Hz ÷ 29,780.5 サイクル）。
	fps = 60.0988
	// powerOnPPUDelayCycles は電源投入直後に PPU を止めておく CPU サイクル数（nes-go と同じ）。
	powerOnPPUDelayCycles = 7
)

// Factory は NES を作る。machine.Factory を満たす。
type Factory struct{}

var (
	_ machine.Factory      = Factory{}
	_ machine.Machine      = (*nes)(nil)
	_ machine.MemoryReader = (*nes)(nil)
	_ machine.Battery      = (*nes)(nil)
	_ machine.Tracer       = (*nes)(nil)
)

// System は NES を返す。
func (Factory) System() machine.System {
	return machine.SystemNES
}

// Extensions は NES の ROM の拡張子を返す。
func (Factory) Extensions() []string {
	return []string{".nes"}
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
// PPU・APU は、CPU がバスを読み書きするたびに 1 サイクルぶん進む（tick）。
type nes struct {
	bus *bus
	cpu *cpu
	ppu *ppu
	apu *apu

	ppuDelayCycles int  // PPU を止めておく残りの CPU サイクル数
	ppuSkipEnd     bool // このサイクルは PPU を止めているので、読み書きのあとも進めない
	cycles         int  // 電源投入から進めた CPU のサイクル数の合計（実行ログ用）

	frameReady bool // PPU が画面を描き終えた。いまの命令を終えたら RunFrame から返す

	// frameEnded は画面を描き終えたところで RunFrame から返したか。次の RunFrame は続き（入力・APU・CPU）から始める
	frameEnded bool

	idleLoop idleLoop // 待ちループの検出（idle_loop.go）

	audio []machine.StereoSample

	traceOut io.Writer // 実行ログの書き出し先（trace.go）。nil なら取らない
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
	b.clock = n.tick
	b.clockEnd = n.tickEnd
	b.clockSkipped = n.tickSkipped
	b.haltedCycleEnd = n.cpu.sampleNMI
	return n
}

// RunFrame は画面を 1 枚描き終えるまで進める。
//
// 入力は、前のフレームを描き終えた直後（この RunFrame の頭）にコントローラへ入れる。
// 電源を入れて最初の RunFrame は、前のフレームが無いので入力を使わない（nes-go と同じ）。
//
// in.SkipFrame が true なら、画面の色をなるべく決めずに進め、Frame を nil にする（ppu_hidden.go）。
func (n *nes) RunFrame(in machine.Input) machine.Output {
	n.ppu.hidden = in.SkipFrame
	for !n.step(in) {
	}
	n.bus.applySkippedCycles()
	out := machine.Output{Frame: n.ppu.frame, Audio: n.takeAudio()}
	if in.SkipFrame {
		out.Frame = nil
	}
	return out
}

// step は CPU を 1 命令ぶん進める。PPU・APU は命令の中で読み書きのたびに進む（tick）。
// 命令の途中で PPU が画面を描き終えたら、その命令を終えて true を返す（続きは次の step から）。
func (n *nes) step(in machine.Input) bool {
	if n.frameEnded {
		n.frameEnded = false
		n.bus.pads[0].load(in.Pads[0])
		n.bus.pads[1].load(in.Pads[1])
	}

	if t := n.cpu.trace; t != nil {
		// 命令を実行する前の PPU の位置と、それまでのサイクル数を実行ログに残す（nestest.log と同じ）
		n.bus.applySkippedCycles()
		n.ppu.catchUp() // 先送りした分を計算しないと、前の位置が残る
		t.dot = n.ppu.dot
		t.scanline = n.ppu.scanline
		t.cycle = n.cycles
	}
	from := n.cpu.pc
	n.cpu.step()
	if n.cpu.pc <= from {
		// 後ろへ飛んだ（ループの頭に戻ったかもしれない）
		n.skipIdleLoop(from)
	}
	n.writeTrace()
	return n.takeFrameReady()
}

// ppuDotsBeforeAccess は CPU の 1 サイクル（PPU の 3 ドット）のうち、CPU が読み書きする前に進むドット数。
// 残りのドットは読み書きのあと、サイクルの終わり（割り込みの判定）の前に進む。
const ppuDotsBeforeAccess = 2

// ppuDotsPerCPUCycle は CPU の 1 サイクルで PPU が進むドット数（NTSC）。
const ppuDotsPerCPUCycle = 3

// tick は CPU の 1 サイクルのうち、読み書きの前のぶん PPU と APU を進める。バスが CPU の読み書きのたびに、読み書きの前に呼ぶ。
func (n *nes) tick() {
	if n.ppuDelayCycles > 0 {
		n.ppuDelayCycles--
		n.ppuSkipEnd = true
	} else {
		n.runPPU(ppuDotsBeforeAccess)
	}
	n.apu.advance()
	n.cycles++
}

// tickEnd は CPU の 1 サイクルのうち、読み書きのあとのぶん PPU を進める。バスが読み書きのあとに呼ぶ。
func (n *nes) tickEnd() {
	if n.ppuSkipEnd {
		n.ppuSkipEnd = false
		return
	}
	n.runPPU(ppuDotsPerCPUCycle - ppuDotsBeforeAccess)
	n.bus.quietCycles = 0
	if n.cpu.trace == nil && n.bus.canSkipCycles() {
		// 命令の実行ログは PPU・APU の今の値を残すので、取っているあいだは毎サイクル進める。
		// PPU の残りはドット、APU の残りは CPU サイクルなので、CPU サイクルにそろえる
		n.bus.quietCycles = min(n.ppu.deferrableDots()/ppuDotsPerCPUCycle, n.apu.deferrableCycles())
	}
}

// tickSkipped は、バスが数えるだけにした cycles サイクルぶん、PPU と APU の時間を進める。
// tickEnd が決めた範囲（PPU・APU が CPU に何も知らせないあいだ）なので、どちらも先送りするだけで済む。
func (n *nes) tickSkipped(cycles int) {
	n.ppu.deferDots(cycles * ppuDotsPerCPUCycle)
	n.apu.deferCycles(cycles)
	n.cycles += cycles
}

// runPPU は PPU の時間を dots ドット進め、画面を描き終えたら印を付ける。
func (n *nes) runPPU(dots int) {
	if n.ppu.advance(dots) {
		n.frameReady = true
	}
}

// takeFrameReady は PPU が画面を描き終えていれば、次の step で入力を入れるようにして true を返す。
func (n *nes) takeFrameReady() bool {
	if !n.frameReady {
		return false
	}
	n.frameReady = false
	n.frameEnded = true
	return true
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

// visibleRect はウィンドウに出す（残す）範囲。PPU の出力 256 × 240 から左右 8 ドットずつと上下 8 ラインずつを除いた 240 × 224。
// 左端 8 ドットを PPUMASK で背景色にするゲームがあり、背景が黒い場面では左だけに黒い帯ができて画面が右に寄って見えるため、
// 左右対称に切る。上下は、ゲームがミラーリングやスクロールでできる表示の乱れを置くことがあり、出すとちらついて見えるため切る。
// 上下 8 ラインずつはエミュレータや液晶のテレビがよく出す範囲（中央の 224 ライン）で、左右 8 ドットとともに、
// 調整の悪いテレビで隠れる範囲（左右 8 ドット・上 16・下 11 ライン）より狭い（docs/spec/nes/ppu.md の「画面の端」）。PPU の出力そのものは変えない。
var visibleRect = image.Rect(8, 8, screenWidth-8, screenHeight-8)

// Info は NES の情報を返す。
func (n *nes) Info() machine.Info {
	return machine.Info{System: machine.SystemNES, FPS: fps, Visible: visibleRect}
}

// ReadMemory は CPU のアドレス addr の値を、読み出しの副作用なしで返す（machine.MemoryReader）。
// PPU のレジスタ（$2000〜$3FFF）は 0、APU・I/O のレジスタは最後に書いた値を返す（bus.peek と同じ）。
// カートリッジの PRG-RAM（$6000〜$7FFF）は、マッパーが切り離していても中身を返す。
// CPU のアドレス空間（$0000〜$FFFF）の外は 0 を返す。
func (n *nes) ReadMemory(addr uint32) byte {
	if addr > 0xFFFF {
		return 0
	}
	return n.bus.peek(uint16(addr))
}
