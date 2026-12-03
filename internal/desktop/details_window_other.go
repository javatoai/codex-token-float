//go:build !windows

package desktop

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func newFloatingWindow(options mygo.WindowOptions) *mygo.Window {
	return mygo.NewWindow(options)
}

func (app *counterWindow) newDetailsWindow(width, height int) *mygo.Window {
	return mygo.NewFlyout(mygo.FlyoutOptions{
		Parent: app.window, Width: width, Height: height, Hidden: true,
		Anchor:    mygo.Rectangle{Width: windowWidth, Height: windowHeight},
		Placement: mygo.PlacementBottom, Gap: detailsGap, Shadow: true,
		Content: ui.View(app.renderDetails),
	})
}

func (app *counterWindow) resizeDetailsWindow(width, height int) {
	app.details.SetSize(width, height)
}
