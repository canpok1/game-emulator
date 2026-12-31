package gba

import (
	"compress/gzip"
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// arm7tdmiDir は SingleStepTests/ARM7TDMI のテストデータのフォルダ。既定は同梱した各ファイルの先頭 100 ケース（test/roms/arm7tdmi/v1/）。
// 上流の全ケースで確かめるときは -arm7tdmi-dir で上流の v1/ を指す（.json.bin と .json.bin.gz のどちらも読む）。
var arm7tdmiDir = flag.String("arm7tdmi-dir", "../../../test/roms/arm7tdmi/v1", "folder of SingleStepTests/ARM7TDMI test data")

// テストデータの形（test/roms/arm7tdmi/README.md）。
const (
	arm7Magic       = 0xD33DBAE0
	arm7StateWords  = 40
	arm7AccessWords = 6
)

// arm7State は CPU の状態。並びはテストデータと同じ。
type arm7State struct {
	R      [16]uint32
	RFIQ   [7]uint32 // R8〜R14
	RSVC   [2]uint32 // R13・R14（下の 3 つも）
	RABT   [2]uint32
	RIRQ   [2]uint32
	RUND   [2]uint32
	CPSR   uint32
	SPSR   [5]uint32 // FIQ・Supervisor・Abort・IRQ・Undefined
	Pipe   [2]uint32
	Access uint32 // 次の読み書きの種類。比べない
}

// normalize は、比べないところをそろえる。
func (s *arm7State) normalize() {
	const psrDefined = psrN | psrZ | psrC | psrV | psrI | psrF | psrT | psrMode
	s.Access = 0
	s.CPSR &= psrDefined // 使われていないビットは、テストデータでは書いた値が残るが、cpu は持たない
	// 飛び先のアドレスの、そろえるときに捨てるビットは、テストデータでは R15 に残る
	if s.CPSR&psrT != 0 {
		s.R[regPC] &^= 1
	} else {
		s.R[regPC] &^= 3
	}
}

// arm7Access は 1 回の読み書き。
type arm7Access struct {
	Kind, Size, Addr, Data uint32
}

// 読み書きの種類。
const (
	arm7Fetch = iota
	arm7Read
	arm7Write
)

func (a arm7Access) String() string {
	return fmt.Sprintf("%s%d %08X=%08X", [...]string{"fetch", "read", "write"}[a.Kind], a.Size*8, a.Addr, a.Data)
}

// arm7Case は 1 ケース。命令は addr にあり、それ以外の場所から命令を読むと、そのアドレスの値が読める。
type arm7Case struct {
	initial, final arm7State
	accesses       []arm7Access
	opcode, addr   uint32
}

// loadARM7TDMI はテストデータのファイルを読む。
func loadARM7TDMI(t *testing.T, path string) []arm7Case {
	t.Helper()

	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("failed to open arm7tdmi file: %v", err)
	}
	defer f.Close()
	var r io.Reader = f
	if strings.HasSuffix(path, ".gz") {
		zr, err := gzip.NewReader(f)
		if err != nil {
			t.Fatalf("failed to read arm7tdmi gzip; path: %v: %v", path, err)
		}
		defer zr.Close()
		r = zr
	}
	data, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("failed to read arm7tdmi file; path: %v: %v", path, err)
	}

	u32 := binary.LittleEndian.Uint32
	if magic := u32(data); magic != arm7Magic {
		t.Fatalf("wrong magic; path: %v\nwant: %#x\ngot : %#x", path, arm7Magic, magic)
	}
	cases := make([]arm7Case, u32(data[4:]))
	data = data[8:]
	for i := range cases {
		cases[i] = parseARM7Case(t, data[4:u32(data)])
		data = data[u32(data):]
	}
	return cases
}

// parseARM7Case は 1 ケースを読む。ケースは 4 つの部分からなり、どれも自分の大きさ（4 バイト）と種類（4 バイト）で始まる。
func parseARM7Case(t *testing.T, data []byte) arm7Case {
	t.Helper()

	u32 := binary.LittleEndian.Uint32
	next := func() []byte {
		part := data[8:u32(data)]
		data = data[u32(data):]
		return part
	}
	var c arm7Case
	for _, s := range []*arm7State{&c.initial, &c.final} {
		if _, err := binary.Decode(next()[:arm7StateWords*4], binary.LittleEndian, s); err != nil {
			t.Fatalf("failed to decode arm7tdmi state: %v", err)
		}
	}
	list := next()
	c.accesses = make([]arm7Access, u32(list))
	for i := range c.accesses {
		a := list[4+i*arm7AccessWords*4:]
		c.accesses[i] = arm7Access{Kind: u32(a), Size: u32(a[4:]), Addr: u32(a[8:]), Data: u32(a[12:])}
	}
	op := next()
	c.opcode, c.addr = u32(op), u32(op[4:])
	return c
}

// arm7Bus はテストデータのとおりに値を返し、読み書きを記録するメモリ。
type arm7Bus struct {
	tc  *arm7Case
	got []arm7Access
}

func (b *arm7Bus) record(kind, size, addr, data uint32) uint32 {
	b.got = append(b.got, arm7Access{Kind: kind, Size: size, Addr: addr, Data: data})
	return data
}

func (b *arm7Bus) fetch(size, addr uint32) uint32 {
	v := addr
	if addr == b.tc.addr {
		v = b.tc.opcode
	}
	if size == 2 {
		v &= 0xFFFF
	}
	return b.record(arm7Fetch, size, addr, v)
}

// read は、同じ順番の読み書きに書いてある値を返す。
func (b *arm7Bus) read(size, addr uint32) uint32 {
	var v uint32
	if i := len(b.got); i < len(b.tc.accesses) {
		v = b.tc.accesses[i].Data
	}
	return b.record(arm7Read, size, addr, v)
}

func (b *arm7Bus) fetch16(addr uint32) uint32       { return b.fetch(2, addr) }
func (b *arm7Bus) fetch32(addr uint32) uint32       { return b.fetch(4, addr) }
func (b *arm7Bus) read8(addr uint32) uint32         { return b.read(1, addr) }
func (b *arm7Bus) read16(addr uint32) uint32        { return b.read(2, addr) }
func (b *arm7Bus) read32(addr uint32) uint32        { return b.read(4, addr) }
func (b *arm7Bus) write8(addr, v uint32)            { b.record(arm7Write, 1, addr, v&0xFF) }
func (b *arm7Bus) write16(addr, v uint32)           { b.record(arm7Write, 2, addr, v&0xFFFF) }
func (b *arm7Bus) write32(addr, v uint32)           { b.record(arm7Write, 4, addr, v) }
func (*arm7Bus) codeWindow(uint32) ([]byte, uint32) { return nil, 0 }

// arm7Banks は、テストデータの SPSR の並びごとの、レジスタの実体。
var arm7Banks = [5]int{bankFIQ, bankSupervisor, bankAbort, bankIRQ, bankUndefined}

// newARM7CPU は、状態 s の CPU を作る。
func newARM7CPU(bus cpuBus, s *arm7State) *cpu {
	c := newCPU(bus, &clock{}, newWaitStates())
	// いったん User の実体で全部を入れてから、モードを変える
	c.r = s.R
	c.fiqHi = [5]uint32(s.RFIQ[:5])
	c.spLR[bankFIQ] = [2]uint32(s.RFIQ[5:])
	c.spLR[bankSupervisor], c.spLR[bankAbort] = s.RSVC, s.RABT
	c.spLR[bankIRQ], c.spLR[bankUndefined] = s.RIRQ, s.RUND
	for i, bank := range arm7Banks {
		c.spsr[bank] = s.SPSR[i]
	}
	c.pipe = s.Pipe
	c.setCPSR(s.CPSR)
	return c
}

// arm7StateOf は CPU の状態を、テストデータの形で返す。c は User の実体に切り替わる。
func arm7StateOf(c *cpu) arm7State {
	s := arm7State{CPSR: c.cpsr(), Pipe: c.pipe}
	c.setMode(modeSystem)
	s.R = c.r
	copy(s.RFIQ[:5], c.fiqHi[:])
	copy(s.RFIQ[5:], c.spLR[bankFIQ][:])
	s.RSVC, s.RABT = c.spLR[bankSupervisor], c.spLR[bankAbort]
	s.RIRQ, s.RUND = c.spLR[bankIRQ], c.spLR[bankUndefined]
	for i, bank := range arm7Banks {
		s.SPSR[i] = c.spsr[bank]
	}
	return s
}

// arm7Diff は、状態の食い違うところだけを文字列にする。
func arm7Diff(want, got *arm7State) string {
	var diffs []string
	w, g := reflect.ValueOf(want).Elem(), reflect.ValueOf(got).Elem()
	for i := range w.NumField() {
		if !w.Field(i).Equal(g.Field(i)) {
			diffs = append(diffs, fmt.Sprintf("%s: want %08X, got %08X", w.Type().Field(i).Name, w.Field(i), g.Field(i)))
		}
	}
	return strings.Join(diffs, "\n")
}

// arm7Skip は、比べないファイル（名前の拡張子より前）。
// thumb_undefined_bcc は、GBATEK で未定義の命令（$DExx）がいつも成り立つ分岐になっている。実機の動きを確かめられないので、
// cpu はほかの未定義の命令と同じ例外にしている（docs/development/roadmap.md の「GBA の既知の課題」）。
var arm7Skip = []string{"thumb_undefined_bcc"}

// arm7Unpredictable は、GBATEK で禁止されている、R15 などの使い方のケースかを返す。実機の動きがはっきりしないので比べない。
func arm7Unpredictable(name string, op uint32) bool {
	rn := op >> 16 & 0xF
	writesBack := op&(1<<24) == 0 || op&(1<<21) != 0
	switch name {
	case "arm_mul_mla", "arm_mull_mlal":
		return rn == regPC || op>>12&0xF == regPC || op>>8&0xF == regPC || op&0xF == regPC
	case "arm_swp":
		return rn == regPC
	case "arm_ldr_str_immediate_offset", "arm_ldr_str_register_offset", "arm_ldrh_strh", "arm_ldrsb_ldrsh":
		return rn == regPC && writesBack
	case "arm_ldm_stm":
		usesUserBank := op&(1<<22) != 0 && (op&(1<<20) == 0 || op&(1<<regPC) == 0)
		return op&(1<<21) != 0 && (rn == regPC || usesUserBank)
	default:
		return false
	}
}

// arm7IsMultiply は、C が壊れる（GBATEK に値の決まりが無い）掛け算かを返す。
func arm7IsMultiply(name string, op uint32) bool {
	return strings.HasPrefix(name, "arm_mul") || name == "thumb_data_proc" && op>>6 == 0b0100001101 // Thumb の MUL
}

// TestARM7TDMI は SingleStepTests/ARM7TDMI のデータで、命令を 1 つずつ確かめる（レジスタ・先読み・読み書きの順番と値）。
func TestARM7TDMI(t *testing.T) {
	t.Parallel()

	files, err := filepath.Glob(filepath.Join(*arm7tdmiDir, "*.json.bin*"))
	if err != nil || len(files) == 0 {
		t.Fatalf("failed to find arm7tdmi files; dir: %v: %v", *arm7tdmiDir, err)
	}
	for _, path := range files {
		name, _, _ := strings.Cut(filepath.Base(path), ".")
		if slices.Contains(arm7Skip, name) {
			continue
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			failed := 0
			cases := loadARM7TDMI(t, path)
			for i := range cases {
				tc := &cases[i]
				if arm7Unpredictable(name, tc.opcode) {
					continue
				}
				bus := &arm7Bus{tc: tc}
				c := newARM7CPU(bus, &tc.initial)
				c.step()

				got, want := arm7StateOf(c), tc.final
				want.normalize()
				got.normalize()
				if arm7IsMultiply(name, tc.opcode) {
					got.CPSR = got.CPSR&^psrC | want.CPSR&psrC
				}
				if got == want && slices.Equal(bus.got, tc.accesses) {
					continue
				}
				failed++
				if failed <= 3 { // 同じ命令の失敗は似ているので、最初の 3 ケースだけ出す
					t.Errorf("wrong result; case: %d, opcode: %08X, address: %08X, initial: %+X\n%s\nwant:%v\ngot :%v",
						i, tc.opcode, tc.addr, tc.initial, arm7Diff(&want, &got), tc.accesses, bus.got)
				}
			}
			if failed > 0 {
				t.Errorf("wrong results; failed: %d, cases: %d", failed, len(cases))
			}
		})
	}
}
