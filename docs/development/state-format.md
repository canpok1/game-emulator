# 状態のファイルの形式（ステート）

エミュレータの状態を保存した JSON の形式。ハードごとの中身は各ハードの `SaveState` が作り、`LoadState` が読む（`machine.Machine`）。エミュレータの機能（`internal/domain/emulator/state.go`）がそれを包み、どのハード・どの ROM の状態かを外側に付ける。ファイルの拡張子は `.state`。

## 方針

- **JSON（UTF-8）で、圧縮しない。** Go（gob など）にも、プログラムの版にも依存しない。キー名はここに書いたものが形式で、Go のフィールド名とは別に決める
- **部品の種類をキーにして、部品ごとの状態を値に置く。** 読み込むときは、**電源を入れた直後の値を初期値にして、JSON にあるキーだけ上書きする**。知らないキーは無視する
    - キーを足してもプログラムの版に関係なく読める（古いファイルは、足したキーが電源を入れた直後の値のまま読める）
    - 形式の版（`version`）は、**キーの意味が変わって古いファイルを正しく読めなくなるときだけ**上げる。キーを足すだけなら上げない
- 読み込みに失敗したとき（壊れている、領域の大きさが違う、値が範囲外など）は、状態を変えない
- 描いている途中の画面と、音を間引く途中経過（フィルタ）は保存しない。画面は読み込んだ次のフレームで描き直され、音は鳴らしている続きのまま使う

## ファイル名と置き場所

ウィンドウ版はメニューの「ステートを保存する」で、ROM と同じフォルダに `ROM名-日時.state`（日時は `20261211-120304` の形、手元の時刻）として保存する。同じ名前があれば `ROM名-日時-2.state` のように番号を付け、上書きしない。「ステートを読み込む」には、この形の名前のファイルを新しい順（日時、同じ日時なら番号の大きい順）に並べる。拡張子だけが違う ROM（`game.nes` と `game.gb`）を同じフォルダに置くと、ステートの名前が重なる（読み込もうとすると「別の ROM のステート」として断る）。画面なし（`game-emulator headless`）はファイル名を引数で指定する。電池付き RAM のあるカートリッジでは、ステートを読み込むと電池付き RAM もステートの中身になるので、読み込む前に `ROM名.sav` を `ROM名-日時.sav.bak` に控える。

## いつ保存するか

`RunFrame` の合間に保存・読み込みする。`RunFrame` はフレームを描き終えたところで返るので、読み込んだあとの次の `RunFrame` の入力から続きが再生できる。同じ状態から同じ入力を与えれば、同じフレームが同じ順で出る（`internal/domain/nes/machine_state_test.go`）。

## 外側（ステートのファイル全体）

```json
{
  "format": "game-emulator-state",
  "version": 1,
  "system": "nes",
  "rom_sha256": "76081aea...",
  "machine": { ... }
}
```

| キー | 値 |
|---|---|
| `format` | `"game-emulator-state"` で固定。違えばステートのファイルではないとして断る |
| `version` | 外側の形式の版（整数、いまは 1）。これより新しければ断る。無いか 1 未満なら、壊れたものとして断る |
| `system` | ハードの種類（`Machine.Info().System`。`nes`・`gb`）。いま動かしているハードと違えば断る |
| `rom_sha256` | ROM ファイルの中身全体（ヘッダを含む）の SHA-256（16進の小文字）。いま開いている ROM と違えば断る |
| `machine` | ハードの状態（下記）。ハードが `SaveState` で作り、`LoadState` で読む |

nes-go の状態のファイル（`format` が `"nes-go-state"`）も読める。中身が NES の状態と同じキーなので、`rom_sha256` が無ければ断り、ファイル全体を NES の `LoadState` へそのまま渡す。nes-go の形式を知っているのはエミュレータの機能のこの分かれ道と NES の `rom_sha256` だけ。nes-go のファイルの `rom_sha256` は PRG-ROM と CHR-ROM だけの SHA-256 なので、NES がカートリッジの値と比べて確かめる。保存すると、このページの形式になる。

## NES

`machine` の中身。キーは nes-go の状態のファイル（`format` が `nes-go-state`、`version` 1）の中身と同じにしてあり、それに省略できるキー（`cpu` の `irq_poll_i`・`jammed`・`interrupt_poll`、`bus` の `open_bus`・`oam_dma_pending`・`oam_dma_page`、`ppu` の `ignore_writes`・`io_latch_decay`・`sprite_evaluation`・`sprite_fetch`・`sprite_zero_hit_pending`・`address_bus`・`data_access`・`mask_delay`・`oam_corruption`）を足している。nes-go のファイルの `format` は知らないキーとして無視し、`rom_sha256` はあればカートリッジの PRG-ROM と CHR-ROM の SHA-256 と比べる（違えば断る）。そのため nes-go のファイルもそのまま読める（`test/it/state_test.go` が nes-go で保存したファイルで確かめる）。

```json
{
  "version": 1,
  "nes": { ... },
  "cpu": { ... },
  "ppu": { ... },
  "apu": { ... },
  "bus": { ... }
}
```

| キー | 値 |
|---|---|
| `version` | NES の状態の形式の版（整数、いまは 1）。これより新しければ断る。無いか 1 未満なら、壊れたものとして断る |
| `rom_sha256` | nes-go のファイルだけが持つ。PRG-ROM と CHR-ROM をつなげたものの SHA-256。あればカートリッジと比べて、違えば断る。保存するときは書かない |
| `nes`・`cpu`・`ppu`・`apu`・`bus` | 部品ごとの状態（下記）。無ければその部品は電源を入れた直後の状態になる |

数値は JSON の数値（10進）。バイト列は16進の文字列（`"00ff..."`、1バイト2文字）で書く。

### `nes`（命令とフレームの区切りのどこにいるか）

| キー | 値 |
|---|---|
| `ppu_delay_cycle` | 電源を入れた直後に PPU を止めておく残りの CPU サイクル（電源投入時は 7） |
| `cpu_before_cycle` | まだ PPU・APU を進めていない CPU のサイクル数。いまは PPU・APU を CPU の読み書きのたびに進めるので常に 0 で保存する。命令のあとでまとめて進めていたころのファイル（nes-go と前の版）には値が入っていて、読み込むと次の命令の前に進める |
| `frame_ended` | フレームを描き終えたところか。true なら、次はパッドの読み込みから始める |
| `cpu_cycle` | 電源を入れてからの CPU サイクル数（実行ログの CYC） |

### `cpu`

| キー | 値 |
|---|---|
| `registers` | `a`・`x`・`y`・`s`（スタックポインタ）・`p`（ステータス、bit 7 から N V R B D I Z C）・`pc` |
| `reset_pending` | 次の命令の前にリセットを受け付けるか（電源投入時は true） |
| `nmi_pending` | 次の命令の前に NMI を受け付けるか |
| `nmi_line` | 前のサイクルの終わりに見た NMI 線の状態（立ち上がりで NMI を出すため、前の値を覚える） |
| `irq_line` | IRQ 線の状態 |
| `irq_poll_i` | 前の版のファイルで、CLI・SEI・PLP の直後だけある。`interrupt_poll` が無いときに、IRQ を受け付けるか決める I（`4` か `0`。I を変える前の値）として使う。読むだけで書かない |
| `interrupt_poll` | 前の命令の最後から 2 番目のサイクルで割り込みを判定した結果（`nmi`・`irq`。次の命令の前に受け付けるもの）。無いときは前の版と同じく、`nmi_pending` と、`irq_line` と I（`irq_poll_i` があればそれ）から決める。そうして決まる値と同じときは書かない |
| `jammed` | STP で CPU が止まっているときだけ `true` で入る（無ければ止まっていない） |

### `ppu`

| キー | 値 |
|---|---|
| `registers` | `ppuctrl`・`ppumask`（$2000 に書いた値と、いま効いている PPUMASK。PPUMASK の表示のビットは書いてから遅れて効き、まだ効いていない値は `mask_delay` に入る）、`vblank`・`sprite_zero_hit`・`sprite_overflow`（PPUSTATUS の各ビット）、`oamaddr`。nes-go の `oamdma`（最後に $4014 に書いた値）は使わないので書かず、あっても読まない |
| `internal_registers` | `v`・`t`（15 ビット）・`x`（fine X、3 ビット）・`w`（書き込みトグル） |
| `background` | BG のシフトレジスタ `pattern_shift_low`・`pattern_shift_high`・`attribute_shift_low`・`attribute_shift_high`（16 ビット）と、次のタイル `next_tile_index`・`next_attribute`（パレット番号 0〜3）・`next_pattern_low`・`next_pattern_high`。属性は、上位 8 ビットが 8 ビットのシフトレジスタ、下位 8 ビットが属性のラッチのビットを 8 個並べ、ラッチを入れてから取得のドット（dot 1〜256・321〜336）でシフトした回数（0〜7）だけ 0 を入れながら左へずらしたもの（nes-go の形と同じ。読むときは bit 7 をラッチとする。シフトは多くて 7 回なので bit 7 は次のタイルの属性のまま残る） |
| `sprite` | `oam`（256 バイト）と `line_sprites`（描画の回路のスプライト 8 個ぶん。セカンダリ OAM の順に最大 8 個で、後ろの空きの枠（すべて 0）は書かない。`x`（X のカウンタ）・`attribute`・`pattern_low`・`pattern_high`（シフトレジスタ。いまのドットが bit 7、左右反転は済ませたもの）・`sprite_zero`（先頭のスプライトだけ。スプライト0か））。nes-go のファイルの `line_sprites` は次のラインに描くスプライトで、フレームの区切りで保存したものならそのまま同じ意味になる |
| `dot`・`scanline` | いまの位置（dot 0〜340、scanline 0〜261）。範囲外なら断る |
| `odd_frame` | 奇数フレームか |
| `read_buffer` | PPUDATA の読み出しバッファ |
| `io_latch` | PPU の I/O ラッチ（書き込み専用のレジスタを読んだときに返る値） |
| `frame_returned` | このフレームの画面をもう渡したか |
| `ignore_writes` | 電源投入直後で、最初のプリレンダーラインまで `$2000`・`$2001`・`$2005`・`$2006` への書き込みを無視しているあいだだけ `true` で入る。キーが無いとき（`ppu` ごと無いときも）は、ほかのキーと違って電源投入直後の値（`true`）ではなく `false` にする。そのため nes-go のファイルを読んでも書き込みを無視しない |
| `io_latch_decay` | I/O ラッチの bit 0〜7 が 0 に消えるまでの残りフレーム数（0〜5 の 8 個）。無いときは全ビットを入れ直した直後（すべて 5）とし、そうして決まる値と同じときは書かない |
| `sprite_evaluation` | スプライト評価の途中の状態。`secondary_oam`（32 バイト）・`buffer`（OAM から読んだ値）・`secondary_oam_address`（0〜31）・`secondary_oam_full`・`step`（いま調べているバイト 0〜3）・`ninth_found`・`oamaddr_wrapped`・`sprite_zero_found`・`reset_delay`（セカンダリ OAM のアドレスを戻すまでの残りドット 0〜2。0 なら書かない）。無いときはセカンダリ OAM が `$FF` で埋まり評価を始める前とし、そうして決まる値と同じときは書かない。そのため、可視ラインの dot 65〜256 で保存した nes-go のファイルを読むと、次のラインのスプライトが欠ける（nes-go のステートはふつうフレームの区切りで保存されるので影響しない） |
| `sprite_fetch` | スプライトのパターンの取得で読んだ `y`・`tile`・`attribute`。無いときはすべて 0 とし、すべて 0 なら書かない |
| `sprite_zero_hit_pending` | 前のドットでスプライト0ヒットが起き、次のドットで PPUSTATUS のフラグが立つところなら `true`。無いときは `false` とし、`false` なら書かない |
| `address_bus` | PPU のアドレスバス `address`（14 ビット）とオクタルラッチ `octal_latch`（アドレスの下位 8 ビット）。無いときは、BG とスプライトの取得が前のドットで出したアドレスとする（取得していないドットでは 0）。そうして決まる値と同じなら書かない |
| `data_access` | PPUDATA の読み書きの途中 `read`・`write`（bit n は残り n ドットのもの）と書く値 `value`、`$2006` の 2 回目から t を v へ写すまでの残りドット数 `v_update_delay`。無いときは途中のものは無いとし、すべて 0 なら書かない |
| `mask_delay` | PPUMASK に書いた値 `mask` と、表示のビットが効くまでの残りドット数 `dots`（0〜3。0 なら待っているものは無い）。無いときは待っているものは無いとし、待っていなければ書かない |
| `oam_corruption` | 待っている OAM の破損で上書きする行 `row`（描画を止めたときのセカンダリ OAM のアドレス、0〜31）。無いときは待っているものは無いとし、待っていなければ書かない |

### `apu`

| キー | 値 |
|---|---|
| `frame_counter` | `five_step`・`irq_inhibit`・`irq_flag`・`cycle`（シーケンスの頭からの CPU サイクル）・`write_delay`・`write_value`（効くのを待っている $4017 の書き込み） |
| `length_counters` | 矩形波 1・矩形波 2・三角波・ノイズの順に4つ。`enabled`・`halt`・`value` |
| `pulse1`・`pulse2` | `duty`・`step`・`timer_period`・`timer_value`・`envelope`・`sweep_enabled`・`sweep_period`・`sweep_negate`・`sweep_shift`・`sweep_divider`・`sweep_reload` |
| `triangle` | `step`・`timer_period`・`timer_value`・`control`・`linear_reload`・`linear_value`・`reload_flag` |
| `noise` | `mode`・`timer_period`・`timer_value`・`shift`（15 ビットの LFSR）・`envelope` |
| `dmc` | `irq_enabled`・`loop`・`irq_flag`・`timer_period`・`timer_value`・`sample_address`・`sample_length`・`current_address`・`bytes_remaining`・`sample_buffer`・`buffer_filled`・`shift`・`bits_remaining`・`silence`・`output_level` |
| `dmc_load_pending` | 前の版で、$4015 で DMC を始めた直後の読み出し（ロード DMA）を待っていたか。いまは DMC が読みたがっているかをサンプルバッファと残りバイトから決めるので、読み込んでも使わず、常に `false` で保存する |
| `cpu_cycles` | 電源を入れてからの CPU サイクル数（get / put サイクルの区別に使う） |
| `irq_line` | APU が CPU へ出している IRQ の状態 |

`envelope` は `start`・`loop`・`constant`・`volume`・`divider`・`decay`。

### `bus`

| キー | 値 |
|---|---|
| `wram` | CPU の RAM（$0000〜$07FF、2KB） |
| `io` | $4000〜$401F に最後に書いた値（32 バイト）。読み出しには使わない（$4000〜$4014・$4018〜$401F を読むとオープンバス）。$4016 の bit 0 は、次の put サイクルでコントローラのストローブ（`pad_strobe`）に移す元の値 |
| `exram` | カートリッジの RAM（$6000〜$7FFF、8KB。マッパー0 でも常に持つ） |
| `chr_ram` | CHR-RAM（8KB）。CHR-RAM のカートリッジのときだけ書く。CHR-ROM のカートリッジに `chr_ram` のある状態を読み込もうとしたら断る |
| `name_tables` | ネームテーブル $2000・$2400・$2800・$2C00 の4面（属性テーブルを含めて 1KB ずつ）。ミラーリングで使われない面も書く |
| `palettes` | パレット $3F00〜$3F1F（32 バイト）。$3F10・$3F14・$3F18・$3F1C は $3F00・$3F04・$3F08・$3F0C のミラーで、読み書きはミラー元へ行くので、ファイルのこの4バイトは使われない（電源投入時の 0 のまま） |
| `stall_cycles` | 前の版で、OAMDMA などで CPU を止める残りのサイクル数。いまは DMA を CPU の読み出しのサイクルの中で行うので常に 0 で保存する。前の版のファイルに値が入っていれば、読み込んだ次の命令のあとで進める |
| `oam_dma_pending`・`oam_dma_page` | `$4014` に書かれて、次の CPU の読み出しで始める OAMDMA と、写すページ。待っていなければ省く |
| `pad_strobe` | コントローラへ出しているストローブ（$4016 に書いた bit 0 を、CPU が get サイクルから put サイクルへ移るときに移したもの） |
| `pad_read_counts` | 1P・2P のコントローラを、ストローブのあと何回読んだか |
| `open_bus` | CPU のデータバスに最後に載った値（オープンバス）。0 なら省く |

バイト列の大きさが違うとき、値が範囲外（パッドの読み出し回数が 0〜8 でない、矩形波の `duty` が 3 を超えるなど、使うと表の範囲を外れる値）のときは断る。`nes` の `cpu_before_cycle`・`bus` の `stall_cycles` は 0〜1024、`ppu_delay_cycle` は 0〜7。範囲の一覧は `internal/domain/nes/*_state.go` の `validate`。パッドのボタンの状態は保存しない（フレームの区切りで保存すると、読み込んだ直後にパッドを読み込み直すため）。

## 状態を足すとき

部品に状態（フィールド）を足したら、次をそろえる。足し忘れると、読み込んだあとの振る舞いが保存しなかったときとずれる。

1. `internal/domain/nes/*_state.go` の状態の構造体と `state`・`setState`（範囲のある値は `validate` も）にキーを足す（キー名は英語の snake_case）
2. このドキュメントの表に足す
3. キーの意味を変えるときだけ `stateVersion` を上げる

`TestNESStateAllFields` は、部品のフィールドをすべて埋めて保存・読み込みし、同じ値に戻るかを確かめる。足し忘れるとここで失敗する（状態に入れないフィールドは、テストの `stateSkipFields` に理由と一緒に書く）。
