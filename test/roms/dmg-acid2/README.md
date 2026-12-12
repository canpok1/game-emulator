# dmg-acid2

白黒のゲームボーイ（DMG）の PPU の描画を 1 枚の画面で確かめる ROM。背景・ウィンドウ・スプライトの重なりの優先順位、1 ラインに出せるスプライトの数、パレットなどが合っていると、参照画像と同じ顔の絵になる。

- 入手先: https://github.com/mattcurrie/dmg-acid2
    - `dmg-acid2.gb`: リリース v1.0 の配布ファイル（https://github.com/mattcurrie/dmg-acid2/releases/download/v1.0/dmg-acid2.gb）
    - `reference-dmg.png`: コミット `8a98ce731f96dde032ffb22ec36dc985d78fdb18` の `img/reference-dmg.png`（DMG の参照画像）
- SHA-256
    - `dmg-acid2.gb`: `464e14b7d42e7feea0b7ede42be7071dc88913f75b9ffa444299424b63d1dff1`
    - `reference-dmg.png`: `ca966d50895c7efef05838590d148c2cbfd7fba57dab986f25b35b4da71abb57`
- ライセンス: MIT（著作権表示と許諾文は同じディレクトリの `LICENSE`）

## テストのしかた

描き終えると `LD B,B`（オペコード `$40`）を実行する（ソースの `src/dmg-acid2.asm` に「スクリーンショットを撮るのによい時機」とコメントがある）。そのときの画面を `reference-dmg.png` と 1 ドットずつ比べ、すべて同じなら合格。比べるときは DMG の階調 0〜3 を RGB のグレー `$FF`・`$AA`・`$55`・`$00` で出す（上流の README）。

画面が違うときにどこが悪いかは、上流の README の「Failure Examples」の表（崩れた画像と、その原因）が手がかりになる。
