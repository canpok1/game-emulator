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
