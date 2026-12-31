# メモリマップ・OAM DMA・電源投入時の値

GB のアドレスバスは 16 ビット。ROM・RAM・I/O をすべてこの空間で読み書きする。

出典: [Memory Map](https://gbdev.io/pandocs/Memory_Map.html)

## アドレス空間

| 範囲 | 内容 | 補足 |
|---|---|---|
| `$0000`〜`$3FFF` | ROM のバンク 0（16KB） | カートリッジ。ふつうは固定（[cartridge.md](./cartridge.md)） |
| `$4000`〜`$7FFF` | ROM のバンク 1〜N（16KB） | カートリッジ。MBC で切り替える。この範囲への書き込みは MBC のレジスタへの書き込み |
| `$8000`〜`$9FFF` | VRAM（8KB） | タイルとタイルマップ（[ppu.md](./ppu.md#vram)） |
| `$A000`〜`$BFFF` | 外部 RAM（8KB） | カートリッジ。MBC で切り替える。無ければ（または無効なら）読むと `$FF` のことが多い |
| `$C000`〜`$DFFF` | WRAM（8KB） | |
| `$E000`〜`$FDFF` | エコー RAM | `$C000`〜`$DDFF` と同じものが見える（読み書きとも） |
| `$FE00`〜`$FE9F` | OAM | スプライトの属性（[ppu.md](./ppu.md#oam)） |
| `$FEA0`〜`$FEFF` | 使えない | DMG では、PPU が OAM を使っているあいだ（モード 2・3、下の「VRAM と OAM を読み書きできる時間」）は `$FF`（読むと OAM 破損のバグが起きる）、それ以外は `$00` を読む |
| `$FF00`〜`$FF7F` | I/O レジスタ | 下の表 |
| `$FF80`〜`$FFFE` | HRAM | |
| `$FFFF` | IE | 割り込みの許可（[cpu.md](./cpu.md#割り込み)） |

- `$0000`〜`$00FF` には `RST`（`$00`・`$08`・…・`$38`）と割り込み（`$40`・`$48`・`$50`・`$58`・`$60`）の飛び先がある
- `$0100`〜`$014F` はカートリッジのヘッダ（[cartridge.md](./cartridge.md#ヘッダ)）

出典: [Memory Map](https://gbdev.io/pandocs/Memory_Map.html)

## I/O レジスタ

DMG にあるもの。

| 範囲 | 内容 | 要約 |
|---|---|---|
| `$FF00` | JOYP | [joypad.md](./joypad.md) |
| `$FF01`〜`$FF02` | シリアル転送（SB・SC） | 下の節 |
| `$FF04`〜`$FF07` | タイマー（DIV・TIMA・TMA・TAC） | [timer.md](./timer.md) |
| `$FF0F` | IF | [cpu.md](./cpu.md#割り込み) |
| `$FF10`〜`$FF26` | 音 | [apu.md](./apu.md) |
| `$FF30`〜`$FF3F` | 波形 RAM | [apu.md](./apu.md#ch3-波形) |
| `$FF40`〜`$FF45`・`$FF47`〜`$FF4B` | 画面（LCDC・STAT・SCY・SCX・LY・LYC・BGP・OBP0・OBP1・WY・WX） | [ppu.md](./ppu.md) |
| `$FF46` | OAM DMA | 下の節 |
| `$FF50` | 起動 ROM を外す | 起動 ROM が最後に書く。起動 ROM が外れたあとは意味が無い（[cpu.md](./cpu.md#電源投入起動-rom-のあと)） |

- **表に無いアドレスを読むと `$FF`、書いても無視される。** レジスタの使われていないビットは 1 で読め、書けない
- GBC のレジスタ（`$FF4C`〜`$FF4D`・`$FF4F`・`$FF51`〜`$FF56`・`$FF68`〜`$FF6C`・`$FF70`・`$FF72`〜`$FF75`。VRAM・WRAM のバンク、カラーパレット、速度切り替えなど）は DMG には無い（[cgb.md](./cgb.md#増える-io-レジスタ)）

出典: [Memory Map](https://gbdev.io/pandocs/Memory_Map.html#io-registers)、[Hardware Registers](https://gbdev.io/pandocs/Hardware_Reg_List.html)

## シリアル転送

`$FF01`〜`$FF02`。通信ケーブルで 1 バイトずつやり取りする。

- SB（`$FF01`）：送るバイト。転送中は 1 ビットずつ左へ押し出され、相手からのビットが右から入る
- SC（`$FF02`）：bit 7 = 転送の要求・転送中、bit 0 = 1 なら自分がクロックを出す（内部クロック）。DMG の内部クロックは 8192 Hz
- 内部クロックで SC に `$81` を書くと転送が始まり、8 ビット送ると SC の bit 7 が 0 になってシリアル割り込みが立つ
- ケーブルがつながっていないと、受け取るビットは 1 になる（`$FF` を受け取る）
- 外部クロック（bit 0 = 0）では、相手がクロックを出すまで転送は進まない
- つないだ 2 台は、内部クロックを選んだ側がクロックを出し、その 1 回ごとに 1 ビットずつ、2 台の SB を入れ替える。8 ビット送ると、どちらも SC の bit 7 が 0 になり、割り込みが立つ
- 相手が転送していないとき（SC の bit 7 が 0）と、2 台とも内部クロックのときに何を受け取るかは Pan Docs に無い。SameBoy の `Core/gb.c` では、転送していない相手からは 0（`$00`）、内部クロックどうしなら 1（`$FF`）を受け取る
- 外部クロックの側が転送の途中から待ち始めたら、残りのクロックのぶんだけビットが入れ替わる。外部クロックの側は 8 ビットに足りないので、次の転送のクロックで残りを送る（クロック 1 回で 1 ビットという決まりから導いたもの）
- SC の読めないビット（bit 6〜1）は 1 で読める（電源投入時は `$7E`）。GBC の CGB モードでは bit 1 が速いクロックのビットになる（[cgb.md](./cgb.md#シリアル転送の速さ)）
- 内部クロックは、SC に書いた時刻ではなく電源投入からの大きなカウンタで決まる（mooneye-test-suite の boot_sclk_align の説明）。どのカウンタのどのビットかは Pan Docs に無い。[SameBoy](https://github.com/LIJI32/SameBoy)（MIT）の `Core/timing.c` では、システムカウンタ（ドットで数えて）の bit 7 が 1 から 0 になるたびに入れ替わるクロックを持ち、それが 0 になるたびに 1 ビット送る（512 ドットで 1 ビット = 8192 Hz）。DIV に書くとシステムカウンタは 0 になるので、そのときも入れ替わることがある

- SC に書くと、送ったビットの数え直しになる（SameBoy の `Core/memory.c`。途中でやめて新しく始めた転送も 8 ビット送る）

出典: [Serial Data Transfer (Link Cable)](https://gbdev.io/pandocs/Serial_Data_Transfer_(Link_Cable).html)、[Power Up Sequence](https://gbdev.io/pandocs/Power_Up_Sequence.html)（SC の `$7E`）、[mooneye-test-suite](https://github.com/Gekkio/mooneye-test-suite)（`acceptance/serial/boot_sclk_align-dmgABCmgb`）、[SameBoy](https://github.com/LIJI32/SameBoy)（`Core/timing.c`・`Core/memory.c`・`Core/gb.c`）

## OAM DMA（`$FF46`）

`$FF46` に `$XX` を書くと、`$XX00`〜`$XX9F` の 160 バイトを OAM（`$FE00`〜`$FE9F`）へ写す。`$XX` は `$00`〜`$DF`。

- `$XX` が `$E0`〜`$FF` のとき、DMG は `$2000` 引いたアドレス（WRAM の `$C000`〜`$DF9F`）から写す。`$FE`・`$FF` も OAM・I/O ではなく `$DE00`・`$DF00` から（Pan Docs に記述が無く、mooneye-test-suite の `acceptance/oam_dma/sources-GS` の確かめた結果。GBC は違う）

- 転送は 160 M サイクル（640 ドット）かかる
- DMG では、転送中に CPU が使えないのは OAM と、転送元と同じバスにあるアドレス（書いても無視、読むと `$FF`）。バスは 2 本あり、VRAM（`$8000`〜`$9FFF`）のバスと、それ以外の `$FE00` より下（カートリッジ・WRAM）の外部バス。ゲームは DMA を始めて待つ短い処理を HRAM に写して実行する
  - Pan Docs は「使えるのは HRAM（`$FF80`〜`$FFFE`）だけ」と書くが、この要約は mooneye-test-suite に合わせて、I/O レジスタ（`$FF00`〜`$FF7F`）・IE（`$FFFF`）と、転送元と別のバスも使えるとする。`acceptance/oam_dma/reg_read` は転送中に `$FF46` を読んで書いた値が返ることを、`acceptance/call_timing` などの命令のタイミングのテストは、VRAM から転送しているあいだに WRAM（エコー RAM）の命令を実行できることを前提にしている
- `$FF46` に書いた M サイクルを 0 とすると、M サイクル 1 は何も起きず、CPU もまだ使える。M サイクル 2〜161 で 1 バイトずつ写し、そのあいだ CPU は上のとおり使えない（mooneye-test-suite の `acceptance/oam_dma_start` の説明）
- 転送中に `$FF46` に書き直すと、いまの転送は上の M サイクル 1 のあいだ続き、M サイクル 2 から新しい転送で始め直す（mooneye-test-suite の `acceptance/oam_dma_restart`）
- 転送中は PPU も OAM を正しく読めない。モード 2 で転送中だと、ほとんどの PPU のリビジョンでは、そのラインのスプライトをすべて画面外として扱う

出典: [OAM DMA Transfer](https://gbdev.io/pandocs/OAM_DMA_Transfer.html)、[mooneye-test-suite](https://github.com/Gekkio/mooneye-test-suite)

## VRAM と OAM を読み書きできる時間

PPU が読んでいるあいだ、CPU は VRAM・OAM を使えない（書いても無視、読むとたいてい `$FF`）。

| PPU のモード | CPU が使えるもの |
|---|---|
| 2（OAM を探す） | VRAM |
| 3（描く） | どちらも使えない |
| 0（HBlank）・1（VBlank） | VRAM・OAM |

LCD を切っている（LCDC の bit 7 = 0）あいだはどちらもいつでも使える。

出典: [Rendering](https://gbdev.io/pandocs/Rendering.html#ppu-modes)、[Accessing VRAM and OAM](https://gbdev.io/pandocs/Accessing_VRAM_and_OAM.html)、[LCDC](https://gbdev.io/pandocs/LCDC.html#lcdc7--lcd-enable)

## 電源投入時の I/O レジスタ

起動 ROM が終わった直後（DMG、PC = `$0100`）の値。CPU のレジスタは [cpu.md](./cpu.md#電源投入起動-rom-のあと)。

| アドレス | 名前 | 値 | アドレス | 名前 | 値 |
|---|---|---|---|---|---|
| `$FF00` | JOYP | `$CF` | `$FF1E` | NR34 | `$BF` |
| `$FF01` | SB | `$00` | `$FF20` | NR41 | `$FF` |
| `$FF02` | SC | `$7E` | `$FF21` | NR42 | `$00` |
| `$FF04` | DIV | `$AB` | `$FF22` | NR43 | `$00` |
| `$FF05` | TIMA | `$00` | `$FF23` | NR44 | `$BF` |
| `$FF06` | TMA | `$00` | `$FF24` | NR50 | `$77` |
| `$FF07` | TAC | `$F8` | `$FF25` | NR51 | `$F3` |
| `$FF0F` | IF | `$E1` | `$FF26` | NR52 | `$F1` |
| `$FF10` | NR10 | `$80` | `$FF40` | LCDC | `$91` |
| `$FF11` | NR11 | `$BF` | `$FF41` | STAT | `$85` |
| `$FF12` | NR12 | `$F3` | `$FF42` | SCY | `$00` |
| `$FF13` | NR13 | `$FF` | `$FF43` | SCX | `$00` |
| `$FF14` | NR14 | `$BF` | `$FF44` | LY | `$00` |
| `$FF16` | NR21 | `$3F` | `$FF45` | LYC | `$00` |
| `$FF17` | NR22 | `$00` | `$FF46` | DMA | `$FF` |
| `$FF18` | NR23 | `$FF` | `$FF47` | BGP | `$FC` |
| `$FF19` | NR24 | `$BF` | `$FF48`・`$FF49` | OBP0・OBP1 | 決まっていない（`$00` か `$FF` が多い） |
| `$FF1A` | NR30 | `$7F` | `$FF4A` | WY | `$00` |
| `$FF1B` | NR31 | `$FF` | `$FF4B` | WX | `$00` |
| `$FF1C` | NR32 | `$9F` | `$FFFF` | IE | `$00` |
| `$FF1D` | NR33 | `$FF` | | | |

- 表の値は読んだときの値で、使われていないビットや書くだけのビットの 1 を含む
- 音のレジスタの名前は Pan Docs の新しい名前（AUD1SWEEP など）と昔の名前（NR10 など）がある。この要約は短い昔の名前を使う（[apu.md](./apu.md)）

出典: [Power Up Sequence](https://gbdev.io/pandocs/Power_Up_Sequence.html#hardware-registers)
