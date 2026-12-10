// Package rules はリポジトリの構成についてのルールを確かめるテスト（docs/development/testing.md）。
package rules

import (
	"fmt"
	"os"
	"os/exec"
	"path"
	"reflect"
	"strings"
	"testing"
)

// romExtensions は ROM とみなす拡張子。.gitignore の ROM の行とそろえる。
var romExtensions = map[string]bool{
	".nes": true,
	".fds": true,
	".unf": true,
	".gb":  true,
	".gbc": true,
	".gba": true,
	".sfc": true,
	".smc": true,
}

// romDir は ROM を置いてよいディレクトリ。同梱してよいのはライセンスを明記した ROM と自作の ROM だけ。
const romDir = "test/roms/"

// checkROMs はリポジトリのファイルの一覧（ルートからの相対パス）から、ルールに反する ROM を見つけて、その説明を返す。
func checkROMs(files []string) []string {
	// ライセンスのファイルがあるディレクトリ
	licensed := map[string]bool{}
	for _, f := range files {
		base := strings.ToUpper(path.Base(f))
		if strings.HasPrefix(base, "LICENSE") || strings.HasPrefix(base, "COPYING") {
			licensed[path.Dir(f)] = true
		}
	}

	var violations []string
	for _, f := range files {
		if !romExtensions[strings.ToLower(path.Ext(f))] {
			continue
		}
		if !strings.HasPrefix(f, romDir) {
			violations = append(violations, fmt.Sprintf("ROM must be under %s; file: %s", romDir, f))
			continue
		}
		if !licensed[path.Dir(f)] {
			violations = append(violations, fmt.Sprintf("ROM must have a LICENSE file in the same directory; file: %s", f))
		}
	}
	return violations
}

// repoFiles はリポジトリのファイル（コミット済みのものと、.gitignore で除外されていない未追跡のもの）を、ルートからの相対パスで返す。
func repoFiles(t *testing.T) []string {
	t.Helper()

	cmd := exec.Command("git", "ls-files", "--cached", "--others", "--exclude-standard", "--full-name")
	cmd.Dir = "../.."
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("failed to list files, this test needs git and a git work tree: %v", err)
	}
	var files []string
	for _, f := range strings.Split(string(out), "\n") {
		if f == "" {
			continue
		}
		// 削除してまだコミットしていないファイルは除く
		if _, err := os.Stat(path.Join("../..", f)); err == nil {
			files = append(files, f)
		}
	}
	return files
}

func TestCheckROMs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		files []string
		want  []string
	}{
		{
			name:  "when ROM is under test/roms with LICENSE, report nothing",
			files: []string{"test/roms/foo/LICENSE", "test/roms/foo/foo.nes", "test/roms/bar/COPYING.txt", "test/roms/bar/bar.GB"},
			want:  nil,
		},
		{
			name:  "when ROM is outside test/roms, report it",
			files: []string{"LICENSE", "foo.nes"},
			want:  []string{"ROM must be under test/roms/; file: foo.nes"},
		},
		{
			name:  "when ROM has no LICENSE in the same directory, report it",
			files: []string{"test/roms/LICENSE", "test/roms/foo/foo.gbc"},
			want:  []string{"ROM must have a LICENSE file in the same directory; file: test/roms/foo/foo.gbc"},
		},
		{
			name:  "when file is not ROM, report nothing",
			files: []string{"README.md", "cmd/game-emulator/main.go"},
			want:  nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := checkROMs(tt.files)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong violations\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}

func TestRepositoryROMs(t *testing.T) {
	t.Parallel()

	files := repoFiles(t)
	if len(files) == 0 {
		t.Fatal("no files found")
	}
	for _, v := range checkROMs(files) {
		t.Error(v)
	}
}
