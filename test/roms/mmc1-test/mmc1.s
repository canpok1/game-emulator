; MMC1 テスト ROM の全体（iNES ヘッダと PRG-ROM 512KB）
;
; 16KB のバンク n の先頭 1 バイトは n（バンク番号）。バンク 15 と 31 は、先頭のバンク番号のあとに
; 固定のバンクのプログラム fixed.bin（fixed.s から作る）を入れる。SUROM は CHR バンク 0 の bit 4 で
; 外側の 256KB を選ぶと $C000 の固定のバンクも 15 から 31 に替わるので、どちらでも同じプログラムが動くようにする。
;
; ビルド: Makefile の roms（fixed.s → fixed.bin → mmc1.nes）

.segment "HEADER"
    .byte "NES", $1A
    .byte 32                    ; PRG-ROM 512KB（16KB × 32）
    .byte 0                     ; CHR-ROM なし（CHR-RAM 8KB）
    .byte $12                   ; flags 6: 上位 4 ビット = マッパー番号の下位 4 ビット（1）、bit 1 = 電池付きの PRG-RAM
    .byte $00
    .byte $00, $00, $00, $00, $00, $00, $00, $00

.segment "BANKS"
.repeat 32, bank
    .byte bank
    .if bank = 15 || bank = 31
        .incbin "fixed.bin"
    .else
        .res $3FFF, $FF
    .endif
.endrepeat
