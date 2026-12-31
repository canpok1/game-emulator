# 音（APU）

チャンネル 1〜4（GBC の音とほぼ同じ）と、DMA で送ったデータを鳴らす 2 つのチャンネル（A・B）がある。

| チャンネル | 音 | 音量 |
|---|---|---|
| 1 | 矩形波（周波数のスイープあり） | エンベロープ |
| 2 | 矩形波 | エンベロープ |
| 3 | 波形 RAM の値を順に出す | 5 段階 |
| 4 | 雑音 | エンベロープ |
| A・B | 符号つき 8 ビットのデータ | 2 段階 |

チャンネル 1〜4 の細かい動きで GBATEK の GBA の節に無いもの（長さ・スイープ・エンベロープを進める順番、スイープがあふれたとき、エンベロープの上位 5 ビットが 0 のとき）は、GB の要約（[gb/apu.md](../gb/apu.md)）と同じとする。

出典: [GBA Sound Controller](https://problemkaputt.de/gbatek.htm#gbasoundcontroller)、[GBA Comparison of CGB and GBA Sound](https://problemkaputt.de/gbatek.htm#gbacomparisonofcgbandgbasound)

## 全体のレジスタ

| アドレス | 名前 | 内容 |
|---|---|---|
| `$04000080` | SOUNDCNT_L | bit 0〜2・4〜6：チャンネル 1〜4 の右・左の音量（0〜7）。bit 8〜11・12〜15：チャンネル 1〜4 を右・左に出す |
| `$04000082` | SOUNDCNT_H | 下の表 |
| `$04000084` | SOUNDCNT_X | bit 0〜3：チャンネル 1〜4 が鳴っているか（読むだけ）。bit 7：音全体を動かす |
| `$04000088` | SOUNDBIAS | bit 1〜9：音の真ん中の値（BIOS の起動のあとは `$200`）。bit 14〜15：出す細かさと周波数（0 = 9 ビット・32768 Hz、1 = 8 ビット・65536 Hz、2 = 7 ビット・131072 Hz、3 = 6 ビット・262144 Hz） |

| bit | SOUNDCNT_H |
|---|---|
| 0〜1 | チャンネル 1〜4 の割合（0 = 25%、1 = 50%、2 = 100%、3 は禁止。ここでは 100% とする） |
| 2・3 | A・B の割合（0 = 50%、1 = 100%） |
| 8・9 | A を右・左に出す |
| 10 | A を進めるタイマー（0・1） |
| 11 | 1 を書くと A の FIFO を空にする（読むと 0） |
| 12〜15 | B について、bit 8〜11 と同じ |

- SOUNDCNT_X の bit 7 が 0 のあいだは、音が出ない。チャンネル 1〜4 のレジスタ（`$04000060`〜`$04000081`）は 0 になり、書けない。SOUNDCNT_H と SOUNDBIAS は読み書きできる
- 使われていないビットと書くだけのビットを読むと 0。`$0400008C`〜`$0400008F` と FIFO は読めない（[memory-map.md](./memory-map.md) の「使われていない場所の読み出し」）

出典: [GBA Sound Control Registers](https://problemkaputt.de/gbatek.htm#gbasoundcontrolregisters)

## 長さ・エンベロープ・スイープ

どれも 512 Hz（32768 サイクルごと）のシーケンサーで進む。1 周は 8 回で、長さは 2 回に 1 回（256 Hz）、スイープは 4 回に 1 回（128 Hz）、エンベロープは 8 回に 1 回（64 Hz）。

- 長さ：鳴らし始めのレジスタの bit 14 が 1 のとき減り、0 になるとチャンネルが止まる。0 のまま鳴らし始めると最大（64、チャンネル 3 は 256）になる
- エンベロープ：鳴らし始めに音量・向き・間隔を写し、間隔ごとに音量を 1 変える。0 と 15 で止まる。止まってもチャンネルは鳴っているとみなす
- 音量の初めの値と向きが両方 0（レジスタの bit 11〜15 が 0）なら、チャンネルは止まる
- スイープ：間隔ごとに、周波数の値 X を X ± (X >> n) にする。2047 を越えるとチャンネル 1 が止まる

出典: [GBA Sound Channel 1 - Tone & Sweep](https://problemkaputt.de/gbatek.htm#gbasoundchannel1tonesweep)、[gb/apu.md](../gb/apu.md#div-apu)（進める順番）

## チャンネル 1・2

| アドレス | 名前 | 内容 |
|---|---|---|
| `$04000060` | SOUND1CNT_L | bit 0〜2：スイープの n。bit 3：向き（1 = 減らす）。bit 4〜6：間隔（0 = 変えない） |
| `$04000062`・`$04000068` | SOUND1CNT_H・SOUND2CNT_L | bit 0〜5：64 − 長さ（書くだけ）。bit 6〜7：波の形。bit 8〜10：エンベロープの間隔（0 = 変えない）。bit 11：向き（1 = 上げる）。bit 12〜15：初めの音量 |
| `$04000064`・`$0400006C` | SOUND1CNT_X・SOUND2CNT_H | bit 0〜10：周波数の値 X（書くだけ）。bit 14：長さを使う。bit 15：鳴らし始める（書くだけ） |

波は 8 つに分かれ、1 つは 16 × (2048 − X) サイクル（波全体で 131072 ÷ (2048 − X) Hz）。高いほうを出すのは、波の形が 0〜3 のとき、先頭から 1・2・4・6 つぶん。

出典: [GBA Sound Channel 1 - Tone & Sweep](https://problemkaputt.de/gbatek.htm#gbasoundchannel1tonesweep)、[GBA Sound Channel 2 - Tone](https://problemkaputt.de/gbatek.htm#gbasoundchannel2tone)

## チャンネル 3

| アドレス | 名前 | 内容 |
|---|---|---|
| `$04000070` | SOUND3CNT_L | bit 5：2 つの面を続けて鳴らす。bit 6：鳴らす面。bit 7：鳴らす（0 = 止める） |
| `$04000072` | SOUND3CNT_H | bit 0〜7：256 − 長さ（書くだけ）。bit 13〜14：音量（0 = 0%、1 = 100%、2 = 50%、3 = 25%）。bit 15：音量を 75% にする |
| `$04000074` | SOUND3CNT_X | チャンネル 1・2 と同じ |
| `$04000090`〜`$0400009F` | 波形 RAM | 4 ビットの値 32 個。1 バイトの上位が先 |

- 波形 RAM は 2 面ある。CPU が読み書きするのは、bit 6 で選んでいないほうの面
- 値は 8 × (2048 − X) サイクルごとに次へ進む。面の終わりまで来たら、bit 5 が 0 なら同じ面、1 ならもう片方の面に続く
- 実機の波形 RAM は、鳴らすと中身がずれていくシフトレジスタで、鳴らしたあとに読むと位置が変わっている

出典: [GBA Sound Channel 3 - Wave Output](https://problemkaputt.de/gbatek.htm#gbasoundchannel3waveoutput)

## チャンネル 4

| アドレス | 名前 | 内容 |
|---|---|---|
| `$04000078` | SOUND4CNT_L | SOUND2CNT_L と同じ（波の形は無い） |
| `$0400007C` | SOUND4CNT_H | bit 0〜2：分周 r（0 は 0.5）。bit 3：乱数の長さ（0 = 15 ビット、1 = 7 ビット）。bit 4〜7：シフト s。bit 14・15：チャンネル 1・2 と同じ |

乱数は 524288 ÷ r ÷ 2^(s+1) Hz で進む。鳴らし始めは `$4000`（7 ビットなら `$40`）。1 回ごとに右へ 1 ずらし、押し出したビットが 1 なら `$6000`（7 ビットなら `$60`）と XOR して高いほう、0 なら低いほうを出す。

出典: [GBA Sound Channel 4 - Noise](https://problemkaputt.de/gbatek.htm#gbasoundchannel4noise)

## DMA の音

FIFO_A（`$040000A0`）・FIFO_B（`$040000A4`）は 32 バイトずつの待ち行列。書いた値の下位のバイトから先に出る。

1. SOUNDCNT_H で選んだタイマー（0 か 1）があふれるたびに、1 バイトを取り出して出す
2. 残りが 16 バイト以下になったら、写し先がその FIFO で、「特別」で始まる DMA1・2 が 16 バイトを写す（[dma.md](./dma.md)）

空のときは出している値のままにし、いっぱいのときに書いた値は捨てる（どちらも GBATEK に無いので、そう決めた）。

出典: [GBA Sound Channel A and B - DMA Sound](https://problemkaputt.de/gbatek.htm#gbasoundchannelaandbdmasound)

## まとめて出す

音の大きさは 10 ビット（0〜`$3FF`）。チャンネルごとの大きさを左右それぞれ足し、SOUNDBIAS の値を足して、はみ出したぶんを切る。

- A・B：100% のとき、値の 4 倍（±`$200`）
- チャンネル 1〜4：100% のとき、1 つがおよそ ±`$80`。ここでは、高いほうを + 音量 × 8、低いほうを − 音量 × 8（最大 ±120）とする。チャンネル 3 は、値 0〜15 を −15〜15 に広げて同じ単位にする。それに (SOUNDCNT_L の音量 + 1) ÷ 8 をかける
- 止まっているチャンネルは 0

出典: [GBA Sound Control Registers](https://problemkaputt.de/gbatek.htm#gbasoundcontrolregisters)（Max Output Levels）
