package desktop

import (
	"syscall"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

var (
	user32        = syscall.NewLazyDLL("user32.dll")
	getWindowLong = user32.NewProc("GetWindowLongW")
	setWindowLong = user32.NewProc("SetWindowLongW")
)

func (app *counterWindow) newDetailsWindow(width, height int) *mygo.Window {
	// MyGO flyouts initialize DirectComposition even with software rendering.
	// An opaque owned window can show the same card through GDI.
	return newFloatingWindow(mygo.WindowOptions{
		Title: "Token 明细", Parent: app.window, Width: width, Height: height,
		Frameless: true, Hidden: true, SkipTaskbar: true, AlwaysOnTop: true,
		DisableResize: true, DisableMinimize: true, DisableMaximize: true, DisableFullScreen: true,
		Content: ui.View(app.renderDetails),
	})
}

func newFloatingWindow(options mygo.WindowOptions) *mygo.Window {
	window := mygo.NewWindow(options)
	// The floating windows leave keyboard focus in the user's active app.
	const noActivate = 0x08000000
	extendedStyle := int32(-20)
	hwnd := window.NativeHandle()
	style, _, _ := getWindowLong.Call(hwnd, uintptr(extendedStyle))
	setWindowLong.Call(hwnd, uintptr(extendedStyle), style|noActivate)
	return window
}

func (app *counterWindow) resizeDetailsWindow(width, height int) {
	anchor := app.window.Bounds()
	work := mygo.Screen.DisplayMatching(anchor).WorkArea
	app.details.SetBounds(detailsWindowBounds(anchor, work, width, height))
}

func detailsWindowBounds(anchor, work mygo.Rectangle, width, height int) mygo.Rectangle {
	bounds := mygo.Rectangle{
		X: anchor.X + anchor.Width/2 - width/2, Y: anchor.Y + anchor.Height + detailsGap,
		Width: width, Height: height,
	}
	if work.Width <= 0 || work.Height <= 0 {
		return bounds
	}
	bounds.Width = min(width, work.Width)
	bounds.Height = min(height, work.Height)
	workBottom := work.Y + work.Height
	above := anchor.Y - detailsGap - bounds.Height
	if bounds.Y+bounds.Height > workBottom && above >= work.Y {
		bounds.Y = above
	}
	bounds.X = max(work.X, min(bounds.X, work.X+work.Width-bounds.Width))
	bounds.Y = max(work.Y, min(bounds.Y, workBottom-bounds.Height))
	return bounds
}
