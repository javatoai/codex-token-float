//go:build !windows

package desktop

import (
	"runtime"

	"github.com/egoist/mygo"
)

func newFloatingWindow(options mygo.WindowOptions) *mygo.Window {
	return mygo.NewWindow(options)
}

func supportsTransparentBackground(*mygo.Window) bool {
	return runtime.GOOS == "darwin"
}
