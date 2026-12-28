---
paths:
  - "internal/domain/nes/ppu*.go"
---

# NES の PPU を触るときに読む仕様

PPU（レジスタ `$2000`〜`$2007`、内部レジスタ v / t / x / w、スクロール、フレームのタイミング、描画、スプライト、スプライト0ヒット、パレット）を実装・修正・レビューするときは、次の仕様要約に従う。要約と食い違う実装にしない。要約で判断がつかないときは、要約の「出典」の NESdev Wiki を読んで確かめる。

**作業を始める前に、Read ツールで [docs/spec/nes/ppu.md](../../docs/spec/nes/ppu.md) を読む。** 一度読んでいれば読み直さなくてよい。

PPU の 1 ドットの処理（`ppu.go` の `step` から呼ぶもの）を変えたら、同じ結果をまとめて計算する `ppu_run.go`（`stepMany`・`stepTile` など）と、画面を使わないフレームで色を決めずに進める `ppu_hidden.go`（`stepHiddenLine`）もそろえて変える。CPU に知らせるものを足したら `dotsToNextEvent` に、遅れて効くものを足したら `settled` にも足す。PPU の状態を CPU 側から直接見る・変えるコードを足すときは、その前に `catchUp` を呼ぶ。食い違いは `ppu_run_test.go`・`ppu_hidden_test.go` が 1 ドットずつ進めた結果と比べて見つける。
