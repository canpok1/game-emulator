# 画面なしで動かす

ROM を全速で動かし、指定のフレームの画面を PNG に、動かしたあいだの画面と音を MP4 に、状態（ステート）をファイルに保存する。フラグの一覧は `game-emulator headless -h`。フレームの番号は 1 から数える（n フレーム目＝n 回目のフレームを描き終えたところ）。市販ゲームの画面や動画を公開するときは、その作品の権利者のガイドラインに従う（[ROM について](../../README.md#rom-について)）。

| フラグ | 中身 |
|---|---|
| `-stop-frame N` | N フレーム目まで動かして止める。省略すると自動操作スクリプトを使い終えたフレーム（電源投入からならスクリプトの長さ + 1、`-load-state` からなら長さ。Lua のスクリプトは再生が終わったフレームで、保存や PNG を頼んだフレームがそれより後なら失敗する。[自動操作スクリプト](autoplay-script.md)）。自動操作スクリプトが無く `-save-state` があれば、動かさずに保存する |
| `-autoplay FILE` | [自動操作スクリプト](autoplay-script.md)（`.txt` か `.lua`）でボタンを自動で押す。終わったフレームで `frame N: autoplay <理由>` を、Lua の `log` は `frame N: log: <文>` を標準出力に出す。Lua のスクリプトが誤りで止まったら、失敗の終了コードで終わる |
| `-load-battery-sav FILE` | 電池付き RAM を `.sav` から読む（読むだけで書かない）。省略すると `.sav` を読まない。電池付き RAM の無い ROM ではエラー（GB の MBC3 で時計だけのカートリッジは読める）。GB の MBC3 の時計は `.sav` の後ろから戻し、過ぎた時間は進めない。`-load-state` もあると、電池付き RAM はステートの中身になる |
| `-load-state FILE` | 電源を入れる代わりに、状態のファイル（`.state`）から始める |
| `-save-state FILE`・`-save-state-frame N` | N フレーム目（省略すると最後）のあとに状態を保存する |
| `-screenshot-frames N,N,...`・`-screenshot-every N`・`-screenshot-dir DIR` | 指定のフレームの画面を `DIR/frame000123.png` に保存する（`DIR` は既にあるもの） |
| `-video-file FILE`・`-video-scale N` | 動かしたフレームすべての画面と音を MP4（H.264・AAC）で保存する（動かすフレームが要るので、`-stop-frame` か `-autoplay` と使う）。失敗したときは、前からあるファイルを上書きしない。画面はドットをぼかさずに N 倍（省略すると 3 倍）に拡大する。[ffmpeg](https://ffmpeg.org/) を PATH に入れておく（macOS: `brew install ffmpeg`、Ubuntu: `sudo apt install ffmpeg`）。macOS では、PATH に無くても Homebrew と MacPorts の置き場所から探す |
| `-print-memory ADDR,...` | PNG を保存するときと最後に、CPU のメモリの値を表示する（16 進）。アドレスは `0xFFFF` までしか指定できないので、`0x02000000` から始まる GBA の RAM はまだ見られない |
| `-trace-file FILE`・`-trace-start-frame N`・`-trace-stop-frame N` | デバッグ用。N〜N フレーム目（省略すると最初・最後）の実行ログを書く。書くものは次の 2 つで選ぶ（どちらかが要る）。いまは NES のみで、ほかのハードではエラー |
| `-trace-instructions` | 実行ログに CPU の命令ごとに 1 行を書く（NES は nestest.log の形）。1 フレームで約 1 万行になる |
| `-trace-memory-access ADDR-ADDR,ADDR,...` | 実行ログに、CPU がこの範囲のアドレスを読み書きしたら 1 回 1 行を書く（16 進）。行には読み書きした瞬間の時刻の位置（NES は PPU のドットとライン）が付く。DMA の読み書きは書かない |

```bash
# 600 フレーム目まで動かしながら自動操作スクリプトを電源投入から再生し、600 フレーム目の画面を PNG に保存する
./game-emulator headless -stop-frame 600 -autoplay play.txt -screenshot-frames 600 game.nes

# 保存した状態から自動操作スクリプトを再生し、最後に CPU のメモリの値を表示する
./game-emulator headless -load-state start.state -autoplay play.txt -print-memory 0x0770,0x075F game.nes

# 保存した状態から Lua の自動操作スクリプトを再生し、止まったところで状態を保存する
./game-emulator headless -load-state start.state -autoplay grind.lua -save-state end.state game.nes

# 保存した状態から自動操作スクリプトを再生し、そのあいだの画面と音を動画にする
./game-emulator headless -load-state start.state -autoplay play.txt -video-file play.mp4 game.nes

# 10 フレーム目の命令と、I/O レジスタの読み書き（どのドットで読み書きしたか）を trace.log に書く
./game-emulator headless -load-state start.state -stop-frame 10 -trace-file trace.log -trace-start-frame 10 -trace-instructions -trace-memory-access 0x2000-0x401F game.nes

# RAM の $0770 がいつ読み書きされたかだけを trace.log に書く
./game-emulator headless -load-state start.state -stop-frame 600 -trace-file trace.log -trace-memory-access 0x0770 game.nes
```
