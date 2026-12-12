package gb

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// 仕様: docs/spec/gb/README.md・docs/spec/gb/ppu.md（フレームのタイミング）

const (
	// screenWidth・screenHeight は画面の大きさ（ドット）。
	screenWidth  = 160
	screenHeight = 144
	// clockHz はマスタークロック（PPU の 1 ドット）の周波数。
	clockHz = 4194304
	// dotsPerFrame は 1 フレームのドット数（456 ドット × 154 ライン）。
	dotsPerFrame = 70224
	// dotsPerMCycle は CPU の 1 M サイクルのドット数。
	dotsPerMCycle = 4
	// mCyclesPerFrame は 1 フレームの M サイクル数（17556）。
	mCyclesPerFrame = dotsPerFrame / dotsPerMCycle
	// fps は 1 秒あたりのフレーム数（約 59.73）。
	fps = float64(clockHz) / dotsPerFrame
)

// errStateNotSupported は、GB のステートにまだ対応していないときのエラー。
var errStateNotSupported = errors.New("GB state is not supported yet")

// Factory は GB を作る。machine.Factory を満たす。
type Factory struct{}

var (
	_ machine.Factory      = Factory{}
	_ machine.Machine      = (*gb)(nil)
	_ machine.MemoryReader = (*gb)(nil)
)

// System は GB を返す。
func (Factory) System() machine.System {
	return machine.SystemGB
}

// Extensions は GB の ROM の拡張子を返す。.gbc は白黒でも動くカラー対応のソフトのため（カラー専用は New で断る）。
func (Factory) Extensions() []string {
	return []string{".gb", ".gbc"}
}

// Detect は、拡張子が GB のもので、ヘッダがあるだけの長さがあれば GB の ROM と判定する。
// GB の ROM には iNES のような目印が無いので、拡張子で決める。ヘッダの中身（チェックサム・GBC 専用か・MBC）は New で確かめ、
// 動かせないときは理由のエラーを返す（ROM の一覧に理由を出すため）。実機の起動 ROM が確かめる任天堂のロゴは見ない（データを持たないため）。
func (f Factory) Detect(name string, rom []byte) bool {
	return slices.Contains(f.Extensions(), strings.ToLower(filepath.Ext(name))) && len(rom) >= headerEnd
}

// New は ROM の中身から電源を入れた直後の GB を作る。
func (Factory) New(rom []byte, opts machine.Options) (machine.Machine, error) {
	cart, err := newCartridge(rom, opts.Now)
	if err != nil {
		return nil, fmt.Errorf("failed to create GB: %w", err)
	}
	return newGB(cart, rom[headerChecksum], opts.SampleRate), nil
}

// gb は電源が入った GB。CPU を 1 命令ずつ進める。PPU・APU は部品ごとに足す。
//
// CPU のバスの読み書き（cpuBus）は gb が受け、1 回ごとに 1 M サイクル進める（tick）。
type gb struct {
	bus *bus
	cpu *cpu
	// frameCycles は、いまのフレームで進めた M サイクル数（音のサンプル数と、LCD を切っているときのフレームの区切りに使う）
	frameCycles int

	sampleRate int
	// audioRemainder は、進めた M サイクルぶんのサンプル数を (ドット数 × sampleRate) ÷ clockHz で求めたときの割り算の余り。次のフレームに足して繰り越す
	audioRemainder int
	audio          []machine.StereoSample
}

// newGB は cart を差して電源を入れた GB を作る。checksum はヘッダのチェックサム（$014D の値。電源投入時の F が変わる）。
// sampleRate が 0 以下なら音のサンプルを作らない。
func newGB(cart cartridge, checksum byte, sampleRate int) *gb {
	g := &gb{bus: newBus(cart), sampleRate: sampleRate}
	g.cpu = newCPU(g, checksum)
	return g
}

// read は CPU の読み出し（cpuBus）。1 M サイクル進めてから、メモリマップ（g.bus）を読む。
// OAM DMA の転送中は $FF00〜$FFFF（I/O レジスタ・HRAM・IE）しか読めず、ほかは openBus を返す。
//
// 塞がれるかは、進める前の状態で決める。$FF46 に書いた次の M サイクルはまだ使え、その次から 160 M サイクル（転送する M サイクル）が塞がれる。
func (g *gb) read(addr uint16) byte {
	blocked := g.dmaBlocks(addr)
	g.tick()
	if blocked {
		return openBus
	}
	return g.bus.read(addr)
}

// write は CPU の書き込み（cpuBus）。1 M サイクル進めてから書く。OAM DMA の転送中は $FF00〜$FFFF にしか書けず、ほかは無視する。
func (g *gb) write(addr uint16, data byte) {
	blocked := g.dmaBlocks(addr)
	g.tick()
	if blocked {
		return
	}
	g.bus.write(addr, data)
}

// dmaBlocks は、OAM DMA の転送中で CPU が addr を使えないとき true を返す（docs/spec/gb/memory-map.md の「OAM DMA」）。
// 使えないのは OAM と、転送元と同じバス（VRAM のバスか、カートリッジと WRAM の外部バス）のアドレス。
func (g *gb) dmaBlocks(addr uint16) bool {
	d := &g.bus.dma
	if !d.active {
		return false
	}
	if addr >= oamStart && addr < ioStart {
		return true
	}
	return addr < ioStart && isVRAMBus(addr) == isVRAMBus(d.src)
}

// isVRAMBus は、addr が VRAM のバス（$8000〜$9FFF）にあるとき true を返す。それ以外の $FE00 より下は外部バス。
func isVRAMBus(addr uint16) bool {
	return addr >= vramStart && addr < extRAMStart
}

// pendingInterrupts は、許可されていて要求の出ている割り込み（cpuBus）。
func (g *gb) pendingInterrupts() byte {
	return g.bus.intr.pending()
}

// acknowledgeInterrupt は割り込み kind の要求を消す（cpuBus）。
func (g *gb) acknowledgeInterrupt(kind byte) {
	g.bus.intr.flag &^= kind
}

// stop は STOP でハードを止める（cpuBus）。
func (g *gb) stop() {
	g.bus.stop()
}

// stopped は STOP で止まったままかを返す（cpuBus）。
func (g *gb) stopped() bool {
	return g.bus.stopped
}

// idle は CPU がバスを使わない 1 M サイクル（cpuBus）。
func (g *gb) idle() {
	g.tick()
}

// tick は 1 M サイクル進める。タイマー・画面・OAM DMA を一緒に進める。
func (g *gb) tick() {
	g.frameCycles++
	g.bus.tick()
}

// RunFrame は、画面が VBlank に入るまで（1 フレーム描き終えるまで）CPU を進める。命令の途中で VBlank に入ったら、
// その命令を終えてから返す。LCD を切っているあいだと STOP で止まっているあいだは画面が進まないので、mCyclesPerFrame M サイクルで 1 フレームとする。
// ボタンは 1P（Pads[0]）だけを使う（GB はコントローラが 1 つ）。
//
// APU はまだ無いので、音は無音を返す。無音でも進めた M サイクルぶんのサンプルを返すのは、
// 出力側が音のたまり具合で速さを合わせるため（emulator.Pacer）。
func (g *gb) RunFrame(in machine.Input) machine.Output {
	g.bus.joypad.setButtons(in.Pads[0])
	p := g.bus.ppu
	for !p.frameReady && ((p.lcdc&lcdcEnable != 0 && !g.bus.stopped) || g.frameCycles < mCyclesPerFrame) {
		g.cpu.step()
	}
	p.frameReady = false
	audio := g.silence(g.frameCycles)
	g.frameCycles = 0
	return machine.Output{Frame: p.frame, Audio: audio}
}

// silence は mCycles M サイクルぶんの無音のサンプルを返す。返すスライスは次の呼び出しで上書きする（machine.Output と同じ）。
func (g *gb) silence(mCycles int) []machine.StereoSample {
	if g.sampleRate <= 0 {
		return nil
	}
	total := mCycles*dotsPerMCycle*g.sampleRate + g.audioRemainder
	n := total / clockHz
	g.audioRemainder = total % clockHz
	g.audio = slices.Grow(g.audio[:0], n)[:n]
	clear(g.audio)
	return g.audio
}

// Info は GB の情報を返す。
func (*gb) Info() machine.Info {
	return machine.Info{System: machine.SystemGB, FPS: fps}
}

// SaveState は、まだ GB のステートに対応していないのでエラーを返す。
func (*gb) SaveState() ([]byte, error) {
	return nil, fmt.Errorf("failed to save GB state: %w", errStateNotSupported)
}

// LoadState は、まだ GB のステートに対応していないのでエラーを返す。
func (*gb) LoadState([]byte) error {
	return fmt.Errorf("failed to load GB state: %w", errStateNotSupported)
}

// ReadMemory は CPU のアドレス addr の値を返す。16 ビットを超えるアドレスは openBus。
// PPU が使っているあいだの VRAM・OAM も中身を返す（bus.peek）。
func (g *gb) ReadMemory(addr uint32) byte {
	if addr > 0xFFFF {
		return openBus
	}
	return g.bus.peek(uint16(addr))
}
