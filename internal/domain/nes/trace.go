package nes

import (
	"fmt"
	"io"
)

// 実行ログ（machine.Tracer）。命令ごとに nestest.log の形の 1 行を書き、その命令の中で CPU が I/O レジスタ
// （$2000〜$401F）を読み書きしたら、続けて 1 回につき 1 行を書く。I/O の行は、CPU が読み書きした瞬間の PPU の位置
// （次に進めるライン・ドット）を持つ。読み書きの位置は CPU のサイクルの 2 ドット目と 3 ドット目のあいだ（ppuDotsBeforeAccess）。
//
// 例:
//
//	C5F5  AD 02 20  LDA $2002 = 00                  A:00 X:00 Y:00 P:26 SP:FB PPU: 30,241 CYC:29658
//	      R $2002 = $80  line 241 dot  32

// ioAccess は CPU が I/O レジスタを読み書きした 1 回。
type ioAccess struct {
	write    bool
	dummy    bool // 読み書きする命令のダミーの書き込み（元の値の書き戻し）
	addr     uint16
	data     byte
	scanline uint16
	dot      uint16
}

// String は実行ログの I/O の 1 行の形にする。
func (a ioAccess) String() string {
	kind := "R"
	switch {
	case a.dummy:
		kind = "W(dummy)"
	case a.write:
		kind = "W"
	}
	return fmt.Sprintf("      %v $%04X = $%02X  line %3d dot %3d", kind, a.addr, a.data, a.scanline, a.dot)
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
func (n *nes) writeTrace() {
	if n.traceOut == nil {
		return
	}
	t := n.bus.ioTrace
	if _, err := fmt.Fprintln(n.traceOut, n.cpu.trace.String()); err != nil {
		n.SetTrace(nil)
		return
	}
	for _, a := range t.accesses {
		if _, err := fmt.Fprintln(n.traceOut, a.String()); err != nil {
			n.SetTrace(nil)
			return
		}
	}
	t.accesses = t.accesses[:0]
}
