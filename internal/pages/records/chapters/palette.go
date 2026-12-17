package chapters

import (
	"errors"
	"fmt"
	"image/color"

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

type paletteReplacement struct {
	draft     *maps.PaletteDraft
	plan      *maps.PalettePlan
	err       error
	preview   bool
	unchanged bool
	changes   binding.Cursor
}

type paletteRenderKey struct {
	source  *maps.Palette
	draft   *maps.PaletteDraft
	section maps.PaletteSection
	tone    maps.PaletteSection
}

type paletteState struct {
	mapPainter

	source       *maps.Palette
	err          error
	revision     uint64
	address      int
	section      int
	tone         int
	replacements [3]paletteReplacement
	filesFocus   ui.Element
	key          paletteRenderKey
	loaded       bool
	chart        *ui.Bitmap
	chartHeight  int
	render       maps.PalettePreview
}

func (v *Page) SetPaletteActions(
	importPNG func(*maps.Palette, maps.PaletteSection, func(*maps.PaletteDraft, error)),
	exportPNG func(*maps.Palette, maps.PaletteSection),
) {
	v.importPalette, v.exportPalette = importPNG, exportPNG
}

func (s *paletteState) pending() bool {
	for _, replacement := range s.replacements {
		if replacement.draft != nil {
			return true
		}
	}
	return false
}

func (v *Page) paletteDraft(
	state *editor.State,
	row records.Row,
) *paletteState {
	entry := v.paletteDrafts[row.ID]
	if entry != nil {
		stale := entry.revision != state.Session.Document.State().Revision ||
			entry.address != row.Address
		if entry.source != nil {
			stale = !entry.source.Current(state.Session.Maps)
		}
		if stale && !entry.pending() {
			entry = nil
		}
	}
	if entry == nil {
		entry = &paletteState{
			revision: state.Session.Document.State().Revision,
			address:  row.Address,
		}
		entry.source, entry.err = state.Session.Maps.Palette(row.ID)
		v.paletteDrafts[row.ID] = entry
	}
	return entry
}

func (s *paletteState) prepare() {
	section, tone := maps.PaletteSection(s.section), maps.PaletteSection(s.tone)
	replacement := &s.replacements[s.section]
	key := paletteRenderKey{
		source:  s.source,
		section: section,
		tone:    tone,
	}
	if replacement.preview {
		key.draft = replacement.draft
	}
	if s.loaded && s.key == key {
		return
	}
	s.loaded, s.key = true, key
	chart, _ := s.source.Image(section)
	s.render = s.source.Preview(tone)
	if key.draft != nil {
		chart, _ = key.draft.Image(section)
		s.render = key.draft.Preview(tone)
	}
	s.chart = ui.NewBitmap(chart).Pixelated()
	s.chartHeight = chart.Bounds().Dy() * 2
	s.image, s.tileset = s.render.Map, s.render.Tileset
	s.bitmap = nil
	if s.render.TilesetErr == nil {
		s.bitmap = ui.NewBitmap(s.tileset.Image).Pixelated()
	}
}

func (v *Page) paletteEditor(
	state *editor.State,
	row records.Row,
	width float32,
) {
	entry := v.paletteDraft(state, row)
	ui.Column().Key(entry).Style(style.Gap(12)).Children(func() {
		if entry.err != nil {
			ui.Text(components.ErrorText(entry.err)).
				Style(style.TextColor(style.Palette.Danger))
		}
		if entry.source == nil {
			ui.Button(locales.MapPaletteReload()).
				Disabled(state.Busy).
				OnClick(binding.Action(func() {
					delete(v.paletteDrafts, row.ID)
				}))
			return
		}
		e := state.Session.Maps
		stale := !entry.source.Current(e)
		if stale {
			components.StaleBanner(locales.DeployStale())
		}
		section := maps.PaletteSection(entry.section)
		replacement := &entry.replacements[entry.section]
		components.CanvasToolbar(
			func() {
				binding.Segmented(&entry.section, locales.MapPaletteNormal(), locales.MapPaletteFog(), locales.MapPaletteAll()).
					Key("section").
					Label(locales.MapPaletteSection()).
					Disabled(state.Busy).
					OnChange(func() {
						if entry.section != int(maps.AllPalettes) {
							entry.tone = entry.section
						}
					})
			},
			func() {
				ui.Button(locales.MapPaletteExport()).Key("export").
					Tooltip(locales.MapPaletteFormat()).
					Ref(&entry.filesFocus).
					Disabled(state.Busy || stale || v.exportPalette == nil).
					OnClick(binding.Action(func() {
						v.exportPalette(entry.source, section)
					}))
				ui.Button(locales.MapPaletteImport()).Key("import").
					Tooltip(locales.MapPaletteFormat()).
					Disabled(state.Busy || stale || v.importPalette == nil).
					OnClick(binding.Action(func() {
						source, session, epoch := entry.source, state.Session, v.resourceEpoch
						v.importPalette(
							source,
							section,
							func(draft *maps.PaletteDraft, err error) {
								if state.Session != session ||
									v.paletteDrafts[row.ID] != entry ||
									v.chapter != row.ID ||
									v.mode() != paletteMode ||
									v.resourceEpoch != epoch ||
									entry.section != int(section) ||
									!source.Current(e) {
									return
								}
								replacement.err = err
								if err != nil || draft == nil {
									return
								}
								replacement.draft, replacement.preview, replacement.unchanged = draft, true, false
								replacement.plan, replacement.err = e.PlanPalette(
									draft,
								)
								state.Report(
									"editor.operation",
									replacement.err,
								)
								if errors.Is(replacement.err, edit.ErrValue) {
									replacement.draft, replacement.plan, replacement.err = nil, nil, nil
									replacement.unchanged = true
								}
								entry.filesFocus.Focus()
							},
						)
					}))
				if entry.pending() {
					ui.Button(locales.MapPaletteReload()).Key("reload").
						Disabled(state.Busy).
						OnClick(binding.Action(func() {
							delete(v.paletteDrafts, row.ID)
							next := v.paletteDraft(state, row)
							next.section, next.tone = entry.section, entry.tone
							next.filesFocus.Focus()
						}))
				}
			},
		)
		components.InlineError(replacement.err)
		if replacement.unchanged {
			ui.Text(locales.MapPaletteUnchanged()).
				Style(style.FontSize(components.FontCaption))
		}
		if entry.pending() {
			ui.Text(locales.MapPaletteDrafts()).
				Style(style.FontSize(components.FontCaption))
		}
		if replacement.draft != nil {
			v.paletteReview(state, row, entry, replacement)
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
			ui.Image(entry.chart).Key("palette-chart").
				Style(style.Width(256), style.Height(float32(entry.chartHeight)), style.NoShrink(true)).
				Label(locales.MapPaletteChart())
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
}

func paletteColorText(value color.RGBA) string {
	return fmt.Sprintf("#%02X%02X%02X", value.R, value.G, value.B)
}

func (v *Page) paletteReview(
	state *editor.State,
	row records.Row,
	entry *paletteState,
	replacement *paletteReplacement,
) {
	ui.Column().Key(replacement).Style(style.Gap(8)).Children(func() {
		ui.Row().Key("actions").
			Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).
			Children(func() {
				binding.Checkbox(&replacement.preview, locales.MapPaletteShowReplacement()).
					Key("preview").
					Disabled(state.Busy || !replacement.draft.Current(state.Session.Maps))
				ui.PrimaryButton(locales.MapPaletteApply()).Key("apply").
					Disabled(state.Busy || !replacement.plan.Current(state.Session.Maps)).
					OnClick(binding.Action(func() {
						replacement.err = state.ApplyDraft(func() error {
							return state.Session.Maps.ApplyPalette(
								replacement.plan,
							)
						})
						if replacement.err == nil {

							*replacement = paletteReplacement{}
							if !entry.pending() {
								delete(v.paletteDrafts, row.ID)
								next := v.paletteDraft(state, row)
								next.section, next.tone = entry.section, entry.tone
								next.filesFocus.Focus()
							} else {
								entry.filesFocus.Focus()
							}
						}
					}))
				ui.Button(locales.Cancel()).Key("cancel").
					Disabled(state.Busy).
					OnClick(binding.Action(func() {
						*replacement = paletteReplacement{}
						entry.filesFocus.Focus()
					}))
			})
		if replacement.plan == nil {
			return
		}
		changes := replacement.plan.Changes()
		ui.Textf(
			"%s: %d · +%d B",
			locales.MapPaletteChanges(),
			len(changes),
			replacement.plan.Length(),
		)
		paletteChangesTable(&replacement.changes, changes)
		mapUses(
			state,
			replacement.plan.Uses(),
			locales.MapPaletteScope(),
			v.nav.Jump,
		)
		ui.Text(locales.MapPaletteScope()).
			Style(style.FontSize(components.FontCaption))
	})
}

func paletteChangesTable(
	state *binding.Cursor,
	changes []maps.PaletteChange,
) {
	binding.Table(state, []ui.TableColumn{
		{
			ID:    "slot",
			Title: locales.MapPaletteSlot(),
			Width: 80,
		},
		{
			ID:       "before",
			Title:    locales.Before(),
			MinWidth: 140,
		},
		{
			ID:       "after",
			Title:    locales.After(),
			MinWidth: 140,
		},
	}, len(changes), func(index, column int) {
		change := changes[index]
		if column == 0 {
			ui.Textf("%03d", change.Index).Style(style.FontFeatures("tnum"))
			return
		}
		value := change.Before
		if column == 2 {
			value = change.After
		}
		ui.Row().
			Style(style.Gap(6), style.Align(style.Center)).
			Children(func() {
				ui.Box().
					Style(style.Width(14), style.Height(14), style.Background(style.RGB(value.R, value.G, value.B)))
				ui.Text(paletteColorText(value)).
					Style(style.Font("monospace"), style.SingleLine(true), style.FontSize(components.FontCaption))
			})
	}).Key("colors").
		Style(style.Height(float32(min(240, max(70, (len(changes)+1)*28)))), style.MaxWidth(style.Percent(100)))
}
