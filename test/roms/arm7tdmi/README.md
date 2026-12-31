# SingleStepTests/ARM7TDMI

GBA の CPU（ARM7TDMI）の命令を 1 つずつ確かめるテストデータ。ROM ではなく、命令の種類ごとのバイナリ。各ケースに、命令の前と後のレジスタ・先読みした命令と、実行中のメモリの読み書きがある。

- 入手先: https://github.com/SingleStepTests/ARM7TDMI の `main` ブランチの `v1/`（2026-12-31 に取得。作業した環境から上流のコミットの番号を調べられなかったので、`SHA256SUMS` で中身を決める）
- 同梱したのは、命令の種類ごとのファイル（1 ファイル 50,000 ケース）の **先頭 100 ケースだけ** を gzip にしたもの（`v1/<種類>.json.bin.gz`、44 ファイル）。全部だと約 900MB になるため。全ケースでの確認は手元で上流のファイルを使って行い、結果を PR に書く
- `thumb_undefined_bcc` は同梱しない。[GBATEK](https://problemkaputt.de/gbatek.htm#thumbopcodesjumpsandcalls) で未定義の命令（`$DExx`）を、いつも成り立つ分岐として扱っていて、実機の動きを確かめられないため
- 各ファイルの SHA-256 は同じディレクトリの `SHA256SUMS`（`sha256sum -c SHA256SUMS` で確かめられる）
- ライセンス: MIT（著作権表示と許諾文は同じディレクトリの `LICENSE`）

## ファイルの形

上流の `transcode_json.py` が読む形。すべて 32 ビットのリトルエンディアン。

- 先頭: 目印 `$D33DBAE0`、ケースの数
- ケース: 全体の大きさ（バイト。この値も含む）、続けて次の 4 つの部分。どの部分も、自分の大きさ（この値も含む）と、種類を表す 4 バイトで始まる
    1. 命令の前の状態: R0〜R15、FIQ の R8〜R14、Supervisor・Abort・IRQ・Undefined の R13・R14、CPSR、SPSR（FIQ・Supervisor・Abort・IRQ・Undefined）、先読みした命令 2 つ、次の読み書きの種類
    2. 命令の後の状態（同じ形）
    3. 読み書き: 数、続けて 1 回ごとに、種類（0 = 命令、1 = 読み出し、2 = 書き込み）・幅（バイト）・アドレス・値・サイクル・読み書きの種類
    4. 命令: 命令のコードとアドレス

命令の読み出しは、「4. 命令」のアドレスなら命令のコード、それ以外ならアドレスと同じ値を返す。サイクルの数は、[上流の README](https://github.com/SingleStepTests/ARM7TDMI#readme) に正しくないと書かれているので使わない（読み書きの順番は正しい）。

## 作り直しかた

上流を `ARM7TDMI/` に clone し、リポジトリのルートで動かす。gzip のヘッダの時刻は 0 にして、作り直しても同じバイト列にする。そのあと `test/roms/arm7tdmi/` で `sha256sum v1/* > SHA256SUMS` を動かす。

```python
import gzip, pathlib, struct
src, dst = pathlib.Path("ARM7TDMI/v1"), pathlib.Path("test/roms/arm7tdmi/v1")
for f in sorted(src.glob("*.json.bin")):
    if f.name.startswith("thumb_undefined_bcc"):
        continue
    data = f.read_bytes()
    magic, count = struct.unpack_from("<II", data)
    count, end = min(count, 100), 8
    for _ in range(count):
        end += struct.unpack_from("<I", data, end)[0]
    with open(dst / (f.name + ".gz"), "wb") as out:
        with gzip.GzipFile(fileobj=out, mode="wb", compresslevel=9, mtime=0, filename="") as gz:
            gz.write(struct.pack("<II", magic, count) + data[8:end])
```
