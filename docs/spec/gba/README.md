# GBA の仕様要約

GBA（ゲームボーイアドバンス）を実装・レビューするときに参照する仕様の要約。一次情報は [GBATEK](https://problemkaputt.de/gbatek.htm) で、各節の「出典」に元の節へのリンクを書いてある。

CPU・メモリ・割り込み・タイマー・DMA・画面・音・セーブを動かすのに要る点に絞っている。網羅はしていないので、ここに無いこと・ここの記述で判断がつかないことは出典を読む。書き方のルールは [docs/spec/README.md](../README.md#書き方のルール) にある。

## 部品ごとの要約

| ドキュメント | 内容 | 主に関係するコード |
|---|---|---|
| [cpu.md](./cpu.md) | CPU（ARM7TDMI）：動作モードとレジスタ、CPSR・SPSR、条件、例外、先読みと R15、アドレスのずれ、サイクル数 | `internal/domain/gba/cpu*.go` |
| [cpu-arm.md](./cpu-arm.md) | 32 ビットの ARM 命令の形と動き | `internal/domain/gba/cpu_arm*.go` |
| [cpu-thumb.md](./cpu-thumb.md) | 16 ビットの Thumb 命令の形と動き | `internal/domain/gba/cpu_thumb*.go` |
| [memory-map.md](./memory-map.md) | アドレス空間、ミラー、バスの幅と待ち、WAITCNT と先読み、使われていない場所の読み出し、画面用メモリへの 8 ビットの書き込み、I/O レジスタの一覧 | `internal/domain/gba/bus*.go` |
| [ppu.md](./ppu.md) | 画面：フレームのタイミング、DISPCNT・DISPSTAT・VCOUNT、背景（タイル・回転と拡大縮小・ビットマップ）、スプライト、ウィンドウ、モザイク、特殊効果、パレットと色 | `internal/domain/gba/ppu*.go` |
| [apu.md](./apu.md) | 音：チャンネル 1〜4、DMA の音（FIFO）、音量と足し方 | `internal/domain/gba/apu*.go` |
| [timer.md](./timer.md) | タイマー 4 本 | `internal/domain/gba/timer*.go` |
| [dma.md](./dma.md) | DMA 4 本 | `internal/domain/gba/dma*.go` |
| [interrupt.md](./interrupt.md) | IE・IF・IME、BIOS の割り込み処理、HALT・STOP、ボタン（KEYINPUT・KEYCNT） | `internal/domain/gba/interrupt*.go`・`keypad*.go` |
| [bios.md](./bios.md) | BIOS の役割、SWI の一覧、ROM へ飛んだ直後の状態、読み出しの保護 | `internal/domain/gba/bios*.go` |
| [cartridge.md](./cartridge.md) | ROM のヘッダと大きさ、セーブ（SRAM・Flash・EEPROM） | `internal/domain/gba/cartridge*.go` |

本体（`machine*.go`）は部品を同期させ、割り込みと入力を配線する。`.claude/rules/spec-gba-*.md` の `paths` は、GBA の実装のファイル名に合わせてある。

## 出典の読み方

GBATEK は 1 ページに全部の節があり、とても長い。`problemkaputt.de` に届かない環境では、同じ文書を Markdown にした [mgba-emu/gbatek の gba.md](https://raw.githubusercontent.com/mgba-emu/gbatek/master/gba.md)（no$gba 3.06 のもの）で読める。リンクの `#gbamemorymap` のような名前は、この Markdown の中の `<a name="...">` と同じ。この要約は Markdown 版を読んで書いた。

GBATEK に無い・はっきりしない細かい動きは、テスト（[testing.md](../../development/testing.md)）の期待値に合わせ、そのことを要約に書く。

## GB・NES とちがうところ

- **CPU は 32 ビットで、命令の形が 2 種類ある。** ARM（32 ビット）と Thumb（16 ビット）を `BX` で行き来する（[cpu.md](./cpu.md#cpsr)）
- **時間の単位は CPU の 1 サイクル（16.78 MHz）。** 画面の 1 ドットは 4 サイクル、1 フレームは 280896 サイクル（[ppu.md](./ppu.md#フレームのタイミング)）
- **メモリの場所ごとに、読み書きにかかるサイクル数が違う**（[memory-map.md](./memory-map.md#バスの幅とサイクル数)）
- **BIOS がゲームの実行中も使われる。** 割り込みは必ず BIOS を通り、割り算や展開などの関数を `SWI` で呼ぶ（[bios.md](./bios.md)）
- **画面が使っているあいだも VRAM などを読み書きできる。** 値は失われず、1 サイクル待つだけ（[memory-map.md](./memory-map.md#バスの幅とサイクル数)）
- **C フラグは借りが無いとき 1**（6502 と同じ、GB と逆）
- 割り込みの要求（IF）は、**1 を書いて消す**（[interrupt.md](./interrupt.md#ieifime)）
