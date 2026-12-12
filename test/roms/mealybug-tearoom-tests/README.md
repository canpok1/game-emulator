# mealybug-tearoom-tests

PPU が 1 ラインを描いている途中（モード 3）に PPU のレジスタを書き換えたとき、どのドットから変わるかを確かめる ROM。背景・ウィンドウのタイルやスプライトのデータを読む時機が合っているかが分かる。

- 入手先: https://github.com/mattcurrie/mealybug-tearoom-tests のコミット `70e88fb90b59d19dfbb9c3ac36c64105202bb1f4`
    - `*.gb`: リポジトリにあるビルド済みの `mealybug-tearoom-tests.zip`（SHA-256 `e2fa6ca96ad48bd64d7297fda042db04c15117a730da3bbd590f139e89b150bd`）から取り出したもの
    - `expected/*.png`: 同じコミットの `expected/DMG-blob/` の参照画像
- 同梱したのは、白黒の DMG の参照画像がある 24 本だけ。ほかの 7 本は参照画像がゲームボーイカラーのものしかなく、白黒では合否を決められない
- 各ファイルの SHA-256 は同じディレクトリの `SHA256SUMS`（`sha256sum -c SHA256SUMS` で確かめられる）
- ライセンス: MIT（著作権表示と許諾文は同じディレクトリの `LICENSE`）

## テストのしかた

終わると `LD B,B`（オペコード `$40`）を実行する。そのときの画面を、同じ名前の `expected/<名前>.png` と 1 ドットずつ比べ、すべて同じなら合格（上流の README の Usage）。比べるときは DMG の階調 0〜3 を RGB のグレー `$FF`・`$AA`・`$55`・`$00` で出す。
