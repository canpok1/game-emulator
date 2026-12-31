# 画面（PPU）

240×160 ドット、15 ビット色。この要約は、フレームのタイミングとビットマップのモードまで。

## フレームのタイミング

| | ドット・ライン | サイクル |
|---|---|---|
| 1 ドット | | 4 |
| 描いている部分 | 240 ドット | 960 |
| HBlank | 68 ドット | 272 |
| 1 ライン | 308 ドット | 1232 |
| 見えるライン | 160 ライン（0〜159） | 197120 |
| VBlank | 68 ライン（160〜227） | 83776 |
| 1 フレーム | 228 ライン | 280896（約 59.737 Hz） |

描いているのは 960 サイクルだが、DISPSTAT の HBlank のフラグが 0 なのは 1006 サイクルのあいだ。

出典: [LCD Dimensions and Timings](https://problemkaputt.de/gbatek.htm#lcddimensionsandtimings)、[LCD I/O Interrupts and Status](https://problemkaputt.de/gbatek.htm#lcdiointerruptsandstatus)

## DISPCNT（`$04000000`）

| bit | 内容 |
|---|---|
| 0〜2 | 背景のモード（0〜5。6・7 は禁止） |
| 3 | GBC モード（BIOS だけが変えられる） |
| 4 | モード 4・5 で出すフレーム（0・1） |
| 5 | HBlank のあいだ OAM を使えるようにする（出せるスプライトは減る） |
| 6 | スプライトのタイルの並べ方（0 = 2 次元、1 = 1 次元） |
| 7 | 強制ブランク（画面は白。VRAM・パレット・OAM を自由に使える） |
| 8〜11 | BG0〜BG3 を出す |
| 12 | スプライトを出す |
| 13・14・15 | ウィンドウ 0・ウィンドウ 1・スプライトのウィンドウを使う |

| モード | 使える背景 | 中身 |
|---|---|---|
| 0 | BG0〜BG3 | タイル（回転なし） |
| 1 | BG0〜BG2 | タイル（BG2 だけ回転・拡大縮小） |
| 2 | BG2・BG3 | タイル（回転・拡大縮小） |
| 3 | BG2 | ビットマップ 240×160、15 ビット色、1 フレーム |
| 4 | BG2 | ビットマップ 240×160、256 色、2 フレーム |
| 5 | BG2 | ビットマップ 160×128、15 ビット色、2 フレーム |

出典: [LCD I/O Display Control](https://problemkaputt.de/gbatek.htm#lcdiodisplaycontrol)

## DISPSTAT（`$04000004`）・VCOUNT（`$04000006`）

| bit | DISPSTAT | 読み書き |
|---|---|---|
| 0 | VBlank のあいだ 1（ライン 160〜226。227 では 0） | 読むだけ |
| 1 | HBlank のあいだ 1（VBlank 中のラインでも変わる） | 読むだけ |
| 2 | VCOUNT が bit 8〜15 と同じなら 1 | 読むだけ |
| 3 | VBlank に入るとき割り込みを要求する | 読み書き |
| 4 | HBlank に入るとき割り込みを要求する | 読み書き |
| 5 | VCOUNT が bit 8〜15 と同じになったとき割り込みを要求する | 読み書き |
| 8〜15 | 比べるラインの番号 | 読み書き |

- VCOUNT は今のライン（0〜227）。読むだけ
- HBlank の割り込みが VBlank のあいだも起きるかは、GBATEK の中で書き方が分かれている。DISPSTAT の節は「VBlank の隠れたラインも含めて、1 ラインに 1 回起きる」、LCD Dimensions and Timings の節は「VBlank のあいだは起きない」。この要約は DISPSTAT の節に合わせる

出典: [LCD I/O Interrupts and Status](https://problemkaputt.de/gbatek.htm#lcdiointerruptsandstatus)、[LCD Dimensions and Timings](https://problemkaputt.de/gbatek.htm#lcddimensionsandtimings)

## ビットマップのモード

どれも BG2 として出る（DISPCNT の bit 10 が 1 のとき）。BG2 の回転・拡大縮小が効く。

| モード | 1 ドット | フレーム 0 | フレーム 1 |
|---|---|---|---|
| 3 | 2 バイト（色） | `$06000000` | - |
| 4 | 1 バイト（背景のパレットの番号。0 は透明で、バックドロップの色が見える） | `$06000000` | `$0600A000` |
| 5 | 2 バイト（色） | `$06000000` | `$0600A000` |

ドットは左上から、横に 1 ラインぶん、次のライン、の順に並ぶ。モード 5 の 160×128 の外にはバックドロップの色が出る。

出典: [LCD VRAM Bitmap BG Modes](https://problemkaputt.de/gbatek.htm#lcdvrambitmapbgmodes)

## パレットと色

- 背景は `$05000000`〜`$050001FF`、スプライトは `$05000200`〜`$050003FF`。それぞれ 256 色か、16 色 × 16
- 1 色 2 バイト：bit 0〜4 が赤、5〜9 が緑、10〜14 が青、15 は使わない
- 各パレットの 0 番は透明。何も出ていないところは、背景のパレットの 0 番の色（バックドロップ）になる

出典: [LCD Color Palettes](https://problemkaputt.de/gbatek.htm#lcdcolorpalettes)
