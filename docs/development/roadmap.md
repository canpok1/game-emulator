# 進め方

1. 骨組み（ハローワールド・CI・開発ルールの文書）
2. NES の移植（[canpok1/nes-go](https://github.com/canpok1/nes-go) から）。AccuracyCoin の結果と、市販 ROM の動作が nes-go と同じになることを確かめる ← いまここ
    - nestest はライセンスが明記されていないため同梱しない。CPU の実行ログが nes-go と同じになることは手元で確かめ、結果を PR に書く
3. エミュレータの機能と画面なしの実行（`emulator`・`game-emulator headless`）
4. ウィンドウ・メニュー・MCP
5. GB（白黒のみ。カラーは将来 `gb` に足す）

- nes-go は NES の移植が終わるまで今のまま残し、終わったら README に game-emulator への案内を書いてアーカイブする
- ブラウザ版・スマートフォン版は作らない
