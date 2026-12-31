# メモリマップ

アドレスは 32 ビットだが、上位 4 ビットは使われない（`$10000000` 以上には何も無い）。

出典: [GBA Memory Map](https://problemkaputt.de/gbatek.htm#gbamemorymap)

## アドレス空間

| アドレス | 中身 | 大きさ | ミラー |
|---|---|---|---|
| `$00000000` | BIOS | 16KB | 無し |
| `$02000000` | EWRAM（外付けの作業用 RAM） | 256KB | `$02` で始まる 16MB の中で繰り返す |
| `$03000000` | IWRAM（CPU と同じチップの RAM） | 32KB | `$03` で始まる 16MB の中で繰り返す |
| `$04000000` | I/O レジスタ | `$3FE` まで | 無し（`$04000800` だけ 64KB ごとに繰り返す） |
| `$05000000` | パレット RAM | 1KB | 16MB の中で繰り返す |
| `$06000000` | VRAM | 96KB | 128KB ごとに繰り返す。128KB の最後の 32KB は、その前の 32KB と同じ |
| `$07000000` | OAM | 1KB | 16MB の中で繰り返す |
| `$08000000` | カートリッジの ROM（ウェイトステート 0） | 32MB まで | 同じ ROM が 3 か所に見える。EEPROM のあるカートリッジでは、`$0D000000` から EEPROM が見える（[cartridge.md](./cartridge.md#eeprom)） |
| `$0A000000` | 同上（ウェイトステート 1） | | |
| `$0C000000` | 同上（ウェイトステート 2） | | |
| `$0E000000` | カートリッジの SRAM・Flash（[cartridge.md](./cartridge.md#セーブの種類)） | 64KB まで | `$0FFFFFFF` まで繰り返す。32KB の SRAM は 64KB の中で 2 回繰り返す |

出典: [GBA Memory Map](https://problemkaputt.de/gbatek.htm#gbamemorymap)、[GBA Unpredictable Things](https://problemkaputt.de/gbatek.htm#gbaunpredictablethings)（Memory Mirrors）

## バスの幅とサイクル数

| 場所 | バスの幅 | 書ける幅 | 8・16・32 ビットのサイクル数 |
|---|---|---|---|
| BIOS | 32 | - | 1・1・1 |
| IWRAM | 32 | 8・16・32 | 1・1・1 |
| I/O | 32 | 8・16・32 | 1・1・1 |
| OAM | 32 | 16・32 | 1・1・1（※） |
| EWRAM | 16 | 8・16・32 | 3・3・6 |
| パレット RAM | 16 | 16・32 | 1・1・2（※） |
| VRAM | 16 | 16・32 | 1・1・2（※） |
| カートリッジの ROM | 16 | - | WAITCNT で決まる（電源投入時は 5・5・8） |
| カートリッジの SRAM | 8 | 8 | WAITCNT で決まる（電源投入時は 5） |

（※）画面が同時に使っているときは 1 サイクル待つ。画面が描いている最中でも、CPU の読み書きは失われない。

EWRAM の待ちは `$04000800` の bit 24〜27 で変えられる（`15 − 値` サイクル。電源投入時はレジスタ全体が `$0D000020` で、値は `$D`、待ちは 2）。

出典: [GBA Memory Map](https://problemkaputt.de/gbatek.htm#gbamemorymap)、[GBA System Control](https://problemkaputt.de/gbatek.htm#gbasystemcontrol)

## WAITCNT（`$04000204`）

カートリッジの読み書きは「1 + 待ち」サイクル。

| bit | 内容 | 値 0・1・2・3 の待ち |
|---|---|---|
| 0〜1 | SRAM | 4・3・2・8 |
| 2〜3 | ウェイトステート 0 の N | 4・3・2・8 |
| 4 | ウェイトステート 0 の S | 2・1 |
| 5〜6 | ウェイトステート 1 の N | 4・3・2・8 |
| 7 | ウェイトステート 1 の S | 4・1 |
| 8〜9 | ウェイトステート 2 の N | 4・3・2・8 |
| 10 | ウェイトステート 2 の S | 8・1 |
| 11〜12 | PHI 端子の出力 | |
| 14 | 先読み（プリフェッチ）を使う | |
| 15 | カートリッジの種類（読むだけ。GBA は 0） | |

- 電源投入時は 0
- ROM のバスは 16 ビットなので、32 ビットの読み出しは 16 ビットを 2 回（1 回目が N なら N + S、S なら S + S）
- ROM の 128KB の境目では、続きのアドレスでも N になる

出典: [GBA System Control](https://problemkaputt.de/gbatek.htm#gbasystemcontrol)

## カートリッジの先読み

WAITCNT の bit 14 が 1 のとき、CPU がカートリッジのバスを使っていないあいだに、続きの命令を 16 ビット × 8 個まで先に読んでおく。先に読んであった命令は待ち 0（1 サイクル）で渡る。効くのは ROM の上で動いている **命令** の読み出しだけ。

先読みを使わないとき、ROM の上の、内部サイクルがあって R15 を変えない命令（量がレジスタのシフト、掛け算、`LDR`・`LDM`・`POP`・`SWP`）の次の命令の読み出しは、1S ではなく 1N になる。

出典: [GBA GamePak Prefetch](https://problemkaputt.de/gbatek.htm#gbagamepakprefetch)

## 使われていない場所の読み出し

- `$00004000`〜`$01FFFFFF` と `$10000000` 以上：CPU が最後に先読みした命令の値が読める
  - ARM：実行中の命令 + 8 の 32 ビット
  - Thumb（EWRAM・パレット・VRAM・ROM の上）：実行中の命令 + 4 の 16 ビットを 2 つ並べた値
  - Thumb（BIOS・OAM の上）：4 の倍数にある命令では、下位が 命令 + 4、上位が 命令 + 6。そうでない命令では、下位が 命令 + 2、上位が 命令 + 4
  - Thumb（IWRAM の上）：4 の倍数にある命令では、下位が 命令 + 4、上位は前に残っていた値（ふつうは 命令 + 2）。そうでない命令では、下位が残っていた値、上位が 命令 + 4
- 書くだけの・使われていない I/O レジスタ：32 ビットのまとまりが全部そうなら上と同じ。まとまりの下位 16 ビットが読めるときは 0
- BIOS を BIOS の外から読んだとき：[bios.md](./bios.md#読み出しの保護)
- カートリッジが無い・ROM の終わりより先：アドレスを 2 で割った値の下位 16 ビットが並んで見える（実機のカートリッジが無いときの動き。ROM が 32MB より小さいときの、終わりより先の値は GBATEK に無い）
- SRAM を 16・32 ビットで読むと、その番地の 8 ビットの値がすべてのバイトに並ぶ。書くと、書く値を「アドレス × 8」ビット右に回した下位 8 ビットだけがその番地に入る

8・16 ビットで読んだときは、上の 32 ビットの値からアドレスに応じた部分を取り出す。

出典: [GBA Unpredictable Things](https://problemkaputt.de/gbatek.htm#gbaunpredictablethings)

## 画面用メモリへの 8 ビットの書き込み

- 背景の VRAM（`$06000000`〜`$0600FFFF`。ビットマップのモードでは `$06013FFF` まで）とパレット RAM：その番地を含む 16 ビットの、上位と下位の両方に同じ値が入る
- スプライトの VRAM（それより上）と OAM：無視される

出典: [GBA Unpredictable Things](https://problemkaputt.de/gbatek.htm#gbaunpredictablethings)（Writing 8bit Data to Video Memory）

## I/O レジスタ

| アドレス | 内容 | 要約 |
|---|---|---|
| `$04000000`〜`$04000054` | 画面 | [ppu.md](./ppu.md) |
| `$04000060`〜`$040000A6` | 音 | [apu.md](./apu.md) |
| `$040000B0`〜`$040000DE` | DMA | [dma.md](./dma.md) |
| `$04000100`〜`$0400010E` | タイマー | [timer.md](./timer.md) |
| `$04000120`〜`$0400012A`・`$04000134`〜`$04000158` | 通信 | 未記載 |
| `$04000130`・`$04000132` | ボタン | [interrupt.md](./interrupt.md#ボタン) |
| `$04000200`・`$04000202`・`$04000208` | IE・IF・IME | [interrupt.md](./interrupt.md#ieifime) |
| `$04000204` | WAITCNT | 上の節 |
| `$04000300` | POSTFLG（bit 0。BIOS が起動のあと 1 にする） | |
| `$04000301` | HALTCNT | [interrupt.md](./interrupt.md#haltstop) |
| `$04000800` | メモリの設定（上の「バスの幅とサイクル数」） | |

「書くだけ」のレジスタ：`$04000010`〜`$04000046`（背景のずらし・回転・ウィンドウの範囲）、`$0400004C`（モザイク）、`$04000054`（明るさ）、`$040000A0`〜`$040000A6`（音の FIFO）、DMA のアドレスと回数。

出典: [GBA I/O Map](https://problemkaputt.de/gbatek.htm#gbaiomap)、[GBA System Control](https://problemkaputt.de/gbatek.htm#gbasystemcontrol)
