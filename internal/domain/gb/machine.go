package gb

import (
	"errors"
	"fmt"
	"image"
	"image/color"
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

// shade0 は階調 0（いちばん明るい）の色。dmg-acid2・mealybug-tearoom-tests の参照画像と同じ RGB のグレー $FF で出す。
var shade0 = color.RGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}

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
	cart, err := newCartridge(rom)
	if err != nil {
		return nil, fmt.Errorf("failed to create GB: %w", err)
	}
	return newGB(cart, rom[headerChecksum], opts.SampleRate), nil
}

// gb は電源が入った GB。CPU を 1 命令ずつ進める。PPU・APU は部品ごとに足す。
//
// CPU のバスの読み書き（cpuBus）は gb が受け、1 回ごとに 1 M サイクル進める（tick）。
type gb struct {
	bus   *bus
	cpu   *cpu
	frame *image.RGBA

	// frameCycles は、いまのフレームで進めた M サイクル数。mCyclesPerFrame を超えたぶんは次のフレームに繰り越す
	frameCycles int

	sampleRate int
	// audioRemainder は、1 フレームぶんのサンプル数を (dotsPerFrame × sampleRate) ÷ clockHz で求めたときの割り算の余り。次のフレームに足して繰り越す
	audioRemainder int
	audio          []machine.StereoSample
}

// newGB は cart を差して電源を入れた GB を作る。checksum はヘッダのチェックサム（$014D の値。電源投入時の F が変わる）。
// sampleRate が 0 以下なら音のサンプルを作らない。
func newGB(cart cartridge, checksum byte, sampleRate int) *gb {
	frame := image.NewRGBA(image.Rect(0, 0, screenWidth, screenHeight))
	for y := range screenHeight {
		for x := range screenWidth {
			frame.SetRGBA(x, y, shade0)
		}
	}
	g := &gb{bus: newBus(cart), frame: frame, sampleRate: sampleRate}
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

// dmaBlocks は、OAM DMA の転送中で CPU が addr を使えないとき true を返す。
// 白黒の GB は $FF00 より下（カートリッジ・VRAM・WRAM・OAM）を使えない（docs/spec/gb/memory-map.md の「OAM DMA」）。
func (g *gb) dmaBlocks(addr uint16) bool {
	return g.bus.dma.active && addr < ioStart
}

// pendingInterrupts は、許可されていて要求の出ている割り込み（cpuBus）。
func (g *gb) pendingInterrupts() byte {
	return g.bus.intr.pending()
}

// acknowledgeInterrupt は割り込み kind の要求を消す（cpuBus）。
func (g *gb) acknowledgeInterrupt(kind byte) {
	g.bus.intr.flag &^= kind
}

// idle は CPU がバスを使わない 1 M サイクル（cpuBus）。
func (g *gb) idle() {
	g.tick()
}

// tick は 1 M サイクル進める。タイマー・OAM DMA を一緒に進める。PPU（1 M サイクル = dotsPerMCycle ドット）などは部品ごとに足す。
func (g *gb) tick() {
	g.frameCycles++
	g.bus.tick()
}

// RunFrame は 1 フレームぶん（mCyclesPerFrame M サイクル）CPU を進める。命令の途中でフレームの終わりを越えたら、
// その命令を終えてから返し、越えたぶんは次のフレームに繰り越す。
//
// PPU・APU はまだ無いので、画面は白いまま、音は無音を返す。無音でも 1 フレームぶんのサンプルを返すのは、
// 出力側が音のたまり具合で速さを合わせるため（emulator.Pacer）。
func (g *gb) RunFrame(machine.Input) machine.Output {
	for g.frameCycles < mCyclesPerFrame {
		g.cpu.step()
	}
	g.frameCycles -= mCyclesPerFrame
	return machine.Output{Frame: g.frame, Audio: g.silence()}
}

// silence は 1 フレーム（dotsPerFrame ドット）ぶんの無音のサンプルを返す。返すスライスは次の呼び出しで上書きする（machine.Output と同じ）。
func (g *gb) silence() []machine.StereoSample {
	if g.sampleRate <= 0 {
		return nil
	}
	total := dotsPerFrame*g.sampleRate + g.audioRemainder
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
// いまは読み出しに副作用のあるレジスタが無いので bus.read で読む（副作用のあるレジスタを足すときは、副作用なしで読む口を分ける）。
func (g *gb) ReadMemory(addr uint32) byte {
	if addr > 0xFFFF {
		return openBus
	}
	return g.bus.read(uint16(addr))
}
