package mapview

import (
	"image"

	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
)

func (v *View) inspectInput(
	canvas ui.Element,
	scale float32,
	choose func(image.Point),
) {
	binding.Pan(canvas, binding.Scroll(&v.scroll), v.pick(scale, choose))
}

func (v *View) pick(
	scale float32,
	choose func(image.Point),
) func(float32, float32) {
	return func(x, y float32) {
		point := image.Pt(int(x/(16*scale)), int(y/(16*scale)))
		if _, valid := v.resource.Cell(point.X, point.Y); !valid {
			return
		}
		v.selection, v.selected = point, true
		if choose != nil {
			choose(point)
		}
	}
}
