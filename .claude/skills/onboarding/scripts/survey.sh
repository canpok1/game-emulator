#!/usr/bin/env bash
# オンボーディングのカリキュラムを作る材料として、いまのコードの事実を集めて標準出力に書く。
# 構成は変わる前提なので、決め打ちのパスは置かず、go list と git から読み取る。
# 使い方: .claude/skills/onboarding/scripts/survey.sh（リポジトリのどこからでも）
set -euo pipefail

root="$(cd "$(dirname "$0")/../../../.." && pwd)"
cd "$root"
module="$(go list -m)"

echo "# 調査結果"
echo
# 最近の変更は main に入ったものから数える（作業ブランチの未マージのコミットを混ぜない）
base="origin/main"
git rev-parse --verify --quiet "${base}" > /dev/null || base="HEAD"

echo "- 作業ツリー: $(git rev-parse --abbrev-ref HEAD) $(git rev-parse --short HEAD)（$(git log -1 --format=%cd --date=format:%Y-%m-%d)）"
echo "- main: $(git rev-parse --short "${base}")（$(git log -1 --format=%cd --date=format:%Y-%m-%d "${base}")、${base}。fetch していなければ古いことがある）"
echo "- モジュール: ${module}"
echo

echo "## パッケージと内部の依存"
echo
echo "go list の import のうち、このモジュールの中のものだけ。依存の図はここから描く（テストからの import は次の節）。"
echo
echo '```'
go list -e -f '{{.ImportPath}}{{range .Imports}} {{.}}{{end}}' ./... 2>/dev/null |
  while read -r pkg imports; do
    p="${pkg#"${module}"/}"
    internal=""
    for i in ${imports}; do
      case "$i" in "${module}"/*) internal="${internal} ${i#"${module}"/}" ;; esac
    done
    echo "${p} ->${internal:- (なし)}"
  done
echo '```'
echo

echo "## テストからの内部の import"
echo
echo '```'
go list -e -f '{{.ImportPath}}{{range .TestImports}} {{.}}{{end}}{{range .XTestImports}} {{.}}{{end}}' ./... 2>/dev/null |
  while read -r pkg imports; do
    internal=""
    for i in ${imports}; do
      case "$i" in "${module}"/*) internal="${internal} ${i#"${module}"/}" ;; esac
    done
    if [ -n "${internal}" ]; then echo "${pkg#"${module}"/} ->$(echo "${internal}" | tr ' ' '\n' | sort -u | tr '\n' ' ')"; fi
  done
echo '```'
echo

echo "## 外部ライブラリを使う場所"
echo
echo '```'
go list -e -f '{{.ImportPath}}{{range .Imports}} {{.}}{{end}}' ./... 2>/dev/null |
  while read -r pkg imports; do
    ext=""
    for i in ${imports}; do
      case "$i" in "${module}"/*) ;; *.*/*) ext="${ext} ${i}" ;; esac
    done
    if [ -n "${ext}" ]; then echo "${pkg#"${module}"/} ->${ext}"; fi
  done
echo '```'
echo

echo "## パッケージごとのファイル（テスト以外、行数）"
echo
for dir in $(go list -e -f '{{.Dir}}' ./... 2>/dev/null); do
  rel="${dir#"${root}"/}"
  files=$(find "${dir}" -maxdepth 1 -name '*.go' ! -name '*_test.go' | sort)
  [ -z "${files}" ] && continue
  tests=$(find "${dir}" -maxdepth 1 -name '*_test.go' | wc -l | tr -d ' ')
  doc=$(grep -h -m1 '^// Package ' ${files} 2>/dev/null | head -1 | sed 's|^// ||' || true)
  echo "### ${rel}（テストのファイル ${tests} 個）"
  [ -n "${doc}" ] && echo "${doc}"
  echo
  echo '```'
  wc -l ${files} | grep -v ' total$' | sed "s|${root}/||" | sort -k2
  echo '```'
  echo
done

echo "## interface（ポートとハードの境目）"
echo
echo '```'
grep -rn --include='*.go' --exclude='*_test.go' -E '^type [A-Za-z0-9_]+ interface' internal cmd | sort
echo '```'
echo

echo "## 公開している型と関数（internal/domain と internal/infra、テスト以外）"
echo
echo '```'
grep -rn --include='*.go' --exclude='*_test.go' -E '^(type [A-Z][A-Za-z0-9_]* |func (\([^)]*\) )?[A-Z][A-Za-z0-9_]*\()' internal | sed -E 's/ \{$//' | sort
echo '```'
echo

echo "## コマンドのフラグとサブコマンド（cmd/）"
echo
echo '```'
grep -rn --include='*.go' --exclude='*_test.go' -E '\.(String|Bool|Int|Int64|Float64|Duration|Uint|Func|Var)\("' cmd | sort || true
grep -rn --include='*.go' --exclude='*_test.go' -E 'case "[a-z-]+":' cmd | sort || true
echo '```'
echo

echo "## Makefile のターゲット"
echo
echo '```'
grep -E '^[a-zA-Z_-]+:' Makefile
echo '```'
echo

echo "## テスト用 ROM と結合テスト"
echo
echo '```'
find test -maxdepth 3 \( -type d -o -name '*.go' -o -name '*.md' -o -name 'LICENSE*' -o -name '*.nes' -o -name '*.gb' -o -name '*.gbc' -o -name '*.tsv' \) | sort
echo '```'
echo

echo "## ドキュメントの見出し"
echo
for f in README.md REVIEW.md docs/usage/*.md docs/development/*.md docs/spec/README.md docs/spec/*/README.md; do
  [ -f "$f" ] || continue
  echo "### $f"
  grep -E '^#{1,3} ' "$f" | sed 's/^/    /'
done
echo
for d in docs/spec/*/; do
  if [ -d "$d" ]; then echo "- ${d}: $(ls "$d" | tr '\n' ' ')"; fi
done
echo

echo "## 最近の変更（${base} の直近 20 件）"
echo
echo '```'
git log -20 --format='%h %cd %s' --date=format:%Y-%m-%d "${base}"
echo '```'
echo
echo "直近 20 件でよく変わったファイル（上位 15）:"
echo
echo '```'
git log -20 --name-only --format= "${base}" | grep -v '^$' | sort | uniq -c | sort -rn | head -15
echo '```'
