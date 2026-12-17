package worldmaps

import (
	"fmt"
	"image"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/worldmap"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

type roadTool int

const (
	roadInspect roadTool = iota
	roadPaint
	roadErase
	roadPick
	roadPan
)

type roadPainter struct {
	tool          int
	grid          bool
	brush         worldmap.RoadCell
	brushBitmap   *ui.Bitmap
	shownBrush    worldmap.RoadCell
	palette       []*ui.Bitmap
	tiles         *ui.ScrollState
	atlas         *image.RGBA
	stroke        []image.Point
	strokeTool    roadTool
	strokeBrush   worldmap.RoadCell
	selection     image.Point
	selected      bool
	canceled      bool
	history       ui.Element
	canvas        ui.Element
	historyActive bool
	restoreFocus  bool
}

func (p *Page) activateRoute(s *routeState) {
	if p.routes.active == s {
		return
	}
	if previous := p.routes.active; previous != nil {
		previous.clearRoadGesture()
		previous.road.historyActive = false
	}
	p.routes.active = s
}

func (s *routeState) clearRoadGesture() {
	s.road.stroke = nil
	s.road.canceled = false
}

func (p *Page) roadHistory(s *routeState, disabled bool) {
	r := &s.road
	road, err := s.draft.Road()
	if err != nil {
		return
	}

	undo := func() {
		if !p.state.Busy && s.draft.Current(p.state.Session.WorldMap) &&
			road.Undo() {
			s.plan, s.err = nil, nil
			s.clearRoadGesture()
			r.restoreFocus = roadTool(r.tool) != roadInspect
		}
	}
	redo := func() {
		if !p.state.Busy && s.draft.Current(p.state.Session.WorldMap) &&
			road.Redo() {
			s.plan, s.err = nil, nil
			s.clearRoadGesture()
			r.restoreFocus = roadTool(r.tool) != roadInspect
		}
	}

	history := &editor.History{}
	if !disabled && road.CanUndo() {
		history.Undo = undo
	}
	if !disabled && road.CanRedo() {
		history.Redo = redo
	}
	binding.DraftFocus(r.history, &r.historyActive, p.state, history)
	if disabled {
		s.clearRoadGesture()
	}
	components.ActionButton(icons.Lucide.CornerUpLeft(), locales.WorldmapUndoRoad()).
		Disabled(disabled || !road.CanUndo()).
		OnClick(binding.Action(undo))
	components.ActionButton(icons.Lucide.CornerUpRight(), locales.WorldmapRedoRoad()).
		Disabled(disabled || !road.CanRedo()).
		OnClick(binding.Action(redo))
}

func (p *Page) roadToolButtons(
	s *routeState,
	disabled bool,
) {
	r := &s.road
	if _, err := s.draft.Road(); err != nil {
		return
	}
	components.IconSegments(
		&r.tool,
		components.IconOption{
			Icon:  icons.Lucide.MousePointer2(),
			Label: locales.WorldmapInspect(),
		},
		components.IconOption{
			Icon:  icons.Lucide.Paintbrush(),
			Label: locales.MapBrush(),
		},
		components.IconOption{
			Icon:  icons.Lucide.Eraser(),
			Label: locales.WorldmapEraseRoad(),
		},
		components.IconOption{
			Icon:  icons.Lucide.Pipette(),
			Label: locales.MapEyedropper(),
		},
		components.IconOption{
			Icon:  icons.Lucide.Hand(),
			Label: locales.MapPan(),
		},
	).
		Label(locales.WorldmapRoadTools()).
		Disabled(disabled).
		OnChange(func() {
			s.clearRoadGesture()
			s.placing = false
		})
	components.ActionToggle(&r.grid, icons.Lucide.Grid2x2(), locales.MapGrid()).
		Disabled(disabled)
}

func (p *Page) roadBrushPanel(s *routeState, disabled bool) {
	r := &s.road
	road, err := s.draft.Road()
	if err != nil {
		return
	}
	if !r.brush.Present {
		r.brush = worldmap.RoadCell{
			Present: true,
		}
	}
	atlas := road.Tileset()
	if p.previewRoadTileset() != nil {
		atlas = p.roadTileset.image
	}
	if r.atlas != atlas {
		r.atlas, r.palette, r.brushBitmap = atlas, nil, nil
		columns := atlas.Bounds().Dx() / worldmap.RoadTileSize
		for i := range road.TileCount() {
			x, y := (i%columns)*worldmap.RoadTileSize, (i/columns)*worldmap.RoadTileSize
			r.palette = append(
				r.palette,
				ui.NewBitmap(atlas.SubImage(image.Rect(x, y, x+worldmap.RoadTileSize, y+worldmap.RoadTileSize))).
					Pixelated(),
			)
		}
	}
	if roadTool(r.tool) == roadInspect || roadTool(r.tool) == roadPan {
		return
	}
	if roadTool(r.tool) != roadErase {
		ui.Row().Key("brush-properties").
			Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).
			Children(func() {
				ui.Textf("%s %02X", locales.MapTile(), r.brush.Tile).
					Style(style.FontFeatures("tnum"))
				components.ActionToggle(&r.brush.FlipX, icons.Lucide.FlipHorizontal(), locales.WorldmapFlipX()).
					Disabled(disabled)
				components.ActionToggle(&r.brush.FlipY, icons.Lucide.FlipVertical(), locales.WorldmapFlipY()).
					Disabled(disabled)
			})
		s.roadPalette(disabled)
	}
	if r.brushBitmap == nil || r.shownBrush != r.brush {
		brush, err := road.Brush(r.brush)
		if replacement := p.previewRoadTileset(); replacement != nil {
			brush, err = replacement.Brush(r.brush)
		}
		if err == nil {
			r.brushBitmap = ui.NewBitmap(brush).Pixelated()
			r.shownBrush = r.brush
		}
	}
}

func (s *routeState) roadPalette(disabled bool) {
	r := &s.road
	selected := r.brush.Tile
	if roadTool(r.tool) == roadPick {
		// The brush keeps its last tile while the eyedropper is active.
		// Any palette choice, including that tile, resumes painting.
		selected = -1
	}
	tile := ui.NewSignal(selected)
	label := locales.WorldmapRoadTile()
	indices := make([]int, len(r.palette))
	for i := range indices {
		indices[i] = i
	}
	ui.GridView(indices, func(i int) int { return i }, func(index int, _ ui.ListRow) {
		ui.Box().
			Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).
			Tooltip(fmt.Sprintf("%s %02X", label, index)).
			Children(func() {
				ui.Image(r.palette[index]).
					Style(style.Width(24), style.Height(24))
			})
	}).
		CellSize(30, 28).
		Select(tile).
		TrackScroll(binding.Scroll(&r.tiles)).
		Key("road-palette").
		Label(label).
		Style(style.Height(96), style.Width(style.Percent(
			100)), style.NoShrink(true)).
		Disabled(disabled).
		OnChange(func() {
			r.brush.Tile = tile.Peek()
			binding.Changed()
			r.tool = int(roadPaint)
			s.clearRoadGesture()
		})
}

// roadInput accumulates one gesture. The domain joins sparse samples;
// no ROM or draft writes occur before release. Cancellation discards the stroke.
func (p *Page) roadInput(
	canvas ui.Element,
	s *routeState,
	scale float32,
	disabled bool,
) bool {
	r := &s.road
	road, err := s.draft.Road()
	if err != nil || roadTool(r.tool) == roadInspect {
		s.clearRoadGesture()
		return false
	}
	canvas.Focusable().Ref(&r.canvas).Disabled(disabled)
	if r.restoreFocus && !disabled {
		r.canvas.Focus()
		r.restoreFocus = false
	}
	canvas.OnShortcut(0, ui.KeyEscape, binding.Action(func() {
		r.stroke = nil
		r.canceled = true
	}))
	if disabled {
		s.clearRoadGesture()
		return true
	}
	if roadTool(r.tool) == roadPan {
		binding.Pan(canvas, binding.Scroll(&p.routes.canvas.scroll), nil)
		return true
	}
	canvas.Style(style.Cursor(style.CursorCrosshair))
	for _, move := range []struct {
		key    ui.Key
		offset image.Point
	}{
		{ui.KeyLeft, image.Pt(-1, 0)},
		{ui.KeyRight, image.Pt(1, 0)},
		{ui.KeyUp, image.Pt(0, -1)},
		{ui.KeyDown, image.Pt(0, 1)},
	} {
		canvas.OnShortcut(0, move.key, binding.Action(func() {
			point := r.selection.Add(move.offset)
			if _, ok := road.Cell(point.X, point.Y); ok {
				r.selection = point
				r.selected = true
			}
		}))
	}
	canvas.OnShortcut(0, ui.KeySpace, binding.Action(func() {
		if p.state.Busy || !s.draft.Current(p.state.Session.WorldMap) ||
			!r.selected {
			return
		}
		if roadTool(r.tool) == roadPick {
			p.pickRoad(s, road, r.selection)
			return
		}
		cell := r.brush
		if roadTool(r.tool) == roadErase {
			cell = worldmap.RoadCell{}
		}
		s.err = road.Stroke([]image.Point{r.selection}, cell)
		s.plan = nil
	}))
	var active bool
	ui.OnCleanup(func() {
		if active {
			s.clearRoadGesture()
		}
	})
	canvas.OnPointer(func(e ui.PointerEvent) {
		if e.Kind == ui.PointerCancel {
			active = false
			s.clearRoadGesture()
			canvas.Repaint()
			return
		}
		if e.Button != 0 {
			return
		}
		if e.Kind == ui.PointerPress {
			s.clearRoadGesture()
			active = true
		}
		if !active || r.canceled || p.state.Busy ||
			!s.draft.Current(p.state.Session.WorldMap) {
			return
		}
		point := image.Pt(
			int(e.X/(worldmap.RoadTileSize*scale)),
			int(e.Y/(worldmap.RoadTileSize*scale)),
		)
		_, valid := road.Cell(point.X, point.Y)
		if e.X >= 0 && e.Y >= 0 && valid {
			r.selection, r.selected = point, true
			if roadTool(r.tool) == roadPick {
				if e.Kind == ui.PointerRelease {
					p.pickRoad(s, road, point)
				}
			} else {
				if len(r.stroke) == 0 {
					r.strokeTool = roadTool(r.tool)
					r.strokeBrush = r.brush
				}
				if len(r.stroke) == 0 || r.stroke[len(r.stroke)-1] != point {
					r.stroke = append(r.stroke, point)
				}
			}
		}
		canvas.Repaint()
		if e.Kind != ui.PointerRelease {
			return
		}
		active = false
		samples := slices.Clone(r.stroke)
		cell := r.strokeBrush
		if r.strokeTool == roadErase {
			cell = worldmap.RoadCell{}
		}
		s.clearRoadGesture()
		if len(samples) > 0 {
			s.err = road.Stroke(samples, cell)
			s.plan = nil
		}
		binding.Changed()
	})
	return true
}

func (p *Page) pickRoad(
	s *routeState,
	road *worldmap.RoadDraft,
	point image.Point,
) {
	cell, ok := road.Cell(point.X, point.Y)
	if ok && cell.Present {
		s.road.brush = cell
		s.road.tool = int(roadPaint)
	}
}

func (s *routeState) roadOverlay(
	p *ui.Painter,
	r ui.Rect,
	scale float32,
	accent style.Color,
) {
	v := &s.road
	size := float32(worldmap.RoadTileSize) * scale
	box := func(point image.Point) ui.Rect {
		return ui.Rect{
			X: r.X + float32(point.X)*size,
			Y: r.Y + float32(point.Y)*size,
			W: size,
			H: size,
		}
	}
	if v.grid {
		for x := 1; x < worldmap.RoadColumns; x++ {
			p.Line(
				r.X+float32(x)*size,
				r.Y,
				r.X+float32(x)*size,
				r.Y+r.H,
				0.5,
				accent,
			)
		}
		for y := 1; y < worldmap.RoadRows; y++ {
			p.Line(
				r.X,
				r.Y+float32(y)*size,
				r.X+r.W,
				r.Y+float32(y)*size,
				0.5,
				accent,
			)
		}
	}
	points, _ := worldmap.RoadStrokeCells(v.stroke)
	for _, point := range points {
		at := box(point)
		if v.strokeTool == roadPaint && v.brushBitmap != nil {
			p.Image(v.brushBitmap, at, ui.FillBox)
		}
		p.Border(at, accent, 1, 0)
		if v.strokeTool == roadErase {
			p.Line(at.X, at.Y, at.X+at.W, at.Y+at.H, 1, accent)
		}
	}
	if v.selected && roadTool(v.tool) != roadInspect {
		p.Border(box(v.selection), style.RGB(255, 255, 255), 3, 0)
		p.Border(box(v.selection), accent, 1, 0)
	}
}
