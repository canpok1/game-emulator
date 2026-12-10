// Package rules はリポジトリの構成についてのルールを確かめるテスト（docs/development/testing.md）。
package rules

import (
	"os"
	"os/exec"
	"path"
	"strings"
	"testing"
)

// romExtensions は ROM とみなす拡張子。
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

// repoFiles はリポジトリのファイル（コミット済みのものと、.gitignore で除外されていない未追跡のもの）を、ルートからの相対パスで返す。
func repoFiles(t *testing.T) []string {
	t.Helper()

	cmd := exec.Command("git", "ls-files", "--cached", "--others", "--exclude-standard", "--full-name")
	cmd.Dir = "../.."
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("failed to list files: %v", err)
	}
	var files []string
	for _, f := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		// 削除してまだコミットしていないファイルは除く
		if _, err := os.Stat(path.Join("../..", f)); err == nil {
			files = append(files, f)
		}
	}
	return files
}

func TestROMsAreOnlyInTestROMDirWithLicense(t *testing.T) {
	t.Parallel()

	files := repoFiles(t)
	if len(files) == 0 {
		t.Fatal("no files found")
	}

	// ライセンスのファイルがあるディレクトリ
	licensed := map[string]bool{}
	for _, f := range files {
		base := strings.ToUpper(path.Base(f))
		if strings.HasPrefix(base, "LICENSE") || strings.HasPrefix(base, "COPYING") {
			licensed[path.Dir(f)] = true
		}
	}

	for _, f := range files {
		if !romExtensions[strings.ToLower(path.Ext(f))] {
			continue
		}
		if !strings.HasPrefix(f, romDir) {
			t.Errorf("ROM must be under %s; file: %s", romDir, f)
			continue
		}
		if !licensed[path.Dir(f)] {
			t.Errorf("ROM must have a LICENSE file in the same directory; file: %s", f)
		}
	}
}
