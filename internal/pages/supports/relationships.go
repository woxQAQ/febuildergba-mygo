package supports

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/game/support"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/input"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

type (
	relationInput struct {
		text    string
		invalid bool
	}
	relationState struct {
		draft       *support.Draft
		original    []support.Relationship
		plan        *support.Plan
		err         error
		inputs      map[string]*relationInput
		synchronize bool
		generation  int
	}
	supportChoice struct {
		label string
		id    uint8
	}
	relationField struct {
		field string
		label string
	}
)

var (
	relationUnit    = relationField{"unit", locales.SupportPartner()}
	relationInitial = relationField{"initial", locales.SupportInitial()}
	relationGrowth  = relationField{"growth", locales.SupportGrowth()}
)

func (s *relationState) invalid() bool {
	for _, v := range s.inputs {
		if v.invalid {
			return true
		}
	}
	return false
}

func (s *relationState) dirty() bool {
	return s != nil && ((s.draft != nil && s.draft.Modified()) || s.invalid())
}

// setRelation applies one field change to a relationship, re-reading the
// current row so concurrent edits are not lost.
func (s *relationState) setRelation(
	index int,
	apply func(*support.Relationship),
) error {
	r := s.draft.Relationships()[index]
	apply(&r)
	return s.draft.Set(index, r)
}

func (p *Page) relationFor(id int) *relationState {
	if p.relations == nil {
		p.relations = make(map[int]*relationState)
	}
	v := p.relations[id]
	if v == nil {
		v = &relationState{}
		p.relations[id] = v
	}
	return v
}

func (p *Page) relationshipUnits() []records.Row {
	table := p.state.Session.Records.Table(records.Units)
	if table == nil || table.Err != nil {
		return nil
	}
	query := strings.ToLower(strings.TrimSpace(p.relQuery))
	if query == "" {
		return table.Rows
	}
	var rows []records.Row
	for _, row := range table.Rows {
		if strings.Contains(strings.ToLower(row.Name), query) ||
			strings.EqualFold(fmt.Sprintf("%02X", row.ID), query) ||
			strings.EqualFold(fmt.Sprintf("0x%02X", row.ID), query) {
			rows = append(rows, row)
		}
	}
	return rows
}

func (p *Page) relationshipView() {
	selectedID := -1
	if p.relSelected >= 0 && p.relSelected < len(p.relRows) {
		selectedID = p.relRows[p.relSelected].ID
	}
	rows := p.relationshipUnits()
	p.relRows = rows
	p.relSelected = -1
	for i, row := range rows {
		if row.ID == selectedID {
			p.relSelected = i
			break
		}
	}
	if p.relSelected < 0 && len(rows) > 0 {
		p.relSelected = 0
	}
	p.relSidebar.Render(p.state, components.SidebarCompact, func() {
		ui.Column().
			Key("rel-nav").
			Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(12), style.Gap(8)).
			Children(func() {
				components.TextDraft(
					p.state,
					binding.Text(&p.relQuery, ui.SearchField).
						Placeholder(locales.Search()).Key("rel-search").
						Label(locales.Search()).
						Disabled(p.state.Busy),
				).OnChange(func() {
					p.relList = binding.Cursor{}
				})
				p.relList.Selected = &p.relSelected
				p.relList.Key = func(i int) any {
					return p.relRows[i].ID
				}
				cols := []ui.TableColumn{
					{
						ID:    "id",
						Title: "ID",
						Width: 52,
						Fixed: true,
					},
					{
						ID:    "name",
						Title: locales.Name(),
					},
				}
				binding.Table(&p.relList, cols, len(p.relRows), func(row, col int) {
					unit := p.relRows[row]
					if col == 0 {
						ui.Textf("%02X", unit.ID).
							Style(style.FontFeatures("tnum"))
						return
					}
					caption := unit.Name
					if p.relations[unit.ID].dirty() {
						caption += " *"
					}
					ui.Row().
						Style(style.Gap(6), style.Align(style.Center)).
						Children(func() {
							portrait := p.thumbnails.Portrait(
								thumbnailSources(p.state),
								unit.ID,
							)
							if portrait.Available() {
								portrait.View(28, unit.Name)
							} else {
								ui.Box().
									Style(style.Width(28), style.Height(28), style.NoShrink(true))
							}
							ui.Text(caption).
								Style(style.SingleLine(true), style.Grow(1), style.MinWidth(0)).
								Tooltip(caption)
						})
				}).
					Key("rel-units").
					Style(style.Grow(1), style.MinHeight(0)).
					Label(locales.Label(string(records.Units))).
					Disabled(p.state.Busy)
				components.RecordCount(len(p.relRows))
			})
	}, func() {
		if p.relSelected < 0 || p.relSelected >= len(p.relRows) {
			components.EmptyPane(locales.NoResults())
			return
		}
		p.relationshipDetail(p.relRows[p.relSelected])
	})
}

func (p *Page) relationshipDetail(row records.Row) {
	v := p.relationFor(row.ID)
	editor := p.state.Session.Supports
	reload := func() {
		*v = relationState{
			generation: v.generation + 1,
		}
	}
	if v.draft != nil && !v.draft.Current(editor) && !v.draft.Modified() &&
		!v.invalid() {
		reload()
	}
	if v.inputs == nil {
		v.inputs = make(map[string]*relationInput)
		v.draft, v.err = editor.NewDraft(row.ID)
		if v.draft != nil {
			v.original = v.draft.Relationships()
		}
	}
	available := components.ContentWidth(p.state, p.relSidebar.Width(), 32)
	ui.ScrollView().Key(fmt.Sprintf("support/%d/%d", row.ID, v.generation)).
		Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(16), style.Gap(12)).
		Children(func() {
			title := row.Name
			if strings.TrimSpace(title) == "" {
				title = fmt.Sprintf("%02X", row.ID)
			}
			components.PageHeader(components.PageHeaderOptions{
				ID:        fmt.Sprintf("%02X", row.ID),
				Title:     title,
				HelpTitle: locales.SupportRelationships(),
				Help:      locales.SupportRelationshipHelp(),
				Actions: func() {
					ui.Button(locales.SupportViewDialogues()).
						Disabled(p.state.Busy).
						OnClick(binding.Action(func() {
							p.OpenPair(row.ID, 0)
						}))
					if p.openUnit != nil {
						unitLabel := locales.Label(string(records.Units))
						ui.Button("").Key("open-unit").
							Label(locales.OpenReference(title)).
							Tooltip(locales.OpenReference(title)).
							Disabled(p.state.Busy).
							OnClick(binding.Action(func() {
								p.openUnit(row.ID)
							})).
							Children(func() {
								ui.Row().
									Style(style.Gap(4), style.Align(style.Center)).
									Children(func() {
										ui.Text(unitLabel).
											Style(style.SingleLine(true))
										ui.Icon(icons.Lucide.ArrowUpRight()).
											Style(style.Width(14), style.Height(14), style.NoShrink(true))
									})
							})
					}
				},
			})
			components.InlineError(v.err)
			if v.draft == nil {
				ui.Button(locales.QuoteReload()).
					Style(style.AlignSelf(style.Start)).
					Disabled(p.state.Busy).
					OnClick(binding.Action(reload))
				return
			}
			stale := !v.draft.Current(editor)
			disabled := stale || p.state.Busy
			if stale {
				components.StaleBanner(locales.SupportStale())
			}
			components.SectionHeader(
				fmt.Sprintf(
					"%s (%d / %d)",
					locales.SupportRelationships(),
					len(v.draft.Relationships()),
					v.draft.Capacity(),
				),
				"",
				nil,
			)
			if v.draft.Address() == 0 {
				ui.Text(locales.SupportInitialize()).
					Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
			}
			p.supportRelations(v, disabled, available)
			binding.Checkbox(&v.synchronize, locales.SupportSynchronize()).
				Disabled(disabled).
				OnChange(func() {
					v.plan = nil
				}).
				Tooltip(locales.SupportSynchronizeHelp())
			if v.draft.Modified() || v.invalid() || stale {
				ui.Row().Style(style.Wrap(true), style.Gap(8)).Children(func() {
					ui.Button(locales.SupportPreview()).
						Disabled(disabled || v.invalid() || !v.draft.Modified()).
						OnClick(binding.Action(func() {
							v.plan, v.err = editor.Plan(v.draft, v.synchronize)
							p.state.Report("editor.operation", v.err)
						}))
					label := locales.QuoteReload()
					if v.draft.Modified() || v.invalid() {
						label = locales.DeployReload()
					}
					ui.Button(label).
						Disabled(p.state.Busy).
						OnClick(binding.Action(reload))
				})
			}
			if v.plan != nil {
				p.supportPreview(v, disabled, reload)
			}
		})
}

func (p *Page) supportRelations(
	v *relationState,
	disabled bool,
	available float32,
) {
	var choices []supportChoice
	if table := p.state.Session.Records.Table(
		records.Units,
	); table != nil &&
		table.Err == nil {
		for _, row := range table.Rows {
			if row.ID < 1 || row.ID > 255 || row.ID == v.draft.Unit().ID {
				continue
			}
			choices = append(choices, supportChoice{
				label: fmt.Sprintf("%02X · %s", row.ID, row.Name),
				id:    uint8(row.ID),
			})
		}
	}
	components.FluidMatrix(
		available,
		460,
		0,
		[]style.Track{
			style.Fr(1),
			style.Fixed(72),
			style.Fixed(72),
			style.Fixed(136),
		},
		func() {
			for _, label := range []string{
				locales.SupportPartner(),
				locales.SupportInitial(),
				locales.SupportGrowth(),
				"",
			} {
				ui.Text(label).
					Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
			}
			for i, relation := range v.draft.Relationships() {
				p.relationField(
					v,
					i,
					relationUnit,
					relation.Unit,
					choices,
					disabled,
					func(value uint8) error {
						return v.setRelation(
							i,
							func(r *support.Relationship) {
								r.Unit = value
							},
						)
					},
				)
				p.relationField(
					v,
					i,
					relationInitial,
					relation.Initial,
					nil,
					disabled,
					func(value uint8) error {
						return v.setRelation(
							i,
							func(r *support.Relationship) {
								r.Initial = value
							},
						)
					},
				)
				p.relationField(
					v,
					i,
					relationGrowth,
					relation.Growth,
					nil,
					disabled,
					func(value uint8) error {
						return v.setRelation(
							i,
							func(r *support.Relationship) {
								r.Growth = value
							},
						)
					},
				)
				ui.Row().Key(fmt.Sprintf("actions/%d", i)).
					Style(style.Gap(4)).
					Children(func() {
						ui.Button(locales.SupportTalkLink()).
							Style(style.Height(26)).
							Disabled(p.state.Busy || v.invalid()).
							OnClick(binding.Action(func() {
								p.OpenPair(
									v.draft.Unit().ID,
									int(relation.Unit),
								)
							}))
						components.ActionButton(icons.Lucide.Trash(), locales.SupportRemove()).
							Label(fmt.Sprintf("%s / %02X", locales.SupportRemove(), relation.Unit)).
							Style(style.Height(26)).
							Disabled(disabled || v.invalid()).
							OnClick(binding.Action(func() {
								v.err = v.draft.Remove(i)
								v.plan = nil
								v.generation++
								v.inputs = make(map[string]*relationInput)
							}))
					})
			}
		},
	)
	used := map[uint8]bool{}
	for _, r := range v.draft.Relationships() {
		used[r.Unit] = true
	}
	next := uint8(0)
	for _, choice := range choices {
		if !used[choice.id] {
			next = choice.id
			break
		}
	}
	components.ActionButton(icons.Lucide.Plus(), locales.SupportAdd()).
		Style(style.AlignSelf(style.Start)).
		Disabled(disabled || v.invalid() || len(v.draft.Relationships()) >= v.draft.Capacity() || next == 0).
		OnClick(binding.Action(func() {
			v.err = v.draft.Add(support.Relationship{
				Unit: next,
			})
			v.plan = nil
		}))
}

func (p *Page) relationField(
	v *relationState,
	index int,
	column relationField,
	value uint8,
	choices []supportChoice,
	disabled bool,
	set func(uint8) error,
) {
	key := fmt.Sprintf("%d/%s", index, column.field)
	current := v.inputs[key]
	if current == nil {
		current = &relationInput{
			text: fmt.Sprint(value),
		}
		for _, choice := range choices {
			if choice.id == value {
				current.text = choice.label
				break
			}
		}
		v.inputs[key] = current
	}
	var control ui.Element
	labels := make([]string, len(choices))
	byLabel := make(map[string]uint8, len(choices))
	for i, choice := range choices {
		labels[i] = choice.label
		byLabel[choice.label] = choice.id
	}
	if choices != nil {
		control = binding.Autocomplete(&current.text, labels).Key(key)
	} else {
		control = binding.Text(&current.text, ui.TextInput).Key(key).
			Style(style.TextAlign(style.End), style.FontFeatures("tnum"))
	}
	components.TextDraft(
		p.state,
		control.Style(style.Height(26)).
			Label(fmt.Sprintf("%s / %d / %s", locales.SupportEditor(), index+1, column.label)).
			Disabled(disabled).
			OnChange(func() {
				v.plan = nil
				number, chosen := byLabel[current.text]
				if !chosen {
					parsed, err := input.ParseInteger(current.text)
					if err != nil || parsed < 0 || parsed > 255 {
						current.invalid = true
						return
					}
					number = uint8(parsed)
				}
				v.err = set(number)
				current.invalid = v.err != nil
			}),
	)
	if current.invalid {
		control.Error(locales.GameInvalidValue())
	}
}

func (p *Page) supportPreview(
	v *relationState,
	disabled bool,
	reload func(),
) {
	components.ReviewSurface().
		Children(func() {
			current := v.draft.Relationships()
			for _, r := range current {
				if slices.Contains(v.original, r) {
					continue
				}
				ui.Textf(
					"%02X %s · %s %d · %s %d",
					r.Unit,
					p.name(int(r.Unit)),
					locales.SupportInitial(),
					r.Initial,
					locales.SupportGrowth(),
					r.Growth,
				)
			}
			for _, r := range v.original {
				if !slices.ContainsFunc(
					current,
					func(next support.Relationship) bool {
						return next.Unit == r.Unit
					},
				) {
					ui.Textf(
						"%s: %02X %s",
						locales.SupportRemove(),
						r.Unit,
						p.name(int(r.Unit)),
					)
				}
			}
			ui.Text(locales.SupportPreviewHelp()).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
			for _, move := range v.plan.Moves() {
				if move.Unit != v.draft.Unit().ID {
					ui.Textf("%s: %02X %s", locales.SupportSynchronize(), move.Unit, p.name(move.Unit)).
						Style(style.FontSize(components.FontCaption))
				}
				for _, other := range move.Shared {
					ui.Textf("%s: %02X %s", locales.SupportShared(), other.ID, other.Name).
						Style(style.FontSize(components.FontCaption))
				}
			}
			for _, unit := range v.plan.Missing() {
				ui.Textf("%s: %02X %s", locales.SupportMissingReverse(), unit.ID, unit.Name).
					Style(style.FontSize(components.FontCaption))
			}
			ui.Row().
				Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).
				Children(func() {
					ui.PrimaryButton(locales.SupportApply()).
						Disabled(disabled || v.invalid() || !v.plan.Current(p.state.Session.Supports)).
						OnClick(binding.Action(func() {
							v.err = p.state.ApplyDraft(
								func() error {
									return p.state.Session.Supports.Apply(
										v.plan,
									)
								},
							)
							if v.err == nil {
								p.state.Session.Refresh()

								reload()
							}
						}))
					ui.Button(locales.Cancel()).
						Disabled(p.state.Busy).
						OnClick(binding.Action(func() {
							v.plan = nil
						}))
				})
		})
}
