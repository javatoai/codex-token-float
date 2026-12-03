package desktop

import (
	"testing"

	"github.com/egoist/mygo"
)

func TestDetailsWindowFitsTheActiveDisplay(t *testing.T) {
	work := mygo.Rectangle{X: -1600, Y: 20, Width: 1600, Height: 880}
	for _, tc := range []struct {
		name   string
		anchor mygo.Rectangle
		want   mygo.Rectangle
	}{
		{
			name:   "centered below",
			anchor: mygo.Rectangle{X: -1200, Y: 120, Width: 330, Height: 76},
			want:   mygo.Rectangle{X: -1207, Y: 200, Width: 344, Height: 250},
		},
		{
			name:   "above and within left edge",
			anchor: mygo.Rectangle{X: -1600, Y: 824, Width: 330, Height: 76},
			want:   mygo.Rectangle{X: -1600, Y: 570, Width: 344, Height: 250},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := detailsWindowBounds(tc.anchor, work, 344, 250); got != tc.want {
				t.Fatalf("details bounds = %+v, want %+v", got, tc.want)
			}
		})
	}
}
