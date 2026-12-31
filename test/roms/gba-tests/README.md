# jsmolka/gba-tests

GBA の CPU とメモリの動きを確かめる ROM。終わると、画面（モード 4）に「All tests passed」か「Failed test 番号」を出す。

| ROM | 見るもの | SHA-256 |
|---|---|---|
| `arm.gba` | ARM 命令（条件・分岐・フラグ・シフト・演算・PSR・掛け算・読み書き・まとめて読み書き） | `77ee88662552bdc885c1080c0172ff119d54db791bd73b21808cf1ff1fe5b40e` |
| `thumb.gba` | Thumb 命令（同じ項目） | `b5cb2291df4ab314b31c598acd9bff2ccfa0b38efff29daadfe97422ce369b67` |
| `memory.gba` | メモリのミラーと、画面用メモリへの 8 ビットの書き込み | `21024fb6aae6343f5f0466dd54e3149de1fbeb23f78e7d85a015c983684d2f87` |
| `nes.gba` | VRAM の上での命令の実行、先読み 2 段、`STM` で書く順番（移植されたファミコンのゲームが頼る動き） | `d990df112763087d0415b3785c1b4d31c0237794a704d0446fc5f5e474a44f98` |

- 入手先: https://github.com/jsmolka/gba-tests の `master` ブランチにあるビルド済みの ROM（`<名前>/<名前>.gba`。2026-12-31 に取得。作業した環境から上流のコミットの番号を調べられなかったので、上の SHA-256 で中身を決める）
- ライセンス: MIT（同じディレクトリの `LICENSE`）
- 上流にはほかに、任天堂の BIOS の中身を前提にした `bios`、カートリッジの SRAM が要る `unsafe`・`save/`、タイルの背景を使う `ppu/` がある。任天堂の BIOS を使わないので `bios` は同梱しない。ほかは、部品を作るときに足す

## テストのしかた

ROM は合否を R12 にも入れる（0 なら合格、それ以外は不合格の番号）。結果を画面に出したあとは、同じ場所で回り続ける。
