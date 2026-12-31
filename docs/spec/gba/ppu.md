# 画面（PPU）

240×160 ドット、15 ビット色。この要約は、フレームのタイミングと背景まで。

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

`$04000002` は Green Swap（bit 0 が 1 なら、となり合う 2 ドットの緑を入れ替える。読み書き）。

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

## 背景のレジスタ（`$04000008`〜`$0400001E`）

BGxCNT（`$04000008` から 2 バイトずつ、BG0〜BG3。読み書き）：

| bit | 内容 |
|---|---|
| 0〜1 | 優先度（0 がいちばん手前） |
| 2〜3 | タイルの絵の置き場所（16KB 単位） |
| 6 | モザイクを使う |
| 7 | 色（0 = 16 色 × 16、1 = 256 色）。回転・拡大縮小のある背景は、いつも 256 色 |
| 8〜12 | タイルの表の置き場所（2KB 単位） |
| 13 | BG2・BG3 だけ：回転・拡大縮小で背景の外に出たとき（0 = 透明、1 = 反対側に続く） |
| 14〜15 | 大きさ（下の表） |

| 値 | 回転なし（ドット） | 回転・拡大縮小あり（ドット） |
|---|---|---|
| 0 | 256×256 | 128×128 |
| 1 | 512×256 | 256×256 |
| 2 | 256×512 | 512×512 |
| 3 | 512×512 | 1024×1024 |

BGxHOFS・BGxVOFS（`$04000010` から、BG0 の横・縦、BG1 の横・縦、…。書くだけ）は、画面の左上に出す背景の位置。bit 0〜8 だけを使う。回転なしの背景だけに効く。

出典: [LCD I/O BG Control](https://problemkaputt.de/gbatek.htm#lcdiobgcontrol)、[LCD I/O BG Scrolling](https://problemkaputt.de/gbatek.htm#lcdiobgscrolling)

## 重ねる順番

優先度の値が小さいほど手前。背景どうしが同じ優先度なら、番号の小さいほうが手前（BG0 がいちばん手前）。

出典: [LCD I/O BG Control](https://problemkaputt.de/gbatek.htm#lcdiobgcontrol)

## タイル

8×8 ドット。左上から、横に 1 行ぶん、次の行、の順に並ぶ。

- 16 色：32 バイト。1 バイトに 2 ドットで、**下位 4 ビットが左**
- 256 色：64 バイト。1 バイトに 1 ドット

出典: [LCD VRAM Character Data](https://problemkaputt.de/gbatek.htm#lcdvramcharacterdata)

## 回転なしの背景

表の 1 マスは 2 バイト。

| bit | 内容 |
|---|---|
| 0〜9 | タイルの番号（背景では、256 色でも 1 つで 1 タイル） |
| 10・11 | 左右・上下を逆にする |
| 12〜15 | 16 色のときのパレットの番号 |

表は 32×32 マス（256×256 ドット、2KB）ごとに分かれる。512×256 では右、256×512 では下の表が後ろに続き、512×512 では左上・右上・左下・右下の順に並ぶ。背景の端を越えると反対側に続く。

背景が使えるのは VRAM の先頭の 64KB。越えたときの動きは GBATEK に無いので、mGBA 0.10.2 の動きに合わせる。

- タイルの絵の置き場所と番号を足して 64KB を越えたタイルは、透明になる（mGBA では画面の左右の端のタイルだけは出るが、そこも透明とする）
- 表が 64KB を越えたところは、続きの VRAM（スプライトのタイルの場所）から読む

出典: [LCD VRAM BG Screen Data Format](https://problemkaputt.de/gbatek.htm#lcdvrambgscreendataformatbgmap)、[LCD VRAM Overview](https://problemkaputt.de/gbatek.htm#lcdvramoverview)

## 回転・拡大縮小のある背景

表の 1 マスは 1 バイトで、タイルの番号（0〜255）だけ。パレットは 256 色が 1 つ。表は背景の大きさぶんの 1 枚で、横に並ぶマスの数は大きさで変わる（128 ドットなら 16 マス）。

レジスタはどれも書くだけ。BG2 は `$04000020`〜`$0400002E`、BG3 は `$04000030`〜`$0400003E` に、同じ順で並ぶ。

| 先頭からの位置 | 名前 | 内容 |
|---|---|---|
| `$0`・`$4` | PA・PC | 画面で右に 1 ドット進んだときに、背景の中で進む x・y |
| `$2`・`$6` | PB・PD | 画面で下に 1 ライン進んだときに、背景の中で進む x・y |
| `$8`・`$C` | BGxX・BGxY（32 ビット） | 画面の左上に出す背景の位置 |

- PA〜PD は符号つき 16 ビット、BGxX・BGxY は符号つき 28 ビットで、どれも下位 8 ビットが小数
- BGxX・BGxY は、VBlank のたびに内部のレジスタに写される。内部のレジスタはラインごとに PB・PD だけ進む
- VBlank の外で BGxX・BGxY に書くと、すぐ内部のレジスタに写り、**今のライン**の左端の位置になる
- 背景の外は、BGxCNT の bit 13 で透明か、反対側に続くかを選ぶ。ビットマップのモードでは、いつも透明

出典: [LCD I/O BG Rotation/Scaling](https://problemkaputt.de/gbatek.htm#lcdiobgrotationscaling)、[LCD VRAM BG Screen Data Format](https://problemkaputt.de/gbatek.htm#lcdvrambgscreendataformatbgmap)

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
