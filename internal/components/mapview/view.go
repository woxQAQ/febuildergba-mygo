// Package mapview displays a chapter's base map and inspects its cells.
package mapview

import (
	"fmt"
	"image"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/maps"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

type Marker struct {
	Position image.Point
	Index    int
	Faction  int
	Selected bool
}

type Region struct {
	Bounds   image.Rectangle
	Index    int
	Selected bool
}

type Overlay struct {
	Title   string
	Help    string
	Regions []Region
	Markers []Marker
	Choose  func(image.Point)
	Focus   *image.Point
	Path    *Path
	Drawing *Drawing
	// Tools builds page-owned controls alongside zoom and grid controls.
	Tools  func()
	Prompt string
}

type View struct {
	loaded     bool
	resource   maps.Preview
	bitmap     *ui.Bitmap
	err        error
	zoom       int
	grid       bool
	scroll     *ui.ScrollState
	selection  image.Point
	selected   bool
	stroke     []image.Point
	strokeTool Tool
}

// ResetInteraction clears selection, scrolling and incomplete gestures while
// retaining the user's zoom and grid preferences.
func (v *View) ResetInteraction() {
	v.selected = false
	v.stroke = nil
	v.scroll = nil
}

func (v *View) Selection() (image.Point, bool) {
	_, valid := v.resource.Cell(v.selection.X, v.selection.Y)
	return v.selection, v.selected && valid && v.err == nil
}

func (v *View) focus(point image.Point) {
	if _, valid := v.resource.Cell(point.X, point.Y); !valid {
		return
	}
	v.selection, v.selected = point, true
	scale := v.scale()
	binding.Scroll(&v.scroll).
		ScrollTo(max(0, (float32(point.X)+0.5)*16*scale-120), 0)
}

// Render consumes a domain preview and page-owned error. It never reads ROMs.
func (v *View) Render(
	preview maps.Preview,
	err error,
	overlay Overlay,
) {
	if !v.loaded {
		v.loaded, v.zoom, v.grid = true, 1, true
	}
	if v.resource.Image != preview.Image || err != nil {
		if v.resource.Width != preview.Width ||
			v.resource.Height != preview.Height {
			v.ResetInteraction()
		}
		v.resource = preview
		v.bitmap = nil
		if err == nil {
			v.bitmap = ui.NewBitmap(preview.Image).Pixelated()
		}
	}
	v.err = err
	v.render(overlay)
}

func (v *View) scale() float32 {
	return float32(uint32(1)<<uint(v.zoom)) / 2
}

// deviated reports whether the viewport differs from its initial zoom and
// pan position; only then do we offer a reset affordance.
func (v *View) deviated() bool {
	return v.zoom != 1 || v.scroll != nil && v.scroll.X() != 0
}

func (v *View) resetView() {
	v.zoom = 1
	v.scroll = nil
}

// resetButton offers the one-click recovery from a deviated viewport as a
// compact icon button, keeping the toolbar free of it at the default view.
func (v *View) resetButton() {
	components.ActionButton(icons.Lucide.RotateCcw(), locales.MapResetView()).
		Style(style.Width(24), style.Height(24)).
		Tooltip(locales.MapResetViewHelp()).
		OnClick(binding.Action(v.resetView))
}

func (v *View) render(overlay Overlay) {
	if overlay.Focus != nil {
		v.focus(*overlay.Focus)
	}
	title, help := overlay.Title, overlay.Help
	if title == "" {
		title = locales.MapPreview()
	}
	if help == "" {
		help = locales.MapPreviewScope()
	}
	ui.Column().Key("chapter-map").Style(style.Gap(8)).Children(func() {
		ui.Row().
			Style(style.Wrap(true), style.Gap(12), style.Align(style.Center)).
			Children(func() {
				ui.Text(title).Style(style.FontWeight(style.Bold)).Tooltip(help)
				if v.err == nil {
					ui.Textf("%d × %d", v.resource.Width, v.resource.Height).
						Style(style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted))
				}
			})
		if v.err == nil || overlay.Tools != nil {
			ui.Row().Key("map-tools").
				Style(style.Wrap(true), style.Gap(12), style.Align(style.Center)).
				Children(func() {
					if overlay.Tools != nil {
						overlay.Tools()
					}
					if v.err != nil {
						return
					}
					beforeScale := v.scale()
					binding.Segmented(&v.zoom, "50%", "100%", "200%").
						Key("zoom").
						Label(locales.MapZoom()).
						OnChange(func() {
							scroll := binding.Scroll(&v.scroll)
							scroll.ScrollTo(scroll.X()*v.scale()/beforeScale, 0)
						})
					grid := &v.grid
					components.ActionToggle(
						grid,
						icons.Lucide.Grid2x2(),
						locales.MapGrid(),
					)
					ui.Show(v.deviated, v.resetButton)
				})
		}
		if overlay.Prompt != "" {
			ui.Text(overlay.Prompt).Key("map-prompt")
		}
		if v.err != nil {
			ui.Text(components.ErrorText(v.err)).
				Style(style.TextColor(style.Palette.Danger))
			return
		}
		scale := v.scale()
		width, height := float32(
			v.resource.Width*16,
		)*scale, float32(
			v.resource.Height*16,
		)*scale
		ui.ScrollView().
			Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(width+2), style.MaxWidth(style.Percent(
				100),
			), style.Height(height+2), style.NoShrink(true), style.BorderWidth(1), style.BorderColor(style.Palette.Border)).
			Key("viewport").
			TrackScroll(binding.Scroll(&v.scroll)).
			Children(func() {
				canvas := ui.Image(v.bitmap).
					Style(style.Width(width), style.Height(height), style.NoShrink(true), style.Cursor(style.CursorCrosshair)).
					Label(locales.MapCanvas())

				if overlay.Drawing != nil && overlay.Drawing.Tool != Pan {
					v.drawInput(canvas, scale, overlay.Drawing)
				} else {
					v.inspectInput(canvas, scale, overlay.Choose)
				}
				accent := style.Palette.Accent
				canvas.DrawOver(
					func(p *ui.Painter, r ui.Rect) {
						v.overlay(p, r, scale, accent, overlay)
					},
				)
			})
		if v.selected {
			cell, _ := v.resource.Cell(v.selection.X, v.selection.Y)
			ui.Textf("X %d · Y %d · %s 0x%04X · %s 0x%02X", v.selection.X, v.selection.Y, locales.MapTile(), cell.Tile, locales.MapTerrain(), cell.Terrain).
				Label(locales.MapSelection()).
				Style(style.FontFeatures("tnum")).
				Selectable()
		} else if overlay.Drawing == nil {
			ui.Text(locales.MapChooseCell()).
				Style(style.TextColor(style.Palette.TextMuted))
		}
	})
}

func (v *View) overlay(
	p *ui.Painter,
	r ui.Rect,
	scale float32,
	accent style.Color,
	overlay Overlay,
) {
	cell := 16 * scale
	v.regions(p, r, cell, accent, overlay.Regions)
	if v.grid {
		for x := 1; x < v.resource.Width; x++ {
			at := r.X + float32(x)*cell
			p.Line(at, r.Y, at, r.Y+r.H, 1, style.RGBA(0, 0, 0, 0.4))
		}
		for y := 1; y < v.resource.Height; y++ {
			at := r.Y + float32(y)*cell
			p.Line(r.X, at, r.X+r.W, at, 1, style.RGBA(0, 0, 0, 0.4))
		}
	}
	colors := []style.Color{
		style.RGB(45, 91, 166),
		style.RGB(45, 122, 74),
		style.RGB(172, 55, 47),
		style.RGB(90, 90, 90),
	}
	for _, marker := range overlay.Markers {
		if _, valid := v.resource.Cell(
			marker.Position.X,
			marker.Position.Y,
		); !valid {
			continue
		}
		box := ui.Rect{
			X: r.X + float32(marker.Position.X)*cell + 1,
			Y: r.Y + float32(marker.Position.Y)*cell + 1,
			W: cell - 2,
			H: cell - 2,
		}
		p.Fill(box, colors[marker.Faction&3], 0)
		p.Border(box, style.RGB(255, 255, 255), 1, 0)
		if cell >= 16 {
			p.Text(
				p.ShapeText(
					fmt.Sprintf("%02X", marker.Index),
					style.FontSize(min(cell*0.6, 16)),
					0,
				),
				box.X+1,
				box.Y,
				style.RGB(255, 255, 255),
			)
		}
		if marker.Selected {
			p.Border(box, style.RGB(255, 255, 255), 3, 0)
			p.Border(box, accent, 1, 0)
		}
	}
	v.path(p, r, cell, accent, overlay.Path)
	v.drawStroke(p, r, cell, accent, overlay.Drawing)
	if v.selected {
		selected := ui.Rect{
			X: r.X + float32(v.selection.X)*cell,
			Y: r.Y + float32(v.selection.Y)*cell,
			W: cell,
			H: cell,
		}
		p.Border(selected, style.RGB(255, 255, 255), 3, 0)
		p.Border(selected, accent, 2, 0)
	}
}
