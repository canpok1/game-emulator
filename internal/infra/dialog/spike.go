package dialog

import (
	"time"

	"github.com/ncruces/zenity"
)

func zen(dir string) (string, error) {
	return zenity.SelectFile(zenity.Title("ROM を選ぶ"), zenity.Filename(dir+"/"), zenity.FileFilter{Name: "ROM", Patterns: []string{"*.nes"}, CaseFold: true})
}

var _ = time.Second
