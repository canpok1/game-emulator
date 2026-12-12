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
		if !hasLicense(licensed, path.Dir(f)) {
			violations = append(violations, fmt.Sprintf("ROM must have a LICENSE file in the same directory or a parent directory under %s<name>/; file: %s", romDir, f))
		}
	}
	return violations
}

// hasLicense は、dir か、test/roms/<名前>/ までの親のディレクトリにライセンスのファイルがあるかを返す。
// 上流のディレクトリ構成のまま同梱したテスト ROM（mooneye-test-suite など）は、ライセンスのファイルが一番上にだけある。
// test/roms/ の直下のライセンスのファイルは数えない（ROM ごとにライセンスを明記するため）。
func hasLicense(licensed map[string]bool, dir string) bool {
	for d := dir; strings.HasPrefix(d+"/", romDir) && d+"/" != romDir; d = path.Dir(d) {
		if licensed[d] {
			return true
		}
	}
	return false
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
			name:  "when ROM has LICENSE in a parent directory under test/roms/<name>, report nothing",
			files: []string{"test/roms/foo/LICENSE", "test/roms/foo/sub/dir/foo.gb"},
			want:  nil,
		},
		{
			name:  "when ROM has LICENSE in an intermediate parent directory, report nothing",
			files: []string{"test/roms/foo/sub/LICENSE", "test/roms/foo/sub/dir/foo.gb"},
			want:  nil,
		},
		{
			name:  "when LICENSE is only in a child directory of ROM, report it",
			files: []string{"test/roms/foo/sub/LICENSE", "test/roms/foo/foo.gb"},
			want:  []string{"ROM must have a LICENSE file in the same directory or a parent directory under test/roms/<name>/; file: test/roms/foo/foo.gb"},
		},
		{
			name:  "when ROM has LICENSE only directly under test/roms, report it",
			files: []string{"test/roms/LICENSE", "test/roms/foo/foo.gbc"},
			want:  []string{"ROM must have a LICENSE file in the same directory or a parent directory under test/roms/<name>/; file: test/roms/foo/foo.gbc"},
		},
		{
			name:  "when ROM directly under test/roms has LICENSE next to it, report it",
			files: []string{"test/roms/LICENSE", "test/roms/foo.gb"},
			want:  []string{"ROM must have a LICENSE file in the same directory or a parent directory under test/roms/<name>/; file: test/roms/foo.gb"},
		},
		{
			name:  "when LICENSE is in a sibling directory, report it",
			files: []string{"test/roms/foo/LICENSE", "test/roms/bar/bar.gb"},
			want:  []string{"ROM must have a LICENSE file in the same directory or a parent directory under test/roms/<name>/; file: test/roms/bar/bar.gb"},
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
