package chapters

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/maps"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/mapview"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

type graphicsRenderKey struct {
	source *maps.Graphics
	draft  *maps.GraphicsDraft
	bank   int
	tone   int
}

type graphicsEntry struct {
	mapPainter

	source       *maps.Graphics
	draft        *maps.GraphicsDraft
	plan         *maps.GraphicsPlan
	err          error
	revision     uint64
	address      int
	bank         string
	importBank   string
	withPalette  bool
	tone         int
	preview      bool
	unchanged    bool
	filesFocus   ui.Element
	key          graphicsRenderKey
	loaded       bool
	sheet        *ui.Bitmap
	sheetHeight  int
	sheetErr     error
	render       maps.GraphicsPreview
	colorChanges binding.Cursor
}

type graphicsState struct {
	slot    int
	entries [2]*graphicsEntry
}

func (v *Page) SetGraphicsActions(
	importPNG func(*maps.Graphics, maps.GraphicsImport, func(*maps.GraphicsDraft, error)),
	exportPNG func(*maps.Graphics, int),
) {
	v.importGraphics, v.exportGraphics = importPNG, exportPNG
}

func (v *Page) graphicsDraft(
	state *editor.State,
	row records.Row,
) (*graphicsState, *graphicsEntry) {
	group := v.graphicsDrafts[row.ID]
	if group == nil {
		group = &graphicsState{}
		v.graphicsDrafts[row.ID] = group
	}
	entry := group.entries[group.slot]
	if entry != nil {
		stale := entry.revision != state.Session.Document.State().Revision ||
			entry.address != row.Address
		if entry.source != nil {
			stale = !entry.source.Current(state.Session.Maps)
		}
		if stale && entry.draft == nil {
			entry = nil
		}
	}
	if entry == nil {
		entry = &graphicsEntry{
			bank:       "0",
			importBank: "0",
			revision:   state.Session.Document.State().Revision,
			address:    row.Address,
		}
		entry.source, entry.err = state.Session.Maps.Graphics(
			row.ID,
			maps.GraphicsSlot(group.slot),
		)
		group.entries[group.slot] = entry
	}
	return group, entry
}

func (entry *graphicsEntry) prepare() {
	bank, _ := strconv.Atoi(entry.bank)
	key := graphicsRenderKey{
		source: entry.source,
		bank:   bank,
		tone:   entry.tone,
	}
	if entry.preview {
		key.draft = entry.draft
	}
	if entry.loaded && entry.key == key {
		return
	}
	entry.loaded, entry.key = true, key
	sheet, err := entry.source.Image(bank)
	entry.render = entry.source.Preview(maps.PaletteSection(entry.tone))
	if key.draft != nil {
		sheet, err = key.draft.Image(bank)
		entry.render = key.draft.Preview(maps.PaletteSection(entry.tone))
	}
	entry.sheet, entry.sheetErr = nil, err
	if err == nil {
		entry.sheet = ui.NewBitmap(sheet).Pixelated()
		entry.sheetHeight = sheet.Bounds().Dy() * 2
	}
	entry.image, entry.tileset = entry.render.Map, entry.render.Tileset
	entry.bitmap = nil
	if entry.render.TilesetErr == nil {
		entry.bitmap = ui.NewBitmap(entry.tileset.Image).Pixelated()
	}
}

func (v *Page) graphicsEditor(
	state *editor.State,
	row records.Row,
	width float32,
) {
	group, entry := v.graphicsDraft(state, row)
	ui.Column().Key(group).Style(style.Gap(12)).Children(func() {
		if group.entries[group.slot] != entry {
			binding.Segmented(&group.slot, locales.MapGraphicsFirst(), locales.MapGraphicsSecond()).
				Key("slot").
				Label(locales.MapGraphicsSource()).
				Disabled(state.Busy).
				OnChange(func() {
					v.resourceEpoch++
				})
			return
		}
		ui.Column().Key(entry).Style(style.Gap(12)).Children(func() {
			if entry.source == nil {
				components.CanvasToolbar(
					func() {
						binding.Segmented(&group.slot, locales.MapGraphicsFirst(), locales.MapGraphicsSecond()).
							Key("slot").
							Label(locales.MapGraphicsSource()).
							Disabled(state.Busy).
							OnChange(func() {
								v.resourceEpoch++
							})
					},
					func() {
						ui.Button(locales.MapGraphicsReload()).
							Ref(&entry.filesFocus).
							Disabled(state.Busy).
							OnClick(binding.Action(func() {
								v.reloadGraphics(state, row, group, entry)
							}))
					},
				)
				if entry.err != nil {
					textColor := style.Palette.Danger
					if errors.Is(entry.err, maps.ErrGraphicsAbsent) {
						textColor = style.Palette.TextMuted
					}
					ui.Text(components.ErrorText(entry.err)).
						Style(style.TextColor(textColor))
				}
				return
			}
			e := state.Session.Maps
			stale := !entry.source.Current(e)
			if stale {
				components.StaleBanner(locales.DeployStale())
			}
			components.CanvasToolbar(
				func() {
					binding.Segmented(&group.slot, locales.MapGraphicsFirst(), locales.MapGraphicsSecond()).
						Key("slot").
						Label(locales.MapGraphicsSource()).
						Disabled(state.Busy).
						OnChange(func() {
							v.resourceEpoch++
						})
				},
				func() {
					binding.Checkbox(&entry.withPalette, locales.MapGraphicsWithPalette()).
						Key("with-palette").
						Disabled(state.Busy || stale || entry.source.PaletteCount() == 0 && !entry.withPalette).
						OnChange(func() {
							v.resourceEpoch++
						})
					if entry.withPalette {
						choices := make([]string, entry.source.PaletteCount())
						for index := range choices {
							choices[index] = strconv.Itoa(index)
						}
						ui.Text(locales.MapGraphicsImportBank()).
							Style(style.FontSize(components.FontCaption))
						binding.Choice(&entry.importBank, choices).
							Key("import-bank").
							Label(locales.MapGraphicsImportBank()).
							Style(style.Width(80)).
							Disabled(state.Busy || stale || entry.source.PaletteCount() == 0).
							OnChange(func() {
								v.resourceEpoch++
							})
					}
				},
				func() {
					ui.Button(locales.MapGraphicsExport()).Key("export").
						Tooltip(locales.MapGraphicsFormat()).
						Disabled(state.Busy || stale || entry.source.PaletteCount() == 0 || v.exportGraphics == nil).
						OnClick(binding.Action(func() {
							bank, _ := strconv.Atoi(entry.bank)
							v.exportGraphics(entry.source, bank)
						}))
					ui.Button(locales.MapGraphicsImport()).Key("import").
						Tooltip(locales.MapGraphicsFormat()).
						Ref(&entry.filesFocus).
						Disabled(state.Busy || stale || v.importGraphics == nil || entry.withPalette && entry.source.PaletteCount() == 0).
						OnClick(binding.Action(func() {
							source, session, slot, epoch := entry.source, state.Session, group.slot, v.resourceEpoch
							bank, _ := strconv.Atoi(entry.importBank)
							options := maps.GraphicsImport{
								WithPalette: entry.withPalette,
								Bank:        bank,
							}
							v.importGraphics(
								source,
								options,
								func(draft *maps.GraphicsDraft, err error) {
									if state.Session != session ||
										v.graphicsDrafts[row.ID] != group ||
										group.entries[slot] != entry ||
										group.slot != slot ||
										v.chapter != row.ID ||
										v.mode() != graphicsMode ||
										v.resourceEpoch != epoch ||
										!source.Current(e) {
										return
									}
									entry.err = err
									if err != nil || draft == nil {
										return
									}
									entry.draft, entry.preview, entry.unchanged = draft, true, false
									if options.WithPalette {
										entry.bank = strconv.Itoa(options.Bank)
										entry.tone = options.Bank / 5
									}
									entry.plan, entry.err = e.PlanGraphics(
										draft,
									)
									state.Report("editor.operation", entry.err)
									if errors.Is(entry.err, edit.ErrValue) {
										entry.draft, entry.plan, entry.err = nil, nil, nil
										entry.unchanged = true
									}
									entry.filesFocus.Focus()
								},
							)
						}))
					if entry.draft != nil {
						ui.Button(locales.MapGraphicsReload()).Key("reload").
							Disabled(state.Busy).
							OnClick(binding.Action(func() {
								v.reloadGraphics(state, row, group, entry)
							}))
					}
				},
				func() {
					ui.Textf(
						"%s: %d",
						locales.MapGraphicsCount(),
						entry.source.Count(),
					).
						Style(style.FontSize(components.FontCaption), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted))
				},
			)
			components.InlineError(entry.err)
			if entry.unchanged {
				ui.Text(locales.MapGraphicsUnchanged()).
					Style(style.FontSize(components.FontCaption))
			}
			if entry.draft != nil {
				ui.Text(locales.MapGraphicsDrafts()).
					Style(style.FontSize(components.FontCaption))
				v.graphicsReview(state, row, group, entry)
			}
			entry.prepare()
			mapWorkspace(width, func() {
				if !stale {
					entry.view.Render(
						entry.image,
						entry.render.MapErr,
						mapview.Overlay{},
					)
				}
			}, func() {
				if count := entry.source.PaletteCount(); count > 0 {
					choices := make([]string, count)
					for index := range choices {
						choices[index] = strconv.Itoa(index)
					}
					ui.Row().Key("bank-row").
						Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).
						Children(func() {
							ui.Text(locales.MapGraphicsDisplayBank())
							binding.Choice(&entry.bank, choices).
								Key("display-bank").
								Label(locales.MapGraphicsDisplayBank()).
								Style(style.Width(100)).
								Disabled(state.Busy)
						})
				}
				entry.prepare()
				if entry.sheetErr != nil {
					ui.Text(components.ErrorText(entry.sheetErr)).
						Style(style.TextColor(style.Palette.Danger))
				} else {
					binding.ScrollView("sheet-scroll").
						Style(style.Width(258), style.MaxWidth(style.Percent(
							100,
						)), style.Height(float32(min(360, entry.sheetHeight+2)))).
						Children(func() {
							ui.Image(entry.sheet).Key("sheet").
								Style(style.Width(256), style.Height(float32(entry.sheetHeight)), style.NoShrink(true)).
								Label(locales.MapGraphicsSheet())
						})
				}
				if stale {
					return
				}
				binding.Segmented(&entry.tone, locales.MapPaletteNormal(), locales.MapPaletteFog()).
					Key("preview-tone").
					Label(locales.MapPalettePreviewTone()).
					Tooltip(locales.MapPalettePreviewTone()).
					Disabled(state.Busy)
				if entry.render.TilesetErr != nil {
					ui.Text(components.ErrorText(entry.render.TilesetErr)).
						Style(style.TextColor(style.Palette.Danger))
				} else {
					entry.palette(true)
				}
			})
		})
	})
}

func (v *Page) reloadGraphics(
	state *editor.State,
	row records.Row,
	group *graphicsState,
	entry *graphicsEntry,
) {
	group.entries[group.slot] = nil
	_, next := v.graphicsDraft(state, row)
	next.bank, next.tone = entry.bank, entry.tone
	next.withPalette, next.importBank = entry.withPalette, entry.importBank
	next.filesFocus.Focus()
}

func (v *Page) graphicsReview(
	state *editor.State,
	row records.Row,
	group *graphicsState,
	entry *graphicsEntry,
) {
	ui.Column().Key("review").Style(style.Gap(8)).Children(func() {
		ui.Row().Key("actions").
			Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).
			Children(func() {
				binding.Checkbox(&entry.preview, locales.MapGraphicsShowReplacement()).
					Key("preview").
					Disabled(state.Busy || !entry.draft.Current(state.Session.Maps))
				ui.PrimaryButton(locales.MapGraphicsApply()).Key("apply").
					Disabled(state.Busy || !entry.plan.Current(state.Session.Maps)).
					OnClick(binding.Action(func() {
						entry.err = state.ApplyDraft(
							func() error {
								return state.Session.Maps.ApplyGraphics(
									entry.plan,
								)
							},
						)
						if entry.err == nil {
							v.reloadGraphics(state, row, group, entry)
						}
					}))
				ui.Button(locales.Cancel()).Key("cancel").
					Disabled(state.Busy).
					OnClick(binding.Action(func() {
						v.reloadGraphics(state, row, group, entry)
					}))
			})
		if entry.plan == nil {
			return
		}
		ui.Textf(
			"%s: %d / %d · +%d B",
			locales.MapGraphicsChanges(),
			len(entry.plan.ChangedTiles()),
			entry.source.Count(),
			entry.plan.Length(),
		)
		uses := entry.plan.Uses()
		if len(uses) > 0 {
			ui.Text(locales.MapGraphicsSource()).
				Style(style.FontWeight(style.Bold))
		}
		for _, updated := range []bool{true, false} {
			var selected []maps.GraphicsUse
			for _, use := range uses {
				if use.Updated == updated {
					selected = append(selected, use)
				}
			}
			if len(selected) == 0 {
				continue
			}
			ui.Column().Key(updated).Style(style.Gap(6)).Children(func() {
				label := locales.MapUsesChanged()
				if !updated {
					label = locales.MapUsesRetained()
				}
				ui.Text(label).Style(style.FontWeight(style.Bold))
				ui.Row().Style(style.Wrap(true), style.Gap(8)).Children(func() {
					for _, use := range selected {
						slot := locales.MapGraphicsFirst()
						if use.Slot == maps.SecondGraphics {
							slot = locales.MapGraphicsSecond()
						}
						ui.Button(fmt.Sprintf("%02X %s · %s", use.Chapter, nameOf(state.Session, records.Chapters, use.Chapter), slot)).
							Key(use).
							Disabled(state.Busy || v.nav.Jump == nil).
							OnClick(binding.Action(func() {
								v.nav.Jump(records.Chapters, use.Chapter)
							}))
					}
				})
			})
		}
		if len(uses) > 0 {
			ui.Text(locales.MapGraphicsScope()).
				Style(style.FontSize(components.FontCaption))
		}
		if options := entry.plan.ImportOptions(); options.WithPalette {
			ui.Column().
				Key("palette-review").
				Style(style.Gap(6)).
				Children(func() {
					ui.Text(locales.MapPaletteEditor()).
						Style(style.FontWeight(style.Bold))
					ui.Textf(
						"%s: %d · %s: %d",
						locales.MapGraphicsImportBank(),
						options.Bank,
						locales.MapPaletteChanges(),
						len(entry.plan.PaletteChanges()),
					)
					if changes := entry.plan.PaletteChanges(); len(
						changes,
					) > 0 {
						paletteChangesTable(&entry.colorChanges, changes)
					}
					if uses := entry.plan.PaletteUses(); len(uses) > 0 {
						mapUses(
							state,
							uses,
							locales.MapGraphicsPaletteScope(),
							v.nav.Jump,
						)
						ui.Text(locales.MapGraphicsPaletteScope()).
							Style(style.FontSize(components.FontCaption))
					}
				})
		}
	})
}
