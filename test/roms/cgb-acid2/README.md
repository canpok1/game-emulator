# cgb-acid2

ゲームボーイカラー（CGB モード）の PPU の描画を 1 枚の画面で確かめる ROM。カラーパレット、背景マップの属性（パレット・タイルのバンク・反転・優先）、スプライトの属性（パレット・バンク）、スプライトどうしの優先（OAM の順）、背景とスプライトの優先（LCDC bit 0 の意味）などが合っていると、参照画像と同じ顔の絵になる。

- 入手先: https://github.com/mattcurrie/cgb-acid2
    - `cgb-acid2.gbc`: リリース v1.1 の配布ファイル（https://github.com/mattcurrie/cgb-acid2/releases/download/v1.1/cgb-acid2.gbc）
    - `reference.png`: コミット `04c6ca40cf75b6a93513fe596de4ab797efaff97` の `img/reference.png`（参照画像）
- SHA-256
    - `cgb-acid2.gbc`: `197fb0bcec544f0400527fc707e0a94f55435974986e6986b424ace5de81720e`
    - `reference.png`: `9ea9c262c5383353e77d715d021a0f7c5ccbe438f88082cb225756e50c4fdf01`
- ヘッダの GBC のフラグ（`$0143`）は `$C0`（GBC 専用）
- ライセンス: MIT（著作権表示と許諾文は同じディレクトリの `LICENSE`）

## テストのしかた

描き終えると `LD B,B`（オペコード `$40`）を実行する。そのときの画面を `reference.png` と 1 ドットずつ比べ、すべて同じなら合格。比べるときは、パレットの色の 5 ビットの成分 `x` を `(x << 3) | (x >> 2)` で 8 ビットにする（上流の README）。

画面が違うときにどこが悪いかは、上流の README の「Failure Examples」の表（崩れた画像と、その原因）が手がかりになる。
