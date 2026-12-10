---
paths:
  - "internal/domain/nes/cpu*.go"
---

# NES の CPU を触るときに読む仕様

CPU（命令・フラグ・アドレッシングモード・サイクル数・割り込み）を実装・修正・レビューするときは、次の仕様要約に従う。要約と食い違う実装にしない。要約で判断がつかないときは、要約の「出典」の NESdev Wiki を読んで確かめる。

**作業を始める前に、Read ツールで [docs/spec/nes/cpu.md](../../docs/spec/nes/cpu.md) を読む。** 一度読んでいれば読み直さなくてよい。

- 割り込みの発生元（PPU の NMI、APU のフレーム IRQ）を触るときは [docs/spec/nes/ppu.md](../../docs/spec/nes/ppu.md#vblank-と-nmi) と [docs/spec/nes/apu.md](../../docs/spec/nes/apu.md#フレームカウンタ4017) も読む
