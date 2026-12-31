package gba

import (
	"encoding/binary"
	"reflect"
	"testing"
)

// memoryBus は、どのアドレスも同じ 4KB のメモリに見えるバス。サイクル数はアドレスの場所（bit 27〜24）で決まる。
type memoryBus struct {
	mem [4 << 10]byte
}

func (b *memoryBus) at(addr uint32) []byte { return b.mem[addr%uint32(len(b.mem)):] }

func (b *memoryBus) read8(addr uint32) uint32 { return uint32(b.at(addr)[0]) }
func (b *memoryBus) read16(addr uint32) uint32 {
	return uint32(binary.LittleEndian.Uint16(b.at(addr &^ 1)))
}
func (b *memoryBus) read32(addr uint32) uint32 { return binary.LittleEndian.Uint32(b.at(addr &^ 3)) }
func (b *memoryBus) write8(addr, v uint32)     { b.at(addr)[0] = byte(v) }
func (b *memoryBus) write16(addr, v uint32) {
	binary.LittleEndian.PutUint16(b.at(addr&^1), uint16(v))
}
func (b *memoryBus) write32(addr, v uint32)                    { binary.LittleEndian.PutUint32(b.at(addr&^3), v) }
func (b *memoryBus) fetch16(addr uint32) uint32                { return b.read16(addr) }
func (b *memoryBus) fetch32(addr uint32) uint32                { return b.read32(addr) }
func (*memoryBus) codeWindow(uint32) (mem []byte, base uint32) { return nil, 0 }

// テストのプログラムを置く場所。
const (
	testIWRAM = 0x03000000
	testROM   = 0x08000000
	testData  = testIWRAM + 0x800
)

// newTestCPU は、addr に命令 code を置き、先頭から実行する直前の CPU を作る。時刻は 0 にする。
func newTestCPU(addr uint32, thumb bool, waitcnt uint16, code ...uint32) *cpu {
	bus := &memoryBus{}
	for i, op := range code {
		if thumb {
			bus.write16(addr+uint32(i)*2, op)
		} else {
			bus.write32(addr+uint32(i)*4, op)
		}
	}
	wait := newWaitStates()
	wait.setWAITCNT(waitcnt)
	c := newCPU(bus, &clock{next: 1 << 62}, wait)
	c.thumb = thumb
	c.jump(addr)
	c.jumped = false
	c.clk.now = 0
	return c
}

// TestCPUCycles は、命令にかかるサイクル数（docs/spec/gba/cpu.md の「サイクル数」）を確かめる。
// R0 はデータの場所（IWRAM）、R1 は 1、R2 は 3 バイトぶんの値。
func TestCPUCycles(t *testing.T) {
	t.Parallel()

	const (
		thumbMOV  = 0x2300 // MOV R3,#0
		thumbLDR  = 0x6803 // LDR R3,[R0]
		thumbSTR  = 0x6003 // STR R3,[R0]
		thumbB    = 0xE000 // B（次の次の命令へ）
		prefetch  = 1 << 14
		fastest   = 1<<2 | 1<<4 // ウェイトステート 0 の待ちを N = 3、S = 1 にする
		thumbMode = true
	)
	tests := []struct {
		name    string
		addr    uint32
		thumb   bool
		waitcnt uint16
		code    []uint32
		want    int64
	}{
		{"when ALU, 1S", testIWRAM, false, 0, []uint32{0xE0833001}, 1},
		{"when condition fails, 1S", testIWRAM, false, 0, []uint32{0x05903000}, 1},
		{"when ALU shifts by register, 1S+1I", testIWRAM, false, 0, []uint32{0xE0833110}, 2},
		{"when ALU writes R15, 2S+1N", testIWRAM, false, 0, []uint32{0xE1A0F000}, 3},
		{"when B, 2S+1N", testIWRAM, false, 0, []uint32{0xEA000000}, 3},
		{"when SWI, 2S+1N", testIWRAM, false, 0, []uint32{0xEF000000}, 3},
		{"when undefined, 2S+1I+1N", testIWRAM, false, 0, []uint32{0xE7F000F0}, 4},
		{"when LDR, 1S+1N+1I", testIWRAM, false, 0, []uint32{0xE5903000}, 3},
		{"when LDR to R15, 2S+2N+1I", testIWRAM, false, 0, []uint32{0xE590F000}, 5},
		{"when STR, 2N", testIWRAM, false, 0, []uint32{0xE5803000}, 2},
		{"when LDM of 3, 3S+1N+1I", testIWRAM, false, 0, []uint32{0xE8900070}, 5},
		{"when STM of 3, 2S+2N", testIWRAM, false, 0, []uint32{0xE8800070}, 4},
		{"when SWP, 1S+2N+1I", testIWRAM, false, 0, []uint32{0xE1003091}, 4},
		{"when MUL by 1 byte, 1S+1I", testIWRAM, false, 0, []uint32{0xE0030192}, 2},
		{"when MUL by 3 bytes, 1S+3I", testIWRAM, false, 0, []uint32{0xE0030291}, 4},
		{"when MLA by 1 byte, 1S+2I", testIWRAM, false, 0, []uint32{0xE0234192}, 3},
		{"when UMULL by 1 byte, 1S+2I", testIWRAM, false, 0, []uint32{0xE0834192}, 3},
		{"when UMLAL by 1 byte, 1S+3I", testIWRAM, false, 0, []uint32{0xE0A34192}, 4},
		{"when Thumb BL, 3S+1N", testIWRAM, thumbMode, 0, []uint32{0xF000, 0xF800}, 4},

		{"when ARM in ROM, 32bit S", testROM, false, 0, []uint32{0xE0833001}, 6},
		{"when Thumb in ROM, 16bit S", testROM, thumbMode, 0, []uint32{thumbMOV}, 3},
		{"when Thumb B in ROM, 2S+1N", testROM, thumbMode, 0, []uint32{thumbB}, 11},
		{"when LDR in ROM without prefetch, next fetch is N", testROM, thumbMode, 0, []uint32{thumbLDR, thumbMOV}, 3 + 1 + 1 + 5},
		{"when STR in ROM without prefetch, next fetch is N", testROM, thumbMode, 0, []uint32{thumbSTR, thumbMOV}, 3 + 1 + 5},
		{"when faster WAITCNT, 16bit S", testROM, thumbMode, fastest, []uint32{thumbMOV}, 2},
		{"when LDR in ROM with prefetch, next fetch has no wait", testROM, thumbMode, fastest | prefetch, []uint32{thumbLDR, thumbMOV}, 2 + 1 + 1 + 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := newTestCPU(tt.addr, tt.thumb, tt.waitcnt, tt.code...)
			c.r[0], c.r[1], c.r[2] = testData, 1, 0x123456
			for range tt.code {
				c.step()
			}
			if got := c.clk.now; got != tt.want {
				t.Errorf("wrong cycles\nwant:%d\ngot :%d", tt.want, got)
			}
		})
	}
}

// TestCPURunInterrupt は、割り込みの受け付けと HALT を確かめる。
func TestCPURunInterrupt(t *testing.T) {
	t.Parallel()

	const stop = 1 // 1 サイクル進んだら止める
	type result struct {
		pc, lr, spsr uint32 // pc は次に実行する命令のアドレス
		mode         uint32
		thumb        bool
		cycles       int64
	}
	tests := []struct {
		name    string
		thumb   bool
		irqLine bool
		irqOff  bool
		halted  bool
		want    result
	}{
		{"when no request, run instruction", false, false, false, false, result{pc: testIWRAM + 4, mode: modeSystem, cycles: 1}},
		{"when request in ARM, enter IRQ", false, true, false, false, result{pc: vectorIRQ, lr: testIWRAM + 4, spsr: modeSystem, mode: modeIRQ, cycles: 3}},
		{"when request in Thumb, enter IRQ in ARM", true, true, false, false, result{pc: vectorIRQ, lr: testIWRAM + 4, spsr: modeSystem | psrT, mode: modeIRQ, cycles: 3}},
		{"when request but I is set, run instruction", false, true, true, false, result{pc: testIWRAM + 4, mode: modeSystem, cycles: 1}},
		{"when halted, do nothing", false, false, false, true, result{pc: testIWRAM, mode: modeSystem}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := newTestCPU(testIWRAM, tt.thumb, 0, 0, 0, 0)
			c.irqLine, c.irqOff, c.halted = tt.irqLine, tt.irqOff, tt.halted
			c.clk.next = stop
			c.run()

			got := result{pc: c.r[regPC] - 2*c.instructionSize(), lr: c.r[regLR], spsr: c.spsr[c.bank], mode: c.mode, thumb: c.thumb, cycles: c.clk.now}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong state\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}

// TestCPUReturnFromInterrupt は、IRQ から SUBS PC,R14,#4 で戻ると、受け付けた命令から続くことを確かめる。
func TestCPUReturnFromInterrupt(t *testing.T) {
	t.Parallel()

	for name, thumb := range map[string]bool{
		"when interrupted in ARM, resume the same instruction":   false,
		"when interrupted in Thumb, resume the same instruction": true,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			const at = testIWRAM + 0x100
			c := newTestCPU(at, thumb, 0)
			c.bus.write32(vectorIRQ, 0xE25EF004) // SUBS PC,R14,#4
			c.irqLine = true
			c.clk.next = 1
			c.run()
			c.step()

			if c.mode != modeSystem || c.thumb != thumb {
				t.Errorf("wrong mode\nwant:%#x, thumb: %v\ngot :%#x, thumb: %v", modeSystem, thumb, c.mode, c.thumb)
			}
			if got := c.r[regPC] - 2*c.instructionSize(); got != at {
				t.Errorf("wrong address\nwant:%#x\ngot :%#x", at, got)
			}
		})
	}
}

// TestCPUCodeWindow は、codeWindow の範囲の中ではそのメモリから、範囲を出たら bus から命令を読むことを確かめる。
func TestCPUCodeWindow(t *testing.T) {
	t.Parallel()

	for name, thumb := range map[string]bool{
		"when ARM leaves the window, fetch from bus":   false,
		"when Thumb leaves the window, fetch from bus": true,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			bus := &windowBus{base: testIWRAM, window: make([]byte, 12)}
			c := newCPU(bus, &clock{}, newWaitStates())
			c.thumb = thumb
			c.jump(testIWRAM + 12 - 2*c.instructionSize())
			if bus.fetches != 0 {
				t.Errorf("wrong bus fetches in the window\nwant:%d\ngot :%d", 0, bus.fetches)
			}
			c.jumped = false
			c.step()
			if bus.fetches != 1 {
				t.Errorf("wrong bus fetches out of the window\nwant:%d\ngot :%d", 1, bus.fetches)
			}
		})
	}
}

// windowBus は、base から window の大きさだけ、命令をそのまま読めるバス。
type windowBus struct {
	memoryBus
	base    uint32
	window  []byte
	fetches int
}

func (b *windowBus) codeWindow(uint32) (mem []byte, base uint32) { return b.window, b.base }

func (b *windowBus) fetch16(uint32) uint32 {
	b.fetches++
	return 0
}

func (b *windowBus) fetch32(uint32) uint32 {
	b.fetches++
	return 0
}
