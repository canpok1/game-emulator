# SingleStepTests/sm83

CPU（SM83）の命令を 1 つずつ確かめるテストデータ。ROM ではなく、オペコードごとの JSON。各ケースに、命令の前のレジスタとメモリ（`initial`）、1 命令実行したあとのレジスタとメモリ（`final`）、M サイクルごとのバスの読み書き（`cycles`）がある。

- 入手先: https://github.com/SingleStepTests/sm83 のコミット `f9c30210245dd691661db39f5ace022c465ecc2f` の `v1/`
- 同梱したのは、オペコードごとの JSON（1 ファイル 1,000 ケース）の **先頭 100 ケースだけ** を gzip にしたもの（`v1/<オペコード>.json.gz`、500 ファイル）。全部だと約 1GB になるため。名前は上流と同じ（`$CB` 前置の命令は `cb 00.json.gz` のように空白が入る）。全ケースでの確認は手元で上流のファイルを使って行い、結果を PR に書く
- 各ファイルの SHA-256 は同じディレクトリの `SHA256SUMS`（`sha256sum -c SHA256SUMS` で確かめられる）
- ライセンス: MIT（著作権表示と許諾文は同じディレクトリの `LICENSE`）

## テストのしかた

`initial` の状態を CPU とメモリに入れて 1 命令実行し、レジスタとメモリが `final` と同じか確かめる。`cycles` の並びと比べると、M サイクルごとのバスの読み書きも確かめられる（上流の `README.MD`）。

## 作り直しかた

上流の `v1/*.json` から、先頭 100 ケースを取り出して gzip にする（JSON は空白なしで書き、gzip のヘッダの時刻は 0 にして、作り直しても同じバイト列にする）。リポジトリのルートで、上流を `sm83/` に clone してから動かす。

```python
import gzip, json, pathlib
src, dst = pathlib.Path("sm83/v1"), pathlib.Path("test/roms/sm83/v1")
for f in sorted(src.glob("*.json")):
    cases = json.loads(f.read_text())[:100]
    data = json.dumps(cases, separators=(",", ":")).encode()
    with open(dst / (f.name + ".gz"), "wb") as out:
        with gzip.GzipFile(fileobj=out, mode="wb", compresslevel=9, mtime=0, filename="") as gz:
            gz.write(data)
```
