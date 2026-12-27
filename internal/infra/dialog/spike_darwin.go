package dialog

import (
	"fmt"
	"os"

	"github.com/ebitengine/purego/objc"
)

func refocus() {
	app := objc.ID(objc.GetClass("NSApplication")).Send(objc.RegisterName("sharedApplication"))
	win := app.Send(objc.RegisterName("mainWindow"))
	if win == 0 {
		win = app.Send(objc.RegisterName("windows")).Send(objc.RegisterName("firstObject"))
	}
	fmt.Fprintln(os.Stderr, "refocus", win != 0)
	win.Send(objc.RegisterName("performSelectorOnMainThread:withObject:waitUntilDone:"), objc.RegisterName("makeKeyAndOrderFront:"), 0, false)
}
