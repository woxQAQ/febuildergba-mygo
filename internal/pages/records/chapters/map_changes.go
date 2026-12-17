package chapters

import (
	"fmt"
	"image"
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/maps"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/mapview"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/input"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

type mapChangesState struct {
	mapPainter

	data              *maps.ChangesDraft
	preview           *maps.ChangesPlan
	selected          int
	lastSelected      int
	list              binding.Cursor
	referenceList     binding.Cursor
	referenceSelected int
	fields            [5]string
	showBase          bool
	showReferences    bool
	details           bool
	references        maps.ChangeReferences
	editFocus         ui.Element
	reviewFocus       ui.Element
	historyFocus      ui.Element
	err               error
	imageErr          error
	revision          uint64
}

func (v *Page) changeDraft(
	state *editor.State,
	chapter int,
) *mapChangesState {
	entry := v.changeDrafts[chapter]
	if entry != nil {
		stale := entry.revision != state.Session.Document.State().Revision
		if entry.data != nil {
			stale = !entry.data.Current(state.Session.Maps)
		}
		if stale &&
			(entry.data == nil || (!entry.data.Modified() && !entry.pending())) {
			delete(v.changeDrafts, chapter)
			entry = nil
		}
	}
	if entry != nil {
		return entry
	}
	entry = &mapChangesState{
		selected:          0,
		lastSelected:      -1,
		referenceSelected: -1,
		revision:          state.Session.Document.State().Revision,
	}
	entry.data, entry.err = state.Session.Maps.NewChangesDraft(chapter)
	if entry.err == nil {
		entry.tileset, entry.err = entry.data.Tileset()
	}
	if entry.err == nil {
		entry.bitmap = ui.NewBitmap(entry.tileset.Image).Pixelated()
		entry.choose(entry.tileset, image.Point{})
		entry.refresh()
	}
	v.changeDrafts[chapter] = entry
	return entry
}

func (entry *mapChangesState) refresh() {
	entry.preview = nil
	entry.showReferences = false
	entry.references = maps.ChangeReferences{}
	entry.referenceSelected = -1
	entry.referenceList = binding.Cursor{}
	rows := entry.data.Entries()
	entry.selected = max(0, min(entry.selected, len(rows)-1))
	entry.lastSelected = entry.selected
	if len(rows) > 0 {
		row := rows[entry.selected]
		entry.fields = [5]string{
			fmt.Sprintf("0x%02X", row.ID),
			strconv.Itoa(row.Bounds.Min.X),
			strconv.Itoa(row.Bounds.Min.Y),
			strconv.Itoa(row.Bounds.Dx()),
			strconv.Itoa(row.Bounds.Dy()),
		}
	}
	entry.image, entry.imageErr = entry.data.Preview(
		entry.selected,
		!entry.showBase,
	)
}

func (entry *mapChangesState) values() (int, image.Rectangle, bool) {
	var values [5]int64
	for index, text := range entry.fields {
		value, err := input.ParseInteger(text)
		if err != nil {
			return 0, image.Rectangle{}, false
		}
		values[index] = value
	}
	id, x, y, w, h := values[0], values[1], values[2], values[3], values[4]
	size := entry.data.Size()
	if id < 0 || id > 127 || x < 0 || x >= int64(size.X) || y < 0 ||
		y >= int64(size.Y) ||
		w < 1 ||
		w > int64(size.X)-x ||
		h < 1 ||
		h > int64(size.Y)-y {
		return 0, image.Rectangle{}, false
	}
	return int(id), image.Rect(int(x), int(y), int(x+w), int(y+h)), true
}

func (entry *mapChangesState) pending() bool {
	rows := entry.data.Entries()
	if entry.selected < 0 || entry.selected >= len(rows) {
		return false
	}
	row := rows[entry.selected]
	original := [5]int{
		row.ID,
		row.Bounds.Min.X,
		row.Bounds.Min.Y,
		row.Bounds.Dx(),
		row.Bounds.Dy(),
	}
	for index, text := range entry.fields {
		value, err := input.ParseInteger(text)
		if err != nil || value != int64(original[index]) {
			return true
		}
	}
	return false
}

func (v *Page) OpenMapChange(state *editor.State, chapter, id int) {
	table := state.Session.Records.Table(records.Chapters)
	if table == nil || table.Err != nil {
		state.SetErr(edit.ErrLayout)
		return
	}
	for _, row := range table.Rows {
		if row.ID == chapter {
			v.load(state, row)
			v.selectMode(mapChangesMode)
			entry := v.changeDraft(state, chapter)
			if entry.err != nil {
				state.SetErr(entry.err)
				return
			}
			for index, change := range entry.data.Entries() {
				if change.ID == id {
					if entry.pending() {
						state.SetErr(edit.ErrValue)
						return
					}
					entry.selected = index
					entry.refresh()
					return
				}
			}
			state.SetErr(edit.ErrField)
			return
		}
	}
	state.SetErr(edit.ErrField)
}

func (v *Page) mapChangesEditor(
	state *editor.State,
	row records.Row,
	width float32,
) {
	entry := v.changeDraft(state, row.ID)
	if entry.err != nil {
		ui.Text(components.ErrorText(entry.err)).
			Style(style.TextColor(style.Palette.Danger)).
			Tooltip(entry.err.Error())
		return
	}
	stale := !entry.data.Current(state.Session.Maps)
	disabled := state.Busy || stale
	if entry.restoreFocus {
		entry.editFocus.Focus()
		entry.restoreFocus = false
	}
	ui.Column().Key("map-changes-editor").
		Ref(&entry.historyFocus).
		Style(style.Gap(12)).
		Children(func() {
			if stale {
				ui.Text(locales.DeployStale()).
					Style(style.TextColor(style.Palette.Danger))
			}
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

			history := &editor.History{}
			if !disabled && entry.data.CanUndo() {
				history.Undo = undo
			}
			if !disabled && entry.data.CanRedo() {
				history.Redo = redo
			}
			binding.DraftFocus(
				entry.historyFocus,
				&entry.historyActive,
				state,
				history,
			)
			if entry.preview != nil {
				v.changeReview(state, row, entry)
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
						Tooltip(locales.MapChangePaintHelp()).
						Disabled(disabled || entry.pending())
					ui.Image(entry.brush).
						Style(style.Width(24), style.Height(24), style.NoShrink(true))
					ui.Textf("0x%04X", entry.tile.Tile).
						Style(style.FontSize(components.FontCaption), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted))
					ui.Button(locales.MapChangeKeepCell()).
						Disabled(disabled).
						OnClick(binding.Action(func() {
							entry.tile = maps.Cell{}
							entry.brush = nil
						}))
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
					binding.Checkbox(&entry.showBase, locales.MapChangeShowBase()).
						Ref(&entry.editFocus).
						Disabled(disabled || entry.pending()).
						OnChange(entry.refresh)
				},
				func() {
					if entry.data.Modified() {
						ui.Button(locales.MapChangesReview()).
							Disabled(disabled || entry.pending()).
							OnClick(binding.Action(func() {
								preview, err := state.Session.Maps.PlanChanges(
									entry.data,
								)
								entry.preview = preview
								state.SetErr(err)
								entry.details = false
								if state.Err == nil {
									entry.reviewFocus.Focus()
								}
							}))
						ui.Button(locales.MapChangesReload()).
							Disabled(state.Busy).
							OnClick(binding.Action(func() {
								delete(v.changeDrafts, row.ID)
							}))
					}
				},
			)
			if entry.tile.Tile == 0 {
				ui.Text(locales.MapChangeZero()).
					Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
			}
			mapWorkspace(width, func() {
				entry.drawing(state, disabled || entry.pending())
			}, func() {
				v.changeRows(state, entry, disabled)
				if len(entry.data.Entries()) > 0 {
					entry.properties(state, disabled)
				}
				entry.palette(disabled || entry.pending())
			})
			binding.Checkbox(&entry.showReferences, locales.MapChangesReferences()).
				Disabled(disabled || entry.pending()).
				OnChange(func() {
					if entry.showReferences {
						references, err := state.Session.Maps.References(
							entry.data,
						)
						entry.references = references
						state.SetErr(err)
					}
				})
			if entry.showReferences {
				v.changeReferences(state, entry, entry.references)
			}
		})
}

func (v *Page) changeRows(
	state *editor.State,
	entry *mapChangesState,
	disabled bool,
) {
	c := ui.Current()
	rows := entry.data.Entries()
	if len(rows) == 0 {
		ui.Text(locales.MapChangesEmpty()).
			Style(style.TextColor(style.Palette.TextMuted))
	} else {
		entry.list.Selected = &entry.selected
		entry.list.Key = func(index int) any {
			return index
		}
		columns := []ui.TableColumn{
			{
				ID:    "id",
				Title: locales.MapChangeId(),
				Width: 48,
				Fixed: true,
			},
			{
				ID:    "bounds",
				Title: locales.MapImpactBounds(),
			},
		}
		binding.Table(&entry.list, columns, len(rows), func(index, column int) {
			change := rows[index]
			text := ""
			switch column {
			case 0:
				text = fmt.Sprintf("%02X", change.ID)
			case 1:
				text = fmt.Sprintf(
					"%d,%d · %d × %d",
					change.Bounds.Min.X,
					change.Bounds.Min.Y,
					change.Bounds.Dx(),
					change.Bounds.Dy(),
				)
			}
			ui.Text(text).
				Style(style.SingleLine(true), style.FontFeatures("tnum"))
		}).Key("changes").
			Style(style.Height(min(144, float32(len(rows)+1)*max(28, ui.Untrack(c.Theme).Space(8))))).
			Label(locales.MapChangeList()).
			Disabled(disabled || entry.pending())
		if entry.selected != entry.lastSelected {
			entry.refresh()
		}
	}
	ui.Row().Style(style.Wrap(true), style.Gap(8)).Children(func() {
		components.ActionButton(icons.Lucide.Plus(), locales.MapChangeAdd()).
			Disabled(disabled || entry.pending()).
			OnClick(binding.Action(func() {
				id, err := entry.data.FreeID()
				if err == nil {
					err = entry.data.Add(id, image.Rect(0, 0, 1, 1))
				}
				state.SetErr(err)
				if err == nil {
					entry.selected = len(entry.data.Entries()) - 1
					entry.refresh()
				}
			}))
		components.ActionButton(icons.Lucide.Copy(), locales.MapChangeCopy()).
			Disabled(disabled || entry.pending() || len(rows) == 0).
			OnClick(binding.Action(func() {
				id, err := entry.data.FreeID()
				if err == nil {
					err = entry.data.Copy(entry.selected, id)
				}
				state.SetErr(err)
				if err == nil {
					entry.selected = len(entry.data.Entries()) - 1
					entry.refresh()
				}
			}))
		components.ActionButton(icons.Lucide.Trash(), locales.MapChangeDelete()).
			Disabled(disabled || entry.pending() || len(rows) == 0).
			OnClick(binding.Action(func() {
				state.SetErr(entry.data.Delete(entry.selected))
				if state.Err == nil {
					entry.refresh()
				}
			}))
	})
}

func (entry *mapChangesState) properties(
	state *editor.State,
	disabled bool,
) {
	labels := []string{
		locales.MapChangeId(),
		locales.MapChangeX(),
		locales.MapChangeY(),
		locales.MapChangeWidth(),
		locales.MapChangeHeight(),
	}
	ui.Row().
		Style(style.Wrap(true), style.Gap(10), style.Align(style.Center)).
		Children(func() {
			for index, label := range labels {
				ui.Row().
					Key(index).
					Style(style.Gap(6), style.Align(style.Center)).
					Children(func() {
						ui.Text(label).Tooltip(locales.MapChangeGeometryHelp())
						components.TextDraft(
							state,
							binding.Text(&entry.fields[index], ui.TextInput).
								Style(style.Width(64)).
								Label(locales.MapChangesEditor()+" / "+label).
								Disabled(disabled).
								OnChange(func() {
									entry.preview = nil
									entry.showReferences = false
								}),
						)
					})
			}
			id, bounds, valid := entry.values()
			ui.Button(locales.MapChangeUpdate()).
				Disabled(disabled || !valid || !entry.pending()).
				OnClick(binding.Action(func() {
					state.SetErr(entry.data.Set(entry.selected, id, bounds))
					if state.Err == nil {
						entry.refresh()
						entry.editFocus.Focus()
					}
				}))
			if entry.pending() {
				ui.Button(locales.MapChangeReset()).
					Disabled(disabled).
					OnClick(binding.Action(entry.refresh))
			}
		})
	if entry.pending() {
		components.NoticeBanner(
			style.Palette.Warning,
			locales.MapChangesPendingNotice(),
		)
	}
}

func (entry *mapChangesState) drawing(
	state *editor.State,
	disabled bool,
) {
	if entry.imageErr != nil {
		ui.Text(components.ErrorText(entry.imageErr)).
			Style(style.TextColor(style.Palette.Danger))
		return
	}
	rows := entry.data.Entries()
	overlay := mapview.Overlay{
		Title: locales.MapChangePreview(),
		Help:  locales.MapChangePaintHelp(),
	}
	if len(rows) > 0 {
		overlay.Regions = []mapview.Region{
			{
				Bounds:   rows[entry.selected].Bounds,
				Index:    rows[entry.selected].ID,
				Selected: true,
			},
		}
	}
	overlay.Drawing = &mapview.Drawing{
		Tool: mapview.Tool(
			entry.tool,
		),
		Enabled: !disabled && !entry.showBase && len(rows) > 0,
		Brush:   entry.brush,
		Pick: func(point image.Point) {
			if tile, ok := entry.data.Cell(
				entry.selected,
				point.X,
				point.Y,
			); ok &&
				tile == 0 {
				entry.tile = maps.Cell{}
				entry.brush = nil
			} else {
				entry.choose(entry.image, point)
			}
			entry.tool = int(mapview.Brush)
		},
		Commit: func(points []image.Point) {
			if state.Busy || !entry.data.Current(state.Session.Maps) {
				return
			}
			if mapview.Tool(entry.tool) == mapview.Rectangle {
				a, b := points[0], points[len(points)-1]
				state.SetErr(entry.data.Fill(
					entry.selected,
					image.Rect(
						min(a.X, b.X),
						min(a.Y, b.Y),
						max(a.X, b.X)+1,
						max(a.Y, b.Y)+1,
					),
					entry.tile.Tile,
				))
			} else {
				state.SetErr(entry.data.Stroke(
					entry.selected,
					points,
					entry.tile.Tile,
				))
			}
			if state.Err == nil {
				entry.refresh()
			}
		},
	}
	entry.view.Render(entry.image, nil, overlay)
}
