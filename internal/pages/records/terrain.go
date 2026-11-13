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
		!v.invalid() {
		*v = terrainState{query: v.query, generation: v.generation + 1}
	}
	if v.inputs == nil {
		v.inputs = make(map[string]*terrainInput)
		v.format = editor.Format()
		v.draft, v.err = editor.NewDraft(row.ID)
	}
	source, generation := v.draft, v.generation
	sameDraft := func() bool { return v.draft == source && v.generation == generation }
	reload := func() {
		if a.state.Busy || !sameDraft() {
			return
		}
		*v = terrainState{
			query: v.query, generation: generation + 1,
			focusKey: v.focusKey, restoreFocus: true,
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
			width, _ := c.Size()
			available := max(float32(300), width-a.sidebar-40)
			matched := false
			ui.ScrollHorizontal(c.Key("tables")).
				Width(available).
				MaxWidthPercent(100).
				Children(func() {
					tracks := []ui.Track{ui.Fixed(154)}
					for range tables {
						tracks = append(tracks, ui.Fr(1))
					}
					ui.Grid(c).
						Width(max(available, 154+float32(len(tables))*80)).
						ColumnTracks(tracks...).
						GapX(8).
						GapY(4).
						AlignItems(ui.Center).
						Children(func() {
							ui.Text(c, locales.TerrainName()).
								Bold()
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
									a.terrainField(
										c,
										v,
										table,
										id,
										name,
										!current,
									)
								}
							}
						})
				})
			if !matched {
				ui.Text(c, locales.NoResults()).TextColor(c.Theme().TextMuted)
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
	stale bool,
) {
	key := fmt.Sprintf("%s/%d", table.Kind, id)
	field := v.inputs[key]
	if field == nil {
		field = &terrainInput{text: strconv.Itoa(table.Values[id])}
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

func (a *form) terrainPreview(c *ui.Context, v *terrainState, reload func()) {
	plan := v.plan
	ui.Column(c.Key("preview")).
		Gap(8).
		Padding(8, 0).
		BorderWidth(1, 0).
		BorderColor(c.Theme().Border).
		Children(func() {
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
				FontSize(components.FontCaption)
			ui.Button(c, locales.TerrainApply()).
				Disabled(a.state.Busy || v.invalid() || !plan.Current(a.state.Session.Terrain)).
				OnClick(func() {
					if a.state.Busy || v.plan != plan ||
						!plan.Current(a.state.Session.Terrain) {
						return
					}
					v.err = a.state.Edit(
						func() error { return a.state.Session.Terrain.Apply(plan) },
					)
					if v.err == nil {
						a.state.Session.Refresh()
						reload()
					}
				})
		})
}
