# カートリッジ

## ヘッダ

ROM の先頭の 192 バイト。

| 位置 | 大きさ | 内容 |
|---|---|---|
| `$000` | 4 | 最初に実行する ARM の分岐命令 |
| `$004` | 156 | ロゴ（実機の BIOS が確かめる） |
| `$0A0` | 12 | タイトル（大文字の ASCII。余りは 0） |
| `$0AC` | 4 | ゲームコード |
| `$0B0` | 2 | メーカーコード |
| `$0B2` | 1 | いつも `$96` |
| `$0B3` | 1 | 本体の種類（GBA は 0） |
| `$0BC` | 1 | 版 |
| `$0BD` | 1 | ヘッダのチェックサム |

出典: [GBA Cartridge Header](https://problemkaputt.de/gbatek.htm#gbacartridgeheader)

## ROM の大きさ

32MB まで。`$08000000`・`$0A000000`・`$0C000000` の 3 か所に同じ中身が見え、待ちだけが違う（[memory-map.md](./memory-map.md#waitcnt04000204)）。

出典: [GBA Memory Map](https://problemkaputt.de/gbatek.htm#gbamemorymap)、[GBA System Control](https://problemkaputt.de/gbatek.htm#gbasystemcontrol)

EEPROM のあるカートリッジでは、`$0D000000` からの場所に ROM の代わりに EEPROM が見える（[EEPROM](#eeprom)）。

## セーブの種類

セーブの種類はヘッダに無い。任天堂の開発ツールが ROM に入れる文字列（4 の倍数の場所にある。`nnn` は版の番号）で見分ける。

| 文字列 | 種類 | 大きさ |
|---|---|---|
| `SRAM_Vnnn`・`SRAM_F_Vnnn` | SRAM・FRAM | 32KB |
| `FLASH_Vnnn`・`FLASH512_Vnnn` | Flash | 64KB |
| `FLASH1M_Vnnn` | Flash | 128KB |
| `EEPROM_Vnnn` | EEPROM | 512 バイトか 8KB（文字列では分からない） |

- `SRAM_F_Vnnn`（FRAM）は GBATEK の一覧に無いが、FRAM の動きは SRAM と同じ
- SRAM・FRAM・Flash は `$0E000000` から、8 ビットずつ読み書きする（16・32 ビットのときは [memory-map.md](./memory-map.md#使われていない場所の読み出し)）
- 何も書いていない場所は `$FF`（GBATEK に書いてあるのは Flash を消したあとだけ。SRAM は [jsmolka/gba-tests](../../../test/roms/gba-tests/README.md) に、EEPROM は mGBA 0.10.2 に合わせる）

出典: [GBA Cart Backup IDs](https://problemkaputt.de/gbatek.htm#gbacartbackupids)

## SRAM

`$0E000000`〜`$0E007FFF` の 32KB。そのまま読み書きできる。

出典: [GBA Cart Backup SRAM/FRAM](https://problemkaputt.de/gbatek.htm#gbacartbackupsramfram)

## Flash

読むのはそのまま。書く・消すには、`$0E005555` に `$AA`、`$0E002AAA` に `$55` を書いてから、`$0E005555` にコマンドを書く。

| コマンド | 続き | 動き |
|---|---|---|
| `$90` | — | `$0E000000` にメーカー、`$0E000001` にチップの番号が見える |
| `$F0` | — | 番号を見せるのをやめる。前の 2 つを書かずに `$F0` だけを書いてもよい（マクロニクスのチップで、コマンドを途中でやめるときの方法） |
| `$80` → `$10` | — | 全体を消す（`$FF` にする）。2 つ目も `$AA`・`$55` から書く |
| `$80` → `$30` | `$30` は `$0E00n000` に書く | 4KB のセクター n を消す |
| `$A0` | 好きな場所に値を書く | 1 バイト書く。先に消しておく |
| `$B0` | `$0E000000` にバンクの番号（0・1）を書く | 見える 64KB を選ぶ（128KB だけ） |

- 番号（チップ・メーカーの順）は、64KB なら `$1B32`（パナソニック）、128KB なら `$1362`（三洋）とする。ゲームは GBATEK の表のどのチップでも動く
- アトメルのチップ（128 バイトずつ書く）だけは手順が違う
- 消していない場所に書いたときの値は GBATEK に無い。mGBA 0.10.2 と同じく、書いた値になるとする

出典: [GBA Cart Backup Flash ROM](https://problemkaputt.de/gbatek.htm#gbacartbackupflashrom)

## EEPROM

データバスの bit 0 だけで、1 ビットずつ読み書きする。`$0D000000`〜`$0DFFFFFF`（ROM が 16MB より大きければ `$0DFFFF00`〜`$0DFFFFFF`）に見える。ビット列は、DMA3 で 16 ビットずつまとめて送り、まとめて受け取る。CPU で 1 つずつ送ったり受け取ったりしても動かない。

| 頼むこと | 送るビット列 |
|---|---|
| 読む | `11`、番地、`0` |
| 書く | `10`、番地、値 64 ビット、`0` |

- 番地は 8 バイトごとで、512 バイトなら 6 ビット、8KB なら 14 ビット（使うのは下位 10 ビット）。どちらも上位のビットから送る。どちらの大きさかを調べる方法は無く、ゲームが決め打ちで使う
- 読むよう頼んだあと、68 ビットを受け取る。先頭の 4 ビットは意味が無く、残りが値（上位のビットから）
- 書いたあと、終わるまで（約 108368 サイクル）は 0、終わると 1 が読める。これは CPU の `LDRH` で読む

出典: [GBA Cart Backup EEPROM](https://problemkaputt.de/gbatek.htm#gbacartbackupeeprom)
