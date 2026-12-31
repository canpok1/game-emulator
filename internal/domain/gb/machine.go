package gb

import (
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

// Factory は GB を作る。machine.Factory を満たす。
type Factory struct{}

var (
	_ machine.Factory      = Factory{}
	_ machine.Machine      = (*gb)(nil)
	_ machine.MemoryReader = (*gb)(nil)
	_ machine.Linker       = (*gb)(nil)
)

// System は GB を返す。
func (Factory) System() machine.System {
	return machine.SystemGB
}

// Extensions は GB の ROM の拡張子を返す。.gbc は GBC（カラー）のソフト。
func (Factory) Extensions() []string {
	return []string{".gb", ".gbc"}
}

// Detect は、拡張子が GB のもので、ヘッダがあるだけの長さがあれば GB の ROM と判定する。
// GB の ROM には iNES のような目印が無いので、拡張子で決める。ヘッダの中身（チェックサム・MBC）は New で確かめ、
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
	return newGB(cart, rom[headerChecksum], modelOf(rom[headerCGBFlag]), opts.SampleRate), nil
}

// model は動かすハードの種類。GBC のソフトは GBC（CGB モード）で動かす。
type model int

const (
	// modelDMG は白黒の GB（DMG）。
	modelDMG model = iota
	// modelCGB は GBC の CGB モード（docs/spec/gb/cgb.md）。
	modelCGB
)

// modelOf は、ヘッダの GBC のフラグ（$0143）から動かすハードを決める（docs/spec/gb/cgb.md の「CGB モードと互換モード」）。
// bit 7 が 1 なら GBC（CGB モード）、それ以外は白黒の GB で動かす。実機の GBC はそれ以外を互換モードで動かすが、互換モードは作らない
// （docs/development/roadmap.md）。bit 7 に加えて bit 2・3 が立つ値は、実機では別の特殊なモードになるかもしれないが、出典でも調べ中なので CGB モードにする。
func modelOf(cgbFlag byte) model {
	if cgbFlag&cgbFlagBit != 0 {
		return modelCGB
	}
	return modelDMG
}

// gb は電源が入った GB。CPU を 1 命令ずつ進める。
//
// CPU のバスの読み書き（cpuBus）は gb が受け、1 回ごとに 1 M サイクル進める（tick）。
type gb struct {
	bus *bus
	cpu *cpu
	// checksum はヘッダのチェックサム（電源投入時の F を決める。ステートを読み込むときに電源を入れた直後の状態を作るのに使う）
	checksum byte
	// model は動かしているハードの種類（ステートを読み込むときに電源を入れた直後の状態を作るのに使う）
	model model
}

// newGB は cart を差して電源を入れた GB を作る。checksum はヘッダのチェックサム（$014D の値。白黒の GB の電源投入時の F が変わる）。
// m は動かすハードの種類。sampleRate が 0 以下なら音のサンプルを作らない。
func newGB(cart cartridge, checksum byte, m model, sampleRate int) *gb {
	g := &gb{bus: newBus(cart, sampleRate, m), checksum: checksum, model: m}
	g.cpu = newCPU(g, checksum, m)
	return g
}

// read は CPU の読み出し（cpuBus）。1 M サイクル進めてから、メモリマップ（g.bus）を読む。
// OAM DMA の転送中は $FF00〜$FFFF（I/O レジスタ・HRAM・IE）しか読めず、ほかは openBus を返す。
//
// 塞がれるかは、進める前の状態で決める。$FF46 に書いた次の M サイクルはまだ使え、その次から 160 M サイクル（転送する M サイクル）が塞がれる。
// GBC の VRAM への DMA で写すものがあれば、先に写す（runVDMA。write・idle も同じ）。
func (g *gb) read(addr uint16) byte {
	if g.bus.quiet > 0 {
		// 何も起きない M サイクル。DMA も動いていない（bus.quietCycles）
		g.bus.skip()
		return g.bus.read(addr)
	}
	g.runVDMA()
	blocked := g.dmaBlocks(addr)
	g.bus.tick()
	if blocked {
		return openBus
	}
	return g.bus.read(addr)
}

// write は CPU の書き込み（cpuBus）。1 M サイクル進めてから書く。OAM DMA の転送中は $FF00〜$FFFF にしか書けず、ほかは無視する。
func (g *gb) write(addr uint16, data byte) {
	if g.bus.quiet > 0 {
		g.bus.skip() // read と同じ
		g.bus.write(addr, data)
		return
	}
	g.runVDMA()
	blocked := g.dmaBlocks(addr)
	g.bus.tick()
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

// buttonHeld は、JOYP で選んでいるボタンのどれかが押されているかを返す（cpuBus）。
func (g *gb) buttonHeld() bool {
	return g.bus.joypad.pressed()
}

// stop は STOP でハードを止める（cpuBus）。
func (g *gb) stop(pending bool) {
	g.bus.stop(pending)
}

// stopped は STOP で止まったままか、GBC で速さを切り替えたあと CPU が止まっているかを返す（cpuBus）。
func (g *gb) stopped() bool {
	return g.bus.stopped || g.bus.cgb.switchWait > 0
}

// idle は CPU がバスを使わない 1 M サイクル（cpuBus）。
func (g *gb) idle() {
	if g.bus.quiet > 0 {
		g.bus.skip() // read と同じ
		return
	}
	g.runVDMA()
	g.bus.tick()
}

// skipHalt は、HALT で割り込みを待っているあいだの、何も起きない M サイクルを一度に進める。
func (g *gb) skipHalt() {
	if g.cpu.halted && g.pendingInterrupts() == 0 {
		g.bus.skipQuiet()
	}
}

// SetLink は通信ケーブルを差す（machine.Linker）。nil なら抜く。
func (g *gb) SetLink(l machine.Link) {
	g.bus.setLink(l)
}

// Linked は通信ケーブルを差しているかを返す（machine.Linker）。
func (g *gb) Linked() bool {
	return g.bus.link != nil
}

// RunFrame は、画面が VBlank に入るまで（1 フレーム描き終えるまで）CPU を進める。命令の途中で VBlank に入ったら、
// その命令を終えてから返す。LCD を切っているあいだと、白黒の GB が STOP で止まっているあいだは画面が進まないので、1 フレームぶんの時間（dotsPerFrame ドット。ふつうの速さで mCyclesPerFrame M サイクル）で 1 フレームとする。
// 通信ケーブルを差しているときは、相手と時刻をそろえる。相手が追いついていなければ、フレームの途中で Output.Waiting を true にして返す（serial_link.go）。
// ボタンは 1P（Pads[0]）だけを使う（GB はコントローラが 1 つ）。音は進めた M サイクルぶんのサンプルを返す。
func (g *gb) RunFrame(in machine.Input) machine.Output {
	g.bus.joypad.setButtons(in.Pads[0])
	p := g.bus.ppu
	for !p.frameReady && ((p.lcdc&lcdcEnable != 0 && !g.bus.ppuStopped()) || g.bus.frameDots < dotsPerFrame) {
		if g.bus.link != nil && !g.bus.syncLink() {
			// 途中で返っても、部品の状態を外から見られるように先送りを残さない
			g.bus.catchUp()
			g.bus.apu.catchUp()
			return machine.Output{Waiting: true}
		}
		g.skipHalt()
		g.cpu.step()
	}
	g.bus.catchUp()
	g.bus.apu.catchUp()
	p.frameReady = false
	if g.bus.link != nil {
		g.bus.link.base += int64(g.bus.frameDots)
	}
	g.bus.frameDots = 0
	var audio []machine.StereoSample
	if s := g.bus.apu.sampler; s != nil {
		audio = s.take()
	}
	return machine.Output{Frame: p.frame, Audio: audio}
}

// Info は GB の情報を返す。
func (*gb) Info() machine.Info {
	return machine.Info{System: machine.SystemGB, FPS: fps}
}

// ReadMemory は CPU のアドレス addr の値を返す。16 ビットを超えるアドレスは openBus。
// PPU が使っているあいだの VRAM・OAM も中身を返す（bus.peek）。
func (g *gb) ReadMemory(addr uint32) byte {
	if addr > 0xFFFF {
		return openBus
	}
	return g.bus.peek(uint16(addr))
}
