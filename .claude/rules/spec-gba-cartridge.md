---
paths:
  - "internal/domain/gba/cartridge*.go"
  - "internal/domain/gba/machine_battery.go"
---

# GBA のカートリッジを触るときに読む仕様

カートリッジを実装・修正・レビューするときは、次の仕様要約に従う。要約と食い違う実装にしない。要約で判断がつかないときは、要約の「出典」の GBATEK を読んで確かめる（読み方は [docs/spec/gba/README.md](../../docs/spec/gba/README.md#出典の読み方)）。

**作業を始める前に、Read ツールで次の要約を読む。** 一度読んでいれば読み直さなくてよい。

- [docs/spec/gba/cartridge.md](../../docs/spec/gba/cartridge.md)
