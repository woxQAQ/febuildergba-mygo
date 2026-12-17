// Package supports owns the native support relationship, dialog and affinity
// bonus panels.
package supports

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/game/support"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

const (
	supportRelationshipsSection = iota
	supportDialoguesSection
	supportBonusesSection
)

type dialogueState struct {
	draft    *support.TalkDraft
	original []support.Talk
	plan     *support.Plan
	err      error
	editText *dialogueTextNavigation
}

type Page struct {
	section     int
	sections    ui.Element
	bonuses     *bonusState
	state       *editor.State
	openUnit    func(int)
	openText    func(uint16)
	relSidebar  components.Sidebar
	relQuery    string
	relSelected int
	relList     binding.Cursor
	relRows     []records.Row
	relations   map[int]*relationState
	thumbnails  components.Thumbnails
	sidebar     components.Sidebar
	query       string
	unit        int
	partner     int
	selected    int
	list        binding.Cursor
	rows        []support.Talk
	entry       *dialogueState
	rank        int
	content     components.DialogueContent
	choice      *dialogueTextChoice
}

func thumbnailSources(state *editor.State) components.ThumbnailSources {
	if state.Session == nil {
		return components.ThumbnailSources{}
	}
	return components.ThumbnailSources{
		Records:   state.Session.Records,
		Portraits: state.Session.Portraits,
		Sprites:   state.Session.Sprites,
	}
}

func New(
	state *editor.State,
	character func(int),
	text func(uint16),
) *Page {
	return &Page{
		state:    state,
		openUnit: character,
		openText: text,
	}
}

func (p *Page) Reset() {
	state, character, text, sidebar, relSidebar := p.state, p.openUnit, p.openText, p.sidebar, p.relSidebar
	*p = *New(state, character, text)
	p.sidebar, p.relSidebar = sidebar, relSidebar
}

func (p *Page) OpenUnit(unit int) {
	p.section = supportRelationshipsSection
	p.relQuery = ""
	rows := p.relationshipUnits()
	p.relRows = rows
	p.relList = binding.Cursor{}
	if unit == 0 {
		if len(rows) > 0 {
			p.relSelected = 0
			p.relList.ScrollTo(0, style.Center)
		}
		return
	}
	for i, row := range rows {
		if row.ID == unit {
			p.relSelected = i
			p.relList.ScrollTo(i, style.Center)
			return
		}
	}
}

func (p *Page) OpenPair(unit, partner int) {
	p.choice = nil
	if p.entry != nil {
		p.entry.editText = nil
	}
	p.section = supportDialoguesSection
	p.unit, p.partner, p.query = unit, partner, ""
	p.selected = 0
	p.rows = nil
	p.list = binding.Cursor{}
}

func (p *Page) OpenTalk(index int, field string) {
	p.OpenPair(0, 0)
	p.rank = max(
		0,
		slices.Index([]string{"support_c", "support_b", "support_a"}, field),
	)
	p.query = fmt.Sprintf("#%03X", index)
}

// NavState reports the active support tab, selected unit or dialog pair and
// rank for workspace breadcrumbs and Back/Forward history.
func (p *Page) NavState() components.NavState {
	switch p.section {
	case supportRelationshipsSection:
		crumbs := []components.NavCrumb{
			{
				Label: locales.SupportRelationships(),
				OnClick: func() {
					p.relQuery = ""
				},
			},
		}
		rows := p.relRows
		if len(rows) == 0 && p.state.Session != nil {
			rows = p.relationshipUnits()
		}
		if p.relSelected < 0 || p.relSelected >= len(rows) {
			return components.NavState{
				Key:    "relationships",
				Crumbs: crumbs,
				Restore: func() {
					p.section = supportRelationshipsSection
				},
			}
		}
		row := rows[p.relSelected]
		label := fmt.Sprintf("%02X · %s", row.ID, row.Name)
		if strings.TrimSpace(row.Name) == "" {
			label = fmt.Sprintf("%02X", row.ID)
		}
		crumbs = append(crumbs, components.NavCrumb{
			Label: label,
		})
		unitID := row.ID
		return components.NavState{
			Key:    fmt.Sprintf("rel/%d", unitID),
			Crumbs: crumbs,
			Restore: func() {
				p.OpenUnit(unitID)
			},
		}
	case supportBonusesSection:
		return components.NavState{
			Key: "bonuses",
			Crumbs: []components.NavCrumb{
				{
					Label: locales.SupportBonuses(),
				},
			},
			Restore: func() {
				p.section = supportBonusesSection
			},
		}
	}
	crumbs := []components.NavCrumb{
		{
			Label: locales.SupportDialogues(),
			OnClick: func() {
				p.OpenPair(0, 0)
			},
		},
	}
	if p.selected < 0 || p.selected >= len(p.rows) {
		return components.NavState{
			Key:    "dialogs",
			Crumbs: crumbs,
			Restore: func() {
				p.section = supportDialoguesSection
			},
		}
	}
	row := p.rows[p.selected]
	rank := min(max(0, p.rank), 2)
	rankLabels := [3]string{
		locales.SupportC(),
		locales.SupportB(),
		locales.SupportA(),
	}
	pairLabel := fmt.Sprintf(
		"%s / %s",
		p.name(int(row.Unit)),
		p.name(int(row.Partner)),
	)
	crumbs = append(crumbs,
		components.NavCrumb{
			Label: pairLabel,
			OnClick: func() {
				p.rank = 0
			},
		},
		components.NavCrumb{
			Label: rankLabels[rank],
		},
	)
	talkIdx := row.Index
	return components.NavState{
		Key:    fmt.Sprintf("talk/%d/%d", talkIdx, rank),
		Crumbs: crumbs,
		Restore: func() {
			p.section = supportDialoguesSection
			p.unit, p.partner, p.query = 0, 0, ""
			p.rank = rank
			if entry := p.draft(); entry.draft != nil {
				for i, r := range entry.draft.Talks() {
					if r.Index == talkIdx {
						p.selected = i
						p.list.ScrollTo(i, style.Center)
						break
					}
				}
			}
		},
	}
}

func (p *Page) draft() *dialogueState {
	e := p.entry
	if e != nil && e.draft != nil &&
		!e.draft.Current(p.state.Session.Supports) &&
		!e.draft.Modified() {
		e = nil
	}
	if e == nil {
		e = &dialogueState{}
		e.draft, e.err = p.state.Session.Supports.NewTalkDraft()
		if e.draft != nil {
			e.original = e.draft.Talks()
		}
		p.entry = e
	}
	return e
}

func (p *Page) name(id int) string {
	if table := p.state.Session.Records.Table(
		records.Units,
	); table != nil &&
		table.Err == nil {
		for _, row := range table.Rows {
			if row.ID == id {
				return row.Name
			}
		}
	}
	return ""
}

func (p *Page) talkCaption(row support.Talk) string {
	return fmt.Sprintf(
		"%03X · %02X %s / %02X %s",
		row.Index,
		row.Unit,
		p.name(int(row.Unit)),
		row.Partner,
		p.name(int(row.Partner)),
	)
}

func (p *Page) View() {
	ui.Column().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
		binding.Tabs(&p.section, locales.SupportRelationships(),
			locales.SupportDialogues(),
			locales.SupportBonuses(),
		).Key("support-section").
			Ref(&p.sections).
			Style(style.NoShrink(true)).
			Disabled(p.state.Busy)
		ui.Column().
			Key(p.section).
			Style(style.Grow(1), style.MinHeight(0)).
			Children(func() {
				switch p.section {
				case supportRelationshipsSection:
					p.relationshipView()
				case supportBonusesSection:
					p.bonusView()
				default:
					p.dialogView()
				}
			})
	})
}

func (p *Page) dialogView() {
	entry := p.draft()
	if entry.draft == nil {
		ui.Column().Style(style.Padding(16), style.Gap(8)).Children(func() {
			ui.Text(components.ErrorText(entry.err)).
				Style(style.TextColor(style.Palette.Danger))
			ui.Button(locales.QuoteReload()).
				Disabled(p.state.Busy).
				OnClick(binding.Action(func() {
					p.entry = nil
				}))
		})
		return
	}
	previous := -1
	if p.selected >= 0 && p.selected < len(p.rows) {
		previous = p.rows[p.selected].Index
	}
	p.rows = nil
	query := strings.ToLower(strings.TrimSpace(p.query))
	id, idErr := strconv.ParseUint(strings.TrimPrefix(query, "0x"), 16, 16)
	index, indexErr := strconv.ParseUint(strings.TrimPrefix(query, "#"), 16, 16)
	for _, row := range entry.draft.Talks() {
		if p.unit != 0 && int(row.Unit) != p.unit &&
			int(row.Partner) != p.unit {
			continue
		}
		if p.partner != 0 && int(row.Unit) != p.partner &&
			int(row.Partner) != p.partner {
			continue
		}
		matches := query == "" ||
			strings.Contains(
				strings.ToLower(
					p.name(int(row.Unit))+" "+p.name(int(row.Partner)),
				),
				query,
			) ||
			idErr == nil &&
				(id == uint64(row.Unit) || id == uint64(row.Partner))
		if strings.HasPrefix(query, "#") {
			matches = indexErr == nil && int(index) == row.Index
		}
		if matches {
			p.rows = append(p.rows, row)
		}
	}
	p.selected = min(max(0, p.selected), len(p.rows)-1)
	for i, row := range p.rows {
		if row.Index == previous {
			p.selected = i
		}
	}
	stale := !entry.draft.Current(p.state.Session.Supports)
	p.sidebar.Render(p.state, components.SidebarWide, func() {
		ui.Column().
			Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(12), style.Gap(8)).
			Children(func() {
				components.TextDraft(
					p.state,
					binding.Text(&p.query, ui.SearchField).
						Placeholder(locales.SupportSearch()).Key("search").
						Label(locales.SupportSearch()).
						Disabled(p.state.Busy),
				)
				if p.unit != 0 {
					caption := fmt.Sprintf("%02X %s", p.unit, p.name(p.unit))
					if p.partner != 0 {
						caption += fmt.Sprintf(
							" / %02X %s",
							p.partner,
							p.name(p.partner),
						)
					}
					ui.Text(caption).
						Style(style.FontSize(components.FontCaption))
					ui.Button(locales.SupportAllDialogues()).
						OnClick(binding.Action(func() {
							p.OpenPair(0, 0)
						}))
				}
				p.list.Selected = &p.selected
				p.list.Key = func(i int) any {
					return p.rows[i].Index
				}
				binding.Table(&p.list, []ui.TableColumn{
					{
						ID:    "pair",
						Title: locales.SupportDialogues(),
					},
				}, len(p.rows), func(row, _ int) {
					r := p.rows[row]
					caption := p.talkCaption(r)
					if r.Texts != entry.original[r.Index].Texts {
						caption += " *"
					}
					ui.Text(caption).
						Style(style.SingleLine(true)).
						Tooltip(caption)
				}).
					Style(style.Grow(1)).
					Disabled(p.state.Busy)
				components.RecordCount(len(p.rows))
			})
	}, func() {
		if p.selected < 0 || p.selected >= len(p.rows) {
			components.EmptyPane(locales.SupportNoDialogue())
			return
		}
		binding.ScrollView(entry).
			Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(16), style.Gap(12)).
			Children(func() {
				if stale {
					components.StaleBanner(
						locales.SupportStale(),
					)
				}
				row := p.rows[p.selected]
				ui.Column().
					Key(row.Index).
					Style(style.Gap(12)).
					Children(func() {
						p.detail(entry, row, stale)
					})
				components.InlineError(entry.err)
				p.actions(entry, stale)
			})
	})
	p.textChoiceView()
}

func (p *Page) detail(
	entry *dialogueState,
	row support.Talk,
	stale bool,
) {
	components.PageHeader(components.PageHeaderOptions{
		ID: fmt.Sprintf("#%03X", row.Index),
		Title: fmt.Sprintf(
			"%s / %s",
			p.name(int(row.Unit)),
			p.name(int(row.Partner)),
		),
		Help: locales.SupportDialogueHelp(),
		Actions: func() {
			for _, id := range []uint16{row.Unit, row.Partner} {
				label := fmt.Sprintf("%02X %s", id, p.name(int(id)))
				ui.Button("").Key(id).
					Label(label).
					Tooltip(locales.SupportOpenUnit()).
					Disabled(p.state.Busy || id == 0 || id > 255).
					OnClick(binding.Action(func() {
						p.OpenUnit(int(id))
					})).
					Children(func() {
						ui.Row().
							Style(style.Gap(4), style.Align(style.Center)).
							Children(func() {
								ui.Text(label).Style(style.SingleLine(true))
								ui.Icon(icons.Lucide.ArrowUpRight()).
									Style(style.Width(14), style.Height(14), style.NoShrink(true))
							})
					})
			}
		},
	})
	binding.Tabs(&p.rank, locales.SupportC(), locales.SupportB(), locales.SupportA()).
		Key("rank").
		Disabled(p.state.Busy)
	target := dialogueTextTarget{
		entry: entry,
		index: row.Index,
		rank:  p.rank,
	}
	actions := components.DialogueActions{
		Choose: func() {
			p.chooseDialogueText(target)
		},
	}
	if p.openText != nil {
		actions.Edit = func() {
			p.editDialogueText(target)
		}
	}
	if entry.draft.Modified() {
		actions.EditLabel = locales.QuoteApplyThenEdit()
	}
	p.content.Render(
		p.state,
		row.Texts[p.rank],
		stale,
		"",
		actions,
	)
}

func (p *Page) actions(entry *dialogueState, stale bool) {
	p.checkTextNavigation(entry, stale)
	if !entry.draft.Modified() && !stale && entry.err == nil {
		return
	}
	ui.Row().Style(style.Wrap(true), style.Gap(8)).Children(func() {
		ui.Button(locales.SupportPreview()).
			Disabled(p.state.Busy || stale || !entry.draft.Modified()).
			OnClick(binding.Action(func() {
				entry.editText = nil
				entry.plan, entry.err = p.state.Session.Supports.PlanTalks(
					entry.draft,
				)
				p.state.Report("editor.operation", entry.err)
			}))
		label := locales.QuoteReload()
		if entry.draft.Modified() {
			label = locales.DeployReload()
		}
		ui.Button(label).
			Disabled(p.state.Busy).
			OnClick(binding.Action(func() {
				p.entry = nil
			}))
	})
	if entry.plan == nil {
		return
	}
	components.ReviewSurface().Children(func() {
		for _, row := range entry.draft.Talks() {
			if row.Texts == entry.original[row.Index].Texts {
				continue
			}
			ui.Text(p.talkCaption(row)).Style(style.FontWeight(style.Bold))
			for rank, id := range row.Texts {
				before := entry.original[row.Index].Texts[rank]
				if before != id {
					ui.Textf("%s: %04X → %04X", []string{
						locales.SupportC(),
						locales.SupportB(),
						locales.SupportA(),
					}[rank], before, id).
						Style(style.FontSize(components.FontCaption))
				}
			}
		}
		ui.Text(locales.SupportTalkApplyHelp()).
			Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
		label := locales.SupportApply()
		if entry.editText != nil {
			label = locales.QuoteApplyAndEdit()
		}
		ui.Row().
			Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).
			Children(func() {
				ui.PrimaryButton(label).
					Disabled(p.state.Busy || stale || !entry.plan.Current(p.state.Session.Supports)).
					OnClick(binding.Action(func() {
						next := entry.editText
						entry.err = p.state.ApplyDraft(
							func() error {
								return p.state.Session.Supports.Apply(
									entry.plan,
								)
							},
						)
						if entry.err == nil {
							p.entry = nil

							p.state.Session.Refresh()
							if next != nil && p.openText != nil {
								p.openText(next.id)
							}
						}
					}))
				ui.Button(locales.Cancel()).
					Disabled(p.state.Busy).
					OnClick(binding.Action(func() {
						entry.plan, entry.editText = nil, nil
					}))
			})
	})
}
