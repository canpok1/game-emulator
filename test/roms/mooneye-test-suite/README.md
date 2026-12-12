# mooneye-test-suite

CPU の命令のタイミング・割り込み・タイマー・OAM DMA・PPU のタイミング・MBC など、項目ごとに 1 本ずつに分かれたテスト ROM。

- 入手先: https://github.com/Gekkio/mooneye-test-suite のコミット `31510e12eea6286d36eea060a6adde755e1067aa` のソースから、WLA-DX（https://github.com/vhelin/wla-dx のコミット `a8880e7427b7ca5e58f1c780d9fce209dc8edc72`）でビルドしたもの。上流の配布サイトにはこの作業環境からつながらないので、ソースから作った
- 同梱したのは `acceptance/` と `emulator-only/` のうち、白黒の DMG（名前の末尾が `-dmgABC` を含むもの・`-GS`）向けと、機種を問わない（末尾に機種が無い）87 本。ほかの機種向け（`-dmg0`・`-mgb`・`-S`・`-sgb`・`-sgb2`・`-C`・`-A`・`-cgb…`）と、MBC2（このエミュレータでは扱わない）は入れていない。`manual-only/`・`madness/`・`misc/`・`utils/` も入れていない
- ディレクトリの構成は上流と同じ。各ファイルの SHA-256 は同じディレクトリの `SHA256SUMS`（`sha256sum -c SHA256SUMS` で確かめられる）
- ライセンス: MIT（著作権表示と許諾文は同じディレクトリの `LICENSE`）

## テストのしかた

終わると `LD B,B`（オペコード `$40`）を実行する。そのとき B・C・D・E・H・L が 3・5・8・13・21・34 なら合格、すべて `$42` なら不合格（上流の README）。同じ値をシリアル転送でも送る。

## 作り直しかた

```bash
git clone https://github.com/vhelin/wla-dx && cd wla-dx && git checkout a8880e7427b7ca5e58f1c780d9fce209dc8edc72
cmake -B build && cmake --build build   # build/binaries/ に wla-gb と wlalink ができる
cd .. && git clone https://github.com/Gekkio/mooneye-test-suite && cd mooneye-test-suite && git checkout 31510e12eea6286d36eea060a6adde755e1067aa
make WLA=../wla-dx/build/binaries/wla-gb WLALINK=../wla-dx/build/binaries/wlalink   # build/ に .gb ができる
```
