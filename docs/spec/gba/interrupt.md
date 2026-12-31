# 割り込み・ボタン・HALT

## IE・IF・IME

| アドレス | 名前 | 内容 |
|---|---|---|
| `$04000200` | IE | 受け付ける割り込み（1 = 受け付ける） |
| `$04000202` | IF | 要求の出ている割り込み。**1 を書いたビットが 0 になる** |
| `$04000208` | IME | bit 0：0 = すべて受け付けない、1 = IE に従う |

| bit | 割り込み | bit | 割り込み |
|---|---|---|---|
| 0 | VBlank | 7 | 通信 |
| 1 | HBlank | 8〜11 | DMA 0〜3 |
| 2 | VCOUNT の一致 | 12 | ボタン |
| 3〜6 | タイマー 0〜3 | 13 | カートリッジ |

IME の bit 0 が 1、IE & IF が 0 でなく、CPSR の I が 0 のとき、CPU が IRQ の例外に入る（[cpu.md](./cpu.md#例外)）。IF は、IE で受け付けていない割り込みでも立つ（GBATEK に明記は無い）。

出典: [GBA Interrupt Control](https://problemkaputt.de/gbatek.htm#gbainterruptcontrol)

## BIOS の割り込み処理

IRQ のベクタは BIOS の中にあり、BIOS は次のことをする。

1. SP_irq に R0〜R3・R12・R14 を積む
2. R0 に `$04000000` を入れ、R14 に戻り先を入れて、`$03FFFFFC`（`$03007FFC` のミラー）に書いてあるアドレスへ ARM 状態で飛ぶ
3. 戻ってきたら、積んだレジスタを戻して `SUBS PC,R14,#4` で戻る

ゲームの処理は IF に 1 を書いて要求を消す。`IntrWait`・`VBlankIntrWait` を使うときは、`$03007FF8`（16 ビット）にも消したビットを OR しておく。

出典: [GBA Interrupt Control](https://problemkaputt.de/gbatek.htm#gbainterruptcontrol)、[BIOS Halt Functions](https://problemkaputt.de/gbatek.htm#bioshaltfunctions)

## HALT・STOP

HALTCNT（`$04000301`）に書くと止まる。bit 7 が 0 なら HALT、1 なら STOP。

- HALT：CPU だけが止まる。IE & IF が 0 でなくなると動きだす。IME と CPSR の I は関係ない
- STOP：CPU・画面・音・タイマー・DMA などが止まる。IE で受け付けている、ボタン・カートリッジ・通信の割り込みで動きだす

出典: [GBA System Control](https://problemkaputt.de/gbatek.htm#gbasystemcontrol)、[BIOS Halt Functions](https://problemkaputt.de/gbatek.htm#bioshaltfunctions)

## ボタン

KEYINPUT（`$04000130`、読むだけ）は、**押しているボタンのビットが 0**。

| bit | ボタン | bit | ボタン |
|---|---|---|---|
| 0 | A | 5 | 左 |
| 1 | B | 6 | 上 |
| 2 | SELECT | 7 | 下 |
| 3 | START | 8 | R |
| 4 | 右 | 9 | L |

KEYCNT（`$04000132`）：bit 0〜9 で見るボタンを選び、bit 14 が 1 なら割り込みを要求する。bit 15 が 0 なら選んだボタンのどれかを、1 なら全部を押したとき。

出典: [GBA Keypad Input](https://problemkaputt.de/gbatek.htm#gbakeypadinput)
