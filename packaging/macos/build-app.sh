#!/bin/bash
# 実行ファイルから macOS のアプリ（game-emulator.app）を作り、zip にまとめる。
# GoReleaser（.goreleaser.yaml の universal_binaries の hooks）が呼ぶ。sips・iconutil・codesign・ditto を使うので macOS で動かす。
#
#   packaging/macos/build-app.sh <実行ファイル> <版> <出力する zip>
set -euo pipefail

binary=$1
version=$2
zip=$3

root=$(cd "$(dirname "$0")/../.." && pwd)
src=$root/packaging/macos
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

app=$work/game-emulator.app
contents=$app/Contents
mkdir -p "$contents/MacOS" "$contents/Resources/licenses"

cp "$binary" "$contents/MacOS/game-emulator"
chmod 755 "$contents/MacOS/game-emulator"

# CFBundleShortVersionString には数字と点しか書けないので、スナップショットの版（1.2.3-snapshot-abc）は後ろを落とす
sed "s/@VERSION@/${version%%-*}/g" "$src/Info.plist" >"$contents/Info.plist"
plutil -lint "$contents/Info.plist"

iconset=$work/AppIcon.iconset
mkdir "$iconset"
for size in 16 32 128 256 512; do
	sips -z "$size" "$size" "$src/icon.png" --out "$iconset/icon_${size}x${size}.png" >/dev/null
	sips -z "$((size * 2))" "$((size * 2))" "$src/icon.png" --out "$iconset/icon_${size}x${size}@2x.png" >/dev/null
done
iconutil -c icns "$iconset" -o "$contents/Resources/AppIcon.icns"

# メニューのフォント（M PLUS 1p）は実行ファイルに埋め込んで配るので、OFL に従ってライセンス文を添える
cp "$root/LICENSE" "$contents/Resources/licenses/LICENSE"
cp "$root/internal/infra/desktop/fonts/mplus1p/OFL.txt" "$contents/Resources/licenses/M-PLUS-1p-OFL.txt"
# GBA の代替の BIOS（Cult-of-GBA/BIOS）も実行ファイルに埋め込んで配る
cp "$root/internal/domain/gba/bios/LICENSE" "$contents/Resources/licenses/Cult-of-GBA-BIOS-LICENSE.txt"

# 開発者の証明書を使わない署名（ad-hoc）。アプリ全体の署名がそろっていないと、macOS は「壊れているため開けません」と出し、
# 設定から許可することもできなくなる
codesign --force --sign - "$app"
codesign --verify --strict --verbose=2 "$app"

rm -f "$zip"
ditto -c -k --keepParent "$app" "$zip"
