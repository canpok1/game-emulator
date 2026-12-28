---
paths:
  - "internal/domain/nes/machine*.go"
  - "internal/domain/nes/idle_loop*.go"
---

# NES の本体（部品の同期・割り込みの配線・入力）を触るときに読む仕様

CPU・PPU・APU を進める順番、割り込みの配線、コントローラへの入力の渡し方を実装・修正・レビューするときは、次の仕様要約に従う。要約と食い違う実装にしない。要約で判断がつかないときは、要約の「出典」の NESdev Wiki を読んで確かめる。

**作業を始める前に、Read ツールで次の要約を読む。** 一度読んでいれば読み直さなくてよい。

- [docs/spec/nes/cpu.md](../../docs/spec/nes/cpu.md#割り込み)（割り込みの受け付け）
- [docs/spec/nes/ppu.md](../../docs/spec/nes/ppu.md#vblank-と-nmi)（VBlank と NMI、フレームのタイミング）
- [docs/spec/nes/apu.md](../../docs/spec/nes/apu.md#フレームカウンタ4017)（フレーム IRQ）
- [docs/spec/nes/controller.md](../../docs/spec/nes/controller.md)（コントローラ）
- [docs/spec/nes/ppu.md](../../docs/spec/nes/ppu.md#画面の端オーバースキャン)（画面の端。ウィンドウに出す範囲 `visibleRect` の根拠）

nes-go から引き継いだ、実機とのずれは [docs/development/roadmap.md](../../docs/development/roadmap.md#既知の課題) の「本体（CPU・PPU・APU の同期）」と「CPU」にある。移植が終わったので、小さいものから直している。

PPU は計算を先送りしている（`internal/domain/nes/ppu_run.go`）。PPU の状態や、PPU から見えるもの（CHR のバンク・ミラーリング・VRAM）を、PPU のレジスタを通さずに見る・変えるコードを足すときは、その前に `catchUp` を呼ぶ。

CPU がメモリだけを読み書きするサイクルは、バスが数えるだけにして、PPU・APU の時間をあとでまとめて進める（`bus.go` の `quietCycles`・`applySkippedCycles`）。バスの読み書きの外から PPU・APU の状態を見る・変えるコードを足すときは、`catchUp` の前に `bus.applySkippedCycles` を呼ぶ。PPU・APU から CPU に知らせるものを足したら `dotsToNextEvent`・`cyclesToNextEvent` に、サイクルごとにバスがすることを足したら `canSkipCycles` にも足す。食い違いは `machine_run_test.go` が、数えるだけにしない場合と比べて見つける。

CPU が待ちループを回っているだけのあいだは、`idle_loop.go` が周回をまとめて進める。CPU の状態は `cpu` 構造体をまるごと比べるので、フィールドを足しても直さなくてよい。CPU が読み書きのほかに状態を変えるものをバスに足したら、`idleLoop` にも足す。
