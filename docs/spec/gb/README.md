# GB の仕様要約

GB（白黒のゲームボーイ、DMG）を実装・レビューするときに参照する仕様の要約。一次情報は [Pan Docs](https://gbdev.io/pandocs/) で、各節の「出典」に元のページを書いてある。命令ごとの細かい動きは [gbz80(7)](https://rgbds.gbdev.io/docs/gbz80.7) と [opcode の表](https://gbdev.io/gb-opcodes/optables/) も使う。

白黒の GB 用の市販ソフトを動かすのに要る点に絞っている。GBC（カラー）で増えるものは [cgb.md](./cgb.md) にまとめ、部品ごとの要約には DMG のことだけを書く。SGB の機能は書いていない。網羅はしていないので、ここに無いこと・ここの記述で判断がつかないことは出典のページを読む。書き方のルールは [docs/spec/README.md](../README.md#書き方のルール) にある。

## 部品ごとの要約

| ドキュメント | 内容 | 主に関係するコード |
|---|---|---|
| [cpu.md](./cpu.md) | CPU（SM83）：レジスタ、フラグ、命令の形、サイクル数、割り込み、HALT・STOP、電源投入時のレジスタ | `internal/domain/gb/cpu*.go` |
| [ppu.md](./ppu.md) | 画面：フレームのタイミングとモード、LCDC・STAT・LY・LYC、STAT 割り込み、タイル、背景とスクロール、ウィンドウ、OAM、パレット、Pixel FIFO | `internal/domain/gb/ppu*.go` |
| [apu.md](./apu.md) | 音：全体のレジスタ、DIV-APU、トリガー・長さ・エンベロープ・周期、CH1〜CH4、DAC とミキサー | `internal/domain/gb/apu*.go` |
| [timer.md](./timer.md) | タイマー：システムカウンタと DIV、TIMA・TMA・TAC、あふれたときの遅れ | `internal/domain/gb/timer*.go` |
| [joypad.md](./joypad.md) | ジョイパッド：JOYP、ジョイパッド割り込み | `internal/domain/gb/joypad*.go` |
| [memory-map.md](./memory-map.md) | アドレス空間、I/O レジスタ、シリアル転送、OAM DMA、VRAM・OAM を読み書きできる時間、電源投入時の I/O レジスタ | `internal/domain/gb/bus*.go`・`serial*.go` |
| [cartridge.md](./cartridge.md) | ヘッダ、GBC 専用の見分け方、ROM だけ・MBC1・MBC3（時計）・MBC5 | `internal/domain/gb/cartridge*.go` |
| [cgb.md](./cgb.md) | GBC で増えるもの：CGB モードと互換モード、WRAM・VRAM のバンク、背景とスプライトの属性と優先、カラーパレット、VRAM への DMA、倍速モード、増えるレジスタ、電源投入時の値 | 上の部品のうち GBC の部分（`bus*.go`・`ppu*.go`・`cpu*.go`・`timer*.go`・`machine*.go` など） |

本体（`machine*.go`）は CPU・PPU・APU・タイマーを M サイクル単位で同期させ、割り込みと入力を配線する。開くと cpu.md・ppu.md・apu.md・timer.md・joypad.md・memory-map.md の関係する節を読むよう指示される（`.claude/rules/spec-gb-machine.md`）。

`.claude/rules/spec-gb-*.md` の `paths` は、GB の実装のファイル名（`internal/domain/gb/<部品>*.go`。まだ無い部品は、置く予定の名前）に合わせてある。

GBC の部分は部品をまたぐので、各部品のルールが cgb.md の関係する節を示す。

バスはアドレスごとに複数の要約にまたがる。`bus*.go` を開いたときは memory-map.md を読むよう指示され、そこから触るアドレスに応じた要約へ案内する（`.claude/rules/spec-gb-memory-map.md`）。

## NES とちがうところ

NES の実装に慣れていると取り違えやすい点。

- **起動 ROM がある。** 実機は本体の起動 ROM がロゴを出してから `$0100` に飛ぶ。起動 ROM が終わった直後のレジスタと I/O の値が決まっている（[cpu.md](./cpu.md#電源投入起動-rom-のあと)、[memory-map.md](./memory-map.md#電源投入時の-io-レジスタ)）
- **ROM のファイルに別のヘッダが無い。** 種類は ROM の中の `$0147` で決まる（[cartridge.md](./cartridge.md#ヘッダ)）
- **時間の単位は M サイクル（4 ドット）。** PPU の 1 ドットはマスタークロック 1 回で、CPU の 1 M サイクルに PPU は 4 ドット進む
- **フレームは約 59.73 fps。** 1 フレームは 70224 ドット（[ppu.md](./ppu.md#フレームのタイミング)）
- **割り込みは 5 種類で、IE と IF と IME で受け付けを決める。** NES の NMI のように止められない割り込みは無い（[cpu.md](./cpu.md#割り込み)）
- **C フラグは借りがあると 1**（6502 と逆）
- **ボタンは押していると 0**（[joypad.md](./joypad.md)）

## 白黒の市販ソフトで特に効く点

ここをまちがえると起動しない・表示が崩れる・先へ進まない。

- `HALT` と割り込みで待つ作りが多い。IME・IE・IF と `EI` の 1 命令の遅れ、HALT のバグ（[cpu.md](./cpu.md#halt)）
- VBlank 割り込みと STAT 割り込み（LYC = LY・モード 0）でラインの途中に SCX・SCY・LCDC を書き換える（[ppu.md](./ppu.md#stat-割り込み)）
- OAM DMA を HRAM から実行し、終わるまで HRAM で待つ（[memory-map.md](./memory-map.md#oam-dmaff46)）
- ウィンドウを画面の下や上の欄に使う。ウィンドウのライン番号は LY と別に数える（[ppu.md](./ppu.md#ウィンドウwy-ff4awx-ff4b)）
- MBC1 のバンクの読み替え（0 → 1、`$20` → `$21`）とモード（[cartridge.md](./cartridge.md#mbc1)）
- 電池付き RAM は `$0000`〜`$1FFF` に `$0A` を書いてから使う（[cartridge.md](./cartridge.md#共通)）

出典: [Reducing Power Consumption](https://gbdev.io/pandocs/Reducing_Power_Consumption.html#using-the-halt-instruction)（HALT で待つ）、[Interrupt Sources](https://gbdev.io/pandocs/Interrupt_Sources.html#using-the-stat-interrupt)（STAT 割り込みの使いみち）、[OAM DMA Transfer](https://gbdev.io/pandocs/OAM_DMA_Transfer.html#best-practices)
