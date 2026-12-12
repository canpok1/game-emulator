// Package gb は白黒のゲームボーイ（DMG）。machine.Machine を満たす。
//
// 部品はファイルで分ける（cartridge*.go・bus*.go・machine*.go。CPU・PPU・APU なども部品ごとに足す）。
// 仕様は docs/spec/gb/ の要約に従う。
package gb
