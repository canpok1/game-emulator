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

ウィンドウ版はメニューの「ステートを保存する」で、ROM と同じフォルダに `ROM名-日時.state`（日時は `20261211-120304` の形、手元の時刻）として保存する。同じ名前があれば `ROM名-日時-2.state` のように番号を付け、上書きしない。「ステートを読み込む」（と MCP の `list_states`）には、ROM と同じフォルダの拡張子が `.state` のファイルをすべて並べる。この形の名前のものを先に新しい順（日時、同じ日時なら番号の大きい順）に、そのほか（手で名前を付けたもの・別の ROM のもの）をあとに名前の順にする。別の ROM のステートは、読み込もうとすると「別の ROM のステート」として断る。拡張子だけが違う ROM（`game.nes` と `game.gb`）を同じフォルダに置くと、ステートの名前が重なり、どちらの ROM でも新しい順の側に並ぶ。画面なし（`game-emulator headless`）はファイル名を引数で指定する。電池付き RAM のあるカートリッジでは、ステートを読み込むと電池付き RAM もステートの中身になるので、読み込む前に `ROM名.sav` を `ROM名-日時.sav.bak` に控える。

## 中身と扱い

ステートは ROM そのものを含まない。ROM について書くのは、別の ROM のステートを断るための `rom_sha256`（[外側](#外側ステートのファイル全体)）だけ。ステートだけではゲームを動かせない。

ただし、ゲームの中身の一部を含む。

| ハード | ゲームの RAM | 画面のデータ | ROM から写した絵 |
|---|---|---|---|
| NES | `wram`・`exram` | `oam`・`name_tables`・`palettes` | `chr_ram`（CHR-RAM のカートリッジだけ） |
| GB | `wram`・`hram`・カートリッジの `ram` | `oam`・`vram` の $9800〜$9FFF（タイルの並び） | `vram` の $8000〜$97FF |
| GBA | `ewram`・`iwram`・カートリッジの `save` | `oam`・`palette`・`vram` のうちタイルの並び | `vram` の残り。`ewram`・`iwram` に絵を置くゲームもある |

「ROM から写した絵」は、ゲームのプログラムが ROM にある絵のデータを読み、CHR-RAM や VRAM へ書き込んだもの（圧縮を解いて書くゲームもある）。ステートを保存した時点で書き込まれていた絵が、そのまま入る。NES の CHR-ROM のカートリッジ（マッパー0 など）は、絵を ROM から直接読むので、ステートには入らない。

このため、市販ゲームの ROM で作ったステートは、絵を含まないものも含めて ROM と同じく扱う。リポジトリに置かず、公開・配布もしない。テストに使うステートは、`test/roms/` の ROM（ライセンスを明記したものと自作のもの）から作ったものだけにする。

## いつ保存するか

`RunFrame` の合間に保存・読み込みする。`RunFrame` はフレームを描き終えたところで返るので、読み込んだあとの次の `RunFrame` の入力から続きが再生できる。同じ状態から同じ入力を与えれば、同じフレームが同じ順で出る（`internal/domain/nes/machine_state_test.go`・`internal/domain/gb/machine_state_test.go`・`internal/domain/gba/machine_state_test.go`）。通信ケーブルでつないでいるあいだは、フレームの途中で相手を待つことがあり、片方だけ前の状態に戻ると 2 台が食い違うので、保存も読み込みも断る。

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
| `system` | ハードの種類（`Machine.Info().System`。`nes`・`gb`・`gba`）。いま動かしているハードと違えば断る |
| `rom_sha256` | ROM ファイルの中身全体（ヘッダを含む）の SHA-256（16進の小文字）。いま開いている ROM と違えば断る |
| `machine` | ハードの状態（下記）。ハードが `SaveState` で作り、`LoadState` で読む |

## NES

`machine` の中身。部品の中の状態を、省かずにそのままの形で書く（値が 0 でもキーを書く）。nes-go の状態のファイルと、版 1 の状態のファイルは読まない（版 2 で、nes-go と前の版を読むための変換をやめた）。

```json
{
  "version": 2,
  "nes": { ... },
  "cpu": { ... },
  "ppu": { ... },
  "apu": { ... },
  "bus": { ... },
  "mapper": { ... }
}
```

| キー | 値 |
|---|---|
| `version` | NES の状態の形式の版（整数、いまは 2）。2 でなければ断る。無いか 1 未満なら、壊れたものとして断る |
| `nes`・`cpu`・`ppu`・`apu`・`bus`・`mapper` | 部品ごとの状態（下記）。無ければその部品は電源を入れた直後の状態になる |

数値は JSON の数値（10進）。バイト列は16進の文字列（`"00ff..."`、1バイト2文字）で書く。

### `nes`（命令とフレームの区切りのどこにいるか）

| キー | 値 |
|---|---|
| `ppu_delay_cycle` | 電源を入れた直後に PPU を止めておく残りの CPU サイクル（電源投入時は 7） |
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
| `interrupt_poll` | 前の命令の最後から 2 番目のサイクルで割り込みを判定した結果（`nmi`・`irq`。次の命令の前に受け付けるもの） |
| `jammed` | STP で CPU が止まっているか |

### `ppu`

| キー | 値 |
|---|---|
| `registers` | `ppuctrl`・`ppumask`（$2000 に書いた値と、いま効いている PPUMASK。PPUMASK の表示のビットは書いてから遅れて効き、まだ効いていない値は `mask_delay` に入る）、`vblank`・`sprite_zero_hit`・`sprite_overflow`（PPUSTATUS の各ビット）、`oamaddr` |
| `internal_registers` | `v`・`t`（15 ビット）・`x`（fine X、3 ビット）・`w`（書き込みトグル） |
| `background` | BG のパターンのシフトレジスタ `pattern_shift_low`・`pattern_shift_high`（16 ビット）、属性のシフトレジスタ `attribute_shift_low`・`attribute_shift_high`（8 ビット）と次のタイルの属性のラッチ `attribute_latch`（パレット番号 0〜3）、次のタイル `next_tile_index`・`next_attribute`（パレット番号 0〜3）・`next_pattern_low`・`next_pattern_high` |
| `sprite` | `oam`（256 バイト）、`line_sprites`（描画の回路のスプライト 8 個。セカンダリ OAM の順に `counter`（X のカウンタ）・`attribute`・`pattern_low`・`pattern_high`（シフトレジスタ。いまのドットが bit 7、左右反転は済ませたもの））、`sprite_zero`（`line_sprites` の先頭がスプライト0か） |
| `dot`・`scanline` | いまの位置（dot 0〜340、scanline 0〜261）。範囲外なら断る |
| `odd_frame` | 奇数フレームか |
| `read_buffer` | PPUDATA の読み出しバッファ |
| `io_latch` | PPU の I/O ラッチ（書き込み専用のレジスタを読んだときに返る値） |
| `frame_returned` | このフレームの画面をもう渡したか |
| `ignore_writes` | 電源投入直後で、最初のプリレンダーラインまで `$2000`・`$2001`・`$2005`・`$2006` への書き込みを無視しているあいだ `true` |
| `io_latch_decay` | I/O ラッチの bit 0〜7 が 0 に消えるまでの残りフレーム数（0〜5 の 8 個） |
| `sprite_evaluation` | スプライト評価の途中の状態。`secondary_oam`（32 バイト）・`buffer`（OAM から読んだ値）・`secondary_oam_address`（0〜31）・`secondary_oam_full`・`step`（いま調べているバイト 0〜3）・`ninth_found`・`oamaddr_wrapped`・`sprite_zero_found`・`reset_delay`（セカンダリ OAM のアドレスを戻すまでの残りドット 0〜2） |
| `sprite_fetch` | スプライトのパターンの取得で読んだ `y`・`tile`・`attribute` |
| `sprite_zero_hit_pending` | 前のドットでスプライト0ヒットが起き、次のドットで PPUSTATUS のフラグが立つところなら `true` |
| `address_bus` | PPU のアドレスバス `address`（14 ビット）とオクタルラッチ `octal_latch`（アドレスの下位 8 ビット） |
| `data_access` | PPUDATA の読み書きの途中 `read`・`write`（bit n は残り n ドットのもの）と書く値 `value`、`$2006` の 2 回目から t を v へ写すまでの残りドット数 `v_update_delay` |
| `mask_delay` | PPUMASK に書いた値 `mask` と、表示のビットが効くまでの残りドット数 `dots`（0〜3。0 なら待っているものは無い） |
| `oam_corruption` | 待っている OAM の破損があるか `pending` と、上書きする行 `row`（描画を止めたときのセカンダリ OAM のアドレス、0〜31） |

### `apu`

| キー | 値 |
|---|---|
| `frame_counter` | `five_step`・`irq_inhibit`・`irq_flag`・`cycle`（シーケンスの頭からの CPU サイクル）・`write_delay`・`write_value`（効くのを待っている $4017 の書き込み）・`irq_clear_pending`（$4015 を読み、次の get サイクルの頭でフラグを下ろすのを待っている。このキーを足す前に保存した状態のファイルには無く、無いときは偽） |
| `length_counters` | 矩形波 1・矩形波 2・三角波・ノイズの順に4つ。`enabled`・`halt`・`value` |
| `pulse1`・`pulse2` | `duty`・`step`・`timer_period`・`timer_value`・`envelope`・`sweep_enabled`・`sweep_period`・`sweep_negate`・`sweep_shift`・`sweep_divider`・`sweep_reload` |
| `triangle` | `step`・`timer_period`・`timer_value`・`control`・`linear_reload`・`linear_value`・`reload_flag` |
| `noise` | `mode`・`timer_period`・`timer_value`・`shift`（15 ビットの LFSR）・`envelope` |
| `dmc` | `irq_enabled`・`loop`・`irq_flag`・`timer_period`・`timer_value`・`sample_address`・`sample_length`・`current_address`・`bytes_remaining`・`sample_buffer`・`buffer_filled`・`shift`・`bits_remaining`・`silence`・`output_level`・`load_delay`（`$4015` で始めてからロード DMA を頼むまでに残っている APU サイクルの区切り、0〜2。このキーを足す前に保存した状態のファイルには無く、無いときは 0）・`disable_delay`（`$4015` で無効にしてから残りバイトを 0 にするまでに残っている CPU サイクル、0〜5）・`implicit_abort_armed`（中止される DMA が起きうる時機に有効にしたか）・`one_cycle_dma`（1 サイクルだけの DMA を頼んでいるか）。この 3 つは足す前に保存した状態のファイルには無く、無いときは 0・false |
| `cpu_cycles` | 電源を入れてからの CPU サイクル数（get / put サイクルの区別に使う） |
| `irq_line` | APU が CPU へ出している IRQ の状態 |

`envelope` は `start`・`loop`・`constant`・`volume`・`divider`・`decay`。

### `bus`

| キー | 値 |
|---|---|
| `wram` | CPU の RAM（$0000〜$07FF、2KB） |
| `exram` | カートリッジの RAM（$6000〜$7FFF、8KB。マッパー0 でも常に持つ。MMC1 で切り離しているあいだも中身は保つ） |
| `chr_ram` | CHR-RAM（8KB）。CHR-RAM のカートリッジのときだけ書く。CHR-ROM のカートリッジに `chr_ram` のある状態を読み込もうとしたら断る |
| `name_tables` | ネームテーブル $2000・$2400・$2800・$2C00 の4面（属性テーブルを含めて 1KB ずつ）。ミラーリングで使われない面も書く |
| `palettes` | パレット $3F00〜$3F1F（32 バイト）。$3F10・$3F14・$3F18・$3F1C は $3F00・$3F04・$3F08・$3F0C のミラーで、読み書きはミラー元へ行くので、ファイルのこの4バイトは使われない（電源投入時の 0 のまま） |
| `oam_dma_pending`・`oam_dma_page` | `$4014` に書かれて、次の CPU の読み出しで始める OAMDMA と、写すページ |
| `pad_output` | `$4016` に最後に書いた値。bit 0 を、次の put サイクルでコントローラのストローブ（`pad_strobe`）に移す |
| `pad_strobe` | コントローラへ出しているストローブ（$4016 に書いた bit 0 を、CPU が get サイクルから put サイクルへ移るときに移したもの） |
| `pad_read_counts` | 1P・2P のコントローラを、ストローブのあと何回読んだか |
| `open_bus` | CPU の外のデータバスに最後に載った値（オープンバス） |
| `internal_bus` | CPU の中のデータバスに最後に載った値（`$4015` の bit 5）。DMA の読み出しでは変わらず、`$4015` の読み出しではこちらだけが変わる。このキーを足す前に保存した状態のファイルには無く、無いときは 0 |

バイト列の大きさが違うとき、値が範囲外（パッドの読み出し回数が 0〜8 でない、矩形波の `duty` が 3 を超えるなど、使うと表の範囲を外れる値）のときは断る。`ppu_delay_cycle` は 0〜7、`line_sprites` は 8 個、`io_latch_decay` は 8 個。範囲の一覧は `internal/domain/nes/*_state.go` の `validate` と、マッパーの `validateState`（`internal/domain/nes/cartridge_*.go`）。パッドのボタンの状態は保存しない（フレームの区切りで保存すると、読み込んだ直後にパッドを読み込み直すため）。

### `mapper`

カートリッジのマッパーのレジスタ。マッパーごとのキーを 1 つだけ持ち、状態の無いマッパー0 では `{}`。いま差しているカートリッジと違うマッパーのキーがあれば断る（`rom_sha256` で ROM を確かめているので、手で作った状態のファイルでだけ起きる）。

| キー | 値 |
|---|---|
| `mmc1` | マッパー1。`shift`（送りかけのビット）・`shift_count`（送ったビットの数、0〜4）・`control`・`chr_bank0`・`chr_bank1`・`prg_bank`（5 ビットのレジスタ、0〜31）・`last_write_cycle`・`has_last_write`（最後にレジスタへ書いた CPU サイクル。続けたサイクルの書き込みを無視するのに使う） |

## GB

`machine` の中身。NES と同じく、部品の中の状態を省かずにそのままの形で書く。

```json
{
  "version": 1,
  "cpu": { ... },
  "bus": { ... },
  "ppu": { ... },
  "apu": { ... },
  "cartridge": { ... }
}
```

NES と同じく、バイト列の大きさが違うとき・値が範囲外のときは断る。白黒の GB の状態に GBC にしか無い値（VRAM・WRAM のバンク、背景マップの属性）が 0 でなく入っているときも断る。範囲の一覧は `internal/domain/gb/*_state.go` の `validate`。

| キー | 値 |
|---|---|
| `version` | GB の状態の形式の版（整数、いまは 1）。これより新しければ断る。無いか 1 未満なら、壊れたものとして断る |
| `cpu`・`bus`・`ppu`・`apu`・`cartridge` | 部品ごとの状態（下記）。無ければその部品は電源を入れた直後の状態になる |

数値とバイト列の書き方は NES と同じ。

### `cpu`

| キー | 値 |
|---|---|
| `registers` | `a`・`f`（下位 4 ビットは 0 にして読む）・`b`・`c`・`d`・`e`・`h`・`l`・`sp`・`pc` |
| `ime` | 割り込みのマスター許可 |
| `ei_delay` | EI の効果が出るまでの残りの命令の数（0〜2） |
| `halted`・`halt_bug`・`stopped`・`locked` | HALT で止まっている・HALT のバグで次の取り出しで PC を進めない・STOP で止まっている・無効な命令で止まった |

### `bus`

| キー | 値 |
|---|---|
| `wram`・`hram` | WRAM（白黒の GB は 8KB、GBC（CGB モード）は 8 バンクの 32KB）・HRAM（127 バイト） |
| `interrupt_flag`・`interrupt_enable` | IF（bit 0〜4）・IE |
| `stopped` | STOP でシステムカウンタを止めている（白黒の GB は画面も止める。GBC は画面を進め、`ppu.frozen_access` で VRAM・OAM を使えるかを固める） |
| `joypad_select` | JOYP の bit 4・5。押しているボタンは入れない（読み込んだ次の `RunFrame` で入れ直す） |
| `timer` | `counter`（14 ビットのシステムカウンタ。DIV はその上位 8 ビット）・`tima`・`tma`・`tac`・`overflowed`（TIMA があふれた次の M サイクルで TMA を入れる）・`reloading`（TMA を入れた M サイクル） |
| `serial` | `sb`・`sc`・`clock_high`（内部クロックの高低）・`count`（この転送で送ったビット数、0〜7） |
| `dma` | OAM DMA。`register`（$FF46 に書いた値）・`starting`（始めるまでの残り M サイクル、0〜1）・`pending_src`・`active`・`src`・`index`（次に写すバイト、0〜160。160 は写し終えたあと） |
| `double_speed`・`speed_prepare`・`speed_switch_wait`・`odd_cycle` | GBC の倍速モード。倍速で動いているか（SPD の bit 7）・切り替えの準備（bit 0）・切り替えのあと CPU が止まっている残りの M サイクル数（0〜2050。0 でなければ CPU は STOP と同じく命令を実行しない）・倍速で音とカートリッジの時計を進めない側の M サイクルか（倍速ではこれらを 2 M サイクルに 1 回進める）。白黒の GB では `double_speed` は偽、`speed_switch_wait` は 0 |
| `vdma` | GBC の VRAM への DMA。`src`・`dst`（次に読む・書く番地。`dst` は VRAM の中の位置が下位 13 ビット）・`blocks`（残りの 16 バイトの数、0〜128）・`hblank`（HDMA が進んでいる）・`running`（いま写している）・`hblank_edge`（HBlank に入ったのをまだ見ていない）・`missed`（HALT のあいだに HBlank を逃した）。白黒の GB では `hblank`・`running` は偽 |
| `wram_bank`・`rp`・`opri`・`undocumented` | GBC で増えるレジスタ。WBK（0〜7）・RP（書けるビットだけ）・OPRI・$FF72〜$FF75（4 バイト）。白黒の GB では使わない |

### `ppu`

| キー | 値 |
|---|---|
| `vram`・`oam` | VRAM（白黒の GB は 8KB、GBC（CGB モード）は 2 バンクの 16KB）・OAM（160 バイト） |
| `vram_bank` | GBC の VBK（0〜1）。白黒の GB では 0 |
| `bg_palette`・`obj_palette` | GBC の背景・スプライトのカラーパレット。`ram`（64 バイト）・`index`（BGPI・OBPI の番地と自動加算）。白黒の GB では使わない |
| `lcdc`・`stat`・`scy`・`scx`・`lyc`・`bgp`・`obp0`・`obp1`・`wy`・`wx` | レジスタ。`stat` は割り込みの条件のビット（bit 3〜6）だけ |
| `line`・`dot`・`ly`・`mode` | いまのライン（0〜153）・ラインの中のドット（0〜455）・LY で見える値・モード（0〜3） |
| `stat_line`・`lyc_equal` | STAT 割り込みの線・LYC = LY の比べた結果 |
| `window_y`・`window_line`・`window_active` | ウィンドウの Y 条件・ウィンドウのライン番号・このラインでウィンドウに切り替えたか |
| `x`・`discard`・`stall` | モード 3 の、次に出す画素の X・ラインの初めに捨てる画素の数・止まるドット数 |
| `bg_fifo`・`bg_head`・`bg_len` | 背景の FIFO（16 画素。bit 0〜1 が色番号。GBC では bit 2〜4 が背景のパレットの番号、bit 7 が優先）・先頭の位置・入っている数 |
| `fetcher` | タイルの取得。`step`（0〜3）・`dots`・`tile_x`・`window`・`tile`・`attr`（GBC の背景マップの属性。白黒の GB では 0）・`row`（0〜7）・`low`・`high` |
| `objs` | モード 2 で選んだスプライト（10 個まで）。それぞれ `x`・`y`・`tile`・`attr`・`fetched` |
| `obj_fifo` | スプライト用の FIFO（8 画素）。それぞれ `color`・`palette`（白黒の GB では OBP0 か OBP1 の値、GBC ではスプライトのカラーパレットの番号 0〜7）・`priority`・`order`（そのスプライトの、いまのラインで選んだ中での順 0〜9。GBC で重なったときの優先に使う） |
| `obj_tile`・`obj_tile_window`・`obj_tile_used` | スプライトが背景の取得の終わりを待ったタイル |
| `dma_active`・`oam_blocked` | OAM DMA の転送中か・このラインのモード 2 で OAM を読めなかったか |
| `frozen_access` | GBC で CPU が `STOP` や速さの切り替えで止まっているあいだ、画面が VRAM・OAM を使えるか（0 = 使える、1 = OAM だけ使えない、2 = どちらも使えない）。白黒の GB では 0 |
| `hide_frame`・`first_line` | LCD を入れた最初のフレームを出さないか・LCD を入れた直後のライン 0 か |

描いている途中の画面は入れない（`RunFrame` は VBlank に入ったところで返るので、次のフレームで描き直される）。

### `apu`

| キー | 値 |
|---|---|
| `power`・`nr50`・`nr51`・`div_apu` | APU の電源・NR50・NR51・DIV-APU のカウンタ |
| `ch1`・`ch2` | 矩形波。`active`・`duty`（0〜3）・`length`・`envelope`・`period`・`timer`（周期のカウンタ）・`step`（波形の歩、0〜7）・`clocking`（電源を入れてからトリガーしたか）・`silent`（電源を入れてから歩を進めていないか） |
| `sweep` | CH1 のスイープ。`register`（NR10）・`shadow`（影の周期）・`enabled`・`timer`・`negated`（減らす向きで計算したか） |
| `ch3` | 波形。`active`・`dac_on`・`length`・`level`（0〜3）・`period`・`timer`・`index`（0〜31）・`sample`（バッファ）・`ram`（波形 RAM、16 バイト）・`read_now` |
| `ch4` | ノイズ。`active`・`length`・`envelope`・`poly`（NR43）・`timer`・`lfsr`・`out`（最後に押し出したビット） |

`length` は `remain`（止まるまでの残り）・`enabled`、`envelope` は `register`（NRx2）・`volume`（0〜15）・`up`・`pace`・`timer`。音を間引く途中経過は入れない。

### `cartridge`

外部 RAM は MBC によらず `ram`（中身。外部 RAM の無いカートリッジでは空）・`ram_enabled` に置く。MBC のレジスタは MBC ごとのキーを 1 つだけ持ち、MBC の無いカートリッジは持たない。いま差しているカートリッジと違う MBC のキーがあれば断る。電池付きのカートリッジでは、読み込むと `.sav` に書き戻す印を付ける。

| キー | 値 |
|---|---|
| `mbc1` | `bank1`（5 ビット）・`bank2`（2 ビット）・`mode`（0〜1） |
| `mbc3` | `rom_bank`（1〜127）・`select`（$4000〜$5FFF に書いた値）・`clock`（時計付きのときだけ。`registers`・`latched`（S・M・H・DL・DH の 5 バイト）・`sub`（いまの秒の中で進んだ M サイクル数）・`latch_armed`） |
| `mbc5` | `rom_bank`（0〜511）・`ram_bank`（0〜15） |

時計は保存したときの値のまま戻し、保存してから過ぎた時間は進めない（`.sav` から戻すときは進める）。

## GBA

`machine` の中身。NES と同じく、部品の中の状態をそのままの形で書く。ほかの値から決まるもの（WAITCNT で決まる待ちのサイクル数など）は書かず、読み込むときに決め直す。

```json
{
  "version": 1,
  "cpu": { ... },
  "bus": { ... },
  "ppu": { ... },
  "apu": { ... },
  "timers": [ ... ],
  "dma": { ... },
  "cartridge": { ... }
}
```

GBA はサイクルごとに部品を進めないので、時刻をいくつも持つ。どれも、電源を入れてからのサイクル数。時刻どうしが合わないとき（次に HBlank になる時刻が、いまより前など）も断る。そのほか、バイト列の大きさが違うとき・使うと表の範囲を外れたり終わらなくなったりする値のときに断る。レジスタの使われないビットは確かめない。範囲の一覧は `internal/domain/gba/*_state.go` の `validate`。

| キー | 値 |
|---|---|
| `version` | GBA の状態の形式の版（整数、いまは 1）。これより新しければ断る。無いか 1 未満なら、壊れたものとして断る |
| ほか | 部品ごとの状態（下記）。無ければその部品は電源を入れた直後の状態になる。ただし、時刻（`bus.now`・`ppu.next_at`・`apu.at`・`apu.next_step`）が合わなくなるので、`bus`・`ppu`・`apu` を欠いた状態は、電源を入れた直後のもののほかは断る |

数値とバイト列の書き方は NES と同じ。16 ビットのレジスタは、書いた値を 16 ビットのまま持つ。

### `cpu`

| キー | 値 |
|---|---|
| `r`・`cpsr` | いまのモードの R0〜R15・CPSR。R15 は次に実行する命令 + 8（Thumb は + 4） |
| `banked_sp_lr`・`spsr` | モードごとの R13・R14 の組と SPSR。User・FIQ・IRQ・Supervisor・Abort・Undefined の順。いまのモードの R13・R14 は `r` にあり、ここの値は使わない |
| `user_r8_r12`・`fiq_r8_r12` | 使っていないほうの R8〜R12（FIQ モードなら User の、それ以外なら FIQ の） |
| `pipe` | 先に読んだ命令 2 つ（次に実行するもの・その次） |
| `halted` | HALT か STOP で止まっている |
| `fetch_n`・`prefetched` | カートリッジの上の命令の、次の読み出しが N サイクルになるか・先読みで先に済んでいるサイクル数 |
| `bios_latch` | BIOS の外から BIOS を読んだときに見える値 |

### `bus`

| キー | 値 |
|---|---|
| `now` | いまの時刻 |
| `ewram`・`iwram` | 作業用メモリ（256KB・32KB） |
| `stopped` | STOP で、CPU のほかの部品も止まっている |
| `waitcnt`・`postflg`・`memory_control` | WAITCNT・POSTFLG・`$04000800` |
| `serial` | 通信のレジスタ（`$04000120`〜`$04000159`）に書いた値。16 ビットずつ |
| `interrupt_enable`・`interrupt_flag`・`interrupt_master` | IE・IF・IME |
| `key_control`・`key_matched` | KEYCNT・その条件が成り立っているか。押しているボタンは入れない（読み込んだ次の `RunFrame` で入れ直す） |

### `ppu`

| キー | 値 |
|---|---|
| `palette`・`vram`・`oam` | パレット（1KB）・VRAM（96KB）・OAM（1KB） |
| `dispcnt`・`dispstat`・`green_swap`・`mosaic` | レジスタ |
| `line`・`next_at` | いまのライン（VCOUNT、0〜227）・次に HBlank かラインの頭になる時刻 |
| `backgrounds` | BG0〜BG3 の `control`（BGxCNT）・`x`・`y`（スクロール） |
| `affine` | BG2・BG3 の `pa`〜`pd`・`ref_x`・`ref_y`（レジスタ）・`x`・`y`（いまのラインの左端に出す位置） |
| `windows` | `horizontal`・`vertical`（WIN0・WIN1 の範囲）・`inside`・`outside`（WININ・WINOUT） |
| `blend` | `control`・`alpha`・`brightness`（BLDCNT・BLDALPHA・BLDY） |

描いている画面は、STOP で止まっているときだけ `frame`（240 × 160 の RGBA）に入れる。止まっているあいだは同じ画面を出し続け、ラインの途中で止まったなら、起きたあとはそこから続きを描くため。ふだんは入れない（`RunFrame` は VBlank に入ったところで返るので、次のフレームで全体を描き直す）。

### `apu`

| キー | 値 |
|---|---|
| `at` | どの時刻まで音を進めたか |
| `registers` | `$04000060`〜`$0400008F` の、読めるビット。16 ビットずつ |
| `next_step`・`step` | 512 Hz のシーケンサーを次に進める時刻・何回目か（0〜7） |
| `channel1`・`channel2` | 矩形波。`on`（鳴っているか）・`frequency`（周波数の値）・`length`・`envelope`・`position`（波の形のどこか、0〜7）・`left`（次に進むまでのサイクル数） |
| `sweep` | チャンネル 1 のスイープ。`frequency`（計算の元の値）・`on`・`left` |
| `channel3` | 波形。`on`・`frequency`・`length`・`position`（0〜63）・`left`・`ram`（波形 RAM の 2 つの面） |
| `channel4` | 雑音。`on`・`length`・`envelope`・`lfsr`（乱数）・`high`（高いほうを出しているか）・`left` |
| `fifo` | A・B の `data`（32 個）・`first`（次に出す場所）・`count`（残りの数）・`sample`（出している値） |

`length` は `left`（残り）・`used`（長さを使うか）、`envelope` は `volume`（0〜15）・`up`・`interval`・`left`（次に変えるまで）。サンプルを作っている途中経過は入れない。

### `timers`・`dma`

| キー | 値 |
|---|---|
| `timers` | タイマー 0〜3 の `reload`・`control`・`count`（時刻 `since` でのカウンタの値）・`since` |
| `dma.active` | 写している DMA のビット |
| `dma.channels` | DMA0〜3 の `source`・`dest`・`length`・`control`（レジスタ）・`src`・`dst`・`left`（写している最中の写し元・写し先・残りの回数）・`started`（1 回目を写したあとか） |

### `cartridge`

`save` はセーブの中身（セーブの無いカートリッジでは空）。`flash`・`eeprom` は、その種類のカートリッジだけが持つ。いま差しているカートリッジと違えば断る。読み込むと `.sav` に書き戻す印を付ける。

| キー | 値 |
|---|---|
| `flash` | `state`（次の書き込みを何とみなすか。0 = ふつう、1 = `$AA` のあと、2 = コマンド、3 = 書く値、4 = バンクの番号）・`erasing`（消去のコマンドの 1 つ目を受け取ったか）・`show_id`（番号を見せているか）・`bank` |
| `eeprom` | `sized`（大きさが決まったか）・`request`（受け取ったビット。1 つを 1 バイトで書く）・`left`（受け取るビットの残り）・`reply`・`reply_left`（返す値とその残りのビット数） |

## 状態を足すとき

部品に状態（フィールド）を足したら、次をそろえる。足し忘れると、読み込んだあとの振る舞いが保存しなかったときとずれる。

1. `internal/domain/nes/*_state.go`・`internal/domain/gb/*_state.go`・`internal/domain/gba/*_state.go` の状態の構造体と `state`・`setState`（範囲のある値は `validate` も）にキーを足す（キー名は英語の snake_case）
2. このドキュメントの表に足す
3. キーの意味を変えるときだけ、そのハードの `stateVersion` を上げる

`TestNESStateAllFields`・`TestGBStateAllFields`・`TestStateAllFields`（GBA）は、部品のフィールド（マッパーの中身を含む。マッパーごとに、GBA はセーブの種類ごとに、カートリッジを替えて確かめる）をすべて埋めて保存・読み込みし、同じ値に戻るかを確かめる。足し忘れるとここで失敗する（状態に入れないフィールドは、テストの `stateSkipFields` に理由と一緒に書く）。
