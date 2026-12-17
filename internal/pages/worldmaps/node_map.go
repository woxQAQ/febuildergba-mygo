package worldmaps

import (
	"fmt"
	"image"
	"math"
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/worldmap"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

// The viewport keeps its identity while the selected node's fields change.
// Only the current, valid draft is overlaid on the committed node positions.
type nodeCanvas struct {
	draft      *worldmap.Draft
	background *image.RGBA
	bitmap     *ui.Bitmap
	zoom       int
	scroll     *ui.ScrollState
	handle     ui.Element
	placing    bool
}

// Map pixels have already been bounded and numeric drafts validated before
// positioning. Both setters accept these coordinates without further I/O.
func (s *nodeState) setPosition(point image.Point) {
	s.plan, s.err = nil, nil
	for _, coordinate := range []struct {
		field worldmap.Field
		value int
	}{
		{worldmap.X, point.X},
		{worldmap.Y, point.Y},
	} {
		if err := s.draft.Set(coordinate.field, coordinate.value); err != nil {
			s.err = err
			return
		}
		inputState := s.inputs[coordinate.field]
		if inputState == nil {
			inputState = &valueInput{}
			s.inputs[coordinate.field] = inputState
		}
		inputState.text = strconv.Itoa(coordinate.value)
	}
}

func (p *Page) nodeMap(entry *nodeState, paneWidth float32) {
	c := ui.Current()
	if entry.draft == nil {
		return
	}
	e, v := p.state.Session.WorldMap, &p.nodeCanvas
	current := entry.draft.Current(e)
	mapBounds := image.Rect(0, 0, worldmap.MapWidth, worldmap.MapHeight)
	disabled := p.state.Busy || !current || entry.invalid()
	if v.draft != entry.draft || disabled {
		v.draft, v.placing = entry.draft, false
	}
	background, err := e.BackgroundImage(
		worldmap.BackgroundTone(p.backgroundTone),
	)
	if v.bitmap == nil || background != v.background {
		v.background = background
		if background == nil {
			background = image.NewRGBA(mapBounds)
		}
		v.bitmap = ui.NewBitmap(background).Pixelated()
	}
	nodes, _ := e.Nodes()
	selected := entry.draft.Node().ID
	if current {
		for i, node := range nodes {
			if node.ID == selected {
				nodes[i] = entry.draft.Node()
			}
		}
	}
	ui.Column().
		Key("node-map").
		Style(style.Width(style.Percent(100)), style.MinWidth(0), style.Gap(8)).
		Children(func() {
			components.CanvasToolbar(
				func() {
					binding.Segmented(&p.backgroundTone, locales.WorldmapDaytime(), locales.WorldmapDarkened()).
						Key("tone").
						Label(locales.WorldmapBackgroundTone()).
						Disabled(p.state.Busy).
						OnChange(p.cancelBackgroundImports)
				},
				func() {
					binding.Segmented(&v.zoom, "50%", "100%", "200%").
						Key("zoom").
						Label(locales.MapZoom())
				},
				func() {
					binding.Checkbox(&v.placing, locales.WorldmapPlaceNode()).
						Key("place").
						Disabled(disabled).
						OnChange(func() {
							if v.placing {
								v.handle.Focus()
							}
						})
				},
			)
			scale := float32(1)
			switch v.zoom {
			case 0:
				scale = 0.5
			case 2:
				scale = 2
			}
			width, height := float32(
				worldmap.MapWidth,
			)*scale, float32(
				worldmap.MapHeight,
			)*scale
			viewWidth := min(width+2, max(120, paneWidth))
			ui.ScrollView().
				Style(style.Overflow(style.ScrollBoth), style.Width(viewWidth), style.Height(min(height+2, 420)), style.NoShrink(true), style.Background(components.StageSurface(ui.Untrack(c.Theme))), style.BorderWidth(1), style.BorderColor(style.Palette.Border)).
				Key("viewport").
				TrackScroll(binding.Scroll(&v.scroll)).
				Children(func() {
					canvas := ui.Image(v.bitmap).Key("canvas").
						Style(style.Width(width), style.Height(height), style.NoShrink(true)).
						Ref(&v.handle).Focusable().
						Label(locales.WorldmapNodeCanvas()).
						Disabled(p.state.Busy)
					if v.placing {
						canvas.Style(style.Cursor(style.CursorCrosshair))
					}
					v.handle.OnShortcut(0, ui.KeyEscape, binding.Action(func() {
						v.placing = false
					}))
					binding.Pick(canvas, func(x, y float32) {
						if p.state.Busy {
							return
						}
						point := image.Pt(int(x/scale), int(y/scale))
						if point.In(mapBounds) {
							if v.placing && !disabled {
								entry.setPosition(point)
							} else {
								var hits []int
								for _, node := range nodes {
									if math.Hypot(
										float64(node.Value(worldmap.X)-point.X),
										float64(node.Value(worldmap.Y)-point.Y),
									)*float64(
										scale,
									) <= 9 {
										hits = append(hits, node.ID)
									}
								}
								if len(hits) > 0 {
									next := hits[0]
									for i, id := range hits {
										if id == selected {
											next = hits[(i+1)%len(hits)]
											break
										}
									}
									p.Open(next)
								}
							}
						}
					})
					accent := style.Palette.Accent
					canvas.DrawOver(func(painter *ui.Painter, bounds ui.Rect) {
						painter.Clip(bounds, 0, func() {
							// Paint the selection last so overlapping nodes remain visible.
							for _, active := range []bool{false, true} {
								for _, node := range nodes {
									if (node.ID == selected) != active {
										continue
									}
									x := bounds.X + float32(
										node.Value(worldmap.X),
									)*scale
									y := bounds.Y + float32(
										node.Value(worldmap.Y),
									)*scale
									box := ui.Rect{
										X: x - 7,
										Y: y - 7,
										W: 14,
										H: 14,
									}
									fill := style.RGB(40, 40, 40)
									if active {
										fill = accent
										painter.Border(
											ui.Rect{
												X: x - 10,
												Y: y - 10,
												W: 20,
												H: 20,
											},
											accent,
											2, 10,
										)
									}
									painter.Fill(box, fill, 7)
									painter.Border(
										box,
										style.RGB(255, 255, 255),
										1,
										7,
									)
									painter.Fill(
										ui.Rect{
											X: x + 7,
											Y: y - 8,
											W: 22,
											H: 16,
										},
										fill,
										2,
									)
									painter.Text(
										painter.ShapeText(
											fmt.Sprintf("%02X", node.ID),
											style.FontSize(12),
											0,
										),
										x+9,
										y-7,
										style.RGB(255, 255, 255),
									)
								}
							}
						})
					})
				})
			if current {
				node := entry.draft.Node()
				if !image.Pt(node.Value(worldmap.X), node.Value(worldmap.Y)).
					In(mapBounds) {
					ui.Text(locales.WorldmapNodeOffMap()).
						Style(style.FontSize(components.FontCaption))
				}
			}
			if err != nil {
				ui.Text(components.ErrorText(err)).
					Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Danger))
			}
		})
}
