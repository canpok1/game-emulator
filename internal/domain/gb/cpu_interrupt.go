package gb

// 仕様: docs/spec/gb/cpu.md の「割り込み」

// 割り込みの種類（IE・IF のビット）。番号が小さいほど優先される。
const (
	intVBlank byte = 1 << iota // VBlank（$0040）
	intSTAT                    // STAT（$0048）
	intTimer                   // タイマー（$0050）
	intSerial                  // シリアル（$0058）
	intJoypad                  // ジョイパッド（$0060）
)

const (
	// intMask は IE・IF のうち割り込みに使う bit 0〜4。
	intMask = 0x1F
	// ifUnused は IF の使われていない bit 5〜7。読むと 1。
	ifUnused = 0xE0
	// intVectorBase・intVectorStep は割り込みの飛び先。bit n（0 始まり）の割り込みは intVectorBase + n × intVectorStep。
	intVectorBase = 0x0040
	intVectorStep = 8

	// ifAddr は IF（割り込みの要求）のアドレス。IE は ieAddr（bus.go）。
	ifAddr = 0xFF0F
)

// interrupts は IF（$FF0F、要求）と IE（$FFFF、許可）。部品が request で要求を立て、CPU が受け付ける。
type interrupts struct {
	flag   byte // IF の bit 0〜4
	enable byte // IE（8 ビットすべて読み書きできる）
}

// request は割り込み kind（intVBlank など）の要求を立てる。
func (i *interrupts) request(kind byte) {
	i.flag |= kind
}

// pending は、許可されていて要求の出ている割り込み（IE & IF の bit 0〜4）を返す。
func (i *interrupts) pending() byte {
	return i.flag & i.enable & intMask
}

// readFlag は IF を読む。使われていない bit 5〜7 は 1。
func (i *interrupts) readFlag() byte {
	return i.flag | ifUnused
}

// writeFlag は IF に書く。プログラムから要求を立てたり消したりできる。
func (i *interrupts) writeFlag(v byte) {
	i.flag = v & intMask
}
