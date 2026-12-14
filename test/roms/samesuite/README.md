# SameSuite

ゲームボーイとゲームボーイカラーの、細かいハードの振る舞いを確かめる ROM 集。ここには、ゲームボーイカラーの VRAM への DMA（`dma/`）と、カラーパレットの番地の自動加算（`ppu/blocking_bgpi_increase`）を確かめる 5 本だけを置いている。

- 入手先: https://github.com/LIJI32/SameSuite のコミット `f15645fb049a47ea235f6d2c9a033e72d8087901` のソースから、RGBDS v1.0.0 でビルドしたもの。上流はビルド済みの ROM を配っていない
- 同梱したのは次の 5 本。どれもヘッダの GBC のフラグ（`$0143`）が `$80`（GBC の機能を使う）
    - `dma/gbc_dma_cont.gb`: VRAM への DMA の写し元・写し先の番地が、転送のあとも続きから進むか
    - `dma/gdma_addr_mask.gb`: GDMA の写し元・写し先の番地の下位 4 ビット・上位ビットの扱い
    - `dma/hdma_lcd_off.gb`: LCD が切れているときに HDMA を始めると 16 バイトだけ写すか
    - `dma/hdma_mode0.gb`: HBlank のあいだに HDMA を始めたときの動き
    - `ppu/blocking_bgpi_increase.gb`: モード 3 で BGPD への書き込みが無視されても、BGPI の番地が増えるか
- ほかの ROM（`apu/`・`interrupt/`・`sgb/`）は入れていない
- ディレクトリの構成は上流と同じ。各ファイルの SHA-256 は同じディレクトリの `SHA256SUMS`（`sha256sum -c SHA256SUMS` で確かめられる）
- ライセンス: X11 License（MIT License と同じ形。著作権表示と許諾文は同じディレクトリの `LICENSE`）

## テストのしかた

終わると `LD B,B`（オペコード `$40`）を実行する。そのとき B・C・D・E・H・L が 3・5・8・13・21・34 なら合格、すべて `$42` なら不合格（上流の `include/base.inc`）。mooneye-test-suite と同じ形なので、同じ仕組みで判定できる。同じ値をシリアル転送でも送る。

## 作り直しかた

RGBDS v1.0.0 を入れて（[contributing.md](../../../docs/development/contributing.md) の「前提条件」）、次を動かす。ビルドのときに「文字列を数として扱うのは非推奨」という警告が出るが、ROM はできる。

```bash
git clone https://github.com/LIJI32/SameSuite && cd SameSuite && git checkout f15645fb049a47ea235f6d2c9a033e72d8087901
make dma/gbc_dma_cont.gb dma/gdma_addr_mask.gb dma/hdma_lcd_off.gb dma/hdma_mode0.gb ppu/blocking_bgpi_increase.gb
```
