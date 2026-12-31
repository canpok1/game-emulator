package gba

import _ "embed" // biosImage

// 仕様: docs/spec/gba/bios.md

const (
	// romStart は、カートリッジで最初に実行するアドレス
	romStart = 0x08000000
	// biosStartupLatch は、起動のあとに BIOS を読むと返る値（任天堂の BIOS の $00E4 の命令 MSR CPSR_cf,R0）。
	// 代替の BIOS では同じ番地に別の命令があるので、値で持つ。jsmolka/gba-tests の bios.asm にある値
	biosStartupLatch = 0xE129F000

	stackUser       = 0x03007F00
	stackIRQ        = 0x03007FA0
	stackSupervisor = 0x03007FE0
)

// biosImage は、任天堂の BIOS の代わりに使う、オープンソースの BIOS（bios/README.md）。
//
//go:embed bios/bios.bin
var biosImage []byte

// boot は、BIOS の起動の処理が終わってカートリッジへ飛んだ直後の状態にする。
func (b *bus) boot() {
	c := b.cpu
	// spLR の [0] は SP
	c.spLR[bankIRQ][0] = stackIRQ
	c.spLR[bankSupervisor][0] = stackSupervisor
	c.r[regSP] = stackUser
	b.io.postflg = 1
	// 回転・拡大縮小は等倍にしておく。設定しないで画面を出すプログラムがある
	for i := range b.ppu.affine {
		b.ppu.affine[i].pa, b.ppu.affine[i].pd = 1<<8, 1<<8
	}
	c.jump(romStart)
	// 命令で飛んだのではなく、BIOS の命令も読んでいないので、jump が変えたものを起動の直後の値に直す
	c.jumped = false
	c.biosLatch = biosStartupLatch
}
