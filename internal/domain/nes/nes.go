// Package nes は NES（NTSC 版ファミコン）のエミュレーション。
//
// CPU・PPU・APU・バス・カートリッジ・コントローラはファイルで分ける。外に出すのは
// machine.Factory を満たす Factory だけで、Factory.New が machine.Machine を返す（docs/development/architecture.md）。
// 振る舞いは docs/spec/nes/ の仕様要約に従う。
package nes
