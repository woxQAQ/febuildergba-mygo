package records

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/game/terrain"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/input"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

type terrainInput struct {
	text    string
	invalid bool
	focus   ui.Handle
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
	search       ui.Handle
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

func (v *terrainState) focusEditor(c *ui.Context) {
	if field := v.inputs[v.focusKey]; field != nil &&
		c.Resolve(field.focus).Valid() {
		field.focus.Focus(c)
		return
	}
	v.search.Focus(c)
}

func terrainColumn(
	kind terrain.Kind,
) string {
	return locales.Label("terrain_column_" + string(kind))
}

func (a *form) profileTerrain(
	c *ui.Context,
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
	ui.Column(c.Key(fmt.Sprintf("terrain/%d", v.generation))).
		Gap(10).
		Children(func() {
			if v.draft == nil {
				ui.Text(c, components.ErrorText(v.err)).
					TextColor(c.Theme().Danger)
				ui.Button(c, locales.TerrainReload()).
					Bind(&v.search).
					Disabled(a.state.Busy).
					OnClick(reload)
				return
			}
			current := v.draft.Current(editor)
			if !current && v.plan == nil {
				ui.Text(c, locales.TerrainStale()).
					TextColor(c.Theme().Danger)
			}
			ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
				components.TextDraft(
					a.state,
					ui.SearchField(c.Key("search"), &v.query).
						Bind(&v.search).
						Width(190).
						Height(26).
						Label(locales.TerrainSearch()).
						Placeholder(locales.TerrainSearch()).
						Tooltip(locales.TerrainNamesHelp()).
						Disabled(a.state.Busy),
				)
			})
			available := max(
				float32(300),
				components.ContentWidth(c, a.state, a.sidebar, 32),
			)
			renderClassTable := func(width float32) {
				if v.draft.Modified() || v.invalid() || !current {
					v.review.Render(c, a.state, components.DraftReviewActions{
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
								v.focusEditor(c)
							}
						},
						Reload: reload,
					})
					if v.invalid() {
						ui.Text(c, locales.TerrainRange()).
							FontSize(components.FontCaption).
							TextColor(c.Theme().Danger)
					}
				}
				if v.err != nil {
					ui.Text(c, components.ErrorText(v.err)).
						TextColor(c.Theme().Danger)
				}
				if v.plan != nil {
					a.terrainPreview(c, v, reload)
				}
				tables := v.draft.Tables()
				for _, table := range tables {
					if table.Err != nil || table.Empty {
						message := locales.TerrainEmpty()
						if table.Err != nil {
							message = components.ErrorText(table.Err)
						}
						ui.Text(c, terrainColumn(table.Kind)+": "+message).
							FontSize(components.FontCaption).
							TextColor(c.Theme().TextMuted)
					}
				}
				format := v.format
				matched := false
				tracks := []ui.Track{ui.Fixed(154)}
				for range tables {
					tracks = append(tracks, ui.Fr(1))
				}
				components.FluidMatrix(
					c.Key("tables"),
					max(float32(300), width),
					154+float32(len(tables))*80,
					0,
					tracks,
					func() {
						ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
							ui.Text(c, locales.TerrainName()).Bold()
							components.HelpButton(
								c.Key("terrain-help"),
								locales.TerrainEditor(),
								locales.TerrainImpassableHint(),
							)
						})
						for _, table := range tables {
							help := locales.TerrainBonusHelp()
							if table.Kind.Movement() {
								help = locales.TerrainMovementHelp()
							}
							ui.Text(c, terrainColumn(table.Kind)).
								FontSize(components.FontCaption).
								TextAlign(ui.End).
								PaddingX(6).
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
							ui.Textf(c, "%02X  %s", id, name).
								SingleLine().
								Tooltip(name)
							for _, table := range tables {
								if table.Empty || table.Err != nil {
									ui.Text(c, "—").
										TextAlign(ui.End).
										PaddingX(6)
									continue
								}
								a.terrainField(c, v, table, id, name)
							}
						}
					},
				)
				if !matched {
					ui.Text(c, locales.NoResults()).TextColor(c.Theme().TextMuted)
				}
			}

			if len(v.format.Globals()) > 0 {
				const splitBreakpoint float32 = 880
				sideBySide := available >= splitBreakpoint
				components.SplitPane(
					c.Key("terrain-split"),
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
						a.terrainGlobals(c, v, rightW, sideBySide)
					},
				)
			} else {
				renderClassTable(available)
			}
		})
	if v.restoreFocus {
		v.focusEditor(c)
		v.restoreFocus = false
	}
}

func (a *form) terrainField(
	c *ui.Context,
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
		ui.TextInput(c.Key(key), &field.text).
			Bind(&field.focus).
			Height(26).
			Padding(3, 6).FontFeatures("tnum").TextAlign(ui.End).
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
	if control.Focused() {
		v.focusKey = key
	}
	if field.invalid {
		control.Error(locales.TerrainRange()).Tooltip(locales.TerrainRange())
	}
}

// terrainGlobals renders the version's shared terrain tables inside the
// class terrain tab. The section reuses the tab's search filter.
func (a *form) terrainGlobals(
	c *ui.Context,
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
	col := ui.Column(c.Key("globals")).Gap(8).WidthPercent(100).MinWidth(0)
	tableWidth := available
	if sideBySide {
		col.Padding(0, 0, 0, 16).
			BorderWidth(0, 0, 0, 1).
			BorderColor(c.Theme().Border)
		tableWidth = max(0, available-17)
	} else {
		col.Padding(10, 0, 0).
			BorderWidth(1, 0, 0, 0).
			BorderColor(c.Theme().Border)
	}
	col.Children(func() {
		components.SectionHeader(
			c.Key("globals-heading"),
			locales.TerrainGlobals(),
			locales.TerrainGlobalsHelp(),
			func() {
				ui.Select(c.Key("kind"), &current, labels).
					Width(150).
					MaxWidthPercent(100).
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
			c.Key("globals-warning"),
			c.Theme().Warning,
			locales.TerrainGlobalsWarning(),
		)
		if gd.draft == nil {
			components.InlineError(c, gd.err)
			return
		}
		current2 := gd.draft.Current(editor)
		if !current2 && gd.plan == nil {
			components.StaleBanner(c.Key("stale"), locales.TerrainStale())
		}
		if gd.draft.Modified() || gd.invalid() || !current2 {
			gd.review.Render(c, a.state, components.DraftReviewActions{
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
				ui.Text(c, locales.TerrainRange()).
					FontSize(components.FontCaption).
					TextColor(c.Theme().Danger)
			}
		}
		if gd.err != nil {
			ui.Text(c, components.ErrorText(gd.err)).
				TextColor(c.Theme().Danger)
		}
		if gd.plan != nil {
			a.terrainGlobalPreview(c, v, gd)
		}
		if gd.draft.Empty() {
			ui.Text(c, locales.TerrainEmpty()).
				FontSize(components.FontCaption).
				TextColor(c.Theme().TextMuted)
			return
		}
		values := gd.draft.Values()
		query := strings.ToLower(strings.TrimSpace(v.query))
		matched := false
		components.FluidMatrix(
			c.Key("globals-table"),
			max(float32(240), tableWidth),
			240,
			0,
			[]ui.Track{ui.Fixed(154), ui.Fr(1)},
			func() {
				ui.Text(c, locales.TerrainName()).Bold()
				ui.Text(c, terrainColumn(gd.draft.Kind())).
					FontSize(components.FontCaption).
					TextAlign(ui.End).
					PaddingX(6)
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
					ui.Textf(c, "%02X  %s", id, name).
						SingleLine().
						Tooltip(name)
					a.terrainGlobalField(c, v, gd, id, name)
				}
			},
		)
		if !matched {
			ui.Text(c, locales.NoResults()).TextColor(c.Theme().TextMuted)
		}
	})
}

func (a *form) terrainGlobalField(
	c *ui.Context,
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
		ui.TextInput(c.Key(id), &field.text).
			Bind(&field.focus).
			Height(26).
			Padding(3, 6).FontFeatures("tnum").TextAlign(ui.End).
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
	c *ui.Context,
	v *terrainState,
	gd *terrainGlobalDraft,
) {
	plan := gd.plan
	move := plan.Move()
	components.ReviewSurface(c.Key("global-preview")).Children(func() {
		ui.Row(c).Wrap().Gap(12).Children(func() {
			for _, change := range move.Changes {
				ui.Textf(c, "%02X %s: %d → %d", change.Terrain, locales.Label(v.format.NameKey(change.Terrain)), change.Before, change.After).
					FontSize(components.FontCaption)
			}
		})
		if len(move.Shared) > 0 {
			ui.Text(c, locales.TerrainShared()).
				FontSize(components.FontCaption).
				Tooltip(locales.TerrainSharedHelp())
			ui.Scroll(c.Key("shared")).
				MaxHeight(100).
				Gap(2).
				Children(func() {
					for _, ref := range move.Shared {
						ui.Textf(c, "%02X %s / %s", ref.Class.ID, ref.Class.Name, terrainColumn(ref.Kind)).
							FontSize(components.FontCaption)
					}
				})
		}
		ui.Text(c, locales.TerrainGlobalsHelp()).
			FontSize(components.FontCaption).
			TextColor(c.Theme().TextMuted)
		ui.PrimaryButton(c, locales.TerrainApply()).
			AlignSelf(ui.Start).
			Disabled(a.state.Busy || gd.invalid() || !plan.Current(a.state.Session.Terrain)).
			OnClick(func() {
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
			})
	})
}

func (a *form) terrainPreview(c *ui.Context, v *terrainState, reload func()) {
	plan := v.plan
	components.ReviewSurface(c.Key("preview")).Children(func() {
		for _, move := range plan.Moves() {
			ui.Text(c, terrainColumn(move.Kind)).Bold()
			ui.Row(c).Wrap().Gap(12).Children(func() {
				for _, change := range move.Changes {
					ui.Textf(c, "%02X %s: %d → %d", change.Terrain, locales.Label(v.format.NameKey(change.Terrain)), change.Before, change.After).
						FontSize(components.FontCaption)
				}
			})
			if len(move.Shared) > 0 {
				ui.Text(c, locales.TerrainShared()).
					FontSize(components.FontCaption).
					Tooltip(locales.TerrainSharedHelp())
				ui.Scroll(c.Key(move.Kind)).
					MaxHeight(100).
					Gap(2).
					Children(func() {
						for _, ref := range move.Shared {
							ui.Textf(c, "%02X %s / %s", ref.Class.ID, ref.Class.Name, terrainColumn(ref.Kind)).
								FontSize(components.FontCaption)
						}
					})
			}
		}
		ui.Text(c, locales.TerrainApplyHelp()).
			FontSize(components.FontCaption).
			TextColor(c.Theme().TextMuted)
		ui.PrimaryButton(c, locales.TerrainApply()).
			AlignSelf(ui.Start).
			Disabled(a.state.Busy || v.invalid() || !plan.Current(a.state.Session.Terrain)).
			OnClick(func() {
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
			})
	})
}
