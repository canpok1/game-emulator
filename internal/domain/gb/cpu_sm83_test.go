package gb

import (
	"compress/gzip"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// sm83Dir は SingleStepTests/sm83 のテストデータのフォルダ。既定は同梱した各オペコードの先頭 100 ケース（test/roms/sm83/）。
// 上流の全ケース（v1/*.json）で確かめるときは -sm83-dir で上流のフォルダを指す（.json と .json.gz のどちらも読む）。
var sm83Dir = flag.String("sm83-dir", "../../../test/roms/sm83/v1", "folder of SingleStepTests/sm83 test data")

// sm83Skip は比べないオペコード（ファイル名の拡張子より前）。
// HALT と STOP は、sm83 のデータが割り込みもジョイパッドも無い独自の前提で作られているので、Pan Docs に沿って割り込み・ジョイパッドと一緒に確かめる。
var sm83Skip = []string{"10", "76"}

// sm83State は sm83 のテストの CPU とメモリの状態。
type sm83State struct {
	PC  uint16   `json:"pc"`
	SP  uint16   `json:"sp"`
	A   byte     `json:"a"`
	B   byte     `json:"b"`
	C   byte     `json:"c"`
	D   byte     `json:"d"`
	E   byte     `json:"e"`
	F   byte     `json:"f"`
	H   byte     `json:"h"`
	L   byte     `json:"l"`
	IME byte     `json:"ime"`
	EI  byte     `json:"ei"` // 1 なら EI の効果が 1 命令遅れて残っている（この命令のあとで IME が 1 になる）
	RAM [][2]int `json:"ram"`
}

// sm83Case は sm83 のテストの 1 ケース。Cycles は M サイクルごとの [アドレス, 値, 種類]（種類は "r-m" 読み出し・"-wm" 書き込み・"---" 何もしない）。
type sm83Case struct {
	Name    string    `json:"name"`
	Initial sm83State `json:"initial"`
	Final   sm83State `json:"final"`
	Cycles  [][3]any  `json:"cycles"`
}

// sm83Bus は 64KB がすべて RAM のバス。M サイクルごとの読み書きを記録する。
type sm83Bus struct {
	mem    [0x10000]byte
	cycles []string // M サイクルごとに "r-m addr val"・"-wm addr val"・"---"
}

func (b *sm83Bus) read(addr uint16) byte {
	v := b.mem[addr]
	b.cycles = append(b.cycles, fmt.Sprintf("r-m %d %d", addr, v))
	return v
}

func (b *sm83Bus) write(addr uint16, data byte) {
	b.mem[addr] = data
	b.cycles = append(b.cycles, fmt.Sprintf("-wm %d %d", addr, data))
}

func (b *sm83Bus) idle() {
	b.cycles = append(b.cycles, "---")
}

// sm83Files は sm83Dir のテストデータのファイルを返す。
func sm83Files(t *testing.T) []string {
	t.Helper()

	var files []string
	for _, pattern := range []string{"*.json", "*.json.gz"} {
		m, err := filepath.Glob(filepath.Join(*sm83Dir, pattern))
		if err != nil {
			t.Fatalf("failed to list sm83 files: %v", err)
		}
		files = append(files, m...)
	}
	if len(files) == 0 {
		t.Fatalf("no sm83 files; dir: %v", *sm83Dir)
	}
	slices.Sort(files)
	return files
}

// loadSM83 は sm83 のテストデータのファイル（.json か .json.gz）を読む。
func loadSM83(t *testing.T, path string) []sm83Case {
	t.Helper()

	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("failed to open sm83 file: %v", err)
	}
	defer f.Close()
	var cases []sm83Case
	if strings.HasSuffix(path, ".gz") {
		zr, err := gzip.NewReader(f)
		if err != nil {
			t.Fatalf("failed to read sm83 gzip; path: %v: %v", path, err)
		}
		defer zr.Close()
		err = json.NewDecoder(zr).Decode(&cases)
		if err != nil {
			t.Fatalf("failed to decode sm83 file; path: %v: %v", path, err)
		}
		return cases
	}
	if err := json.NewDecoder(f).Decode(&cases); err != nil {
		t.Fatalf("failed to decode sm83 file; path: %v: %v", path, err)
	}
	return cases
}

// runSM83 は 1 ケースを実行し、食い違いの説明を返す（無ければ空）。
func runSM83(tc sm83Case) []string {
	bus := &sm83Bus{}
	for _, m := range tc.Initial.RAM {
		bus.mem[m[0]] = byte(m[1])
	}
	in := tc.Initial
	c := &cpu{
		a: in.A, f: in.F, b: in.B, c: in.C, d: in.D, e: in.E, h: in.H, l: in.L,
		sp: in.SP, pc: in.PC, ime: in.IME == 1, bus: bus,
	}
	if in.EI == 1 {
		c.eiDelay = 1
	}
	c.step()

	want := tc.Final
	got := sm83State{
		PC: c.pc, SP: c.sp, A: c.a, B: c.b, C: c.c, D: c.d, E: c.e, F: c.f, H: c.h, L: c.l,
		IME: boolByte(c.ime), EI: boolByte(c.eiDelay > 0),
	}
	var diffs []string
	regs := []struct {
		name      string
		want, got int
	}{
		{"pc", int(want.PC), int(got.PC)}, {"sp", int(want.SP), int(got.SP)},
		{"a", int(want.A), int(got.A)}, {"f", int(want.F), int(got.F)},
		{"b", int(want.B), int(got.B)}, {"c", int(want.C), int(got.C)},
		{"d", int(want.D), int(got.D)}, {"e", int(want.E), int(got.E)},
		{"h", int(want.H), int(got.H)}, {"l", int(want.L), int(got.L)},
		{"ime", int(want.IME), int(got.IME)}, {"ei", int(want.EI), int(got.EI)},
	}
	for _, r := range regs {
		if r.want != r.got {
			diffs = append(diffs, fmt.Sprintf("%s: want %#x, got %#x", r.name, r.want, r.got))
		}
	}
	for _, m := range want.RAM {
		if got := bus.mem[m[0]]; got != byte(m[1]) {
			diffs = append(diffs, fmt.Sprintf("ram %#04x: want %#02x, got %#02x", m[0], m[1], got))
		}
	}
	wantCycles := make([]string, len(tc.Cycles))
	for i, cy := range tc.Cycles {
		// 何もしないサイクルのアドレス・値はバスに残っているものなので比べない
		if kind, _ := cy[2].(string); kind == "---" {
			wantCycles[i] = kind
		} else {
			wantCycles[i] = fmt.Sprintf("%v %v %v", kind, cy[0], cy[1])
		}
	}
	if !slices.Equal(wantCycles, bus.cycles) {
		diffs = append(diffs, fmt.Sprintf("cycles:\nwant:%v\ngot :%v", wantCycles, bus.cycles))
	}
	return diffs
}

func boolByte(b bool) byte {
	if b {
		return 1
	}
	return 0
}

// TestSM83 は SingleStepTests/sm83 のデータで、命令を 1 つずつ確かめる（レジスタ・メモリ・M サイクルごとのバスの読み書き）。
func TestSM83(t *testing.T) {
	t.Parallel()

	for _, path := range sm83Files(t) {
		op := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(path), ".gz"), ".json")
		if slices.Contains(sm83Skip, op) {
			continue
		}
		t.Run(op, func(t *testing.T) {
			t.Parallel()

			failed := 0
			for _, tc := range loadSM83(t, path) {
				diffs := runSM83(tc)
				if len(diffs) == 0 {
					continue
				}
				failed++
				// 同じ命令の失敗は似ているので、最初の 3 ケースだけ詳しく出す
				if failed <= 3 {
					t.Errorf("wrong result; case: %v\n%v", tc.Name, strings.Join(diffs, "\n"))
				}
			}
			if failed > 3 {
				t.Errorf("%d cases failed in total", failed)
			}
		})
	}
}
