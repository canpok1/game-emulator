---
paths:
  - "internal/domain/gb/ppu*.go"
---

# GB の画面（PPU）を触るときに読む仕様

画面（モードとタイミング・LCDC・STAT・STAT 割り込み・背景・ウィンドウ・スプライト・パレット）を実装・修正・レビューするときは、次の仕様要約に従う。要約と食い違う実装にしない。要約で判断がつかないときは、要約の「出典」の Pan Docs を読んで確かめる。

**作業を始める前に、Read ツールで [docs/spec/gb/ppu.md](../../docs/spec/gb/ppu.md) を読む。** 一度読んでいれば読み直さなくてよい。

- GBC（CGB モード）の部分（VRAM のバンク・背景とスプライトの属性と優先・カラーパレット・LCDC bit 0 の意味）を触るときは [docs/spec/gb/cgb.md](../../docs/spec/gb/cgb.md) も読む

GB の実装は、速くするために計算を先送りしている（`internal/domain/gb/bus_run.go`。何も起きない M サイクルは数えるだけにして、`catchUp` でまとめて計算する）。画面の 1 ドットの処理（`ppu.go` の `tick`・`drawDot`）を変えたら、同じ結果をまとめて計算する `ppu_run.go`（`tickMany`・`drawMany`・`nextChange` など）もそろえて変える。CPU に知らせるものを足したら `dotsToEvent` にも足す。食い違いは `machine_run_test.go` が、1 M サイクルずつ進めた結果と比べて見つける。
