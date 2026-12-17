package binding

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Pick reports a primary click in canvas coordinates. Captured releases
// outside the image and canceled gestures do not select anything.
func Pick(canvas ui.Element, choose func(float32, float32)) {
	var x, y float32
	canvas.OnPointer(func(e ui.PointerEvent) {
		if e.Button == 0 && e.Kind == ui.PointerRelease {
			x, y = e.X, e.Y
		}
	}).OnClick(func() {
		b := canvas.Bounds()
		if x >= 0 && y >= 0 && x < b.W && y < b.H {
			choose(x, y)
			Changed()
		}
	})
}

// Pan measures motion in window coordinates so scrolling the canvas below
// the pointer does not add a second movement to the gesture.
func Pan(
	canvas ui.Element,
	viewport *ui.ScrollState,
	choose func(float32, float32),
) {
	var start ui.Point
	var x, y float32
	var moved bool
	canvas.Style(style.Cursor(style.CursorGrab), style.Pressed(style.Cursor(style.CursorGrabbing))).
		OnPointer(func(e ui.PointerEvent) {
			if e.Button != 0 {
				return
			}
			switch e.Kind {
			case ui.PointerPress:
				start = e.Window
				x, y = viewport.X(), viewport.Y()
				moved = false
			case ui.PointerMove:
				dx, dy := start.X-e.Window.X, start.Y-e.Window.Y
				if dx != 0 || dy != 0 {
					moved = true
					viewport.ScrollTo(x+dx, y+dy)
				}
			case ui.PointerRelease:
				if !moved && choose != nil && e.X >= 0 && e.Y >= 0 {
					choose(e.X, e.Y)
				}
				Changed()
			}
		})
}
