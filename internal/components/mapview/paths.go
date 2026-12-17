package mapview

import (
	"fmt"
	"image"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Path joins encoded absolute destinations; it does not simulate terrain routing.
type Path struct {
	Start    image.Point
	Steps    []image.Point
	Selected int
}

func (v *View) path(
	p *ui.Painter,
	r ui.Rect,
	cell float32,
	accent style.Color,
	path *Path,
) {
	if path == nil {
		return
	}
	center := func(point image.Point) (float32, float32) {
		return r.X + (float32(point.X)+0.5)*cell, r.Y + (float32(point.Y)+0.5)*cell
	}
	p.Clip(r, 0, func() {
		x, y := center(path.Start)
		line := (&ui.Path{}).MoveTo(x, y).Cap(ui.RoundCap).Join(ui.RoundJoin)
		for _, point := range path.Steps {
			x, y := center(point)
			line.LineTo(x, y)
		}
		p.StrokePath(line, 4, style.RGB(255, 255, 255))
		p.StrokePath(line, 2, accent)
		for index, point := range path.Steps {
			if _, valid := v.resource.Cell(point.X, point.Y); !valid {
				continue
			}
			x, y := center(point)
			size := min(cell-3, float32(17))
			box := ui.Rect{
				X: x - size/2,
				Y: y - size/2,
				W: size,
				H: size,
			}
			fill, text := style.RGB(255, 255, 255), style.RGB(30, 30, 30)
			border := float32(1)
			if index == path.Selected {
				fill, text, border = accent, style.RGB(255, 255, 255), 2
			}
			p.Fill(box, fill, 0)
			p.Border(box, style.RGB(255, 255, 255), border+2, 0)
			p.Border(box, accent, border, 0)
			if cell >= 16 {
				p.Text(
					p.ShapeText(
						fmt.Sprintf("%02X", index),
						style.FontSize(min(cell*0.6, 12)),
						0,
					),
					box.X+1,
					box.Y,
					text,
				)
			}
		}
	})
}
