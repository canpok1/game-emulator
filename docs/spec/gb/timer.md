# タイマー（DIV・TIMA・TMA・TAC）

本体のタイマー。カートリッジの MBC3 の時計（[cartridge.md](./cartridge.md#mbc3)）とは別のもの。

出典: [Timer and Divider Registers](https://gbdev.io/pandocs/Timer_and_Divider_Registers.html)、[Timer Obscure Behaviour](https://gbdev.io/pandocs/Timer_Obscure_Behaviour.html)

## システムカウンタ

タイマーの元は、M サイクルごとに 1 進む **システムカウンタ**（14 ビット）。STOP のあいだだけ止まる。

- DIV（`$FF04`）はシステムカウンタの上位 8 ビット（bit 6〜13）が見えているもの。16384 Hz（64 M サイクルごと）に 1 進む
- 電源投入（起動 ROM のあと）では DIV は `$AB`（[memory-map.md](./memory-map.md#電源投入時の-io-レジスタ)）。下位 6 ビットは Pan Docs に無く、mooneye-test-suite の `acceptance/boot_div-dmgABCmgb` に合わせて、システムカウンタは `$2AF2` から始める
- DIV に何を書いても、システムカウンタ全体が 0 になる。STOP を実行したときも 0 になり、STOP を抜けるまで止まる

出典: [Timer and Divider Registers](https://gbdev.io/pandocs/Timer_and_Divider_Registers.html#ff04--div-divider-register)、[Timer Obscure Behaviour](https://gbdev.io/pandocs/Timer_Obscure_Behaviour.html)、[mooneye-test-suite](https://github.com/Gekkio/mooneye-test-suite)（電源投入時の下位ビット）

## TIMA・TMA・TAC

| アドレス | 名前 | 内容 |
|---|---|---|
| `$FF05` | TIMA | TAC で選んだ速さで 1 ずつ増える。`$FF` を超えると TMA の値に戻り、タイマー割り込みを要求する |
| `$FF06` | TMA | TIMA があふれたときに入れ直す値 |
| `$FF07` | TAC | bit 2：TIMA を進めるか（DIV は常に進む）。bit 1〜0：速さ |

| TAC bit 1〜0 | TIMA が進む間隔 | 周波数 | 見るシステムカウンタのビット |
|---|---|---|---|
| 00 | 256 M サイクル | 4096 Hz | bit 7 |
| 01 | 4 M サイクル | 262144 Hz | bit 1 |
| 10 | 16 M サイクル | 65536 Hz | bit 3 |
| 11 | 64 M サイクル | 16384 Hz | bit 5 |

TIMA は、TAC で選んだシステムカウンタのビットと TAC の bit 2 の AND が **1 から 0 に変わったとき**（立ち下がり）に 1 進む。このため次の動きになる。

- DIV に書いてシステムカウンタを 0 にしたとき、選んでいるビットが 1 だったら、TIMA が 1 進む
- TAC の速さを、選んでいるビットが 1 のものから 0 のものへ変えると、TIMA が 1 進む（例：システムカウンタが `$3FF0`、TAC が `$FC` のとき、`$05` か `$06` を書くと進み、`$04` か `$07` では進まない）
- 白黒の GB では、選んでいるビットが 1 のときに TAC の bit 2 を 0 にすると、TIMA が 1 進む

表の「見るシステムカウンタのビット」は、上の M サイクルの間隔と Pan Docs の例（TAC が `$FD` のときシステムカウンタの bit 1 を見る、`$3FF0` での TAC の書き換え）から決まる。

出典: [Timer and Divider Registers](https://gbdev.io/pandocs/Timer_and_Divider_Registers.html#ff07--tac-timer-control)、[Timer Obscure Behaviour](https://gbdev.io/pandocs/Timer_Obscure_Behaviour.html#relation-between-timer-and-divider-register)

## TIMA があふれたとき

TIMA が `$FF` から増えてあふれると、**その M サイクル（A）は TIMA が `$00` のまま** で、**次の M サイクル（B）** に TMA の値が TIMA に入り、IF の bit 2 が立つ。

- A のあいだに TIMA に書くと、あふれは無かったことになる（TMA は入らず、割り込みも立たない。書いた値が残る）。DIV・TAC などほかのレジスタに書いても止まらない
- B のあいだに TIMA に書いても無視される（B の終わりに TIMA は TMA の値になる）
- B のあいだに TMA に書くと、書いた新しい値がその場で TIMA にも入る
- 上の遅れは、増えてあふれたときだけ起きる。TIMA に書いて起こすことはできない
- Timer and Divider Registers の TMA の節には「TMA への書き込みが、TMA を TIMA へ写すのと同じ M サイクルになったときは古い値が写る」とあり、上の「B のあいだに TMA に書くと新しい値が入る」（Timer Obscure Behaviour）と書き方が合わない。Pan Docs の中で記述が分かれている

出典: [Timer Obscure Behaviour](https://gbdev.io/pandocs/Timer_Obscure_Behaviour.html#timer-overflow-behavior)、[Timer and Divider Registers](https://gbdev.io/pandocs/Timer_and_Divider_Registers.html#ff06--tma-timer-modulo)

## DIV と音（DIV-APU）

DIV の bit 4 が 1 から 0 に変わるたびに、APU の中のカウンタ（DIV-APU）が 1 進む（512 Hz）。DIV に書いて bit 4 が 1 から 0 になったときも進む。長さ・エンベロープ・スイープはこれで進む（[apu.md](./apu.md#div-apu)）。

出典: [Audio Details](https://gbdev.io/pandocs/Audio_details.html#div-apu)

## システムカウンタとシリアル転送

シリアル転送の内部クロック（8192 Hz）もシステムカウンタから作る。ドットで数えて bit 7（M サイクルで数えるシステムカウンタの bit 5）が 1 から 0 に変わるたびに入れ替わる。DIV に書いてそのビットが 1 から 0 になったときも入れ替わる（[memory-map.md](./memory-map.md#シリアル転送)）。
