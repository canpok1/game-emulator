# GB の CPU の自作テスト ROM

GB の CPU の命令を 1 つずつ確かめるための自作 ROM。**1 命令につき 1 ファイル**（`<命令>.asm` から `<命令>.gb` を 1 つ作る）。1 命令は gbz80(7) の命令の項目 1 つで、レジスタだけが違うものはまとめて 1 つにする（[docs/development/testing.md](../../../docs/development/testing.md#gb-のテスト用-rom)）。

- ライセンス: MIT（同じディレクトリの `LICENSE`。リポジトリと同じ）
- 合否は mooneye-test-suite と同じ形で知らせる。終わると `LD B,B`（オペコード `$40`）を実行し、そのとき B・C・D・E・H・L が 3・5・8・13・21・34 なら合格、すべて `$42` なら不合格。そのあとは同じ場所で止まる
- カートリッジは MBC なし・ROM 32KB だけ（ヘッダの `$0147` が `$00`）

## ファイル

| ファイル | 中身 |
|---|---|
| `common.inc` | 共通のマクロ。RST・割り込みの飛び先とヘッダ（`header`。本体は `$0150` から置く）・合格（`test_pass`）・不合格（`test_fail`） |
| `nop.asm`・`nop.gb` | NOP。フラグをすべて 1 にした場合と、すべて 0 にした場合に、A・F・B・C・D・E・H・L・SP が変わらないか |

## ビルド

RGBDS（v1.0.0）の rgbasm / rgblink / rgbfix で作る。ビルド済みの `.gb` もコミットしているので、テストを動かすだけなら RGBDS は要らない。RGBDS の入れ方は [contributing.md](../../../docs/development/contributing.md) の「前提条件」。

```bash
make gb-roms        # .asm からそれぞれ .gb を作り直す
make check-gb-roms  # 作り直した結果がコミット済みの .gb と一致するか確かめる（CI でも実行する）
```

命令を足すときは `<命令>.asm` を足して `make gb-roms` を実行し、できた `.gb` もコミットする。ソースを変えたときも同じ。
