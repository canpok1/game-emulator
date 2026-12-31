---
paths:
  - "internal/domain/gba/cpu*.go"
---

# GBA のCPU（命令・フラグ・例外・サイクル数）を触るときに読む仕様

CPU（命令・フラグ・例外・サイクル数）を実装・修正・レビューするときは、次の仕様要約に従う。要約と食い違う実装にしない。要約で判断がつかないときは、要約の「出典」の GBATEK を読んで確かめる（読み方は [docs/spec/gba/README.md](../../docs/spec/gba/README.md#出典の読み方)）。

**作業を始める前に、Read ツールで次の要約を読む。** 一度読んでいれば読み直さなくてよい。

- [docs/spec/gba/cpu.md](../../docs/spec/gba/cpu.md)（レジスタ・例外・先読み・ずれたアドレス・サイクル数）
- ARM 命令（`cpu_arm*.go`）を触るときは [docs/spec/gba/cpu-arm.md](../../docs/spec/gba/cpu-arm.md)
- Thumb 命令（`cpu_thumb*.go`）を触るときは [docs/spec/gba/cpu-thumb.md](../../docs/spec/gba/cpu-thumb.md)
