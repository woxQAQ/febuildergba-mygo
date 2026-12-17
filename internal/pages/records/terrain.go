package records

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/game/terrain"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/input"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

type terrainInput struct {
	text    string
	invalid bool
	focus   ui.Element
}

type terrainState struct {
	draft        *terrain.Draft
	plan         *terrain.Plan
	err          error
	query        string
	inputs       map[string]*terrainInput
	generation   int
	format       terrain.Format
	review       components.DraftReview
	search       ui.Element
	focusKey     string
	restoreFocus bool
	globals      terrainGlobalsState
}

type terrainGlobalDraft struct {
	draft  *terrain.GlobalDraft
	plan   *terrain.GlobalPlan
	err    error
	inputs map[int]*terrainInput
	review components.DraftReview
}

func (g *terrainGlobalDraft) invalid() bool {
	for _, field := range g.inputs {
		if field.invalid {
			return true
		}
	}
	return false
}

type terrainGlobalsState struct {
	initialized bool
	kind        terrain.Kind
	drafts      map[terrain.Kind]*terrainGlobalDraft
}

// dirty reports any shared-table draft or input worth preserving across a
// document or layout change.
func (g *terrainGlobalsState) dirty() bool {
	for _, draft := range g.drafts {
		if (draft.draft != nil && draft.draft.Modified()) || draft.invalid() {
			return true
		}
	}
	return false
}

func (v *terrainState) invalid() bool {
	for _, field := range v.inputs {
		if field.invalid {
			return true
		}
	}
	return false
}

func (v *terrainState) focusEditor() {
	if field := v.inputs[v.focusKey]; field != nil &&
		field.focus.Valid() {
		field.focus.Focus()
		return
	}
	v.search.Focus()
}

func terrainColumn(
	kind terrain.Kind,
) string {
	return locales.Label("terrain_column_" + string(kind))
}

func (a *form) profileTerrain(
	row records.Row,
	entry *profileState,
) {
	v := &entry.terrain
	editor := a.state.Session.Terrain
	if v.draft != nil && !v.draft.Current(editor) && !v.draft.Modified() &&
		!v.invalid() && !v.globals.dirty() {
		kind := v.globals.kind
		*v = terrainState{
			query:      v.query,
			generation: v.generation + 1,
		}
		if kind != "" {
			v.globals = terrainGlobalsState{
				initialized: true,
				kind:        kind,
				drafts:      make(map[terrain.Kind]*terrainGlobalDraft),
			}
		}
	}
	if v.inputs == nil {
		v.inputs = make(map[string]*terrainInput)
		v.format = editor.Format()
		v.draft, v.err = editor.NewDraft(row.ID)
	}
	source, generation := v.draft, v.generation
	sameDraft := func() bool {
		return v.draft == source && v.generation == generation
	}
	reload := func() {
		if a.state.Busy || !sameDraft() {
			return
		}
		*v = terrainState{
			query:        v.query,
			generation:   generation + 1,
			focusKey:     v.focusKey,
			restoreFocus: true,
		}
	}
	ui.Column().Key(fmt.Sprintf("terrain/%d", v.generation)).
		Style(style.Gap(10)).
		Children(func() {
			if v.draft == nil {
				ui.Text(components.ErrorText(v.err)).
					Style(style.TextColor(style.Palette.Danger))
				ui.Button(locales.TerrainReload()).
					Ref(&v.search).
					Disabled(a.state.Busy).
					OnClick(binding.Action(reload))
				return
			}
			current := v.draft.Current(editor)
			if !current && v.plan == nil {
				ui.Text(locales.TerrainStale()).
					Style(style.TextColor(style.Palette.Danger))
			}
			ui.Row().
				Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).
				Children(func() {
					components.TextDraft(
						a.state,
						binding.Text(&v.query, ui.SearchField).
							Placeholder(locales.TerrainSearch()).Key("search").
							Ref(&v.search).
							Style(style.Width(190), style.Height(26)).
							Label(locales.TerrainSearch()).
							Tooltip(locales.TerrainNamesHelp()).
							Disabled(a.state.Busy),
					)
				})
			available := max(
				float32(300),
				components.ContentWidth(a.state, a.sidebar, 32),
			)
			renderClassTable := func(width float32) {
				if v.draft.Modified() || v.invalid() || !current {
					v.review.Render(a.state, components.DraftReviewActions{
						PreviewLabel: locales.TerrainPreview(),
						PreviewHelp:  locales.TerrainScope(),
						Reviewed:     v.plan != nil,
						Stale:        !current,
						CanPreview:   !v.invalid() && v.draft.Modified(),
						Preview: func() bool {
							if !sameDraft() ||
								!source.Current(a.state.Session.Terrain) {
								return false
							}
							v.plan, v.err = a.state.Session.Terrain.Plan(source)
							a.state.Report("editor.operation", v.err)
							return v.plan != nil
						},
						Edit: func() {
							if sameDraft() &&
								source.Current(a.state.Session.Terrain) {
								v.plan = nil
								v.focusEditor()
							}
						},
						Reload: reload,
					})
					if v.invalid() {
						ui.Text(locales.TerrainRange()).
							Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Danger))
					}
				}
				if v.err != nil {
					ui.Text(components.ErrorText(v.err)).
						Style(style.TextColor(style.Palette.Danger))
				}
				if v.plan != nil {
					a.terrainPreview(v, reload)
				}
				tables := v.draft.Tables()
				for _, table := range tables {
					if table.Err != nil || table.Empty {
						message := locales.TerrainEmpty()
						if table.Err != nil {
							message = components.ErrorText(table.Err)
						}
						ui.Text(terrainColumn(table.Kind)+": "+message).
							Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
					}
				}
				format := v.format
				matched := false
				tracks := []style.Track{style.Fixed(154)}
				for range tables {
					tracks = append(tracks, style.Fr(1))
				}
				components.FluidMatrix(
					max(float32(300), width),
					154+float32(len(tables))*80,
					0,
					tracks,
					func() {
						ui.Row().
							Style(style.Gap(4), style.Align(style.Center)).
							Children(func() {
								ui.Text(locales.TerrainName()).
									Style(style.FontWeight(style.Bold))
								components.HelpButton(
									locales.TerrainEditor(),
									locales.TerrainImpassableHint(),
								)
							})
						for _, table := range tables {
							help := locales.TerrainBonusHelp()
							if table.Kind.Movement() {
								help = locales.TerrainMovementHelp()
							}
							ui.Text(terrainColumn(table.Kind)).
								Style(style.FontSize(components.FontCaption), style.TextAlign(style.End), style.Padding(0, 6, 0, 6)).
								Tooltip(help)
						}
						query := strings.ToLower(strings.TrimSpace(v.query))
						for id := range format.Count() {
							name := locales.Label(format.NameKey(id))
							if query != "" &&
								!strings.Contains(
									strings.ToLower(name),
									query,
								) &&
								!strings.EqualFold(
									query,
									fmt.Sprintf("%02X", id),
								) &&
								!strings.EqualFold(
									query,
									fmt.Sprintf("0x%02X", id),
								) {
								continue
							}
							matched = true
							ui.Textf("%02X  %s", id, name).
								Style(style.SingleLine(true)).
								Tooltip(name)
							for _, table := range tables {
								if table.Empty || table.Err != nil {
									ui.Text("—").
										Style(style.TextAlign(style.End), style.Padding(0, 6, 0, 6))
									continue
								}
								a.terrainField(v, table, id, name)
							}
						}
					},
				)
				if !matched {
					ui.Text(locales.NoResults()).
						Style(style.TextColor(style.Palette.TextMuted))
				}
			}

			if len(v.format.Globals()) > 0 {
				const splitBreakpoint float32 = 880
				sideBySide := available >= splitBreakpoint
				components.SplitPane(
					available,
					components.SplitPaneOptions{
						Breakpoint:      splitBreakpoint,
						SecondaryWidth:  320,
						PrimaryMinWidth: 480,
						Gap:             16,
					},
					func(leftW float32) {
						renderClassTable(leftW)
					},
					func(rightW float32) {
						a.terrainGlobals(v, rightW, sideBySide)
					},
				)
			} else {
				renderClassTable(available)
			}
		})
	if v.restoreFocus {
		v.focusEditor()
		v.restoreFocus = false
	}
}

func (a *form) terrainField(
	v *terrainState,
	table terrain.Table,
	id int,
	name string,
) {
	stale := !v.draft.Current(a.state.Session.Terrain)
	key := fmt.Sprintf("%s/%d", table.Kind, id)
	field := v.inputs[key]
	if field == nil {
		field = &terrainInput{
			text: strconv.Itoa(table.Values[id]),
		}
		v.inputs[key] = field
	}
	help := locales.TerrainBonusHelp()
	if table.Kind.Movement() {
		help = locales.TerrainMovementHelp()
	}
	if table.Kind.Movement() && table.Values[id] == -1 {
		help = locales.TerrainImpassable() + "\n" + help
	}
	control := components.TextDraft(
		a.state,
		binding.Text(&field.text, ui.TextInput).Key(key).
			Ref(&field.focus).
			Style(style.Height(26), style.Padding(3, 6), style.FontFeatures("tnum"), style.TextAlign(style.End)).
			Label(fmt.Sprintf("%02X %s / %s", id, name, terrainColumn(table.Kind))).
			Tooltip(help).
			Disabled(a.state.Busy || stale).
			OnChange(func() {
				v.plan = nil
				value, err := input.ParseInteger(field.text)
				field.invalid = err != nil || value < -128 || value > 127
				if !field.invalid {
					v.err = v.draft.Set(table.Kind, id, int(value))
				}
			}),
	)
	ui.Watch(control.Focused, func(focused, _ bool) {
		if focused {
			v.focusKey = key
		}
	})
	if field.invalid {
		control.Error(locales.TerrainRange()).Tooltip(locales.TerrainRange())
	}
}

// terrainGlobals renders the version's shared terrain tables inside the
// class terrain tab. The section reuses the tab's search filter.
func (a *form) terrainGlobals(
	v *terrainState,
	available float32,
	sideBySide bool,
) {
	sites := v.format.Globals()
	if len(sites) == 0 {
		return
	}
	editor := a.state.Session.Terrain
	g := &v.globals
	if !g.initialized {
		g.kind = sites[0].Kind
		g.drafts = make(map[terrain.Kind]*terrainGlobalDraft)
		g.initialized = true
	}
	gd := g.drafts[g.kind]
	if gd == nil {
		gd = &terrainGlobalDraft{
			inputs: make(map[int]*terrainInput),
		}
		g.drafts[g.kind] = gd
	}
	if gd.draft != nil && !gd.draft.Current(editor) && !gd.draft.Modified() &&
		!gd.invalid() {
		gd.draft, gd.err = editor.NewGlobalDraft(g.kind)
		gd.plan = nil
		gd.inputs = make(map[int]*terrainInput)
	}
	if gd.draft == nil && gd.err == nil {
		gd.draft, gd.err = editor.NewGlobalDraft(g.kind)
	}
	source := gd.draft
	labels := make([]string, len(sites))
	for i, site := range sites {
		labels[i] = terrainColumn(site.Kind)
	}
	current := terrainColumn(g.kind)
	col := ui.Column().
		Key("globals").
		Style(style.Gap(8), style.Width(style.Percent(100)), style.MinWidth(0))
	tableWidth := available
	if sideBySide {
		col.Style(style.Padding(0, 0, 0, 16)).
			Style(style.BorderWidth(0, 0, 0, 1), style.BorderColor(style.Palette.Border))
		tableWidth = max(0, available-17)
	} else {
		col.Style(style.Padding(10, 0, 0)).
			Style(style.BorderWidth(1, 0, 0, 0), style.BorderColor(style.Palette.Border))
	}
	col.Children(func() {
		components.SectionHeader(
			locales.TerrainGlobals(),
			locales.TerrainGlobalsHelp(),
			func() {
				binding.Choice(&current, labels).Key("kind").
					Style(style.Width(150), style.MaxWidth(style.Percent(
						100))).
					Label(locales.TerrainGlobals()).
					Disabled(a.state.Busy).
					OnChange(func() {
						for _, site := range sites {
							if terrainColumn(site.Kind) == current {
								g.kind = site.Kind
							}
						}
					})
			},
		)
		components.NoticeBanner(
			style.Palette.Warning,
			locales.TerrainGlobalsWarning(),
		)
		if gd.draft == nil {
			components.InlineError(gd.err)
			return
		}
		current2 := gd.draft.Current(editor)
		if !current2 && gd.plan == nil {
			components.StaleBanner(locales.TerrainStale())
		}
		if gd.draft.Modified() || gd.invalid() || !current2 {
			gd.review.Render(a.state, components.DraftReviewActions{
				PreviewLabel: locales.TerrainPreview(),
				PreviewHelp:  locales.TerrainGlobalsHelp(),
				Reviewed:     gd.plan != nil,
				Stale:        !current2,
				CanPreview:   !gd.invalid() && gd.draft.Modified(),
				Preview: func() bool {
					if gd.draft != source ||
						!source.Current(a.state.Session.Terrain) {
						return false
					}
					gd.plan, gd.err = a.state.Session.Terrain.PlanGlobal(
						source,
					)
					a.state.Report("editor.operation", gd.err)
					return gd.plan != nil
				},
				Edit: func() {
					if gd.draft == source &&
						source.Current(a.state.Session.Terrain) {
						gd.plan = nil
					}
				},
				Reload: func() {
					if a.state.Busy || gd.draft != source {
						return
					}
					gd.draft, gd.err = editor.NewGlobalDraft(g.kind)
					gd.plan = nil
					gd.inputs = make(map[int]*terrainInput)
				},
			})
			if gd.invalid() {
				ui.Text(locales.TerrainRange()).
					Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Danger))
			}
		}
		if gd.err != nil {
			ui.Text(components.ErrorText(gd.err)).
				Style(style.TextColor(style.Palette.Danger))
		}
		if gd.plan != nil {
			a.terrainGlobalPreview(v, gd)
		}
		if gd.draft.Empty() {
			ui.Text(locales.TerrainEmpty()).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
			return
		}
		values := gd.draft.Values()
		query := strings.ToLower(strings.TrimSpace(v.query))
		matched := false
		components.FluidMatrix(
			max(float32(240), tableWidth),
			240,
			0,
			[]style.Track{style.Fixed(154), style.Fr(1)},
			func() {
				ui.Text(locales.TerrainName()).
					Style(style.FontWeight(style.Bold))
				ui.Text(terrainColumn(gd.draft.Kind())).
					Style(style.FontSize(components.FontCaption), style.TextAlign(style.End), style.Padding(0, 6, 0, 6))
				for id := range values {
					name := locales.Label(v.format.NameKey(id))
					if query != "" &&
						!strings.Contains(
							strings.ToLower(name),
							query,
						) &&
						!strings.EqualFold(
							query,
							fmt.Sprintf("%02X", id),
						) &&
						!strings.EqualFold(
							query,
							fmt.Sprintf("0x%02X", id),
						) {
						continue
					}
					matched = true
					ui.Textf("%02X  %s", id, name).
						Style(style.SingleLine(true)).
						Tooltip(name)
					a.terrainGlobalField(v, gd, id, name)
				}
			},
		)
		if !matched {
			ui.Text(locales.NoResults()).
				Style(style.TextColor(style.Palette.TextMuted))
		}
	})
}

func (a *form) terrainGlobalField(
	v *terrainState,
	gd *terrainGlobalDraft,
	id int,
	name string,
) {
	stale := !gd.draft.Current(a.state.Session.Terrain)
	field := gd.inputs[id]
	if field == nil {
		field = &terrainInput{
			text: strconv.Itoa(gd.draft.Values()[id]),
		}
		gd.inputs[id] = field
	}
	help := locales.TerrainBonusHelp()
	if gd.draft.Kind().Movement() {
		help = locales.TerrainMovementHelp()
	}
	control := components.TextDraft(
		a.state,
		binding.Text(&field.text, ui.TextInput).Key(id).
			Ref(&field.focus).
			Style(style.Height(26), style.Padding(3, 6), style.FontFeatures("tnum"), style.TextAlign(style.End)).
			Label(fmt.Sprintf("%02X %s / %s", id, name, terrainColumn(gd.draft.Kind()))).
			Tooltip(help).
			Disabled(a.state.Busy || stale).
			OnChange(func() {
				gd.plan = nil
				value, err := input.ParseInteger(field.text)
				field.invalid = err != nil || value < -128 || value > 127
				if !field.invalid {
					gd.err = gd.draft.Set(id, int(value))
				}
			}),
	)
	if field.invalid {
		control.Error(locales.TerrainRange()).Tooltip(locales.TerrainRange())
	}
}

func (a *form) terrainGlobalPreview(
	v *terrainState,
	gd *terrainGlobalDraft,
) {
	plan := gd.plan
	move := plan.Move()
	components.ReviewSurface().Children(func() {
		ui.Row().Style(style.Wrap(true), style.Gap(12)).Children(func() {
			for _, change := range move.Changes {
				ui.Textf("%02X %s: %d → %d", change.Terrain, locales.Label(v.format.NameKey(change.Terrain)), change.Before, change.After).
					Style(style.FontSize(components.FontCaption))
			}
		})
		if len(move.Shared) > 0 {
			ui.Text(locales.TerrainShared()).
				Style(style.FontSize(components.FontCaption)).
				Tooltip(locales.TerrainSharedHelp())
			binding.ScrollView("shared").
				Style(style.MaxHeight(100), style.Gap(2)).
				Children(func() {
					for _, ref := range move.Shared {
						ui.Textf("%02X %s / %s", ref.Class.ID, ref.Class.Name, terrainColumn(ref.Kind)).
							Style(style.FontSize(components.FontCaption))
					}
				})
		}
		ui.Text(locales.TerrainGlobalsHelp()).
			Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
		ui.PrimaryButton(locales.TerrainApply()).
			Style(style.AlignSelf(style.Start)).
			Disabled(a.state.Busy || gd.invalid() || !plan.Current(a.state.Session.Terrain)).
			OnClick(binding.Action(func() {
				if a.state.Busy || gd.plan != plan ||
					!plan.Current(a.state.Session.Terrain) {
					return
				}
				gd.err = a.state.Edit(
					func() error {
						return a.state.Session.Terrain.ApplyGlobal(plan)
					},
				)
				if gd.err == nil {
					a.state.Session.Refresh()
					gd.draft, gd.err = a.state.Session.Terrain.NewGlobalDraft(
						gd.draft.Kind(),
					)
					gd.plan = nil
					gd.inputs = make(map[int]*terrainInput)
				}
			}))
	})
}

func (a *form) terrainPreview(v *terrainState, reload func()) {
	plan := v.plan
	components.ReviewSurface().Children(func() {
		for _, move := range plan.Moves() {
			ui.Text(terrainColumn(move.Kind)).
				Style(style.FontWeight(style.Bold))
			ui.Row().Style(style.Wrap(true), style.Gap(12)).Children(func() {
				for _, change := range move.Changes {
					ui.Textf("%02X %s: %d → %d", change.Terrain, locales.Label(v.format.NameKey(change.Terrain)), change.Before, change.After).
						Style(style.FontSize(components.FontCaption))
				}
			})
			if len(move.Shared) > 0 {
				ui.Text(locales.TerrainShared()).
					Style(style.FontSize(components.FontCaption)).
					Tooltip(locales.TerrainSharedHelp())
				binding.ScrollView(move.Kind).
					Style(style.MaxHeight(100), style.Gap(2)).
					Children(func() {
						for _, ref := range move.Shared {
							ui.Textf("%02X %s / %s", ref.Class.ID, ref.Class.Name, terrainColumn(ref.Kind)).
								Style(style.FontSize(components.FontCaption))
						}
					})
			}
		}
		ui.Text(locales.TerrainApplyHelp()).
			Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
		ui.PrimaryButton(locales.TerrainApply()).
			Style(style.AlignSelf(style.Start)).
			Disabled(a.state.Busy || v.invalid() || !plan.Current(a.state.Session.Terrain)).
			OnClick(binding.Action(func() {
				if a.state.Busy || v.plan != plan ||
					!plan.Current(a.state.Session.Terrain) {
					return
				}
				v.err = a.state.Edit(
					func() error {
						return a.state.Session.Terrain.Apply(plan)
					},
				)
				if v.err == nil {
					a.state.Session.Refresh()
					reload()
				}
			}))
	})
}
