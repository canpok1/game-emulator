---
paths:
  - "internal/domain/nes/cartridge*.go"
  - "internal/domain/nes/machine_battery*.go"
---

# NES のカートリッジ（iNES・マッパー）を触るときに読む仕様

iNES ヘッダの解析、PRG-ROM / CHR-ROM の配置、マッパー0（NROM）・マッパー1（MMC1）、ネームテーブルのミラーリングを実装・修正・レビューするときは、次の仕様要約に従う。要約と食い違う実装にしない。要約で判断がつかないときは、要約の「出典」の NESdev Wiki を読んで確かめる。

**作業を始める前に、Read ツールで [docs/spec/nes/cartridge.md](../../docs/spec/nes/cartridge.md) を読む。** 一度読んでいれば読み直さなくてよい。

市販ゲームの ROM とその中身は、テストのデータにもドキュメントにも入れない。テストのヘッダはテストの中で組み立てる。

PPU は計算を先送りしている（`internal/domain/nes/ppu_run.go`）。PPU の状態や、PPU から見えるもの（CHR のバンク・ミラーリング・VRAM）を、PPU のレジスタを通さずに見る・変えるコードを足すときは、その前に `catchUp` を呼ぶ。PPU のアドレスバスを見張るマッパー（MMC3 の IRQ など）を足すときは、タイルの取得を省く `ppu_hidden.go` も見直す。
