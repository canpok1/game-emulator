# jsmolka/gba-tests

GBA の CPU・メモリ・セーブの動きを確かめる ROM。終わると、画面（モード 4）に「All tests passed」か「Failed test 番号」を出す。

| ROM | 見るもの | SHA-256 |
|---|---|---|
| `arm.gba` | ARM 命令（条件・分岐・フラグ・シフト・演算・PSR・掛け算・読み書き・まとめて読み書き） | `77ee88662552bdc885c1080c0172ff119d54db791bd73b21808cf1ff1fe5b40e` |
| `thumb.gba` | Thumb 命令（論理演算・シフト・算術・分岐・読み書き） | `b5cb2291df4ab314b31c598acd9bff2ccfa0b38efff29daadfe97422ce369b67` |
| `memory.gba` | メモリのミラーと、画面用メモリへの 8 ビットの書き込み | `21024fb6aae6343f5f0466dd54e3149de1fbeb23f78e7d85a015c983684d2f87` |
| `nes.gba` | VRAM の上での命令の実行、先読み 2 段、`STM` で書く順番（移植されたファミコンのゲームが頼る動き） | `d990df112763087d0415b3785c1b4d31c0237794a704d0446fc5f5e474a44f98` |
| `unsafe.gba` | 32KB の SRAM の繰り返しと、ROM の終わりより先を読んだ値 | `bb727d59fa81915a5f5c609f4befb64872d3a3d830bc6ae0149e26410e648f85` |
| `save/none.gba` | セーブが無いときに読める値 | `edb34ba6590d070c8a50cf0f3566b1e3cc679377b978224ff1b872d27f2b1630` |
| `save/sram.gba` | SRAM の繰り返しと、16・32 ビットの読み書き | `a37ad99c31e3f805eb05a00e498b65bd78e6f43a0a139cd695bea1f88229af2c` |
| `save/flash64.gba` | 64KB の Flash の読み書き・消去 | `7e2aa32e943aedde88bd750eadcdbf55152d3a1ec61385011b7f15cd85b07c02` |
| `save/flash128.gba` | 128KB の Flash の読み書き・消去・バンク | `9ac50e51d3ce4209dbdf85e472e70c067d5827e9af1bb3e707f6bd9059d5f0c6` |

- 入手先: https://github.com/jsmolka/gba-tests の `master` ブランチにあるビルド済みの ROM（`<名前>/<名前>.gba` と `save/`。2026-12-31 に取得。作業した環境から上流のコミットの番号を調べられなかったので、上の SHA-256 で中身を決める）
- ライセンス: MIT（同じディレクトリの `LICENSE`）
- 上流にはほかに、任天堂の BIOS の中身を前提にした `bios`、合否を出さずに絵を出すだけの `ppu/` がある。任天堂の BIOS を使わないので `bios` は、正しい絵の画像が付いていないので `ppu/` は同梱しない

## テストのしかた

ROM は合否をレジスタにも入れる（0 なら合格、それ以外は不合格の番号）。`thumb.gba` は R7、ほかは R12。結果を画面に出したあとは、自分自身への分岐を繰り返して止まるので、レジスタは変わらない。
