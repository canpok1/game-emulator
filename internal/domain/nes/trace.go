package nes

import (
	"fmt"
	"io"
)

// 実行ログ（machine.Tracer）。命令ごとに nestest.log の形の 1 行を書き、その命令の中で CPU が I/O レジスタ
// （$2000〜$401F）を読み書きしたら、続けて 1 回につき 1 行を書く。I/O の行は、CPU が読み書きした瞬間の PPU の位置
// （次に進めるドット・ライン。命令の行の PPU と同じ順）を持つ。読み書きの位置は CPU のサイクルの 2 ドット目と 3 ドット目のあいだ
// （ppuDotsBeforeAccess）。DMA（OAMDMA・DMC）の読み出しは CPU の読み書きではないので書かない。
//
// 例（命令の行の PPU は命令を始める前の位置。$2002 は 4 サイクル目に読む）:
//
//	C5F5  AD 02 20  LDA $2002 = 00                  A:00 X:00 Y:00 P:26 SP:FB PPU: 30,241 CYC:29658
//	      R $2002 = $80  PPU: 41,241

// ioAccessKind は I/O の読み書きの種類。
type ioAccessKind byte

const (
	ioRead       ioAccessKind = iota
	ioHaltedRead              // DMA で止まっている CPU が読み出しを繰り返したもの（副作用も起きる）
	ioWrite
	ioDummyWrite // 読み書きする命令のダミーの書き込み（元の値の書き戻し）
)

// String は実行ログに書く種類の名前。
func (k ioAccessKind) String() string {
	switch k {
	case ioHaltedRead:
		return "R(halted)"
	case ioWrite:
		return "W"
	case ioDummyWrite:
		return "W(dummy)"
	}
	return "R"
}

// ioAccess は CPU が I/O レジスタを読み書きした 1 回。
type ioAccess struct {
	kind     ioAccessKind
	addr     uint16
	data     byte
	scanline uint16
	dot      uint16
}

// String は実行ログの I/O の 1 行の形にする。
func (a ioAccess) String() string {
	return fmt.Sprintf("      %v $%04X = $%02X  PPU:%3d,%3d", a.kind, a.addr, a.data, a.dot, a.scanline)
}

// isIORegister は addr が実行ログに残す I/O レジスタ（PPU の $2000〜$3FFF と、APU・コントローラの $4000〜$401F）か。
func isIORegister(addr uint16) bool {
	return addr >= 0x2000 && addr <= 0x401F
}

// ioTrace は命令の中の I/O の読み書きをためる。
type ioTrace struct {
	ppu      *ppu
	accesses []ioAccess
}

// position は今の PPU の位置（次に進めるライン・ドット）。
func (t *ioTrace) position() (scanline, dot uint16) {
	return t.ppu.scanline, t.ppu.dot
}

// record は I/O の読み書きを 1 回ためる。
func (t *ioTrace) record(a ioAccess) {
	t.accesses = append(t.accesses, a)
}

// SetTrace は実行ログの書き出し先を決める。nil で止める（machine.Tracer）。
func (n *nes) SetTrace(w io.Writer) {
	n.traceOut = w
	if w == nil {
		n.cpu.trace = nil
		n.bus.ioTrace = nil
		return
	}
	n.cpu.trace = &cpuTrace{}
	n.bus.ioTrace = &ioTrace{ppu: n.ppu}
}

// writeTrace は 1 命令ぶんの実行ログを書く。書けなければ実行ログを止める（エミュレーションは続ける）。
// RunFrame はエラーを返せないので、ここではエラーを返さない。書き出し先が bufio.Writer なら、
// 一度失敗すると Flush も同じエラーを返すので、書き出し先を閉じる側（headless）で失敗が分かる。
func (n *nes) writeTrace() {
	if n.traceOut == nil {
		return
	}
	t := n.bus.ioTrace
	// リセットの処理と、止まった（STP）CPU は命令を読まないので、命令の行を書かない
	if len(n.cpu.trace.fetched) > 0 {
		if _, err := fmt.Fprintln(n.traceOut, n.cpu.trace.String()); err != nil {
			n.SetTrace(nil)
			return
		}
	}
	for _, a := range t.accesses {
		if _, err := fmt.Fprintln(n.traceOut, a.String()); err != nil {
			n.SetTrace(nil)
			return
		}
	}
	t.accesses = t.accesses[:0]
}
