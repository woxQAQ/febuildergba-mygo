// Package arenas owns drafts for native arena rules.
package arenas

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/arena"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/input"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

type (
	rowKey struct {
		kind arena.Kind
		id   int
	}
	valueInput struct {
		text    string
		invalid bool
	}
	draftState struct {
		draft       *arena.Draft
		plan        *arena.Plan
		err         error
		inputs      map[rowKey]*valueInput
		selected    map[arena.Kind]*int
		lists       map[arena.Kind]*ui.ListState
		review      components.DraftReview
		reviewNames map[arena.Kind]map[uint16]string
		focus       ui.Handle
	}
)

func (d *draftState) invalid() bool {
	for _, field := range d.inputs {
		if field.invalid {
			return true
		}
	}
	return false
}

type Page struct {
	state      *editor.State
	openRecord func(records.Kind, int)
	group      int
	entries    map[arena.Kind]*draftState
}

func New(
	state *editor.State,
	record func(records.Kind, int),
) *Page {
	return &Page{
		state:      state,
		openRecord: record,
		entries:    make(map[arena.Kind]*draftState),
	}
}

func (p *Page) Reset() {
	*p = *New(p.state, p.openRecord)
}

// NavState reports the selected arena rule tab for workspace breadcrumbs and
// Back/Forward history.
func (p *Page) NavState() components.NavState {
	if p.state.Session == nil {
		return components.NavState{}
	}
	groups := p.state.Session.Arena.Groups()
	if len(groups) == 0 {
		return components.NavState{}
	}
	idx := min(max(0, p.group), len(groups)-1)
	label := caption(groups[idx])
	if groups[idx] == arena.BaseWeapons {
		label = locales.ArenaWeapons()
	}
	return components.NavState{
		Key: fmt.Sprintf("group/%d", idx),
		Crumbs: []components.NavCrumb{
			{
				Label: label,
			},
		},
		Restore: func() {
			p.group = idx
		},
	}
}

func caption(kind arena.Kind) string {
	labels := [...]string{
		locales.ArenaMelee(),
		locales.ArenaRanged(),
		locales.ArenaMagic(),
		locales.ArenaBaseWeapons(),
		locales.ArenaUpgrades(),
		locales.ArenaLinkUnits(),
	}
	return labels[kind]
}

func recordKind(kind arena.Kind) records.Kind {
	if kind.ClassList() {
		return records.Classes
	}
	if kind == arena.LinkUnits {
		return records.Units
	}
	return records.Items
}

func (p *Page) name(kind arena.Kind, id uint16) string {
	if kind == arena.LinkUnits && id == 0 {
		return fmt.Sprintf("00 · %s", locales.ArenaMarkerNone())
	}
	if table := p.state.Session.Records.Table(
		recordKind(kind),
	); table != nil &&
		table.Err == nil {
		for _, row := range table.Rows {
			if row.ID == int(id) {
				return fmt.Sprintf("%02X · %s", id, row.Name)
			}
		}
	}
	return fmt.Sprintf("0x%04X", id)
}

func (p *Page) draft(group arena.Kind) *draftState {
	entry := p.entries[group]
	if entry != nil && entry.draft != nil &&
		!entry.draft.Current(p.state.Session.Arena) &&
		!entry.draft.Modified() &&
		!entry.invalid() {
		entry = nil
	}
	if entry == nil {
		entry = &draftState{
			inputs:   make(map[rowKey]*valueInput),
			selected: make(map[arena.Kind]*int),
			lists:    make(map[arena.Kind]*ui.ListState),
		}
		entry.draft, entry.err = p.state.Session.Arena.NewDraft(group)
		p.entries[group] = entry
	}
	return entry
}

func (p *Page) View(c *ui.Context) {
	groups := p.state.Session.Arena.Groups()
	labels := make([]string, len(groups))
	for i, group := range groups {
		labels[i] = caption(group)
		if group == arena.BaseWeapons {
			labels[i] = locales.ArenaWeapons()
		}
	}
	p.group = min(p.group, len(groups)-1)
	group := groups[p.group]
	help := locales.ArenaClassHelp()
	if group == arena.BaseWeapons {
		help = locales.ArenaWeaponHelp()
	}
	if group == arena.LinkUnits {
		help = locales.ArenaLinkHelp() + "\n\n" + locales.ArenaLinkSlotHelp()
	}
	ui.Column(c).Fill().MinHeight(0).Children(func() {
		tabLabels := make([]string, len(labels))
		for i, label := range labels {
			tabLabels[i] = label
			if existing := p.entries[groups[i]]; existing != nil &&
				existing.draft != nil && existing.draft.Modified() {
				tabLabels[i] += " *"
			}
		}
		ui.ScrollHorizontal(c.Key("arena-tabs")).Shrink(0).Children(func() {
			ui.Tabs(c, &p.group, tabLabels...).Disabled(p.state.Busy)
		})
		entry := p.draft(group)
		reload := func() {
			if p.state.Busy || p.entries[group] != entry {
				return
			}
			delete(p.entries, group)
			fresh := p.draft(group)
			for kind, selected := range entry.selected {
				fresh.selected[kind] = new(*selected)
			}
			fresh.focus.Focus()
		}
		available := components.ContentWidth(c, p.state, 0, 32)
		maxWidth := float32(720)
		if group == arena.BaseWeapons {
			maxWidth = 920
		}
		ui.Scroll(c.Key(entry)).Fill().Padding(16).Children(func() {
			components.FormMeasure(c, available, maxWidth).Gap(12).Children(func() {
				components.PageHeader(c.Key("arena-header"), components.PageHeaderOptions{
					Title: labels[p.group],
					Help:  help,
				})
				if entry.draft == nil {
					components.InlineError(c, entry.err)
					ui.Button(c, locales.QuoteReload()).
						Bind(&entry.focus).
						Disabled(p.state.Busy).
						OnClick(reload)
					return
				}
				e := p.state.Session.Arena
				stale := !entry.draft.Current(e)
				if stale && entry.plan == nil {
					components.StaleBanner(
						c.Key("stale"),
						locales.SupportStale(),
					)
				}
				if entry.draft.Modified() || entry.invalid() || stale {
					entry.review.Render(c, p.state, components.DraftReviewActions{
						PreviewLabel: locales.ArenaPreview(),
						Reviewed:     entry.plan != nil,
						Stale:        stale,
						CanPreview:   !entry.invalid() && entry.draft.Modified(),
						Preview: func() bool {
							if p.entries[group] != entry ||
								!entry.draft.Current(p.state.Session.Arena) {
								return false
							}
							entry.plan, entry.err = p.state.Session.Arena.Plan(
								entry.draft,
							)
							p.state.Report("editor.operation", entry.err)
							if entry.plan == nil {
								return false
							}
							p.captureReviewNames(entry)
							return true
						},
						Edit: func() {
							if p.entries[group] == entry &&
								entry.draft.Current(p.state.Session.Arena) {
								entry.plan, entry.reviewNames = nil, nil
								entry.focus.Focus()
							}
						},
						Reload: reload,
					})
				}
				if entry.invalid() {
					ui.Text(c, locales.SupportInvalidInput()).
						TextColor(c.Theme().Danger).
						FontSize(components.FontCaption)
				}
				components.InlineError(c, entry.err)
				if entry.plan != nil {
					p.preview(c, entry, reload)
					return
				}
				kinds := entry.draft.Kinds()
				if len(kinds) == 2 {
					components.SplitPane(
						c.Key("arena-split"),
						min(available, maxWidth),
						components.SplitPaneOptions{
							Breakpoint:        700,
							PrimaryRatio:      0.5,
							PrimaryMinWidth:   320,
							SecondaryMinWidth: 320,
							Gap:               16,
						},
						func(_ float32) {
							p.table(c, entry, kinds[0], p.state.Busy || stale)
						},
						func(_ float32) {
							p.table(c, entry, kinds[1], p.state.Busy || stale)
						},
					)
				} else {
					for _, kind := range kinds {
						ui.Column(c.Key(kind)).
							Gap(8).
							Children(func() {
								p.table(c, entry, kind, p.state.Busy || stale)
							})
					}
				}
			})
		})
	})
}

func (p *Page) table(
	c *ui.Context,
	entry *draftState,
	kind arena.Kind,
	disabled bool,
) {
	rows := entry.draft.Rows(kind)
	if entry.selected[kind] == nil {
		entry.selected[kind] = new(int)
	}
	selected := min(max(0, *entry.selected[kind]), max(0, len(rows)-1))
	*entry.selected[kind] = selected
	title := caption(kind)
	if kind.ClassList() || kind == arena.LinkUnits {
		title = locales.Label(string(recordKind(kind)))
	}
	var actions func()
	if kind.ClassList() {
		actions = func() {
			p.structure(c, entry, kind, disabled || entry.invalid())
		}
	}
	components.SectionHeader(
		c.Key("table-header"),
		fmt.Sprintf("%s (%d)", title, len(rows)),
		"",
		actions,
	)
	list := entry.lists[kind]
	if list == nil {
		list = &ui.ListState{}
		entry.lists[kind] = list
	}
	list.Selected = entry.selected[kind]
	list.Key = func(i int) any {
		return rows[i].Key
	}
	if len(rows) > 0 {
		indexTitle, indexWidth, indexAlign := "#", float32(54), ui.End
		if kind == arena.BaseWeapons {
			indexTitle, indexWidth, indexAlign = locales.WeaponType(), 100, ui.Start
		}
		table := ui.Table(c.Key("rows"), list, []ui.TableColumn{
			{
				ID:    "id",
				Title: indexTitle,
				Width: indexWidth,
				Align: indexAlign,
			},
			{
				ID:    "value",
				Title: locales.Label(string(recordKind(kind))),
			},
		}, len(rows), func(index, column int) {
			row := rows[index]
			if column == 0 {
				label := strconv.Itoa(index + 1)
				if row.WeaponType >= 0 {
					label = locales.Label(records.WeaponNames[row.WeaponType])
				}
				ui.Text(c, label).
					FontSize(components.FontCaption).
					SingleLine().
					FontFeatures("tnum")
				return
			}
			label := p.name(kind, row.Value)
			if !row.Editable {
				label = arenaMarkerLabel(kind, row.Value)
			}
			ui.Text(c, label).SingleLine()
		}).
			Height(min(float32(240), float32(len(rows)*28+32)))
		if kind == entry.draft.Kinds()[0] && !rows[selected].Editable {
			table.Bind(&entry.focus)
		}
	}
	if selected < len(rows) {
		row := rows[selected]
		if row.Editable {
			p.field(c, entry, kind, row, disabled)
		} else {
			ui.Text(c, arenaMarkerLabel(kind, row.Value)).
				FontSize(components.FontCaption).
				TextColor(c.Theme().TextMuted)
		}
	}
}

func arenaMarkerLabel(kind arena.Kind, value uint16) string {
	switch value {
	case 0x00:
		if kind == arena.BaseWeapons {
			return locales.ArenaMarkerNone()
		}
		return locales.ArenaMarkerEnd()
	case 0xFF:
		return locales.ArenaMarkerGroup()
	default:
		return fmt.Sprintf("%02X · %s", value, locales.ArenaReserved())
	}
}

func (p *Page) field(
	c *ui.Context,
	entry *draftState,
	kind arena.Kind,
	row arena.Row,
	disabled bool,
) {
	key := rowKey{kind, row.Key}
	field := entry.inputs[key]
	if field == nil {
		field = &valueInput{
			text: p.name(kind, row.Value),
		}
		entry.inputs[key] = field
	}
	var choices []string
	values := make(map[string]int)
	if kind == arena.LinkUnits {
		noneLabel := p.name(kind, 0)
		choices = append(choices, noneLabel)
		values[noneLabel] = 0
	}
	if table := p.state.Session.Records.Table(
		recordKind(kind),
	); table != nil &&
		table.Err == nil {
		for _, r := range table.Rows {
			if r.ID <= 0 || r.ID > 255 ||
				kind == arena.Upgrades && r.ID == 255 {
				continue
			}
			name := p.name(kind, uint16(r.ID))
			choices = append(choices, name)
			values[name] = r.ID
		}
	}
	ui.Column(c.Key(key)).Gap(4).Children(func() {
		ui.Textf(c, "%s #%d", locales.ArenaSelectedValue(), row.Index+1).
			FontSize(components.FontCaption).
			TextColor(c.Theme().TextMuted)
		ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
			control := components.TextDraft(
				p.state,
				ui.Autocomplete(c.Key("value"), &field.text, choices).
					Width(320).
					MaxWidthPercent(100).
					Label(caption(kind)+" / "+strconv.Itoa(row.Index+1)).
					Disabled(disabled).
					OnChange(func() {
						entry.plan = nil
						value, ok := values[field.text]
						if !ok {
							parsed, err := input.ParseInteger(field.text)
							if err != nil || parsed < 0 || parsed > 255 {
								field.invalid = true
								return
							}
							value = int(parsed)
						}
						entry.err = entry.draft.Set(kind, row.Index, value)
						field.invalid = entry.err != nil
					}),
			)
			if kind == entry.draft.Kinds()[0] {
				control.Bind(&entry.focus)
			}
			if field.invalid {
				control.Error(locales.ArenaValueHelp())
			}
			components.ReferenceLink(
				c,
				locales.OpenReference(p.name(kind, row.Value)),
				p.state.Busy || field.invalid || row.Value == 0 || row.Value > 255 ||
					p.openRecord == nil,
				func() {
					p.openRecord(recordKind(kind), int(row.Value))
				},
			)
		})
	})
}

func (p *Page) structure(
	c *ui.Context,
	entry *draftState,
	kind arena.Kind,
	disabled bool,
) {
	rows := entry.draft.Rows(kind)
	selected := min(max(0, *entry.selected[kind]), max(0, len(rows)-1))
	components.CrudBar(c.Key("structure"), disabled, components.CrudActions{
		Add: components.CrudAction{
			Label:    locales.ArenaAdd(),
			Disabled: len(rows) >= arena.MaxClasses,
			OnClick: func() {
				value := 1
				if len(rows) > 0 {
					value = int(rows[selected].Value)
				}
				entry.err = entry.draft.Insert(kind, len(rows), value)
				if entry.err == nil {
					*entry.selected[kind] = len(rows)
					entry.plan = nil
				}
			},
		},
		Duplicate: components.CrudAction{
			Label:    locales.ArenaCopy(),
			Disabled: len(rows) == 0 || len(rows) >= arena.MaxClasses,
			OnClick: func() {
				entry.err = entry.draft.Insert(
					kind,
					selected+1,
					int(rows[selected].Value),
				)
				if entry.err == nil {
					*entry.selected[kind] = selected + 1
					entry.plan = nil
				}
			},
		},
		MoveUp: components.CrudAction{
			Label:    locales.MoveUp(),
			Disabled: len(rows) == 0 || selected == 0,
			OnClick: func() {
				entry.err = entry.draft.Move(kind, selected, selected-1)
				if entry.err == nil {
					*entry.selected[kind] = selected - 1
					entry.plan = nil
				}
			},
		},
		MoveDown: components.CrudAction{
			Label:    locales.MoveDown(),
			Disabled: len(rows) == 0 || selected+1 >= len(rows),
			OnClick: func() {
				entry.err = entry.draft.Move(kind, selected, selected+1)
				if entry.err == nil {
					*entry.selected[kind] = selected + 1
					entry.plan = nil
				}
			},
		},
		Remove: components.CrudAction{
			Label:    locales.ArenaDelete(),
			Disabled: len(rows) == 0,
			OnClick: func() {
				entry.err = entry.draft.Delete(kind, selected)
				if entry.err == nil {
					delete(entry.inputs, rowKey{kind, rows[selected].Key})
					entry.plan = nil
				}
			},
		},
	})
}

func (p *Page) captureReviewNames(entry *draftState) {
	entry.reviewNames = make(map[arena.Kind]map[uint16]string)
	for _, change := range entry.plan.Changes() {
		names := make(map[uint16]string)
		for _, values := range [][]uint16{change.BeforeValues, change.AfterValues} {
			for _, value := range values {
				names[value] = p.name(change.Kind, value)
			}
		}
		entry.reviewNames[change.Kind] = names
	}
}

func (p *Page) preview(c *ui.Context, entry *draftState, reload func()) {
	plan := entry.plan
	components.ReviewSurface(c.Key("preview")).Children(func() {
		help := locales.ArenaApplyHelp()
		if entry.draft.Kinds()[0] == arena.BaseWeapons {
			help = locales.ArenaWeaponApplyHelp()
		}
		ui.Text(c, help).FontSize(components.FontCaption).TextColor(c.Theme().TextMuted)
		for _, change := range plan.Changes() {
			ui.Column(c.Key(change.Kind)).Gap(4).Children(func() {
				ui.Text(c, caption(change.Kind)).Bold()
				var changed []int
				for i := range max(len(change.BeforeValues), len(change.AfterValues)) {
					if i < len(change.BeforeValues) &&
						i < len(change.AfterValues) &&
						change.BeforeValues[i] == change.AfterValues[i] {
						continue
					}
					changed = append(changed, i)
				}
				ui.Table(c.Key("changes"), nil, []ui.TableColumn{
					{
						ID:    "index",
						Title: "#",
						Width: 54,
						Align: ui.End,
					},
					{
						ID:    "before",
						Title: locales.Before(),
					},
					{
						ID:    "after",
						Title: locales.After(),
					},
				}, len(changed), func(index, column int) {
					row := changed[index]
					if column == 0 {
						ui.Textf(c, "%d", row+1).
							FontSize(components.FontCaption).
							FontFeatures("tnum")
						return
					}
					values := change.BeforeValues
					if column == 2 {
						values = change.AfterValues
					}
					value := "—"
					if row < len(values) {
						value = entry.reviewNames[change.Kind][values[row]]
					}
					ui.Text(c, value).
						SingleLine().
						Tooltip(value)
				}).Height(min(float32(240), float32(len(changed)*28+32)))
				if len(change.Shared) > 0 {
					labels := make([]string, len(change.Shared))
					for i, kind := range change.Shared {
						labels[i] = caption(kind)
					}
					ui.Text(c, locales.ArenaShared()+strings.Join(labels, ", ")).
						FontSize(components.FontCaption)
				}
			})
		}
		ui.PrimaryButton(c, locales.ArenaApply()).
			AlignSelf(ui.Start).
			Disabled(p.state.Busy || entry.invalid() || !plan.Current(p.state.Session.Arena)).
			OnClick(func() {
				if p.state.Busy || entry.plan != plan ||
					!plan.Current(p.state.Session.Arena) {
					return
				}
				entry.err = p.state.Edit(
					func() error {
						return p.state.Session.Arena.Apply(plan)
					},
				)
				if entry.err == nil {
					reload()
					p.state.HistoryEpoch++
					p.state.Session.Refresh()
				}
			})
	})
}
