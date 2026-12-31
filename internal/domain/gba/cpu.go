package gba

import "encoding/binary"

// 仕様: docs/spec/gba/cpu.md

// cpuBus は CPU から見たメモリ。かかるサイクル数は CPU が waitStates を見て数えるので、ここでは時間を進めない。
// アドレスは、幅にそろえずに渡す。そろえるのはメモリの側（SRAM だけは、そろえずに使う）で、ずれたアドレスで値を回すのは CPU。
type cpuBus interface {
	read8(addr uint32) uint32
	read16(addr uint32) uint32
	read32(addr uint32) uint32
	write8(addr uint32, v uint32)
	write16(addr uint32, v uint32)
	write32(addr uint32, v uint32)
	// fetch16・fetch32 は命令の読み出し。codeWindow の範囲に無いときに使う
	fetch16(addr uint32) uint32
	fetch32(addr uint32) uint32
	// codeWindow は、addr を含む、そのまま命令を読める範囲とその先頭のアドレスを返す。無ければ nil
	codeWindow(addr uint32) (mem []byte, base uint32)
}

// clock は CPU とほかの部品が共有する時刻（サイクル）。
type clock struct {
	// now は電源を入れてからのサイクル数
	now int64
	// next は CPU が止まって、ほかの部品を進める時刻（いちばん近いイベントの時刻）
	next int64
}

// interrupt は、いまの命令が終わったら CPU を止めて、ほかの部品の処理（processEvents）をさせる。
func (c *clock) interrupt() {
	c.next = c.now
}

// CPSR のモード（bit 4〜0）。
const (
	modeUser       = 0x10
	modeFIQ        = 0x11
	modeIRQ        = 0x12
	modeSupervisor = 0x13
	modeAbort      = 0x17
	modeUndefined  = 0x1B
	modeSystem     = 0x1F
)

// CPSR のビット。
const (
	psrN    = 1 << 31
	psrZ    = 1 << 30
	psrC    = 1 << 29
	psrV    = 1 << 28
	psrI    = 1 << 7
	psrF    = 1 << 6
	psrT    = 1 << 5
	psrMode = 0x1F
)

// 例外のベクタ。
const (
	vectorUndefined = 0x04
	vectorSWI       = 0x08
	vectorIRQ       = 0x18
)

const (
	regSP = 13
	regLR = 14
	regPC = 15
)

// レジスタの実体（バンク）の番号。
const (
	bankUser = iota
	bankFIQ
	bankIRQ
	bankSupervisor
	bankAbort
	bankUndefined
	bankCount
)

// bankOf はモードが使うレジスタの実体を返す。決められていないモードは User と同じにする。
func bankOf(mode uint32) int {
	switch mode {
	case modeFIQ:
		return bankFIQ
	case modeIRQ:
		return bankIRQ
	case modeSupervisor:
		return bankSupervisor
	case modeAbort:
		return bankAbort
	case modeUndefined:
		return bankUndefined
	default:
		return bankUser
	}
}

// cpu は ARM7TDMI。
//
// 命令と命令のあいだでは、pipe[0] が次に実行する命令、pipe[1] がその次の命令で、
// r[15] は次に実行する命令のアドレス + 8（Thumb は + 4）。
type cpu struct {
	r [16]uint32
	// n・z・c・v は CPSR のフラグ
	n, z, c, v bool
	// irqOff・fiqOff・thumb・mode は CPSR の I・F・T・モード
	irqOff, fiqOff, thumb bool
	mode                  uint32
	bank                  int

	// 使っていない実体のレジスタ。いまのモードの値は r にある
	spLR   [bankCount][2]uint32
	userHi [5]uint32 // FIQ モードのあいだの、ふつうの R8〜R12
	fiqHi  [5]uint32 // FIQ モード以外のあいだの、R8_fiq〜R12_fiq
	spsr   [bankCount]uint32

	pipe [2]uint32
	// jumped は、実行中の命令が R15 を変えて pipe を読み直したか
	jumped bool

	// irqLine は割り込みの要求が届いているか（IME・IE・IF から bus が決める）
	irqLine bool
	// halted は HALT で止まっているか
	halted bool

	bus  cpuBus
	clk  *clock
	wait *waitStates

	// code は命令をそのまま読める範囲、codeBase はその先頭のアドレス（飛ぶたびに決め直す）
	code     []byte
	codeBase uint32
	// codeN・codeS は命令を 1 つ読むサイクル数（N・S）。codeROM は命令がカートリッジの ROM にあるか
	codeN, codeS int64
	codeROM      bool
	// fetchN は、次の命令の読み出しが N になるか（codeROM のときだけ意味がある）
	fetchN bool
	// prefetched は、カートリッジの先読みで先に済んでいるサイクル数。大まかな数え方（docs/development/roadmap.md の「GBA の既知の課題」）
	prefetched int64

	// biosLatch は、最後に読み込んだ BIOS の命令。BIOS の外から BIOS を読むとこの値が返る（docs/spec/gba/bios.md）
	biosLatch uint32
}

// newCPU は、起動の処理が終わったあとのモード（System、割り込みを受け付ける）の CPU を作る。
// 命令はまだ読んでいないので、動かす前に jump で最初のアドレスへ飛ぶ。
func newCPU(bus cpuBus, clk *clock, wait *waitStates) *cpu {
	return &cpu{bus: bus, clk: clk, wait: wait, mode: modeSystem}
}

// cpsr は CPSR の値を組み立てる。
func (c *cpu) cpsr() uint32 {
	v := c.mode
	for _, b := range [...]struct {
		on  bool
		bit uint32
	}{{c.n, psrN}, {c.z, psrZ}, {c.c, psrC}, {c.v, psrV}, {c.irqOff, psrI}, {c.fiqOff, psrF}, {c.thumb, psrT}} {
		if b.on {
			v |= b.bit
		}
	}
	return v
}

// setCPSR は CPSR を書き換え、モードが変われば実体を入れ替える。T を変えたときに命令を読み直すのは呼び出し側。
func (c *cpu) setCPSR(v uint32) {
	c.setFlags(v)
	c.irqOff, c.fiqOff, c.thumb = v&psrI != 0, v&psrF != 0, v&psrT != 0
	c.setMode(v&psrMode | modeUser) // モードの bit 4 は、0 を書いても 1 のまま
}

// setFlags は v の bit 31〜28 を N・Z・C・V に入れる。
func (c *cpu) setFlags(v uint32) {
	c.n, c.z, c.c, c.v = v&psrN != 0, v&psrZ != 0, v&psrC != 0, v&psrV != 0
}

func (c *cpu) setMode(mode uint32) {
	c.mode = mode
	from, to := c.bank, bankOf(mode)
	if from == to {
		return
	}
	c.bank = to
	c.spLR[from] = [2]uint32(c.r[regSP:regPC])
	copy(c.r[regSP:regPC], c.spLR[to][:])
	switch {
	case from == bankFIQ:
		copy(c.fiqHi[:], c.r[8:13])
		copy(c.r[8:13], c.userHi[:])
	case to == bankFIQ:
		copy(c.userHi[:], c.r[8:13])
		copy(c.r[8:13], c.fiqHi[:])
	}
}

// userReg は、いまのモードによらず User の実体のレジスタ i を指すポインタを返す（LDM・STM の S = 1）。
func (c *cpu) userReg(i int) *uint32 {
	switch {
	case c.bank != bankUser && (i == regSP || i == regLR):
		return &c.spLR[bankUser][i-regSP]
	case c.bank == bankFIQ && i >= 8 && i < regSP:
		return &c.userHi[i-8]
	default:
		return &c.r[i]
	}
}

// restoreCPSR は、今のモードの SPSR を CPSR に写す（例外から戻るとき）。SPSR の無いモードでは何もしない。
func (c *cpu) restoreCPSR() {
	if c.bank != bankUser {
		c.setCPSR(c.spsr[c.bank])
	}
}

// exception は例外に入る。lr は移った先のモードの R14 に入れる戻り先。
func (c *cpu) exception(vector, mode, lr uint32) {
	old := c.cpsr()
	c.setMode(mode)
	c.spsr[c.bank] = old
	c.r[regLR] = lr
	c.thumb = false
	c.irqOff = true
	c.jump(vector)
}

// run は、次のイベントの時刻（clk.next）になるか HALT するまで命令を実行する。
func (c *cpu) run() {
	for c.clk.now < c.clk.next && !c.halted {
		if c.irqLine && !c.irqOff {
			c.enterIRQ()
			continue
		}
		c.step()
	}
}

// enterIRQ は IRQ の例外に入る。戻り先は、次に実行するはずだった命令 + 4。
func (c *cpu) enterIRQ() {
	lr := c.r[regPC] - 4
	if c.thumb {
		lr = c.r[regPC]
	}
	c.codeCycles(c.r[regPC]) // 実行しない命令のために続きを読む 1S。残りの 1N + 1S は飛んだ先で数える
	c.exception(vectorIRQ, modeIRQ, lr)
	c.jumped = false
}

// step は 1 命令を実行する。
func (c *cpu) step() {
	op := c.pipe[0]
	c.pipe[0] = c.pipe[1]
	if c.thumb {
		c.pipe[1] = c.fetch16(c.r[regPC])
		// ふつうは 16 ビットに収まっている。MSR などで飛ばずに T だけを 1 にすると（禁止された使い方）、先に読んだ ARM 命令が残る
		op &= 0xFFFF
		thumbTable[op>>6](c, op) // bit 15〜6
		if !c.jumped {
			c.r[regPC] += 2
			return
		}
		c.jumped = false
		return
	}
	c.pipe[1] = c.fetch32(c.r[regPC])
	if op>>28 == condAL || c.condition(op>>28) {
		armTable[op>>16&0xFF0|op>>4&0xF](c, op) // bit 27〜20 と bit 7〜4
	}
	if !c.jumped {
		c.r[regPC] += 4
		return
	}
	c.jumped = false
}

// jump は addr へ飛び、先読みを読み直す（1N + 1S）。ARM か Thumb かは c.thumb で決まる。
func (c *cpu) jump(addr uint32) {
	if c.codeBase == biosStart && c.r[regPC] < biosSize { // BIOS の中から飛ぶ。飛ぶ前の最後の先読みを覚えておく
		c.biosLatch = c.pipe[1]
	}
	c.code, c.codeBase = c.bus.codeWindow(addr)
	c.jumped = true
	c.fetchN = true
	c.prefetched = 0
	c.updateCodeWait(addr)
	if c.thumb {
		addr &^= 1
		c.pipe[0] = c.fetch16(addr)
		c.pipe[1] = c.fetch16(addr + 2)
		c.r[regPC] = addr + 4
		return
	}
	addr &^= 3
	c.pipe[0] = c.fetch32(addr)
	c.pipe[1] = c.fetch32(addr + 4)
	c.r[regPC] = addr + 8
}

// updateCodeWait は、addr のあたりから命令を読むサイクル数を決め直す（飛んだときと、WAITCNT が変わったとき）。
func (c *cpu) updateCodeWait(addr uint32) {
	region := regionOf(addr)
	c.codeROM = isROM(region)
	if c.thumb {
		c.codeN, c.codeS = c.wait.n16[region], c.wait.s16[region]
	} else {
		c.codeN, c.codeS = c.wait.n32[region], c.wait.s32[region]
	}
}

func (c *cpu) fetch16(addr uint32) uint32 {
	c.codeCycles(addr)
	if off := uint64(addr - c.codeBase); off+2 <= uint64(len(c.code)) {
		return uint32(binary.LittleEndian.Uint16(c.code[off:]))
	}
	return c.bus.fetch16(addr)
}

func (c *cpu) fetch32(addr uint32) uint32 {
	c.codeCycles(addr)
	if off := uint64(addr - c.codeBase); off+4 <= uint64(len(c.code)) {
		return binary.LittleEndian.Uint32(c.code[off:])
	}
	return c.bus.fetch32(addr)
}

// codeCycles は命令を 1 つ読む時間を進める。ROM の外では N と S が同じ。
func (c *cpu) codeCycles(addr uint32) {
	if !c.codeROM {
		c.clk.now += c.codeS
		return
	}
	c.romCodeCycles(addr)
}

// romCodeCycles は、カートリッジの ROM から命令を 1 つ読む時間を進める。
func (c *cpu) romCodeCycles(addr uint32) {
	if c.fetchN || addr&romBlockMask == 0 {
		c.fetchN = false
		c.prefetched = 0
		c.clk.now += c.codeN
		return
	}
	cost := c.codeS
	if c.prefetched > 0 {
		used := min(c.prefetched, cost-1)
		c.prefetched -= used
		cost -= used
	}
	c.clk.now += cost
}

// idle は内部サイクル（I）を n 回進める。
func (c *cpu) idle(n int64) {
	c.clk.now += n
	if c.codeROM {
		c.besideCode(n)
	}
}

// besideCode は、CPU がカートリッジのバスを使わずに過ごした n サイクルのあいだに、命令の読み出しがどうなるかを決める。
// 先読みを使うなら、そのぶん続きの命令を読んでおける。使わないなら、次の命令の読み出しは N になる。
func (c *cpu) besideCode(n int64) {
	if !c.wait.prefetch {
		c.fetchN = true
		return
	}
	c.prefetched = min(c.prefetched+n, prefetchHalfwords*c.wait.s16[regionOf(c.r[regPC])])
}

// dataCycles は、データを region で 1 回読み書きする n サイクルを進める。
func (c *cpu) dataCycles(region uint32, n int64) {
	c.clk.now += n
	if !c.codeROM {
		return
	}
	if usesGamePakBus(region) {
		c.fetchN = true
		return
	}
	c.besideCode(n)
}

// load8 は 1 バイト読む。load・store はどれも、続きでない読み書き（N）を 1 回する。
func (c *cpu) load8(addr uint32) uint32 {
	region := regionOf(addr)
	c.dataCycles(region, c.wait.n16[region])
	return c.bus.read8(addr)
}

// load16 は、奇数のアドレスなら値を 8 ビット右に回す。
func (c *cpu) load16(addr uint32) uint32 {
	region := regionOf(addr)
	c.dataCycles(region, c.wait.n16[region])
	v := c.bus.read16(addr)
	if addr&1 != 0 {
		return v>>8 | v<<24
	}
	return v
}

// loadSigned16 は 16 ビットを符号拡張する。奇数のアドレスなら、そのアドレスの 1 バイトを符号拡張する。
func (c *cpu) loadSigned16(addr uint32) uint32 {
	if addr&1 != 0 {
		return signExtend8(c.load16(addr))
	}
	return uint32(int32(int16(c.load16(addr))))
}

// load32 は、4 の倍数でないアドレスなら、ずれのぶん値を右に回す。
func (c *cpu) load32(addr uint32) uint32 {
	region := regionOf(addr)
	c.dataCycles(region, c.wait.n32[region])
	v := c.bus.read32(addr)
	if s := addr & 3 * 8; s != 0 {
		return v>>s | v<<(32-s)
	}
	return v
}

func (c *cpu) store8(addr, v uint32) {
	region := regionOf(addr)
	c.dataCycles(region, c.wait.n16[region])
	c.bus.write8(addr, v)
}

func (c *cpu) store16(addr, v uint32) {
	region := regionOf(addr)
	c.dataCycles(region, c.wait.n16[region])
	c.bus.write16(addr, v)
}

func (c *cpu) store32(addr, v uint32) {
	region := regionOf(addr)
	c.dataCycles(region, c.wait.n32[region])
	c.bus.write32(addr, v)
}

// blockCycles は、まとめて読み書きするとき（LDM・STM）の 1 語ぶんのサイクルを進める。first は最初の 1 語か。
func (c *cpu) blockCycles(addr uint32, first bool) {
	region := regionOf(addr)
	n := c.wait.s32[region]
	if first {
		n = c.wait.n32[region]
	}
	c.dataCycles(region, n)
}

func signExtend8(v uint32) uint32 {
	return uint32(int32(int8(v)))
}

// condAL は、いつも実行する条件。
const condAL = 0xE

// condition は、条件（命令の bit 31〜28）が成り立つかを返す。
func (c *cpu) condition(cond uint32) bool {
	switch cond {
	case 0x0:
		return c.z
	case 0x1:
		return !c.z
	case 0x2:
		return c.c
	case 0x3:
		return !c.c
	case 0x4:
		return c.n
	case 0x5:
		return !c.n
	case 0x6:
		return c.v
	case 0x7:
		return !c.v
	case 0x8:
		return c.c && !c.z
	case 0x9:
		return !c.c || c.z
	case 0xA:
		return c.n == c.v
	case 0xB:
		return c.n != c.v
	case 0xC:
		return !c.z && c.n == c.v
	case 0xD:
		return c.z || c.n != c.v
	case condAL:
		return true
	default:
		return false
	}
}

// peek16 は、時間を進めずに addr の命令を読む（先読みより先の命令が要るとき）。codeWindow の外なら 0。
func (c *cpu) peek16(addr uint32) uint32 {
	if off := uint64(addr - c.codeBase); off+2 <= uint64(len(c.code)) {
		return uint32(binary.LittleEndian.Uint16(c.code[off:]))
	}
	return 0
}
