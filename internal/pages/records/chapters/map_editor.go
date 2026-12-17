package chapters

import (
	"fmt"
	"image"
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/maps"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/mapview"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

type mapPainter struct {
	image         maps.Preview
	tileset       maps.Preview
	bitmap        *ui.Bitmap
	brush         *ui.Bitmap
	view          mapview.View
	scroll        *ui.ScrollState
	tool          int
	tile          maps.Cell
	restoreFocus  bool
	historyActive bool
}

type mapRenderKey struct {
	definitions          *maps.TilesetDraft
	layoutGeneration     uint64
	definitionGeneration uint64
}

type mapState struct {
	mapPainter

	data           *maps.Draft
	preview        *maps.Plan
	revision       uint64
	address        int
	generation     uint64
	renderKey      mapRenderKey
	err            error
	resizing       bool
	details        bool
	editFocus      ui.Element
	reviewFocus    ui.Element
	historyFocus   ui.Element
	resizeWidth    string
	resizeHeight   string
	anchorChoice   string
	anchor         maps.Anchor
	impactList     binding.Cursor
	impactSelected int
}

func (v *Page) mapDraft(state *editor.State, row records.Row) *mapState {
	entry := v.mapDrafts[row.ID]
	if entry != nil {
		obsolete := entry.revision != state.Session.Document.State().Revision ||
			entry.address != row.Address
		if entry.data != nil {
			obsolete = !entry.data.Current(state.Session.Maps)
		}
		if obsolete && (entry.data == nil || !entry.data.Modified()) {
			delete(v.mapDrafts, row.ID)
			entry = nil
		}
	}
	if entry != nil {
		return entry
	}
	entry = &mapState{
		revision: state.Session.Document.State().Revision,
		address:  row.Address,
	}
	entry.data, entry.err = state.Session.Maps.NewDraft(row.ID)
	if entry.err == nil {
		entry.tileset, entry.err = entry.data.Tileset()
	}
	if entry.err == nil {
		entry.bitmap = ui.NewBitmap(entry.tileset.Image).Pixelated()
		entry.choose(entry.tileset, image.Point{})
		entry.refresh()
	}
	v.mapDrafts[row.ID] = entry
	return entry
}

func (entry *mapState) refresh() {
	entry.generation++
	entry.preview = nil
	entry.image, entry.err = entry.data.Preview()
	entry.resizeWidth, entry.resizeHeight = strconv.Itoa(
		entry.data.Width(),
	), strconv.Itoa(
		entry.data.Height(),
	)
	entry.impactSelected = -1
	entry.impactList = binding.Cursor{}
}

func (entry *mapPainter) choose(preview maps.Preview, point image.Point) {
	cell, valid := preview.Cell(point.X, point.Y)
	if !valid {
		return
	}
	entry.tile = cell
	bounds := image.Rect(point.X*16, point.Y*16, (point.X+1)*16, (point.Y+1)*16)
	entry.brush = ui.NewBitmap(preview.Image.SubImage(bounds)).Pixelated()
}

func (v *Page) mapEditor(
	state *editor.State,
	row records.Row,
	width float32,
) {
	entry := v.mapDraft(state, row)
	definitions := v.tilesetDraft(state, row)
	selectDefinition := func(index int) {
		current := v.tilesetDraft(state, row)
		if current.data == nil || index < 0 || index >= current.data.Count() {
			return
		}
		current.selectDefinition(index)
		entry.tile, entry.brush = current.tile, current.brush
	}
	if entry.data == nil {
		mapWorkspace(width, func() {
			if definitions.data != nil {
				v.tilesetMap(state, definitions)
			} else {
				ui.Text(components.ErrorText(entry.err)).
					Style(style.TextColor(style.Palette.Danger))
			}
		}, func() {
			v.tilesetControls(state, row, selectDefinition)
		})
		return
	}
	stale := !entry.data.Current(state.Session.Maps)
	disabled := state.Busy || stale
	if entry.restoreFocus {
		entry.editFocus.Focus()
		entry.restoreFocus = false
	}
	previewDefinitions := definitions
	if definitions.imported != nil {
		previewDefinitions = definitions.imported
	}
	if !stale && previewDefinitions.data.Current(state.Session.Maps) {
		entry.composeDefinitions(previewDefinitions)
	}
	ui.Column().Key("map-editor").
		Ref(&entry.historyFocus).
		Style(style.Gap(12)).
		Children(func() {
			if stale {
				components.StaleBanner(locales.DeployStale())
			}
			v.mapActions(state, row, entry, disabled)
			if entry.preview != nil {
				v.mapPreview(state, row, entry)
				return
			}
			if entry.resizing {
				entry.resizeControls(state, disabled)
			}
			mapWorkspace(width, func() {
				entry.drawing(state, disabled || entry.err != nil)
			}, func() {
				entry.palette(disabled)
				if definitions.data != nil &&
					int(entry.tile.Tile>>2) != definitions.selected {
					definitions.selectDefinition(int(entry.tile.Tile >> 2))
				}
				ui.Text(locales.MapTilesetEditor()).
					Style(style.FontWeight(style.Bold))
				v.tilesetControls(state, row, selectDefinition)
			})
		})
}

func (entry *mapState) composeDefinitions(definitions *tilesetState) {
	key := mapRenderKey{
		definitions.data,
		entry.generation,
		definitions.generation,
	}
	if entry.renderKey == key {
		return
	}
	entry.renderKey = key
	entry.image, entry.err = entry.data.PreviewWithTileset(definitions.data)
	entry.tileset, entry.bitmap = definitions.tileset, definitions.bitmap
	for position, cell := range entry.tileset.Cells {
		if cell.Tile == entry.tile.Tile {
			entry.choose(
				entry.tileset,
				image.Pt(
					position%entry.tileset.Width,
					position/entry.tileset.Width,
				),
			)
			break
		}
	}
}

func (entry *mapState) drawing(
	state *editor.State,
	disabled bool,
) {
	entry.view.Render(
		entry.image,
		entry.err,
		mapview.Overlay{
			Drawing: &mapview.Drawing{
				Tool:    mapview.Tool(entry.tool),
				Enabled: !disabled,
				Brush:   entry.brush,
				Pick: func(point image.Point) {
					entry.choose(entry.image, point)
					entry.tool = int(mapview.Brush)
				},
				Commit: func(points []image.Point) {
					if state.Busy || !entry.data.Current(state.Session.Maps) {
						return
					}
					var err error
					if mapview.Tool(entry.tool) == mapview.Rectangle {
						a, b := points[0], points[len(points)-1]
						err = entry.data.Fill(
							image.Rect(
								min(a.X, b.X),
								min(a.Y, b.Y),
								max(a.X, b.X)+1,
								max(a.Y, b.Y)+1,
							),
							entry.tile.Tile,
						)
					} else {
						err = entry.data.Stroke(points, entry.tile.Tile)
					}
					state.SetErr(err)
					if err == nil {
						entry.refresh()
					}
				},
			},
		},
	)
}

func (entry *mapPainter) palette(disabled bool) {
	ui.Text(locales.MapTileset()).Style(style.FontWeight(style.Bold))
	ui.ScrollView().
		Style(style.Overflow(style.ScrollBoth), style.Width(514), style.MaxWidth(style.Percent(
			100),
		), style.Height(194), style.NoShrink(true), style.BorderWidth(1), style.BorderColor(style.Palette.Border)).
		Key("map-tileset-scroll").
		TrackScroll(binding.Scroll(&entry.scroll)).
		Children(func() {
			canvas := ui.Image(entry.bitmap).
				Style(style.Width(float32(entry.tileset.Width*32)), style.Height(float32(entry.tileset.Height*32)), style.NoShrink(true)).
				Label(locales.MapTilesetCanvas())
			if !disabled {
				canvas.Style(style.Cursor(style.CursorCrosshair)).Focusable()
				binding.Pick(canvas, func(x, y float32) {
					entry.choose(entry.tileset, image.Pt(int(x/32), int(y/32)))
				})
			}
			accent := style.Palette.Accent
			canvas.DrawOver(func(p *ui.Painter, r ui.Rect) {
				for i, cell := range entry.tileset.Cells {
					if cell.Tile == entry.tile.Tile {
						box := ui.Rect{
							X: r.X + float32(i%entry.tileset.Width)*32,
							Y: r.Y + float32(i/entry.tileset.Width)*32,
							W: 32,
							H: 32,
						}
						p.Border(box, style.RGB(255, 255, 255), 3, 0)
						p.Border(box, accent, 2, 0)
						break
					}
				}
			})
		})
}

func (v *Page) mapActions(
	state *editor.State,
	row records.Row,
	entry *mapState,
	disabled bool,
) {
	undo := func() {
		if !state.Busy && entry.data.Current(state.Session.Maps) &&
			entry.data.Undo() {
			entry.refresh()
			entry.restoreFocus = true
		}
	}
	redo := func() {
		if !state.Busy && entry.data.Current(state.Session.Maps) &&
			entry.data.Redo() {
			entry.refresh()
			entry.restoreFocus = true
		}
	}
	// Disabling stale controls can clear focus; it must not select ROM history.

	history := &editor.History{}
	if !disabled && entry.data.CanUndo() {
		history.Undo = undo
	}
	if !disabled && entry.data.CanRedo() {
		history.Redo = redo
	}
	binding.DraftFocus(entry.historyFocus, &entry.historyActive, state, history)
	if entry.preview != nil {
		return
	}
	components.CanvasToolbar(
		func() {
			components.IconSegments(
				&entry.tool,
				components.IconOption{
					Icon:  icons.Lucide.Paintbrush(),
					Label: locales.MapBrush(),
				},
				components.IconOption{
					Icon:  icons.Lucide.Square(),
					Label: locales.MapRectangle(),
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
				Label(locales.MapTools()).
				Tooltip(locales.MapEditHelp()).
				Disabled(disabled)
			ui.Image(entry.brush).
				Style(style.Width(24), style.Height(24), style.NoShrink(true))
			ui.Textf("0x%04X · %s 0x%02X", entry.tile.Tile, locales.MapTerrain(), entry.tile.Terrain).
				Style(style.FontSize(components.FontCaption), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted))
		},
		func() {
			components.ActionButton(icons.Lucide.CornerUpLeft(), locales.MapUndo()).
				Disabled(disabled || !entry.data.CanUndo()).
				OnClick(binding.Action(undo))
			components.ActionButton(icons.Lucide.CornerUpRight(), locales.MapRedo()).
				Disabled(disabled || !entry.data.CanRedo()).
				OnClick(binding.Action(redo))
		},
		func() {
			binding.Checkbox(&entry.resizing, locales.MapResizeOptions()).
				Ref(&entry.editFocus).
				Disabled(disabled || entry.resizePending())
		},
		func() {
			if entry.data.Modified() {
				ui.Button(locales.MapPreviewEdit()).
					Disabled(disabled || entry.resizePending()).
					OnClick(binding.Action(func() {
						preview, err := state.Session.Maps.Plan(entry.data)
						entry.preview = preview
						state.SetErr(err)
						entry.details = false
						if state.Err == nil {
							entry.reviewFocus.Focus()
						}
					}))
				ui.Button(locales.MapReload()).
					Disabled(state.Busy).
					OnClick(binding.Action(func() {
						delete(v.mapDrafts, row.ID)
					}))
			}
		},
	)
}

func (v *Page) mapPreview(
	state *editor.State,
	row records.Row,
	entry *mapState,
) {
	preview := entry.preview
	ui.Column().Key("map-edit-preview").Style(style.Gap(16)).Children(func() {
		ui.Column().Key("summary").Style(style.Gap(6)).Children(func() {
			ui.Text(locales.MapPreviewEdit()).
				Style(style.FontSize(components.FontPanelTitle), style.FontWeight(style.Bold))
			ui.Row().Style(style.Wrap(true), style.Gap(12)).Children(func() {
				if preview.Resized() {
					before, after := preview.BeforeSize(), preview.AfterSize()
					ui.Textf("%d × %d → %d × %d", before.X, before.Y, after.X, after.Y).
						Style(style.FontFeatures("tnum"), style.FontWeight(style.Bold))
				}
				ui.Textf("%s: %d", locales.MapChangedCells(), preview.ChangedCells()).
					Style(style.FontFeatures("tnum"))
			})
		})
		mapUses(state, preview.Uses(), locales.MapCommitScope(), v.nav.Jump)
		if preview.Resized() {
			ui.Column().
				Key("coordinate-impact").
				Style(style.Gap(6)).
				Children(func() {
					v.mapImpacts(state, entry)
				})
		}
		ui.Column().Key("details").Style(style.Gap(6)).Children(func() {
			binding.Checkbox(&entry.details, locales.MapReviewDetails())
			if entry.details {
				ui.Textf("0x%08X → 0x%08X · %d B", preview.Source(), preview.Destination(), preview.Length()).
					Style(style.FontFeatures("tnum")).
					Selectable()
				ui.Text(locales.MapCommitScope())
				if preview.Resized() {
					ui.Text(locales.MapImpactScope())
				}
			}
		})
		ui.Column().Key("apply").Style(style.Gap(6)).Children(func() {
			ui.Row().Style(style.Wrap(true), style.Gap(8)).Children(func() {
				ui.PrimaryButton(locales.MapApply()).
					Disabled(state.Busy || !entry.data.Current(state.Session.Maps) || entry.resizePending()).
					OnClick(binding.Action(func() {
						if state.SetErr(state.ApplyDraft(func() error {
							return state.Session.Maps.Apply(
								preview,
							)
						})); state.Err == nil {
							delete(v.mapDrafts, row.ID)
						}
					}))
				ui.Button(locales.MapBackToEdit()).Disabled(state.Busy).
					Ref(&entry.reviewFocus).
					OnClick(binding.Action(func() {
						entry.preview = nil
						entry.editFocus.Focus()
					}))
			})
			ui.Text(locales.MapEditScope()).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
		})
	})
}

func mapUses(
	state *editor.State,
	uses []maps.Use,
	scope string,
	jump func(records.Kind, int),
) {
	for _, updated := range []bool{true, false} {
		label := locales.MapUsesChanged()
		if !updated {
			label = locales.MapUsesRetained()
		}
		count := 0
		for _, use := range uses {
			if use.Updated == updated {
				count++
			}
		}
		if count == 0 {
			continue
		}
		ui.Column().Key(updated).Style(style.Gap(6)).Children(func() {
			ui.Text(label).Style(style.FontWeight(style.Bold)).Tooltip(scope)
			ui.Row().Style(style.Wrap(true), style.Gap(8)).Children(func() {
				for _, use := range uses {
					if use.Updated != updated {
						continue
					}
					ui.Button(fmt.Sprintf("%02X %s", use.Chapter, nameOf(state.Session, records.Chapters, use.Chapter))).
						Disabled(state.Busy || jump == nil).
						OnClick(binding.Action(func() {
							jump(records.Chapters, use.Chapter)
						}))
				}
			})
		})
	}
}
