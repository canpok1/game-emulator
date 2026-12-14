# rtc3test

MBC3 の時計（RTC）の動きを確かめる ROM。時計を止める・進める・レジスタの書き込みと読み出し・値の範囲・1 秒未満の書き込みなどを見る。

- 入手先: https://github.com/aaaaaa123456789/rtc3test のリリース v004 の配布ファイル `rtc3test.gb`（https://github.com/aaaaaa123456789/rtc3test/releases/download/v004/rtc3test.gb）。上流のコミットは `80ae792bf1b3c3387929b912e6df001af3511e24`
- SHA-256: `a271013fb37ea1d927b854798401320b220d57abb3ca77f3d318ceb8a9def30d`
- ライセンス: Unlicense（同じディレクトリの `LICENSE`）

ソースからは作り直していない。上流の Makefile は RGBDS の古い版のオプションを使っていて、このリポジトリで固定している RGBDS v1.0.0 ではビルドできないため、配布ファイルをそのまま置いた。

## テストのしかた

メニューで項目を選ぶと、結果を画面に文字で出す（項目と期待する結果は上流の `tests.md`）。合否をレジスタで知らせる仕組みは無いので、`internal/domain/gb/rom_test.go` の `TestRTC3Test` が項目（Basic tests・Range tests・Sub-second writes）をそれぞれ選んで動かし、結果の画面を `expected/` の画像と比べる。`expected/` の画像は、このリポジトリのエミュレータで動かして、すべて合格（PASS と期待どおりの ms）になった画面を写したもの（上流のものではない）。ヘッダの GBC のフラグが `$80` なので GBC（CGB モード）で動き、結果は緑の文字で出る。時計の進みは GB のタイマーで測っているので、タイマーが正しく動いていることが前提になる。
