---
paths:
  - "internal/domain/nes/bus*.go"
---

# NES のバス（メモリマップ）を触るときに読む仕様

CPU・PPU のアドレス空間、ミラー、`$4000`〜`$4017` の I/O、OAMDMA を実装・修正・レビューするときは、次の仕様要約に従う。要約と食い違う実装にしない。要約で判断がつかないときは、要約の「出典」の NESdev Wiki を読んで確かめる。

**作業を始める前に、Read ツールで [docs/spec/nes/memory-map.md](../../docs/spec/nes/memory-map.md) を読む。** 一度読んでいれば読み直さなくてよい。

触るアドレスに応じて、次も読む。

- `$2000`〜`$3FFF`（PPU のレジスタ）、PPU のアドレス空間：[docs/spec/nes/ppu.md](../../docs/spec/nes/ppu.md)
- `$4000`〜`$4015`・`$4017` の書き込み（APU）：[docs/spec/nes/apu.md](../../docs/spec/nes/apu.md)
- `$4016`・`$4017` の読み出しと `$4016` の書き込み（コントローラ・ストローブ）：[docs/spec/nes/controller.md](../../docs/spec/nes/controller.md)
- NMI の受け渡し（PPU → CPU）：[docs/spec/nes/cpu.md](../../docs/spec/nes/cpu.md#割り込み)、[docs/spec/nes/ppu.md](../../docs/spec/nes/ppu.md#vblank-と-nmi)
- `$6000`〜`$FFFF`（カートリッジ）、ネームテーブルのミラーリング：[docs/spec/nes/cartridge.md](../../docs/spec/nes/cartridge.md)

PPU は計算を先送りしている（`internal/domain/nes/ppu_run.go`）。PPU の状態や、PPU から見えるもの（CHR のバンク・ミラーリング・VRAM）を、PPU のレジスタを通さずに見る・変えるコードを足すときは、その前に `catchUp` を呼ぶ。

CPU がメモリだけを読み書きするサイクルは、バスが数えるだけにして、PPU・APU の時間をあとでまとめて進める（`bus.go` の `quietCycles`・`applySkippedCycles`）。バスの読み書きの外から PPU・APU の状態を見る・変えるコードを足すときは、`catchUp` の前に `bus.applySkippedCycles` を呼ぶ。PPU・APU から CPU に知らせるものを足したら `dotsToNextEvent`・`cyclesToNextEvent` に、サイクルごとにバスがすることを足したら `canSkipCycles` にも足す。食い違いは `machine_run_test.go` が、数えるだけにしない場合と比べて見つける。

CPU が待ちループを回っているだけのあいだは、`idle_loop.go` が周回をまとめて進める。CPU の状態は `cpu` 構造体をまるごと比べるので、フィールドを足しても直さなくてよい。CPU が読み書きのほかに状態を変えるものをバスに足したら、`idleLoop` にも足す。
