package worldmaps

import (
	"fmt"
	"image"
	"image/draw"
	"math"
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/worldmap"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

type routeCanvas struct {
	loaded     bool
	background *image.RGBA
	road       *image.RGBA
	bitmap     *ui.Bitmap
	zoom       int
	scroll     *ui.ScrollState
}

func (p *Page) routeMap(
	s *routeState,
	paneWidth float32,
	disabled bool,
) {
	c := ui.Current()
	route := s.draft.Route()
	scene := p.state.Session.WorldMap.Scene(route.ID)
	if road, err := s.draft.Road(); err == nil {
		scene.Road = road.Preview()
		if replacement := p.previewRoadTileset(); replacement != nil {
			v := p.roadTileset
			if v.route != s.draft || v.roadInput != scene.Road {
				v.route, v.roadInput = s.draft, scene.Road
				v.road, scene.RoadErr = replacement.Preview(s.draft)
			}
			scene.Road = v.road
		}
	}
	if p.backgroundTone == int(worldmap.Darkened) {
		scene.Background, scene.BackgroundErr = scene.DarkBackground, scene.DarkBackgroundErr
	}
	if b := p.backgrounds[p.backgroundTone]; b.preview &&
		b.draft.Current(p.state.Session.WorldMap) {
		scene.Background, scene.BackgroundErr = b.image, nil
	}
	v := &p.routes.canvas
	if !v.loaded || scene.Background != v.background || scene.Road != v.road {
		v.loaded, v.background, v.road = true, scene.Background, scene.Road
		combined := image.NewRGBA(
			image.Rect(0, 0, worldmap.MapWidth, worldmap.MapHeight),
		)
		if scene.Background != nil {
			draw.Draw(
				combined,
				combined.Bounds(),
				scene.Background,
				image.Point{},
				draw.Src,
			)
		}
		if scene.Road != nil {
			draw.Draw(
				combined,
				combined.Bounds(),
				scene.Road,
				image.Point{},
				draw.Over,
			)
		}
		v.bitmap = ui.NewBitmap(combined).Pixelated()
	}
	ui.Column().
		Key("route-map").
		Style(style.Width(style.Percent(100)), style.MinWidth(0), style.Gap(8)).
		Children(func() {
			if scene.BackgroundErr != nil || scene.RoadErr != nil {
				ui.Text(locales.WorldmapSceneIncomplete()).
					Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Warning))
			}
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
				Key("route-viewport").
				TrackScroll(binding.Scroll(&v.scroll)).
				Children(func() {
					canvas := ui.Image(v.bitmap).Key("route-canvas").
						Style(style.Width(width), style.Height(height), style.NoShrink(true)).
						Label(locales.WorldmapRouteCanvas())
					if s.placing && !disabled {
						canvas.Style(style.Cursor(style.CursorCrosshair))
						ui.Shortcut(0, ui.KeyEscape, binding.Action(func() {
							s.placing = false
						}))
					}
					nodes, _ := p.state.Session.WorldMap.Nodes()
					points := route.Points()
					editingRoad := p.roadInput(canvas, s, scale, disabled)
					if !editingRoad {
						binding.Pick(canvas, func(x, y float32) {
							if p.state.Busy {
								return
							}
							{
								point := image.Pt(int(x/scale), int(y/scale))
								if s.placing && !disabled && !s.invalid() &&
									s.selected >= 0 &&
									s.selected < len(s.points) {
									selected := s.points[s.selected]
									selected.values[1].text, selected.values[2].text = strconv.Itoa(
										point.X,
									), strconv.Itoa(
										point.Y,
									)
									s.syncPoints()
								} else {
									nearest, distance := -1, float64(10/scale)
									for i, p := range points {
										if d := math.Hypot(
											float64(p.X-point.X),
											float64(p.Y-point.Y),
										); d < distance {
											nearest, distance = i, d
										}
									}
									if nearest >= 0 {
										s.selected = nearest
									} else {
										for _, node := range nodes {
											if math.Hypot(
												float64(
													node.Value(
														worldmap.X,
													)-point.X,
												),
												float64(
													node.Value(
														worldmap.Y,
													)-point.Y,
												),
											) < float64(
												8/scale,
											) {
												p.Open(node.ID)
												break
											}
										}
									}
								}
							}
						})
					}
					accent := style.Palette.Accent
					canvas.DrawOver(func(painter *ui.Painter, bounds ui.Rect) {
						painter.Clip(bounds, 0, func() {
							s.roadOverlay(painter, bounds, scale, accent)
							position := func(x, y int) (float32, float32) {
								return bounds.X + float32(
										x,
									)*scale, bounds.Y + float32(
										y,
									)*scale
							}
							var line *ui.Path
							add := func(x, y int) {
								px, py := position(x, y)
								if line == nil {
									line = (&ui.Path{}).MoveTo(px, py)
								} else {
									line.LineTo(px, py)
								}
							}
							if id := route.Nodes[0]; id >= 0 &&
								id < len(nodes) {
								add(
									nodes[id].Value(worldmap.X),
									nodes[id].Value(worldmap.Y),
								)
							}
							for _, point := range points {
								add(point.X, point.Y)
							}
							if id := route.Nodes[1]; id >= 0 &&
								id < len(nodes) {
								add(
									nodes[id].Value(worldmap.X),
									nodes[id].Value(worldmap.Y),
								)
							}
							if line != nil && route.MovementErr == nil {
								painter.StrokePath(
									line,
									4,
									style.RGB(255, 255, 255),
								)
								painter.StrokePath(line, 2, accent)
							}
							for _, node := range nodes {
								x, y := position(
									node.Value(worldmap.X),
									node.Value(worldmap.Y),
								)
								box := ui.Rect{
									X: x - 7,
									Y: y - 7,
									W: 14,
									H: 14,
								}
								fill := style.RGB(40, 40, 40)
								if node.ID == route.Nodes[0] ||
									node.ID == route.Nodes[1] {
									fill = accent
								}
								painter.Fill(box, fill, 7)
								painter.Border(
									box,
									style.RGB(255, 255, 255),
									1,
									7,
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
							for i, point := range points {
								x, y := position(point.X, point.Y)
								box := ui.Rect{
									X: x - 8,
									Y: y - 8,
									W: 16,
									H: 16,
								}
								fill, ink := style.RGB(
									255,
									255,
									255,
								), style.RGB(
									30,
									30,
									30,
								)
								if i == s.selected {
									fill, ink = accent, style.RGB(255, 255, 255)
								}
								painter.Fill(box, fill, 0)
								painter.Border(box, accent, 1, 0)
								painter.Text(
									painter.ShapeText(
										strconv.Itoa(i+1),
										style.FontSize(12),
										0,
									),
									x-4,
									y-7,
									ink,
								)
							}
						})
					})
				})
			if scene.BackgroundErr != nil {
				ui.Text(components.ErrorText(scene.BackgroundErr)).
					Style(style.FontSize(components.FontCaption))
			}
			if scene.RoadErr != nil {
				ui.Text(components.ErrorText(scene.RoadErr)).
					Style(style.FontSize(components.FontCaption))
			}
		})
}
