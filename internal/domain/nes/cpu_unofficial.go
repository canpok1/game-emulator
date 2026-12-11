package nes

// 仕様: docs/spec/nes/cpu.md#非公式命令

// unstableMagic は XAA（ANE）の (A OR 定数) の定数。実機では CPU の個体や温度で変わる（$00・$EE・$FF など）ので $FF とする。
const unstableMagic byte = 0xFF

// storeANDedWithHigh は AHX（SHA）・SHX・SHY・TAS の書き込み。
// value AND (オペランドのアドレスの上位バイト + 1) を書く。index を足してページをまたいだときは、
// 書き込み先の上位バイトも書く値に置き換わる。
func (c *cpu) storeANDedWithHigh(mode addressingMode, operand []byte, value, index byte) {
	addr, pageCrossed := c.writeAddress(mode, operand)
	base := addr - uint16(index)
	data := value & (byte(base>>8) + 1)
	if pageCrossed {
		addr = uint16(data)<<8 | addr&0x00FF
	}
	c.traceData(data)
	c.bus.write(addr, data)
}
