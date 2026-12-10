#!/bin/sh
# PreToolUse フック: main ブランチ上での `git commit` を止める
# 作業ブランチを切って PR を出す運用（docs/development/contributing.md）を守らせるため

set -eu

input=$(cat)
if [ -z "$input" ]; then
  printf 'Error: フックに stdin が渡されていません。\n' >&2
  exit 2
fi

command=$(printf '%s' "$input" | jq -r '.tool_input.command // ""')

# `git commit` のほか、`git -C . commit`・`git -c user.name=x commit` のように間にオプションがあるものも止める。
# ブランチはフックの作業ディレクトリで見るので、`cd 別のリポジトリ && git commit` は正しく判定できない（目安の止め方）
if ! printf '%s' "$command" | grep -qE '(^|[^[:alnum:]_-])git( +-[cC] +[^ ]+| +--[a-z-]+(=[^ ]+)?)* +commit([^[:alnum:]_-]|$)'; then
  exit 0
fi

branch=$(git symbolic-ref --short HEAD 2>/dev/null || true)
if [ "$branch" = "main" ]; then
  printf 'Error: main ブランチへの直接コミットは禁止です。作業ブランチを切ってください。\n' >&2
  exit 2
fi

exit 0
