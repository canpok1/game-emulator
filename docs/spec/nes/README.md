# NES の仕様要約

NES（NTSC 版ファミコン）を実装・レビューするときに参照する仕様の要約。一次情報は [NESdev Wiki](https://www.nesdev.org/wiki/NES_reference_guide) で、各節の「出典」に元のページを書いてある。

実装でまちがえやすい点と、マッパー0・マッパー1（MMC1）の市販ゲームを動かすのに要る点に絞っている。網羅はしていないので、ここに無いこと・ここの記述で判断がつかないことは出典のページを読む。書き方のルールは [docs/spec/README.md](../README.md#書き方のルール) にある。

## 部品ごとの要約

| ドキュメント | 内容 | 主に関係するコード |
|---|---|---|
| [cpu.md](./cpu.md) | CPU（2A03 の 6502 部分）：レジスタ、フラグ、アドレッシングモード、サイクル数、割り込み | `internal/domain/nes/cpu*.go` |
| [ppu.md](./ppu.md) | PPU（2C02）：レジスタ `$2000`〜`$2007`、内部レジスタ v / t / x / w、スクロール、フレームのタイミング、描画、スプライト、スプライト0ヒット、パレット | `internal/domain/nes/ppu*.go` |
| [apu.md](./apu.md) | APU：レジスタ `$4000`〜`$4017`、フレームカウンタ、長さカウンタ、矩形波・エンベロープ・スイープ・三角波・ノイズ・DMC・ミキサー | `internal/domain/nes/apu*.go` |
| [memory-map.md](./memory-map.md) | CPU と PPU のアドレス空間、ミラー、割り込みベクタ、OAMDMA | `internal/domain/nes/bus*.go` |
| [cartridge.md](./cartridge.md) | iNES ファイル形式、マッパー0（NROM）、マッパー1（MMC1・SUROM）、ネームテーブルのミラーリング | `internal/domain/nes/cartridge*.go` |
| [controller.md](./controller.md) | 標準コントローラ（`$4016` / `$4017`） | `internal/domain/nes/controller*.go` |

本体（`machine*.go`）は CPU・PPU・APU を同期させ、割り込みと入力を配線する。開くと cpu.md・ppu.md・apu.md・controller.md の関係する節を読むよう指示される（`.claude/rules/spec-nes-machine.md`）。

バスはアドレスごとに複数の要約にまたがる。`bus*.go` を開いたときは memory-map.md を読むよう指示され、そこから触るアドレスに応じた要約へ案内する（`.claude/rules/spec-nes-memory-map.md`）。

## マッパー0の市販ゲームで特に効く点

ここをまちがえると起動しない・表示が崩れる・先へ進まない。

- PPUADDR（`$2006`）とPPUDATA（`$2007`）のアドレスは 14 ビット（[ppu.md](./ppu.md#ppuaddr2006と-ppudata2007)）
- PPUDATA の読み出しは1回遅れのバッファを返す（[ppu.md](./ppu.md#ppuaddr2006と-ppudata2007)）
- スプライト0ヒットでステータスバーとスクロール面を分ける（[ppu.md](./ppu.md#スプライト0ヒット)）。フラグが立たないとゲームが先へ進まない
- 画面の途中で PPUSCROLL / PPUCTRL を書いて横スクロールを変える。v / t / x / w の更新規則とタイミングが要る（[ppu.md](./ppu.md#内部レジスタ-v--t--x--w)）
- ネームテーブルのミラーリングを iNES ヘッダの flags 6 から決める（[cartridge.md](./cartridge.md#ネームテーブルのミラーリング)）
- NMI（VBlank の開始）で毎フレームの処理を回す（[ppu.md](./ppu.md#vblank-と-nmi)、[cpu.md](./cpu.md#割り込み)）
- OAMDMA（`$4014`）でスプライトを毎フレーム転送する（[memory-map.md](./memory-map.md#oamdma4014)）
- コントローラの読み方（[controller.md](./controller.md)）
- 効果音と BGM に APU を使う。音が出なくてもゲームは進むが、`$4015` の読み出しやフレーム IRQ の扱いをまちがえると止まることがある（[apu.md](./apu.md)）

## NES に固有の書き方

- NTSC 版を前提にする。PAL 版などとの違いは要るときだけ書く
- 出典に書いていないこと（エミュレータでの実装の工夫）は「実装メモ」として分けて書き、仕様と混ぜない
