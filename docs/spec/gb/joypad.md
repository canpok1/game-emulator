# ジョイパッド（JOYP）

GB のボタンは十字キー 4 つとボタン 4 つ（A・B・SELECT・START）で、2×4 のマトリクスになっている。`$FF00`（JOYP）に書いてどちらの 4 つを読むかを選び、bit 0〜3 を読む。

出典: [Joypad Input](https://gbdev.io/pandocs/Joypad_Input.html)

## JOYP（`$FF00`）

```
7  bit  0
--BD 3210
```

| bit | 書く | 読む（bit 5 = 0 で選んだとき） | 読む（bit 4 = 0 で選んだとき） |
|---|---|---|---|
| 5 | 0 でボタンを選ぶ | | |
| 4 | 0 で十字キーを選ぶ | | |
| 3 | - | START | 下 |
| 2 | - | SELECT | 上 |
| 1 | - | B | 左 |
| 0 | - | A | 右 |

- **押しているボタンのビットが 0** になる（ほかのハードと逆）
- bit 0〜3 は読むだけ。書いても変わらない
- どちらも選ばない（`$30` を書いた）ときは、下位 4 ビットは `$F`（どれも押していない）を読む
- bit 4・5 を両方 0 にすると、ボタンと十字キーのどちらかが押されていれば 0 になる（マトリクスの同じ行の線を共有するため。Interrupt Sources の Joypad の節の「両方を選んでいると、ボタンで 0 になっているビットは、十字キーを押しても変わらない」）
- bit 6・7 は使われておらず、読むと 1
- 電源投入（起動 ROM のあと）は `$CF`
- ゲームはふつう、JOYP を続けて何回か読み、最後に読んだ値を使う（最初の何回かは値が落ち着くまでの待ち）

出典: [Joypad Input](https://gbdev.io/pandocs/Joypad_Input.html)、[Interrupt Sources](https://gbdev.io/pandocs/Interrupt_Sources.html#int-60--joypad-interrupt)、[Memory Map](https://gbdev.io/pandocs/Memory_Map.html#io-registers)（使われていないビット）、[Power Up Sequence](https://gbdev.io/pandocs/Power_Up_Sequence.html#hardware-registers)

## ジョイパッド割り込み

JOYP の bit 0〜3 のどれかが 1 から 0 に変わると、IF の bit 4 が立つ。選んでいる側（bit 4・5）のボタンが押されたときに起きる。実機ではスイッチのチャタリングで、1 回押すと何回か立つことがある。主な使いみちは STOP からの復帰（[cpu.md](./cpu.md#stop)）。

出典: [Interrupt Sources](https://gbdev.io/pandocs/Interrupt_Sources.html#int-60--joypad-interrupt)
