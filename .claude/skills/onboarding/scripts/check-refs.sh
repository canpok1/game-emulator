#!/usr/bin/env bash
# 生成したカリキュラムの中の、バッククォートで囲んだパスと「パス:行」が実在するかを確かめる。
# 書いたあとにコードが変わっていない前提で、古い記憶や推測で書いた参照を見つけるために使う。
# 使い方: .claude/skills/onboarding/scripts/check-refs.sh <カリキュラムの Markdown>
# 見つからない参照があれば一覧を出して 1 で終わる。
set -euo pipefail
shopt -s globstar

if [ $# -ne 1 ] || [ ! -f "$1" ]; then
  echo "usage: $0 <curriculum.md>" >&2
  exit 2
fi
doc="$(cd "$(dirname "$1")" && pwd)/$(basename "$1")"
root="$(cd "$(dirname "$0")/../../../.." && pwd)"
cd "$root"

missing=0
checked=0
# `internal/...`・`cmd/...`・`docs/...` など、リポジトリの中を指す参照だけを拾う
while IFS= read -r ref; do
  path="${ref%%:*}"
  line=""
  [ "$path" != "$ref" ] && line="${ref#*:}"
  path="${path%/}"
  checked=$((checked + 1))
  # *.go のようなパターンは、1 つでも一致すればよい
  if [[ "$path" == *[*?]* ]]; then
    if ! compgen -G "$path" > /dev/null; then
      echo "一致するものが無い: ${ref}"
      missing=$((missing + 1))
    fi
    continue
  fi
  if [ ! -e "$path" ]; then
    echo "見つからない: ${ref}"
    missing=$((missing + 1))
    continue
  fi
  # 「パス:行」「パス:行-行」「パス:行:桁」の行のうち、いちばん大きいものが範囲内か
  if [[ "$line" =~ ^([0-9]+)(-([0-9]+))?(:[0-9]+)?$ ]] && [ -f "$path" ]; then
    total=$(wc -l < "$path" | tr -d ' ')
    last="${BASH_REMATCH[3]:-${BASH_REMATCH[1]}}"
    if [ "$last" -gt "$total" ]; then
      echo "行が範囲外: ${ref}（${total} 行まで）"
      missing=$((missing + 1))
    fi
  fi
done < <(grep -oE '`(cmd|internal|test|tools|docs|\.claude|\.github)/[^` ]+`|`(README|REVIEW|Makefile|\.golangci\.yml)[^` ]*`' "$doc" | tr -d '`' | sort -u)

echo "確かめた参照: ${checked} 件、問題: ${missing} 件"
[ "$missing" -eq 0 ]
