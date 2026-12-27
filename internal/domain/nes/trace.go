package nes

import (
	"fmt"
	"io"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// 実行ログ（machine.Tracer）。命令ごとに nestest.log の形の 1 行を書き（TraceOptions.Instructions）、
// その命令の中で CPU が指定の範囲のアドレス（TraceOptions.MemoryAccess）を読み書きしたら、続けて 1 回につき 1 行を書く。
// 読み書きの行は、CPU が読み書きした瞬間の PPU の位置（次に進めるドット・ライン。命令の行の PPU と同じ順）を持つ。
// 読み書きの位置は CPU のサイクルの 2 ドット目と 3 ドット目のあいだ（ppuDotsBeforeAccess）。
// DMA（OAMDMA・DMC）の読み出しは CPU の読み書きではないので書かない。
//
// 例（命令の行の PPU は命令を始める前の位置。$2002 は 4 サイクル目に読む）:
//
//	C5F5  AD 02 20  LDA $2002 = 00                  A:00 X:00 Y:00 P:26 SP:FB PPU: 30,241 CYC:29658
//	      R $2002 = $80  PPU: 41,241

// accessKind は読み書きの種類。
type accessKind byte

const (
	accessRead       accessKind = iota
	accessHaltedRead            // DMA で止まっている CPU が読み出しを繰り返したもの（副作用も起きる）
	accessWrite
	accessDummyWrite // 読み書きする命令のダミーの書き込み（元の値の書き戻し）
)

// String は実行ログに書く種類の名前。
func (k accessKind) String() string {
	switch k {
	case accessHaltedRead:
		return "R(halted)"
	case accessWrite:
		return "W"
	case accessDummyWrite:
		return "W(dummy)"
	}
	return "R"
}

// memoryAccess は CPU が読み書きした 1 回。
type memoryAccess struct {
	kind     accessKind
	addr     uint16
	data     byte
	scanline uint16
	dot      uint16
}

// String は実行ログの読み書きの 1 行の形にする。
func (a memoryAccess) String() string {
	return fmt.Sprintf("      %v $%04X = $%02X  PPU:%3d,%3d", a.kind, a.addr, a.data, a.dot, a.scanline)
}

// accessTrace は命令の中の読み書きのうち、範囲に入るものをためる。
type accessTrace struct {
	ppu      *ppu
	ranges   []machine.AddressRange
	accesses []memoryAccess
}

// traced は addr の読み書きを残すか。
func (t *accessTrace) traced(addr uint16) bool {
	for _, r := range t.ranges {
		if r.Contains(uint32(addr)) {
			return true
		}
	}
	return false
}

// position は、先送りした分を計算してから、今の PPU の位置（次に進めるライン・ドット）を返す。
func (t *accessTrace) position() (scanline, dot uint16) {
	t.ppu.catchUp()
	return t.ppu.scanline, t.ppu.dot
}

// record は addr が範囲に入るなら、今の PPU の位置で読み書きを 1 回ためて true を返す。
func (t *accessTrace) record(kind accessKind, addr uint16, data byte) bool {
	if !t.traced(addr) {
		return false
	}
	scanline, dot := t.position()
	t.accesses = append(t.accesses, memoryAccess{kind: kind, addr: addr, data: data, scanline: scanline, dot: dot})
	return true
}

// setLastData は最後にためた読み書きの値を data に変える。直前の record が true を返したときだけ呼ぶ。
func (t *accessTrace) setLastData(data byte) {
	t.accesses[len(t.accesses)-1].data = data
}

// SetTrace は実行ログの書き出し先と書くものを決める。w が nil なら止める（machine.Tracer）。
func (n *nes) SetTrace(w io.Writer, opts machine.TraceOptions) {
	n.traceOut = w
	n.cpu.trace = nil
	n.bus.accessTrace = nil
	if w == nil {
		return
	}
	if opts.Instructions {
		n.cpu.trace = &cpuTrace{}
	}
	if len(opts.MemoryAccess) > 0 {
		n.bus.accessTrace = &accessTrace{ppu: n.ppu, ranges: append([]machine.AddressRange(nil), opts.MemoryAccess...)}
	}
}

// stopTrace は実行ログを止める。
func (n *nes) stopTrace() {
	n.SetTrace(nil, machine.TraceOptions{})
}

// writeTrace は 1 命令ぶんの実行ログを書く。書けなければ実行ログを止める（エミュレーションは続ける）。
// RunFrame はエラーを返せないので、ここではエラーを返さない。書き出し先が bufio.Writer なら、
// 一度失敗すると Flush も同じエラーを返すので、書き出し先を閉じる側（headless）で失敗が分かる。
func (n *nes) writeTrace() {
	if n.traceOut == nil {
		return
	}
	t := n.bus.accessTrace
	if ct := n.cpu.trace; ct != nil {
		line := ct.String()
		if len(ct.fetched) == 0 {
			// リセット・割り込み（NMI・IRQ）の処理と、止まった（STP）CPU は命令を読まない。読み書きがあれば、その前に印の行を書く
			if t == nil || len(t.accesses) == 0 {
				return
			}
			line = fmt.Sprintf("----  reset or interrupt                          PPU:%3d,%3d CYC:%d", ct.dot, ct.scanline, ct.cycle)
		}
		if _, err := fmt.Fprintln(n.traceOut, line); err != nil {
			n.stopTrace()
			return
		}
	}
	if t == nil {
		return
	}
	for _, a := range t.accesses {
		if _, err := fmt.Fprintln(n.traceOut, a.String()); err != nil {
			n.stopTrace()
			return
		}
	}
	t.accesses = t.accesses[:0]
}
