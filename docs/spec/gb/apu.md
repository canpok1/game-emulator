# 音（APU）

GB の音は 4 チャンネル。CPU・PPU と同じマスタークロックで動く。

| チャンネル | 波形 | 周波数のスイープ | 音量 |
|---|---|---|---|
| CH1 | 矩形波 | あり | エンベロープ |
| CH2 | 矩形波 | なし | エンベロープ |
| CH3 | 任意の波形（波形 RAM） | なし | 4 段階 |
| CH4 | ノイズ | なし | エンベロープ |

各チャンネルの出力は DAC でアナログにし、ミキサーで左右に分けて足し、左右それぞれの音量をかけ、ハイパスフィルタを通して出す。

レジスタの名前は Pan Docs の新しい名前（`AUD1SWEEP` など）と昔の名前（`NR10` など）がある。ここでは昔の名前を使い、表に新しい名前を添える。

出典: [Audio](https://gbdev.io/pandocs/Audio.html)、[Audio Registers](https://gbdev.io/pandocs/Audio_Registers.html)、[Audio Details](https://gbdev.io/pandocs/Audio_details.html)

## 全体のレジスタ

| アドレス | 名前 | 内容 |
|---|---|---|
| `$FF26` | NR52（AUDENA） | bit 7：APU の電源（読み書き）。bit 3〜0：CH4〜CH1 が鳴っているか（読むだけ） |
| `$FF25` | NR51（AUDTERM） | bit 7〜4：CH4〜CH1 を左へ出す。bit 3〜0：CH4〜CH1 を右へ出す |
| `$FF24` | NR50（AUDVOL） | bit 6〜4：左の音量、bit 2〜0：右の音量（0〜7 を 1〜8 倍として使い、0 でも消えない）。bit 7・3：カートリッジからの音（VIN）を左・右へ出す（市販ソフトは使っていない） |

- NR52 の bit 7 を 0 にすると、APU のレジスタがすべて 0 になり、bit 7 を 1 に戻すまで NR52 以外は書けなくなる。波形 RAM と DIV-APU のカウンタには影響しない。DMG では長さのタイマー（NR11・NR21・NR31・NR41 の長さ）は書ける
- NR52 の bit 3〜0 はチャンネルが鳴っているかを表す。書いてもチャンネルは止まらない
- 読めないビット（書くだけのビットと使われていないビット）は 1 で読める。読んだときに 1 になるビットは次のとおり（Pan Docs の各レジスタの Read/Write の説明と同じ。値は mooneye-test-suite の boot_hwio の表に合わせた）。`$FF27`〜`$FF2F` は `$FF`

| レジスタ | 1 になるビット | レジスタ | 1 になるビット | レジスタ | 1 になるビット |
|---|---|---|---|---|---|
| NR10 | `$80` | NR21 | `$3F` | NR41 | `$FF` |
| NR11 | `$3F` | NR22 | `$00` | NR42 | `$00` |
| NR12 | `$00` | NR23 | `$FF` | NR43 | `$00` |
| NR13 | `$FF` | NR24 | `$BF` | NR44 | `$BF` |
| NR14 | `$BF` | NR30〜NR34 | `$7F`・`$FF`・`$9F`・`$FF`・`$BF` | NR50〜NR52 | `$00`・`$00`・`$70` |

- チャンネルは「トリガー」で鳴り始め、次のどれかで止まる：長さのタイマーが切れる、CH1 のスイープで周期があふれる、そのチャンネルの DAC を切る。**エンベロープで音量が 0 になっても止まらない**

出典: [Audio Registers](https://gbdev.io/pandocs/Audio_Registers.html#global-control-registers)

## DIV-APU

DIV の bit 4 が 1 から 0 になるたびに 1 進むカウンタ（512 Hz、[timer.md](./timer.md#div-と音div-apu)）。これで次を進める。

| 進めるもの | DIV-APU の何回ごと | 周波数 |
|---|---|---|
| 長さのタイマー | 2 | 256 Hz |
| CH1 の周波数のスイープ | 4 | 128 Hz |
| エンベロープ | 8 | 64 Hz |

- 何回目で進めるかは Pan Docs に無い。この実装は [SameBoy](https://github.com/LIJI32/SameBoy)（MIT）の `Core/apu.c` に合わせ、カウンタを 1 進めたあと、奇数なら長さ、4 で割った余りが 3 ならスイープ、8 で割った余りが 7 ならエンベロープを進める
- APU の電源を切っているあいだも DIV-APU のカウンタは進む（変わらない）が、長さ・スイープ・エンベロープは進めない

出典: [Audio Details](https://gbdev.io/pandocs/Audio_details.html#div-apu)

## 共通の仕組み

### トリガー

NRx4 の bit 7 に 1 を書くとチャンネルをトリガーする。DAC が切れていれば鳴らない。トリガーで、長さのタイマーが切れていれば戻し、周期のカウンタを周期の値から始め直し、エンベロープのタイマーと音量を NRx2 の値に戻す。矩形波の波形のどこを出しているか（デューティのステップ）は、トリガーでは戻らない（APU の電源を切ったときだけ 0 に戻る）。

出典: [Audio](https://gbdev.io/pandocs/Audio.html#triggering)、[Audio Registers](https://gbdev.io/pandocs/Audio_Registers.html#ff14--aud1high-channel-1-period-high--control)、[Audio Details](https://gbdev.io/pandocs/Audio_details.html#pulse-channels-ch1-ch2)

### 長さのタイマー

NRx4 の bit 6 が 1 のとき、256 Hz で進み、64（CH1・CH2・CH4）または 256（CH3）に達するとチャンネルを止める。NRx1 に書いた値から数え始めるので、書いた値が大きいほど早く止まる。

次の DIV-APU が長さを進めない回のときは、NRx4 の書き込みで次の 2 つが起きる（Audio Details の Obscure Behavior）。

- 「長さを使う」を 0 から 1 にしたとき、長さのタイマーが切れていなければ 1 進める。それで切れて、トリガーもしないならチャンネルを止める
- 長さを使うトリガーで、切れていた長さを戻すときは 64（CH3 は 256）ではなく 63（255）にする

同じく、次の DIV-APU がエンベロープを進める回にトリガーすると、エンベロープのタイマーは 1 多く入る。

出典: [Audio](https://gbdev.io/pandocs/Audio.html#length-timer)、[Audio Details](https://gbdev.io/pandocs/Audio_details.html#obscure-behavior)

### エンベロープ（CH1・CH2・CH4、NRx2）

```
7  bit  0
VVVV DPPP   V: 初めの音量、D: 方向（0 = 下げる、1 = 上げる）、P: 何回ごとに変えるか（0 で音量を変えない）
```

- 64 Hz の P 回ごとに音量を 1 上げる / 下げる（0〜15 の範囲で止まる）
- P = 0 のときは音量を変えない。ただし中のタイマーは周期 0 を 8 として数える（Audio Details の Obscure Behavior）
- NRx2 を読むと書いた値が返る。エンベロープで変わった音量は見えない
- **NRx2 の bit 7〜3 がすべて 0 だと DAC が切れ**、チャンネルも止まる
- 鳴っているあいだに NRx2 を書いたら、トリガーし直さないと効かない

出典: [Audio Registers](https://gbdev.io/pandocs/Audio_Registers.html#ff12--aud1env-channel-1-volume--envelope)、[Audio Details](https://gbdev.io/pandocs/Audio_details.html#dacs)

### 周期

周期の値は 11 ビット（NRx3 が下位 8 ビット、NRx4 の bit 2〜0 が上位 3 ビット）。周期のカウンタは増えていき、`$7FF` から増えるとき（あふれたとき）に周期の値を入れ直して、波形を 1 歩進める。周期の値が大きいほど音は高い。周期の値を書き換えても、いま出している 1 歩が終わるまで効かない。

出典: [Audio Registers](https://gbdev.io/pandocs/Audio_Registers.html#ff13--aud1low-channel-1-period-low-write-only)

## CH1・CH2 矩形波

| CH1 | CH2 | 内容 |
|---|---|---|
| `$FF10` NR10 | - | スイープ（下の節） |
| `$FF11` NR11 | `$FF16` NR21 | bit 7〜6：デューティ、bit 5〜0：長さ（書くだけ） |
| `$FF12` NR12 | `$FF17` NR22 | エンベロープ |
| `$FF13` NR13 | `$FF18` NR23 | 周期の下位 8 ビット（書くだけ） |
| `$FF14` NR14 | `$FF19` NR24 | bit 7：トリガー、bit 6：長さを使う、bit 2〜0：周期の上位 3 ビット（書くだけ） |

- 周期のカウンタは 1048576 Hz（4 ドットごと）で進み、波形は 8 歩。音の周波数は `131072 / (2048 − 周期の値)` Hz
- デューティ：00 = 12.5%、01 = 25%、10 = 50%、11 = 75%
- 電源を入れて最初にトリガーしたあとの最初の 1 歩は 0 を出す

出典: [Audio Registers](https://gbdev.io/pandocs/Audio_Registers.html#sound-channel-1--pulse-with-period-sweep)、[Audio Details](https://gbdev.io/pandocs/Audio_details.html#obscure-behavior)

### CH1 のスイープ（NR10）

```
7  bit  0
-PPP DSSS   P: 何回ごとに変えるか、D: 方向（0 = 周期の値を増やす、1 = 減らす）、S: 1 回の変化の量
```

- 中に「影の周期」「有効フラグ」「タイマー」を持つ
- トリガーで、周期の値を影の周期へ写し、タイマーを戻し、P か S が 0 でなければ有効にする。S が 0 でなければ、すぐに新しい周期を計算してあふれを確かめる
- 新しい周期 = 影の周期 ± (影の周期 >> S)。`$7FF` を超えたらチャンネルを止める
- 128 Hz のタイマーが切れたとき、有効で P が 0 でなければ、新しい周期を計算する。`$7FF` 以下で S が 0 でなければ、影の周期と NR13・NR14 に書き戻し、もう一度計算してあふれだけを確かめる
- P が 0 のときの扱いは、Pan Docs の 2 か所で書き方が違う。Audio Registers の NR10 の節は「P が 0 で変化を止めていても、足す向きであふれるとチャンネルは止まる」、Audio Details の CH1 の節は「タイマーが切れたとき、有効で P が 0 でなければ計算する」。どちらにしても、P = 0 のあいだ周期は書き換わらない
- スイープのタイマーは周期 0 を 8 として数える（エンベロープも同じ）
- 減らす向きで 1 回でも計算したあとに D を 0 にすると、チャンネルがすぐ止まる

出典: [Audio Registers](https://gbdev.io/pandocs/Audio_Registers.html#ff10--aud1sweep-channel-1-sweep)、[Audio Details](https://gbdev.io/pandocs/Audio_details.html#pulse-channel-with-sweep-ch1)

## CH3 波形

| アドレス | 名前 | 内容 |
|---|---|---|
| `$FF1A` | NR30 | bit 7：DAC を入れる |
| `$FF1B` | NR31 | 長さ（8 ビット、書くだけ） |
| `$FF1C` | NR32 | bit 6〜5：音量（00 = 消す、01 = 100%、10 = 50%（1 ビット右シフト）、11 = 25%（2 ビット右シフト）） |
| `$FF1D` | NR33 | 周期の下位 8 ビット（書くだけ） |
| `$FF1E` | NR34 | bit 7：トリガー、bit 6：長さを使う、bit 2〜0：周期の上位 3 ビット |
| `$FF30`〜`$FF3F` | 波形 RAM | 4 ビットのサンプル 32 個。上位 4 ビットが先 |

- 周期のカウンタは 2097152 Hz（2 ドットごと）で進み、波形は 32 歩。音の周波数は `65536 / (2048 − 周期の値)` Hz
- 波形 RAM から読んだサンプルをバッファに入れ、それを出し続ける。トリガーしてもバッファは消えず、次にサンプルを読むまで前のサンプルを出す。APU の電源を入れるとバッファは 0
- トリガー後に最初に読むのはサンプル 1（1 バイト目の下位 4 ビット）。サンプル 0 は 1 周したあとに鳴る
- 鳴っているあいだ（DMG）は、CH3 が波形 RAM を読んでいるのと同じサイクルでしか CPU は波形 RAM を読み書きできない。ほかのサイクルでは読むと `$FF`、書いても無視
- DMG では、CH3 が波形 RAM を読む瞬間にトリガーし直すと波形 RAM の先頭が書き換わる（細かい規則は [Audio Details の Obscure Behavior](https://gbdev.io/pandocs/Audio_details.html#obscure-behavior)）

出典: [Audio Registers](https://gbdev.io/pandocs/Audio_Registers.html#sound-channel-3--wave-output)、[Audio Details](https://gbdev.io/pandocs/Audio_details.html#wave-channel-ch3)

## CH4 ノイズ

| アドレス | 名前 | 内容 |
|---|---|---|
| `$FF20` | NR41 | bit 5〜0：長さ（書くだけ） |
| `$FF21` | NR42 | エンベロープ |
| `$FF22` | NR43 | bit 7〜4：シフト、bit 3：LFSR の幅（0 = 15 ビット、1 = 7 ビット）、bit 2〜0：分周 |
| `$FF23` | NR44 | bit 7：トリガー、bit 6：長さを使う |

- LFSR を進める周波数は `262144 / (分周 × 2^シフト)` Hz。分周 0 は 0.5 として扱う。シフトが 14・15 のときは進めない
- LFSR は 16 ビット（状態 15 ビット + 次に入れるビット）。1 回進めるとき：bit 0 と bit 1 が同じなら 1、違えば 0 を bit 15 に入れる。7 ビットのときは bit 7 にも入れる。全体を右へ 1 つずらす
- 出力は、ずらして **押し出されたビット**（ずらす前の bit 0）が 1 なら音量、0 なら 0（Audio Registers の NR43 の節。Audio Details の手順の「bit 0」も同じものを指すと読む）
- トリガーで LFSR を 0 にする

出典: [Audio Registers](https://gbdev.io/pandocs/Audio_Registers.html#sound-channel-4--noise)、[Audio Details](https://gbdev.io/pandocs/Audio_details.html#noise-channel-ch4)

## DAC とミキサー

- CH1・CH2・CH4 の DAC は NRx2 の bit 7〜3 のどれかが 1 のとき入る。CH3 の DAC は NR30 の bit 7
- DAC はデジタルの 0〜15 をアナログの 1〜−1 に直線で直す（**0 が +1、15 が −1**）。DAC が切れていると 0 に近づく
- チャンネルが止まっていても DAC が入っていれば、デジタルの 0（アナログの +1）を出す
- ミキサーは NR51 で選んだチャンネルを左右それぞれ足し（−4〜4）、NR50 の音量（1〜8 倍）をかける
- 左右それぞれハイパスフィルタを通す。直流の成分（DAC が入っているのに鳴っていないチャンネルが出す一定の値など）を少しずつ 0 へ戻すもの。DMG では、4194304 Hz（1 ドット）ごとに `出力 = 入力 − コンデンサ`、`コンデンサ = 入力 − 出力 × 0.999958` を計算する。0.999958 はコンデンサの減り方の係数で、サンプルの周波数 rate ごとに計算するときは `0.999958^(4194304 / rate)` を使う（44100 Hz なら約 0.996）。DAC が 1 つも入っていなければ出力は 0
- DAC の入り切り・NR51・NR50 の変更は直流の変化になるので、ハイパスフィルタが戻すまで「ポン」という音が出る

出典: [Audio Details](https://gbdev.io/pandocs/Audio_details.html#dacs)、[Audio Details](https://gbdev.io/pandocs/Audio_details.html#mixer)、[Audio Details](https://gbdev.io/pandocs/Audio_details.html#obscure-behavior)

## この実装で真似ていないもの

- DMG で、CH3 が波形 RAM を読む瞬間にトリガーし直すと波形 RAM の先頭が書き換わる動き
- 鳴っているあいだに NRx2 を書いて音量を変える動き（"Zombie" mode。DMG は機種ごとに違う）
- DAC を切ったときにアナログの 0 へゆっくり近づく動き（すぐに 0 にする）
- サンプルは、1 サンプルぶんの M サイクルの出力を平均し、そのあとサンプルごとにハイパスフィルタを通す（係数は上の `0.999958^(4194304 / rate)`）。出力は −1〜1 に収めるため 32（4 チャンネル × 8 倍）で割る
