; MMC1 テスト ROM の固定のバンク（$C001〜$FFFF）
;
; 電源を入れると MMC1 の動きを順に確かめ、項目ごとの結果を RAM に書く。
; game-emulator の結合テスト（test/it/mmc1_test.go）が RAM を読んで確かめる。
;
; RAM:
;   $0010〜$001A  項目ごとの結果（$00 = 合格、$EE = 未実行、そのほか = 不合格で、項目の中で何番目の確認で落ちたか）
;   $0020         すべて終えたら $A5
;
; 項目（$0010 からの順）:
;   0 電源投入時: $C000 が最後のバンク（15）。PRG のモード 3 として扱う（実機は確実ではない。docs/spec/nes/cartridge.md の「電源を入れた直後」）
;   1 PRG のモード 3: PRG バンク 5 で $8000 がバンク 5、$C000 は 15 のまま
;   2 PRG のモード 2: $8000 がバンク 0、$C000 がバンク 5
;   3 PRG のモード 0: 32KB の切り替えで、$8000 がバンク 4、$C000 がバンク 5
;   4 SUROM: CHR バンク 0 の bit 4 で、$8000 がバンク 21、固定の $C000 もバンク 31
;   5 SUROM のモード 2: 固定の $8000 が外側の 256KB の先頭（バンク 16）
;   6 続けたサイクルの書き込み: INC の書き戻しと本当の書き込みの 2 回目が無視される
;   7 リセット（bit 7）: 送りかけのビットを捨て、PRG のモード 3 に戻す
;   8 PRG-RAM: 読み書きできる、PRG バンクの bit 4 で切り離すとオープンバス（Wiki に明記が無く、回路からの推定）、戻すと中身が残っている
;   9 ミラーリング: 1画面 A・1画面 B・垂直・水平
;  10 CHR: 4KB のモードで CHR バンク 0・1 が別々に CHR-RAM の 4KB を選ぶ
;
; バンクの確かめ方: 16KB のバンクの先頭 1 バイトにバンク番号があるので、$8000 と $C000 を読む。
; $C000 を切り替える確認は、固定のバンクのプログラムが消えるので RAM に写したプログラム（probe）で行う。

PPUCTRL   = $2000
PPUMASK   = $2001
PPUSTATUS = $2002
PPUADDR   = $2006
PPUDATA   = $2007

MMC1_CONTROL = $8000
MMC1_CHR0    = $A000
MMC1_CHR1    = $C000
MMC1_PRG     = $E000

results   = $10
NUM_TESTS = 11
done      = $20
lo_id     = $30                 ; probe が読んだ $8000 のバンク番号
hi_id     = $31                 ; probe が読んだ $C000 のバンク番号
expected  = $32                 ; expect_x が比べる期待値
fail_step = $33                 ; いまの項目の中の確認の番号（1 から）
test_no   = $34                 ; いまの項目の番号

PROBE_RAM = $0300               ; probe を写す先

DONE_MARK = $A5
NOT_RUN   = $EE

; A の下位 5 ビットを MMC1 のレジスタ addr に 1 ビットずつ書く（書き込みのあいだに LSR があるので続けたサイクルにならない）
.macro mmc1_write addr
    sta addr
    lsr a
    sta addr
    lsr a
    sta addr
    lsr a
    sta addr
    lsr a
    sta addr
.endmacro

.segment "CODE"
reset:
    sei
    cld
    ldx #$FF
    txs

    ; 項目 0 は MMC1 に何も書かないうちに確かめる
    lda $8000
    sta lo_id
    lda $C000
    sta hi_id

    lda #$00
    sta PPUCTRL
    sta PPUMASK

    ; 電源投入の直後の PPU はレジスタへの書き込みを受け付けないので、VBlank を 2 回待つ
    bit PPUSTATUS
@vblank1:
    bit PPUSTATUS
    bpl @vblank1
@vblank2:
    bit PPUSTATUS
    bpl @vblank2

    ; 結果を「未実行」にする
    ldx #NUM_TESTS - 1
    lda #NOT_RUN
@clear:
    sta results, x
    dex
    bpl @clear
    lda #$00
    sta done
    sta test_no                 ; 結果を書く番号（電源投入時の RAM の値によらず 0 から）

    ; probe を RAM に写す
    ldx #probe_end - probe_start - 1
@copy:
    lda probe_start, x
    sta PROBE_RAM, x
    dex
    bpl @copy

    ; --- 0 電源投入時 ---
    jsr begin_test
    lda hi_id
    ldx #15
    jsr expect_x                ; $C000 はバンク 15
    jsr end_test

    ; --- 1 PRG のモード 3 ---
    jsr begin_test
    lda #$05
    mmc1_write MMC1_PRG
    lda $8000
    ldx #5
    jsr expect_x
    lda $C000
    ldx #15
    jsr expect_x
    jsr end_test

    ; --- 2 PRG のモード 2（PRG バンクは 5 のまま） ---
    jsr begin_test
    lda #$08
    jsr probe
    lda lo_id
    jsr expect_0
    lda hi_id
    ldx #5
    jsr expect_x
    jsr end_test

    ; --- 3 PRG のモード 0 ---
    jsr begin_test
    lda #$00
    jsr probe
    lda lo_id
    ldx #4
    jsr expect_x
    lda hi_id
    ldx #5
    jsr expect_x
    jsr end_test

    ; --- 4 SUROM の外側 256KB ---
    jsr begin_test
    lda #$10
    mmc1_write MMC1_CHR0
    lda $8000
    ldx #21
    jsr expect_x
    lda $C000                   ; 固定のバンクも替わる（このプログラムはバンク 31 の同じものに移って続く）
    ldx #31
    jsr expect_x
    jsr end_test

    ; --- 5 SUROM のモード 2（CHR バンク 0 の bit 4 は 1 のまま） ---
    jsr begin_test
    lda #$08
    jsr probe
    lda lo_id
    ldx #16
    jsr expect_x
    lda hi_id
    ldx #21
    jsr expect_x
    lda #$00
    mmc1_write MMC1_CHR0        ; 外側を前半の 256KB に戻す
    jsr end_test

    ; --- 6 続けたサイクルの書き込み ---
    ; INC $E000 は $01 を読み、続けたサイクルで $01（書き戻し）と $02 を書く。2 回目が無視されると bit 0 = 1 だけが入り、
    ; あとの 4 回（1）と合わせて PRG バンクのレジスタは %11111。無視されないと %11101 になる。
    ; バンク番号は bit 3〜0 なので $8000 はバンク 15（無視されないと 13）。bit 4 は PRG-RAM の切り離し
    jsr begin_test
    lda #$80
    sta MMC1_CONTROL            ; 送りかけのビットを空にする
    inc inc_target
    lda #$01
    sta MMC1_PRG
    sta MMC1_PRG
    sta MMC1_PRG
    sta MMC1_PRG
    lda $8000
    ldx #15
    jsr expect_x
    lda #$00
    mmc1_write MMC1_PRG         ; PRG バンク 0・PRG-RAM を使う、に戻す
    jsr end_test

    ; --- 7 リセット（bit 7） ---
    jsr begin_test
    lda #$01
    sta MMC1_PRG                ; 2 ビット送りかけてからリセットする
    sta MMC1_PRG
    lda #$80
    sta MMC1_CONTROL
    lda #$03
    mmc1_write MMC1_PRG         ; 送りかけが捨てられていれば、ここの 5 回でバンク 3
    lda $8000
    ldx #3
    jsr expect_x
    jsr probe_reset             ; 制御をモード 2 にしてからリセットすると、モード 3 に戻る
    lda lo_id
    ldx #3
    jsr expect_x
    lda hi_id
    ldx #15
    jsr expect_x
    jsr end_test

    ; --- 8 PRG-RAM ---
    jsr begin_test
    lda #$00
    mmc1_write MMC1_PRG
    lda #$A5
    sta $6000
    lda $6000
    ldx #$A5
    jsr expect_x                ; 読み書きできる
    lda #$10
    mmc1_write MMC1_PRG         ; 切り離す
    lda #$5A
    sta $6000                   ; 書いても変わらない
    lda $6000
    ldx #$60                    ; オープンバス（データバスに残ったアドレスの上位バイト）
    jsr expect_x
    lda #$00
    mmc1_write MMC1_PRG         ; 戻す
    lda $6000
    ldx #$A5
    jsr expect_x
    jsr end_test

    ; --- 9 ミラーリング ---
    jsr begin_test
    lda #$0C                    ; 1画面 A
    mmc1_write MMC1_CONTROL
    ldx #$20
    lda #$11
    jsr ppu_write               ; 面 A に $11
    lda #$0D                    ; 1画面 B
    mmc1_write MMC1_CONTROL
    ldx #$20
    lda #$22
    jsr ppu_write               ; 面 B に $22
    lda #$0C
    mmc1_write MMC1_CONTROL
    ldx #$2C
    jsr ppu_read                ; 1画面 A なら $2C00 も面 A
    ldx #$11
    jsr expect_x
    lda #$0D
    mmc1_write MMC1_CONTROL
    ldx #$24
    jsr ppu_read                ; 1画面 B なら $2400 も面 B
    ldx #$22
    jsr expect_x
    lda #$0E                    ; 垂直: $2000 と $2800 が面 A、$2400 と $2C00 が面 B
    mmc1_write MMC1_CONTROL
    ldx #$28
    jsr ppu_read
    ldx #$11
    jsr expect_x
    ldx #$2C
    jsr ppu_read
    ldx #$22
    jsr expect_x
    lda #$0F                    ; 水平: $2000 と $2400 が面 A、$2800 と $2C00 が面 B
    mmc1_write MMC1_CONTROL
    ldx #$24
    jsr ppu_read
    ldx #$11
    jsr expect_x
    ldx #$28
    jsr ppu_read
    ldx #$22
    jsr expect_x
    jsr end_test

    ; --- 10 CHR の 4KB のモード ---
    jsr begin_test
    lda #$0C                    ; 8KB のモードで $0000 に $44、$1000 に $33 を書く
    mmc1_write MMC1_CONTROL
    lda #$00
    mmc1_write MMC1_CHR0
    ldx #$00
    lda #$44
    jsr ppu_write
    ldx #$10
    lda #$33
    jsr ppu_write
    lda #$1C                    ; 4KB のモードで CHR バンク 0 = 1、CHR バンク 1 = 0
    mmc1_write MMC1_CONTROL
    lda #$01
    mmc1_write MMC1_CHR0
    lda #$00
    mmc1_write MMC1_CHR1
    ldx #$00
    jsr ppu_read                ; $0000 は後半の 4KB
    ldx #$33
    jsr expect_x
    ldx #$10
    jsr ppu_read                ; $1000 は前半の 4KB
    ldx #$44
    jsr expect_x
    lda #$0C
    mmc1_write MMC1_CONTROL
    lda #$00
    mmc1_write MMC1_CHR0
    jsr end_test

    lda #DONE_MARK
    sta done
forever:
    jmp forever

; begin_test は次の項目を始める（確かめる番号を 1 から数える）。
begin_test:
    lda #$00
    sta fail_step
    rts

; end_test は、まだ落ちていなければ項目を合格にし、次の項目へ進む。
end_test:
    ldx test_no
    lda fail_step
    bmi @failed
    lda #$00
    sta results, x
    inc test_no
    rts
@failed:
    lda fail_step
    and #$7F
    sta results, x
    inc test_no
    rts

; expect_0 は A が 0 かを確かめる。
expect_0:
    ldx #$00
    ; そのまま expect_x へ

; expect_x は A が X と同じかを確かめる。違えば、項目の中で何番目の確認かを結果にする（bit 7 は落ちた印）。
expect_x:
    stx expected
    bit fail_step
    bmi @done                   ; すでに落ちている（落ちた確認の番号を残す）
    inc fail_step
    cmp expected
    beq @done
    lda fail_step
    ora #$80
    sta fail_step
@done:
    rts

; ppu_write は PPU のアドレス X × $100 に A を書く。
ppu_write:
    pha
    bit PPUSTATUS
    stx PPUADDR
    lda #$00
    sta PPUADDR
    pla
    sta PPUDATA
    rts

; ppu_read は PPU のアドレス X × $100 を読んで A に返す（PPUDATA は 1 回遅れなので 2 回読む）。
ppu_read:
    bit PPUSTATUS
    stx PPUADDR
    lda #$00
    sta PPUADDR
    lda PPUDATA
    lda PPUDATA
    rts

; probe は RAM に写した probe_start へ飛ぶ入り口。制御レジスタを A にして $8000 と $C000 のバンク番号を読み、制御を $0C（モード 3）に戻す。RAM で動かす。
probe:
    jmp PROBE_RAM

; probe_reset は RAM に写した probe_reset_start へ飛ぶ入り口（PROBE セグメントの中の位置で飛び先を決める）。制御レジスタを $08（モード 2）にしてから bit 7 でリセットし、$8000 と $C000 のバンク番号を読む。RAM で動かす。
probe_reset:
    jmp PROBE_RAM + (probe_reset_start - probe_start)

nmi:
irq:
    rti

.segment "PROBE"
; RAM の PROBE_RAM に写して動かすプログラム。$C000 が替わってもよいように、固定のバンクを呼ばない。
; 写した先で動くので、中の分岐とジャンプは相対か、PROBE_RAM を基点にした絶対アドレスにする。
probe_start:
    mmc1_write MMC1_CONTROL
    lda $8000
    sta lo_id
    lda $C000
    sta hi_id
    lda #$0C
    mmc1_write MMC1_CONTROL
    rts
probe_reset_start:
    lda #$08
    mmc1_write MMC1_CONTROL
    lda #$80
    sta MMC1_CONTROL
    lda $8000
    sta lo_id
    lda $C000
    sta hi_id
    rts
probe_end:

.segment "DATAE000"
; 項目 6 で INC する値（ROM なので値は変わらず、書き込みは MMC1 に届く）
inc_target:
    .byte $01

.segment "VECTORS"
    .word nmi
    .word reset
    .word irq
