---
paths:
  - "internal/domain/gba/interrupt*.go"
  - "internal/domain/gba/keypad*.go"
---

# GBA の割り込み・HALT・ボタンを触るときに読む仕様

割り込み・HALT・ボタンを実装・修正・レビューするときは、次の仕様要約に従う。要約と食い違う実装にしない。要約で判断がつかないときは、要約の「出典」の GBATEK を読んで確かめる（読み方は [docs/spec/gba/README.md](../../docs/spec/gba/README.md#出典の読み方)）。

**作業を始める前に、Read ツールで次の要約を読む。** 一度読んでいれば読み直さなくてよい。

- [docs/spec/gba/interrupt.md](../../docs/spec/gba/interrupt.md)
