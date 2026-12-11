package it_test

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
	"github.com/canpok1/game-emulator/internal/domain/nes"
)

const (
	accuracyCoinROMPath      = "../roms/accuracycoin/AccuracyCoin.nes"
	accuracyCoinExpectedPath = "../roms/accuracycoin/expected.tsv"

	// メニューが出るのを待ってから START を押す。押している RunFrame の番号（0 から数える）は nes-go の入力スクリプト
	// 「120 -」「5 START」と同じ。nes-go はスクリプトの k フレーム目を k+1 回目の描画のあとに読むので、ここでは 1 つずれる
	accuracyCoinStartFrom = 121
	accuracyCoinStartTo   = 126 // この番号の RunFrame からは離す
	// START を押すと全項目を順に実行し、約 3,600 フレームで結果の表が出る。余裕を見て nes-go と同じ 4,001 回 RunFrame する
	accuracyCoinFrames = 4001

	// 結果の表を出すときに、AccuracyCoin が実行した項目の数を数える RAM（PostAllTestTally）
	accuracyCoinTallyAddr = 0x0037
)

var updateAccuracyCoin = flag.Bool("update-accuracycoin", false, "AccuracyCoin の結果で expected.tsv を書き直す")

// accuracyCoinCase は expected.tsv の 1 行。項目ごとの結果を置く RAM のアドレスと、期待する結果。
type accuracyCoinCase struct {
	addr   uint32
	suite  string
	name   string
	result string
}

// accuracyCoinResult は RAM の結果の値を読める形にする。bit 0 が 1 なら合格、bit 1 が 1 なら不合格で、bit 2〜7 がエラーコード。
func accuracyCoinResult(v byte) string {
	switch {
	case v == 0x00:
		return "NOT_RUN"
	case v == 0xFF:
		return "SKIPPED"
	case v&0x01 == 0x01:
		return "PASS"
	default:
		return fmt.Sprintf("FAIL(%d)", v>>2)
	}
}

func readAccuracyCoinExpected(t *testing.T) []accuracyCoinCase {
	t.Helper()

	f, err := os.Open(accuracyCoinExpectedPath)
	if err != nil {
		t.Fatalf("failed to open expected; path: %v: %v", accuracyCoinExpectedPath, err)
	}
	defer func() { _ = f.Close() }()

	var cases []accuracyCoinCase
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		cols := strings.Split(line, "\t")
		if len(cols) != 4 {
			t.Fatalf("failed to parse expected, want 4 columns; line: %#v", line)
		}
		addr, err := strconv.ParseUint(strings.TrimPrefix(cols[0], "$"), 16, 16)
		if err != nil {
			t.Fatalf("failed to parse address; line: %#v: %v", line, err)
		}
		cases = append(cases, accuracyCoinCase{addr: uint32(addr), suite: cols[1], name: cols[2], result: cols[3]})
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("failed to read expected; path: %v: %v", accuracyCoinExpectedPath, err)
	}
	return cases
}

func writeAccuracyCoinExpected(t *testing.T, cases []accuracyCoinCase) {
	t.Helper()

	var b strings.Builder
	b.WriteString("# AccuracyCoin の項目ごとの結果（test/it/accuracycoin_test.go が比べる）\n")
	b.WriteString("# 列: 結果を置く RAM のアドレス、ページ、項目名、結果（PASS / FAIL(エラーコード) / SKIPPED / NOT_RUN）\n")
	b.WriteString("# エミュレータを直して結果が変わったら go test ./test/it/ -run TestAccuracyCoin -update-accuracycoin で書き直す\n")
	for _, c := range cases {
		fmt.Fprintf(&b, "$%04X\t%s\t%s\t%s\n", c.addr, c.suite, c.name, c.result)
	}
	if err := os.WriteFile(accuracyCoinExpectedPath, []byte(b.String()), 0o644); err != nil {
		t.Fatalf("failed to write expected; path: %v: %v", accuracyCoinExpectedPath, err)
	}
}

// runAccuracyCoin は AccuracyCoin でメニューから START を押して全項目を実行し、RAM を読めるようにして返す。
func runAccuracyCoin(t *testing.T) machine.MemoryReader {
	t.Helper()

	rom, err := os.ReadFile(accuracyCoinROMPath)
	if err != nil {
		t.Fatalf("failed to read ROM; path: %v: %v", accuracyCoinROMPath, err)
	}
	m, err := nes.Factory{}.New(rom, machine.Options{})
	if err != nil {
		t.Fatalf("failed to create NES; path: %v: %v", accuracyCoinROMPath, err)
	}
	for i := range accuracyCoinFrames {
		var in machine.Input
		if i >= accuracyCoinStartFrom && i < accuracyCoinStartTo {
			in.Pads[0] = machine.Buttons(machine.ButtonStart)
		}
		m.RunFrame(in)
	}
	mem, ok := m.(machine.MemoryReader)
	if !ok {
		t.Fatalf("failed to read memory, NES is not machine.MemoryReader")
	}
	return mem
}

// TestAccuracyCoin は、精度テスト ROM の AccuracyCoin で全項目を実行し、項目ごとの結果が expected.tsv と同じか確かめる。
// 不合格の項目も含めて今の結果を固定し、直して合格が増えたときや、別の変更で合格だった項目が落ちたときに気づけるようにする。
func TestAccuracyCoin(t *testing.T) {
	t.Parallel()

	cases := readAccuracyCoinExpected(t)
	mem := runAccuracyCoin(t)

	// 全項目を実行し終えて結果の表が出ていることを先に確かめる（入力が効かない・フレームが足りないときに、
	// 「全項目が不一致」になることや、-update-accuracycoin で未実行の結果を書いてしまうことを防ぐ）。
	// -update-accuracycoin は expected.tsv の行の結果だけを書き直す。ROM を更新して項目が増減したら、先に行を直す
	if tally := int(mem.ReadMemory(accuracyCoinTallyAddr)); tally != len(cases) {
		t.Fatalf("wrong number of tests run, result table is not shown\nwant:%v\ngot :%v", len(cases), tally)
	}

	got := make([]accuracyCoinCase, len(cases))
	passed := 0
	for i, c := range cases {
		got[i] = c
		got[i].result = accuracyCoinResult(mem.ReadMemory(c.addr))
		if got[i].result == "NOT_RUN" {
			t.Fatalf("failed to run all tests, a test is not run; test: %v / %v ($%04X)", c.suite, c.name, c.addr)
		}
		if got[i].result == "PASS" {
			passed++
		}
	}
	t.Logf("AccuracyCoin: %d / %d passed", passed, len(cases))

	if *updateAccuracyCoin {
		writeAccuracyCoinExpected(t, got)
		return
	}

	for i, c := range cases {
		// 名前に期待する結果や「/」を入れない（書き直しても名前が変わらず、-run で 1 項目を選べるように）
		t.Run(fmt.Sprintf("when $%04X %v %v, result matches expected", c.addr, c.suite, c.name), func(t *testing.T) {
			t.Parallel()

			if got[i].result != c.result {
				t.Errorf("wrong result ($%04X)\nwant:%v\ngot :%v", c.addr, c.result, got[i].result)
			}
		})
	}
}
