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
	"github.com/woxQAQ/febuildergba-mygo/internal/components/mapview"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/input"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

type tileDefinitionInputs struct {
	terrain numberDraft
	parts   [4][2]numberDraft
}

type tilesetState struct {
	mapPainter

	data         *maps.TilesetDraft
	imported     *tilesetState
	unchanged    bool
	filesFocus   ui.Element
	preview      *maps.TilesetPlan
	inputs       map[int]*tileDefinitionInputs
	selected     int
	choice       string
	choices      []string
	revision     uint64
	address      int
	generation   uint64
	err          error
	mapErr       error
	tilesetErr   error
	editFocus    ui.Element
	reviewFocus  ui.Element
	historyFocus ui.Element
	changes      binding.Cursor
}

func (v *Page) SetTilesetActions(
	importConfig func(*maps.TilesetConfig, func(*maps.TilesetDraft, error)),
	exportConfig func(*maps.TilesetConfig),
) {
	v.importTileset, v.exportTileset = importConfig, exportConfig
}

func (s *tileDefinitionInputs) invalid() bool {
	if s.terrain.invalid {
		return true
	}
	for _, part := range s.parts {
		if part[0].invalid || part[1].invalid {
			return true
		}
	}
	return false
}

func (s *tilesetState) invalid() bool {
	for _, definition := range s.inputs {
		if definition.invalid() {
			return true
		}
	}
	return false
}

func (v *Page) tilesetDraft(
	state *editor.State,
	row records.Row,
) *tilesetState {
	entry := v.tilesetDrafts[row.ID]
	if entry != nil {
		stale := entry.revision != state.Session.Document.State().Revision ||
			entry.address != row.Address
		if entry.data != nil {
			stale = !entry.data.Current(state.Session.Maps)
		}
		if stale && entry.imported == nil &&
			(entry.data == nil || (!entry.data.Modified() && !entry.invalid())) {
			entry = nil
		}
	}
	if entry == nil {
		entry = &tilesetState{
			inputs:   make(map[int]*tileDefinitionInputs),
			revision: state.Session.Document.State().Revision,
			address:  row.Address,
		}
		entry.data, entry.err = state.Session.Maps.NewTilesetDraft(row.ID)
		if entry.err == nil {
			for index := range entry.data.Count() {
				entry.choices = append(
					entry.choices,
					fmt.Sprintf("0x%03X", index),
				)
			}
			entry.refresh()
		}
		v.tilesetDrafts[row.ID] = entry
	}
	return entry
}

func (s *tilesetState) refresh() {
	s.generation++
	s.preview = nil
	s.tileset, s.tilesetErr = s.data.Tileset()
	s.image, s.mapErr = s.data.Preview()
	s.bitmap = nil
	if s.tilesetErr == nil {
		s.bitmap = ui.NewBitmap(s.tileset.Image).Pixelated()
	}
	s.selectDefinition(s.selected)
}

func (s *tilesetState) selectDefinition(index int) {
	if index < 0 || index >= 1024 || index >= s.data.Count() {
		return
	}
	s.selected, s.choice = index, fmt.Sprintf("0x%03X", index)
	definition, _ := s.data.Definition(index)
	s.tile = maps.Cell{
		Tile:    uint16(index * 4),
		Terrain: byte(definition.Terrain & 0xFF),
	}
	s.brush = nil
	for i, cell := range s.tileset.Cells {
		if cell.Tile == s.tile.Tile {
			s.choose(s.tileset, image.Pt(i%s.tileset.Width, i/s.tileset.Width))
			break
		}
	}
}

func (v *Page) tilesetControls(
	state *editor.State,
	row records.Row,
	selectDefinition func(int),
) {
	entry := v.tilesetDraft(state, row)
	reload := func() {
		selected := entry.selected
		delete(v.tilesetDrafts, row.ID)
		next := v.tilesetDraft(state, row)
		if next.data != nil {
			next.selectDefinition(min(selected, next.data.Count()-1))
		}
		if entry.imported != nil {
			next.filesFocus.Focus()
		} else {
			next.editFocus.Focus()
		}
	}
	ui.Column().
		Key(entry).
		Ref(&entry.historyFocus).
		Style(style.Gap(12)).
		Children(func() {
			if entry.data == nil {
				ui.Text(components.ErrorText(entry.err)).
					Style(style.TextColor(style.Palette.Danger))
				ui.Button(locales.MapTilesetReload()).
					Disabled(state.Busy).
					OnClick(binding.Action(reload))
				return
			}
			stale := !entry.data.Current(state.Session.Maps)
			disabled := state.Busy || stale
			// Configuration fields use native text history. The map/grid has no
			// local undo, so it must not undo an unrelated ROM edit while focused.

			history := &editor.History{}
			binding.DraftFocus(
				entry.historyFocus,
				&entry.historyActive,
				state,
				history,
			)
			if stale {
				entry.preview = nil
				ui.Text(locales.DeployStale()).
					Style(style.TextColor(style.Palette.Danger))
			}
			if entry.imported != nil {
				v.tilesetImportReview(state, entry, reload)
				return
			}
			v.tilesetFiles(state, row, entry, disabled)
			if entry.invalid() {
				ui.Text(locales.SupportInvalidInput()).
					Style(style.TextColor(style.Palette.Danger))
				ui.Row().
					Key("invalid-definitions").
					Style(style.Wrap(true), style.Gap(6)).
					Children(func() {
						for index := range entry.data.Count() {
							if fields := entry.inputs[index]; fields != nil &&
								fields.invalid() {
								ui.Button(fmt.Sprintf("0x%03X", index)).
									Key(index).
									Disabled(state.Busy).
									OnClick(binding.Action(func() {
										selectDefinition(index)
										entry.editFocus.Focus()
									}))
							}
						}
					})
			}
			if entry.err != nil {
				ui.Text(components.ErrorText(entry.err)).
					Style(style.TextColor(style.Palette.Danger))
			}
			if entry.preview != nil {
				v.tilesetReview(
					state,
					entry,
					locales.MapBackToEdit(),
					reload,
					func() {
						entry.preview = nil
						entry.editFocus.Focus()
					},
				)
				return
			}
			ui.Row().Key("actions").
				Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).
				Children(func() {
					ui.Button(locales.MapTilesetPreview()).Key("preview").
						Disabled(disabled || entry.invalid() || !entry.data.Modified()).
						OnClick(binding.Action(func() {
							entry.preview, entry.err = state.Session.Maps.PlanTileset(
								entry.data,
							)
							state.Report("editor.operation", entry.err)
							if entry.err == nil {
								entry.reviewFocus.Focus()
							}
						}))
					ui.Button(locales.MapTilesetReload()).Key("reload").
						Disabled(state.Busy).
						OnClick(binding.Action(reload))
				})
			entry.definitionControls(state, disabled, selectDefinition)
			if entry.data.Modified() {
				ui.Text(locales.MapTilesetDrafts()).
					Style(style.FontSize(components.FontCaption))
			}
		})
}

func (entry *tilesetState) definitionControls(
	state *editor.State,
	disabled bool,
	selectDefinition func(int),
) {
	ui.Row().Key("selection").
		Style(style.Wrap(true), style.Gap(12), style.Align(style.Center)).
		Children(func() {
			ui.Text(locales.MapDefinitionId()).
				Tooltip(locales.MapTilesetHelp())
			binding.Choice(&entry.choice, entry.choices).Key("definition").
				Ref(&entry.editFocus).
				Label(locales.MapDefinitionId()).Style(style.Width(140)).
				Disabled(state.Busy).
				OnChange(func() {
					if index, err := strconv.ParseInt(
						entry.choice,
						0,
						32,
					); err == nil {
						selectDefinition(int(index))
					}
				})
			if entry.brush != nil {
				ui.Image(entry.brush).Key("selected-image").
					Style(style.Width(64), style.Height(64), style.NoShrink(true))
			}
		})
	ui.Column().Key(entry.selected).Style(style.Gap(8)).Children(func() {
		entry.definitionFields(state, disabled)
	})
}

func (v *Page) tilesetMap(
	state *editor.State,
	entry *tilesetState,
) {
	entry.view.Render(
		entry.image,
		entry.mapErr,
		mapview.Overlay{
			Choose: func(point image.Point) {
				if !state.Busy {
					if cell, ok := entry.image.Cell(point.X, point.Y); ok {
						entry.selectDefinition(int(cell.Tile >> 2))
					}
				}
			},
		},
	)
}

func (v *Page) tilesetFiles(
	state *editor.State,
	row records.Row,
	entry *tilesetState,
	disabled bool,
) {
	ui.Row().
		Key("files").
		Style(style.Wrap(true), style.Gap(8)).
		Children(func() {
			ui.Button(locales.MapTilesetExport()).Key("export").
				Disabled(disabled || entry.invalid() || v.exportTileset == nil).
				OnClick(binding.Action(func() {
					v.exportTileset(entry.data.Config())
				}))
			ui.Button(locales.MapTilesetImport()).Key("import").
				Ref(&entry.filesFocus).
				Disabled(disabled || v.importTileset == nil).
				OnClick(binding.Action(func() {
					source, session, epoch := entry.data.Config(), state.Session, v.resourceEpoch
					v.importTileset(
						source,
						func(draft *maps.TilesetDraft, err error) {
							if state.Session != session ||
								v.tilesetDrafts[row.ID] != entry ||
								v.chapter != row.ID ||
								v.mode() != mapMode ||
								v.resourceEpoch != epoch ||
								!source.Current(session.Maps) {
								return
							}
							entry.err = err
							if err != nil || draft == nil {
								entry.filesFocus.Focus()
								return
							}
							entry.unchanged = !draft.Modified()
							if entry.unchanged {
								entry.filesFocus.Focus()
								return
							}
							next := &tilesetState{
								data:     draft,
								selected: entry.selected,
							}
							next.refresh()
							next.preview, next.err = session.Maps.PlanTileset(
								draft,
							)
							state.Report("editor.operation", next.err)
							entry.imported = next
							next.reviewFocus.Focus()
						},
					)
				}))
		})
	ui.Text(locales.MapTilesetFileFormat(entry.data.ConfigSize())).
		Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
	if entry.unchanged {
		ui.Text(locales.MapTilesetUnchanged()).
			Style(style.FontSize(components.FontCaption))
	}
}

func (v *Page) tilesetImportReview(
	state *editor.State,
	entry *tilesetState,
	reload func(),
) {
	next := entry.imported
	ui.Column().Key(next).Style(style.Gap(12)).Children(func() {
		ui.Text(locales.MapTilesetImportDraft()).
			Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
		if next.err != nil {
			ui.Text(components.ErrorText(next.err)).
				Style(style.TextColor(style.Palette.Danger))
		}
		v.tilesetReview(state, next, locales.Cancel(), reload, func() {
			entry.imported, entry.err = nil, nil
			entry.filesFocus.Focus()
		})
	})
}

func (s *tilesetState) definitionFields(
	state *editor.State,
	disabled bool,
) {
	index := s.selected
	definition, _ := s.data.Definition(index)
	fields := s.inputs[index]
	if fields == nil {
		fields = &tileDefinitionInputs{
			terrain: numberDraft{
				text: strconv.Itoa(definition.Terrain),
			},
		}
		for i, part := range definition.Parts {
			fields.parts[i] = [2]numberDraft{
				{
					text: strconv.Itoa(part.Tile),
				},
				{
					text: strconv.Itoa(part.Palette),
				},
			}
		}
		s.inputs[index] = fields
	}
	ui.Row().
		Key("terrain").
		Style(style.Gap(8), style.Align(style.Center)).
		Children(func() {
			ui.Text(locales.MapTerrainId())
			s.definitionNumber(
				state,
				&fields.terrain,
				locales.MapTerrainId(),
				0,
				255,
				func(value int) error {
					return s.data.SetTerrain(index, value)
				},
			)
		})
	ui.Box().
		Key("parts").
		Style(style.Columns(style.Repeat(2, style.Fr(1))), style.Gap(12)).
		Children(func() {
			for i, part := range definition.Parts {
				ui.Column().Key(i).
					Style(style.Width(250), style.MaxWidth(style.Percent(
						100)), style.Gap(4)).
					Children(func() {
						name := tilePartName(i)
						ui.Text(name).Style(style.FontWeight(style.Bold))
						ui.Row().Key("tile").
							Style(style.Gap(8), style.Align(style.Center)).
							Children(func() {
								ui.Text(locales.MapPartTile()).
									Style(style.Grow(1))
								s.definitionNumber(
									state,
									&fields.parts[i][0],
									name+" / "+locales.MapPartTile(),
									0,
									min(1023, max(0, s.data.GraphicsCount()-1)),
									func(value int) error {
										current, _ := s.data.Definition(index)
										current.Parts[i].Tile = value
										return s.data.SetPart(
											index,
											i,
											current.Parts[i],
										)
									},
								)
							})
						ui.Row().Key("palette").
							Style(style.Gap(8), style.Align(style.Center)).
							Children(func() {
								ui.Text(locales.MapPartPalette()).
									Style(style.Grow(1))
								s.definitionNumber(
									state,
									&fields.parts[i][1],
									name+" / "+locales.MapPartPalette(),
									0,
									s.data.PaletteCount()-1,
									func(value int) error {
										current, _ := s.data.Definition(index)
										current.Parts[i].Palette = value
										return s.data.SetPart(
											index,
											i,
											current.Parts[i],
										)
									},
								)
							})
						ui.Row().
							Key("flips").
							Style(style.Wrap(true), style.Gap(8)).
							Children(func() {
								binding.Checkbox(&part.FlipX, locales.MapPartFlipX()).
									Key("x").
									Label(name + " / " + locales.MapPartFlipX()).
									Disabled(disabled).
									OnChange(func() {
										s.preview = nil
										s.err = s.data.SetPart(index, i, part)
										if s.err == nil {
											s.refresh()
										}
									})
								binding.Checkbox(&part.FlipY, locales.MapPartFlipY()).
									Key("y").
									Label(name + " / " + locales.MapPartFlipY()).
									Disabled(disabled).
									OnChange(func() {
										s.preview = nil
										s.err = s.data.SetPart(index, i, part)
										if s.err == nil {
											s.refresh()
										}
									})
							})
					})
			}
		})
}

func (s *tilesetState) definitionNumber(
	state *editor.State,
	field *numberDraft,
	label string,
	minimum, maximum int,
	set func(int) error,
) {
	control := components.TextDraft(
		state,
		binding.Text(&field.text, ui.TextInput).Key("value").
			Style(style.Width(64), style.TextAlign(style.End), style.FontFeatures("tnum")).
			Label(label).
			Disabled(state.Busy || !s.data.Current(state.Session.Maps)).
			OnChange(func() {
				s.preview, s.err = nil, nil
				parsed, err := input.ParseInteger(field.text)
				field.invalid = err != nil || parsed < int64(minimum) ||
					parsed > int64(maximum)
				if !field.invalid {
					field.invalid = set(int(parsed)) != nil
				}
				if !field.invalid {
					s.refresh()
				}
			}),
	)
	if field.invalid {
		control.Error(fmt.Sprintf("%d…%d", minimum, maximum))
	}
}

func tilePartName(part int) string {
	return [...]string{
		locales.MapPartTopLeft(),
		locales.MapPartTopRight(),
		locales.MapPartBottomLeft(),
		locales.MapPartBottomRight(),
	}[part]
}

func tileFlipValue(value bool) string {
	if value {
		return "1"
	}
	return "0"
}

func (v *Page) tilesetReview(
	state *editor.State,
	entry *tilesetState,
	backLabel string,
	reload, back func(),
) {
	plan := entry.preview
	ui.Column().Key("review").Style(style.Gap(12)).Children(func() {
		ui.Text(locales.MapTilesetPreview()).
			Style(style.FontSize(components.FontPanelTitle), style.FontWeight(style.Bold))
		type changeRow struct {
			index  int
			field  string
			before string
			after  string
		}
		var rows []changeRow
		if plan != nil {
			for _, change := range plan.Changes() {
				if change.Before.Terrain != change.After.Terrain {
					rows = append(
						rows,
						changeRow{
							change.Index,
							locales.MapTerrainId(),
							strconv.Itoa(change.Before.Terrain),
							strconv.Itoa(change.After.Terrain),
						},
					)
				}
				for part, after := range change.After.Parts {
					before := change.Before.Parts[part]
					for _, field := range []struct {
						label  string
						before string
						after  string
					}{
						{locales.MapPartTile(), strconv.Itoa(before.Tile), strconv.Itoa(after.Tile)},
						{locales.MapPartPalette(), strconv.Itoa(before.Palette), strconv.Itoa(after.Palette)},
						{locales.MapPartFlipX(), tileFlipValue(before.FlipX), tileFlipValue(after.FlipX)},
						{locales.MapPartFlipY(), tileFlipValue(before.FlipY), tileFlipValue(after.FlipY)},
					} {
						if field.before != field.after {
							rows = append(
								rows,
								changeRow{
									change.Index,
									tilePartName(part) + " / " + field.label,
									field.before,
									field.after,
								},
							)
						}
					}
				}
			}
			binding.Table(&entry.changes, []ui.TableColumn{
				{
					ID:    "id",
					Title: locales.MapDefinitionId(),
					Width: 100,
				},
				{
					ID:       "part",
					Title:    locales.MapTilesetPart(),
					MinWidth: 230,
				},
				{
					ID:    "before",
					Title: locales.Before(),
					Width: 100,
				},
				{
					ID:    "after",
					Title: locales.After(),
					Width: 100,
				},
			}, len(rows), func(index, column int) {
				row := rows[index]
				values := [4]string{
					fmt.Sprintf("0x%03X", row.index),
					row.field,
					row.before,
					row.after,
				}
				ui.Text(values[column]).
					Style(style.SingleLine(true)).
					Tooltip(values[column])
			}).Key("changes").
				Style(style.Height(float32(min(270, max(72, (len(rows)+1)*32)))), style.MaxWidth(style.Percent(100)))
			mapUses(
				state,
				plan.Uses(),
				locales.MapTilesetScope(),
				v.nav.Jump,
			)
			ui.Text(locales.MapTilesetScope()).
				Style(style.FontSize(components.FontCaption))
			ui.Textf("0x%08X → 0x%08X · %d B", plan.Source(), plan.Destination(), plan.Length()).
				Style(style.FontFeatures("tnum"), style.FontSize(components.FontCaption)).
				Selectable()
		}
		ui.Row().
			Key("actions").
			Style(style.Wrap(true), style.Gap(8)).
			Children(func() {
				ui.PrimaryButton(locales.MapTilesetApply()).Key("apply").
					Disabled(state.Busy || entry.invalid() || !plan.Current(state.Session.Maps)).
					OnClick(binding.Action(func() {
						entry.err = state.ApplyDraft(
							func() error {
								return state.Session.Maps.ApplyTileset(plan)
							},
						)
						if entry.err == nil {
							reload()
						}
					}))
				ui.Button(backLabel).Key("back").
					Ref(&entry.reviewFocus).
					Disabled(state.Busy).
					OnClick(binding.Action(back))
			})
	})
}
