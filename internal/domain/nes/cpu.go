package nes

// 仕様: docs/spec/nes/cpu.md

// P（ステータスレジスタ）のビット。
const (
	flagC byte = 0x01 // キャリー
	flagZ byte = 0x02 // ゼロ
	flagI byte = 0x04 // IRQ 禁止
	flagD byte = 0x08 // デシマル（NES では演算に効かない）
	flagB byte = 0x10 // ブレーク（スタックに積むときだけ意味がある）
	flagR byte = 0x20 // 予約（常に 1）
	flagV byte = 0x40 // オーバーフロー
	flagN byte = 0x80 // ネガティブ
)

// 割り込みベクタ。
const (
	vectorNMI   uint16 = 0xFFFA
	vectorReset uint16 = 0xFFFC
	vectorIRQ   uint16 = 0xFFFE
)

// opcodeBRK は BRK のオペコード。
const opcodeBRK = 0x00

// opcodeJSR は JSR のオペコード。オペランドの上位バイトを読むのが戻り先を積んだあとなので、step が特別に扱う。
const opcodeJSR = 0x20

// resetStackReads は RESET で、積まずにスタックを読むサイクル数（書き込みの代わりに読み出しになる）。
const resetStackReads = 3

// cpuBus は CPU から見たバス。
type cpuBus interface {
	// read は addr を読む。PPU のレジスタなど、読むと状態が変わるところは変わる。
	read(addr uint16) byte
	// write は addr に書く。
	write(addr uint16, data byte)
	// dummyWrite は読み書きする命令が元の値を書き戻すダミーの書き込み。すぐあとに本当の書き込みが続く。
	dummyWrite(addr uint16, data byte)
	// peek は addr の値を、状態を変えずに返す（実行ログ用。PPU のレジスタは 0）。
	peek(addr uint16) byte
	// takeStallCycles は前の版の状態のファイルから読んだ、CPU を止めるサイクル数を返し、0 に戻す。
	takeStallCycles() int
	// takeDMACycles は、CPU の読み出しの前に DMA で止まっていたサイクル数を返し、0 に戻す（時間はもう進んでいる）。
	takeDMACycles() int
	// idle はバスに触らずに 1 サイクル進める（STP で止まっているサイクル・前の版の状態のファイルから読んだ止まるサイクル）。
	idle()
}

// cpu は 2A03 の 6502 部分。1命令ずつ進める。
// バスの読み書き1回が1サイクルで、命令の中の何もしないサイクルも実機と同じダミーの読み出しにする。
// 実際のバスは読み書きのたびに PPU・APU を1サイクルぶん進めるので、命令の途中のサイクルの位置が実機と合う。
type cpu struct {
	a, x, y byte
	s       byte // スタックポインタ
	p       byte // ステータスレジスタ
	pc      uint16

	bus cpuBus

	shouldReset bool
	shouldNMI   bool
	nmiLine     bool // サイクルの終わりに見た NMI 線の状態（下りから上りへ変わったときに割り込む）
	nmiLevel    bool // いまの NMI 線の状態。サイクルの終わりに nmiLine と比べる
	irqLine     bool // IRQ 線の状態（レベルで受けるので、線が立っているあいだ I = 0 なら割り込む）

	// pending は、前の命令の中で割り込みを判定した結果。次の step で受け付ける
	pending interruptPoll

	// 命令の中の割り込みの判定。サイクルを進めるたびに、そのサイクルの終わりの判定を残す
	pollPrev   interruptPoll // 1 つ前のサイクルの終わり（ふつうの命令はここで判定する。最後から 2 番目のサイクル）
	pollCur    interruptPoll // いまのサイクルの終わり
	pollFirst  interruptPoll // 1 サイクル目の終わり（分岐が使う）
	branchPoll branchPollMode

	jammed bool // STP で止まっている。RESET まで何も受け付けない

	cycles int // いま実行している命令（または割り込みの受け付け）で、ここまでに進めたサイクル数

	// resetPC があれば、RESET でベクタを読まずにここから始める（nestest の自動実行用）。
	resetPC    uint16
	hasResetPC bool

	trace *cpuTrace // 実行ログ。nil なら取らない
}

// newCPU は電源を入れた直後の CPU を作る。最初の step で RESET を受け付ける。
func newCPU(bus cpuBus) *cpu {
	return &cpu{
		s:           0xFD,
		p:           flagR | flagI,
		bus:         bus,
		shouldReset: true,
	}
}

// step は1命令（または割り込みの受け付け）を実行し、かかったサイクル数を返す。
// DMA で CPU が止まったサイクルも含む。
func (c *cpu) step() int {
	if c.trace != nil {
		c.trace.begin(c)
	}
	c.cycles = 0

	switch {
	case c.shouldReset:
		c.reset()
	case c.jammed:
		c.idle()
	default:
		c.execute()
	}
	c.stall()
	return c.cycles + c.bus.takeDMACycles()
}

// interruptPoll は、あるサイクルの終わりに割り込みを判定した結果。
type interruptPoll struct {
	nmi bool // NMI の線が上がったのを見つけている
	irq bool // IRQ の線が立っていて、I が 0
}

// branchPollMode は分岐命令の割り込みの判定のしかた。
type branchPollMode uint8

const (
	branchPollNormal  branchPollMode = iota // 分岐しない（ふつうの命令と同じ）
	branchPollTaken                         // 分岐してページをまたがない。3 サイクル目の前では判定しない
	branchPollCrossed                       // 分岐してページをまたぐ。2 サイクル目の前とページを直す前の両方で判定する
)

// execute は割り込みを受け付けるか、次の命令を1つ実行する。
// 割り込みは、前の命令の最後から 2 番目のサイクルの終わりで判定した結果（pending）で受け付ける。
func (c *cpu) execute() {
	pending := c.pending
	c.pending = interruptPoll{}
	switch {
	case pending.nmi:
		c.shouldNMI = false
		c.interrupt(vectorNMI)
		return
	case pending.irq:
		// IRQ 線は割り込みの原因が下ろすまで立ったままなので、ここでは下ろさない
		c.interrupt(vectorIRQ)
		return
	}
	c.branchPoll = branchPollNormal

	code := c.fetch()
	o := &opcodes[code]

	var buf [2]byte
	size := o.mode.operandSize()
	if code == opcodeJSR {
		// JSR は戻り先を積んでから、オペランドの上位バイトを読む（opJSR が読む）
		size = 1
	}
	operand := buf[:size]
	for i := range operand {
		operand[i] = c.fetch()
	}
	if o.mode == modeImplied || o.mode == modeAccumulator {
		// オペランドの無い命令も、2 サイクル目に次のバイトを読んで捨てる（PC は進めない。BRK は opBRK が進める）
		c.read(c.pc)
	}
	if c.trace != nil {
		c.trace.mnemonic = o.mnemonic
		c.trace.documented = o.documented
		c.trace.mode = o.mode
	}

	cycles := o.exec(c, o, operand)
	// 表のサイクル数よりバスに触った回数が少なければ、足りないぶんを進める（命令ごとのテストで 0 になることを確かめている）
	for c.cycles < cycles {
		c.idle()
	}
	if code == opcodeBRK {
		// BRK は割り込みの受け付けと同じ手順で、最後に割り込みを判定しない
		return
	}
	c.pending = c.instructionPoll()
}

// instructionPoll は、いま終えた命令で割り込みを判定した結果を返す。
// ふつうの命令は最後から 2 番目のサイクルの終わり（CLI・SEI・PLP は I を変える前）で判定する。
// 分岐はページをまたがずに分岐すると 1 サイクル目の終わりだけで判定し、ページをまたぐと 1 サイクル目の終わりでも判定する。
func (c *cpu) instructionPoll() interruptPoll {
	switch c.branchPoll {
	case branchPollTaken:
		return c.pollFirst
	case branchPollCrossed:
		return interruptPoll{nmi: c.pollFirst.nmi || c.pollPrev.nmi, irq: c.pollFirst.irq || c.pollPrev.irq}
	case branchPollNormal:
	}
	return c.pollPrev
}

// endCycle は 1 サイクルの終わりに割り込みを判定して残す。
func (c *cpu) endCycle() {
	c.sampleNMI()
	c.pollPrev = c.pollCur
	c.pollCur = interruptPoll{nmi: c.shouldNMI, irq: c.irqLine && c.p&flagI == 0}
	if c.cycles == 1 {
		c.pollFirst = c.pollCur
	}
}

// stall は DMA で CPU が止まるサイクルだけ時間を進める。止まっているあいだに DMC が次の DMA を始めることもあるので、無くなるまで繰り返す。
func (c *cpu) stall() {
	for n := c.bus.takeStallCycles(); n > 0; n = c.bus.takeStallCycles() {
		for range n {
			c.idle()
		}
	}
}

// read はバスを読む（1 サイクル）。
func (c *cpu) read(addr uint16) byte {
	c.cycles++
	b := c.bus.read(addr)
	c.endCycle()
	return b
}

// write はバスに書く（1 サイクル）。
func (c *cpu) write(addr uint16, data byte) {
	c.cycles++
	c.bus.write(addr, data)
	c.endCycle()
}

// dummyWrite は読み書きする命令のダミーの書き込み（1 サイクル）。
func (c *cpu) dummyWrite(addr uint16, data byte) {
	c.cycles++
	c.bus.dummyWrite(addr, data)
	c.endCycle()
}

// idle はバスに触らずに 1 サイクル進める。
func (c *cpu) idle() {
	c.cycles++
	c.bus.idle()
	c.endCycle()
}

// fetch は PC の1バイトを読み、PC を進める。
func (c *cpu) fetch() byte {
	b := c.read(c.pc)
	c.pc++
	if c.trace != nil {
		c.trace.fetched = append(c.trace.fetched, b)
	}
	return b
}

// reset は RESET を受け付ける（7 サイクル）。I を 1 にして、ベクタ（または resetPC）から始める。
// RESET は電源投入時だけ（リセットボタンは無い）なので、S は電源投入時の $FD のまま減らさない。
func (c *cpu) reset() {
	// 割り込みと同じ手順で、PC を2回読み、スタックを3回読む（RESET では書かない）。
	// 電源投入時の S は 0 で、3 回減って $FD になる。S は最初から $FD にしてあるので、読むアドレスだけ合わせる
	c.read(c.pc)
	c.read(c.pc)
	for i := range resetStackReads {
		c.read(0x0100 | uint16(c.s+byte(resetStackReads-i)))
	}
	c.p |= flagI
	c.jammed = false
	c.pending = interruptPoll{}
	c.pc = c.readWord(vectorReset)
	if c.hasResetPC {
		c.pc = c.resetPC
	}
	c.shouldReset = false
}

// interrupt は NMI・IRQ の共通の手順。PC と P（B = 0、bit 5 = 1）を積み、I を 1 にして、ベクタから PC を読む。
func (c *cpu) interrupt(vector uint16) {
	c.p &^= flagB
	// 命令を読む代わりに PC を2回読む（PC は進めない）
	c.read(c.pc)
	c.read(c.pc)
	c.pushInterrupt(vector, c.p&^flagB|flagR)
}

// pushInterrupt は割り込み・BRK の後半。PC と p を積み、I を 1 にして、ベクタから PC を読む。
// ベクタは PC を積んだあと（4 サイクル目の終わり）に決まるので、それまでに NMI が来ていれば NMI のベクタへ行く（乗っ取り）。
// 割り込みの受け付けの手順は、最後に割り込みを判定しない（次の命令を1つ実行してから受け付ける）。
func (c *cpu) pushInterrupt(vector uint16, p byte) {
	c.push(byte(c.pc >> 8))
	c.push(byte(c.pc))
	if vector != vectorNMI && c.shouldNMI {
		vector = vectorNMI
		c.shouldNMI = false
	}
	c.push(p)
	c.p |= flagI
	c.pc = c.readWord(vector)
}

// readWord は addr から下位、addr+1 から上位の順に読む。
func (c *cpu) readWord(addr uint16) uint16 {
	l := c.read(addr)
	h := c.read(addr + 1)
	return uint16(h)<<8 | uint16(l)
}

// sampleNMI はサイクルの終わりに NMI 線を見て、上がっていれば NMI を覚える。
// サイクルの途中で上がってもすぐ下りれば（$2002 を読んだときなど）割り込まない。DMA で止まっているサイクルではバスが呼ぶ。
func (c *cpu) sampleNMI() {
	if c.nmiLevel && !c.nmiLine {
		c.shouldNMI = true
	}
	c.nmiLine = c.nmiLevel
}

// receiveNMI は NMI 線の状態を受け取る。サイクルの終わりに見て、下りから上りへ変わっていれば NMI を受け付ける。
func (c *cpu) receiveNMI(active bool) {
	c.nmiLevel = active
}

// receiveIRQ は IRQ 線の状態を受け取る（レベルで受ける）。
func (c *cpu) receiveIRQ(active bool) {
	c.irqLine = active
}

// readStack は S が指すスタックのアドレスを読んで捨てる（下ろす前の S を増やすサイクル、JSR の中のサイクル）。
func (c *cpu) readStack() {
	c.read(0x0100 | uint16(c.s))
}

// push はスタックに積む。
func (c *cpu) push(b byte) {
	c.write(0x0100|uint16(c.s), b)
	c.s--
}

// pop はスタックから下ろす。
func (c *cpu) pop() byte {
	c.s++
	return c.read(0x0100 | uint16(c.s))
}

// setFlag は P のビット f を v にする。
func (c *cpu) setFlag(f byte, v bool) {
	if v {
		c.p |= f
	} else {
		c.p &^= f
	}
}

// flag は P のビット f が 1 かを返す。
func (c *cpu) flag(f byte) bool {
	return c.p&f != 0
}

// setNZ は値から N と Z を決める。
func (c *cpu) setNZ(v byte) {
	c.setFlag(flagN, v&0x80 != 0)
	c.setFlag(flagZ, v == 0)
}

// addWithCarry は A + b + C を A に入れ、N・Z・C・V を決める。SBC は b を反転して呼ぶ。
// V は、足す2つの符号が同じで、結果の符号がそれと違うとき 1。
func (c *cpu) addWithCarry(b byte) {
	sum := uint16(c.a) + uint16(b) + uint16(c.p&flagC)
	r := byte(sum)
	c.setFlag(flagV, (c.a^r)&(b^r)&0x80 != 0)
	c.setFlag(flagC, sum > 0xFF)
	c.a = r
	c.setNZ(r)
}
