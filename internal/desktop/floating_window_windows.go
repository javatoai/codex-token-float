package desktop

import (
	"syscall"

	"github.com/egoist/mygo"
)

var (
	user32        = syscall.NewLazyDLL("user32.dll")
	getWindowLong = user32.NewProc("GetWindowLongW")
	setWindowLong = user32.NewProc("SetWindowLongW")
)

func newFloatingWindow(options mygo.WindowOptions) *mygo.Window {
	// Select the alpha-capable renderer without leaving a system material applied.
	options.Vibrancy = mygo.VibrancyPopover
	window := mygo.NewWindow(options)
	window.SetVibrancy(mygo.VibrancyNone)
	// The floating window leaves keyboard focus in the user's active app.
	const noActivate = 0x08000000
	extendedStyle := int32(-20)
	hwnd := window.NativeHandle()
	style, _, _ := getWindowLong.Call(hwnd, uintptr(extendedStyle))
	setWindowLong.Call(hwnd, uintptr(extendedStyle), style|noActivate)
	return window
}

func supportsTransparentBackground(window *mygo.Window) bool {
	const noRedirectionBitmap = 0x00200000
	extendedStyle := int32(-20)
	style, _, _ := getWindowLong.Call(window.NativeHandle(), uintptr(extendedStyle))
	return style&noRedirectionBitmap != 0
}
