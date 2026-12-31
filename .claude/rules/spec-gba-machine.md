---
paths:
  - "internal/domain/gba/machine*.go"
---

# GBA の本体（部品の同期・割り込みの配線・入力）を触るときに読む仕様

本体（部品の同期・割り込みの配線・入力）を実装・修正・レビューするときは、次の仕様要約に従う。要約と食い違う実装にしない。要約で判断がつかないときは、要約の「出典」の GBATEK を読んで確かめる（読み方は [docs/spec/gba/README.md](../../docs/spec/gba/README.md#出典の読み方)）。

**作業を始める前に、Read ツールで次の要約を読む。** 一度読んでいれば読み直さなくてよい。

- [docs/spec/gba/cpu.md](../../docs/spec/gba/cpu.md#例外)（割り込みの受け付け）
- [docs/spec/gba/ppu.md](../../docs/spec/gba/ppu.md#フレームのタイミング)（フレームのタイミング、VBlank・HBlank）
- [docs/spec/gba/interrupt.md](../../docs/spec/gba/interrupt.md)（IE・IF・IME、HALT、ボタン）
- [docs/spec/gba/bios.md](../../docs/spec/gba/bios.md#カートリッジへ飛んだときの状態)（直接起動するときの状態）
