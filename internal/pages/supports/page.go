// Package supports owns the native support dialog and affinity bonus panels.
package supports

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/game/support"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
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
	sections    ui.Handle
	bonuses     *bonusState
	state       *editor.State
	openSupport func(int)
	openText    func(uint16)
	sidebar     components.Sidebar
	query       string
	unit        int
	partner     int
	selected    int
	list        ui.ListState
	rows        []support.Talk
	entry       *dialogueState
	rank        int
	content     components.DialogueContent
	choice      *dialogueTextChoice
}

func New(
	state *editor.State,
	character func(int),
	text func(uint16),
) *Page {
	return &Page{
		state:       state,
		openSupport: character,
		openText:    text,
	}
}

func (p *Page) Reset() {
	state, character, text, sidebar := p.state, p.openSupport, p.openText, p.sidebar
	*p = *New(state, character, text)
	p.sidebar = sidebar
}

func (p *Page) OpenPair(unit, partner int) {
	p.choice = nil
	if p.entry != nil {
		p.entry.editText = nil
	}
	p.section = 0
	p.unit, p.partner, p.query = unit, partner, ""
	p.selected = 0
	p.rows = nil
	p.list = ui.ListState{}
}

func (p *Page) OpenTalk(index int, field string) {
	p.OpenPair(0, 0)
	p.rank = max(
		0,
		slices.Index([]string{"support_c", "support_b", "support_a"}, field),
	)
	p.query = fmt.Sprintf("#%03X", index)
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

func (p *Page) View(c *ui.Context) {
	ui.Column(c).Grow(1).MinHeight(0).Children(func() {
		ui.Tabs(c.Key("support-section"), &p.section, locales.SupportDialogues(), locales.SupportBonuses()).
			Bind(&p.sections).
			Shrink(0).
			Disabled(p.state.Busy)
		ui.Column(c.Key(p.section)).Grow(1).MinHeight(0).Children(func() {
			if p.section == 1 {
				p.bonusView(c)
			} else {
				p.dialogView(c)
			}
		})
	})
}

func (p *Page) dialogView(c *ui.Context) {
	entry := p.draft()
	if entry.draft == nil {
		ui.Column(c).Padding(16).Gap(8).Children(func() {
			ui.Text(c, components.ErrorText(entry.err)).
				TextColor(c.Theme().Danger)
			ui.Button(c, locales.QuoteReload()).
				Disabled(p.state.Busy).
				OnClick(func() {
					p.entry = nil
				})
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
	p.sidebar.Render(c, p.state, 280, func() {
		ui.Column(c).Fill().Padding(12).Gap(8).Children(func() {
			components.TextDraft(
				p.state,
				ui.SearchField(c.Key("search"), &p.query).
					Label(locales.SupportSearch()).
					Placeholder(locales.SupportSearch()).Disabled(p.state.Busy),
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
				ui.Text(c, caption).FontSize(components.FontCaption)
				ui.Button(c, locales.SupportAllDialogues()).
					OnClick(func() {
						p.OpenPair(0, 0)
					})
			}
			p.list.Selected = &p.selected
			p.list.Key = func(i int) any {
				return p.rows[i].Index
			}
			ui.Table(c, &p.list, []ui.TableColumn{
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
				ui.Text(c, caption).SingleLine().Tooltip(caption)
			}).
				Grow(1).
				Disabled(p.state.Busy)
			components.RecordCount(c, len(p.rows))
		})
	}, func() {
		if p.selected < 0 || p.selected >= len(p.rows) {
			components.EmptyPane(c, locales.SupportNoDialogue())
			return
		}
		ui.Scroll(c.Key(entry)).Fill().Padding(16).Gap(12).Children(func() {
			if stale {
				components.NoticeBanner(
					c.Key("stale"),
					c.Theme().Danger,
					locales.SupportStale(),
				)
			}
			row := p.rows[p.selected]
			ui.Column(c.Key(row.Index)).Gap(12).Children(func() {
				p.detail(c, entry, row, stale)
			})
			if entry.err != nil {
				ui.Text(c, components.ErrorText(entry.err)).
					TextColor(c.Theme().Danger)
			}
			p.actions(c, entry, stale)
		})
	})
	p.textChoiceView(c)
}

func (p *Page) detail(
	c *ui.Context,
	entry *dialogueState,
	row support.Talk,
	stale bool,
) {
	t := c.Theme()
	ui.Column(c.Key("support-header")).
		Gap(6).
		Padding(0, 0, 10, 0).
		BorderWidth(0, 0, 1, 0).
		BorderColor(t.Border).
		Children(func() {
			ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Textf(c, "#%03X", row.Index).
					FontSize(components.FontCaption).
					FontFeatures("tnum").
					TextColor(t.TextMuted)
				ui.Textf(
					c,
					"%s / %s",
					p.name(int(row.Unit)),
					p.name(int(row.Partner)),
				).
					FontSize(components.FontSectionTitle).
					Bold().
					Role(ui.RoleHeading).
					Level(1)
				ui.Box(c).Grow(1)
				for _, id := range []uint16{row.Unit, row.Partner} {
					ui.Button(c.Key(id), fmt.Sprintf("%02X %s ↗", id, p.name(int(id)))).
						Tooltip(locales.SupportOpenUnit()).
						Disabled(p.state.Busy || id == 0 || id > 255 || p.openSupport == nil).
						OnClick(func() {
							p.openSupport(int(id))
						})
				}
			})
			ui.Text(c, locales.SupportDialogueHelp()).
				FontSize(components.FontCaption).
				TextColor(t.TextMuted)
		})
	ui.Tabs(c.Key("rank"), &p.rank, locales.SupportC(), locales.SupportB(), locales.SupportA()).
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
		c.Key("text"),
		p.state,
		row.Texts[p.rank],
		stale,
		"",
		actions,
	)
}

func (p *Page) actions(c *ui.Context, entry *dialogueState, stale bool) {
	p.checkTextNavigation(entry, stale)
	if !entry.draft.Modified() && !stale && entry.err == nil {
		return
	}
	ui.Row(c).Wrap().Gap(8).Children(func() {
		ui.Button(c, locales.SupportPreview()).
			Disabled(p.state.Busy || stale || !entry.draft.Modified()).
			OnClick(func() {
				entry.editText = nil
				entry.plan, entry.err = p.state.Session.Supports.PlanTalks(
					entry.draft,
				)
				p.state.Report("editor.operation", entry.err)
			})
		label := locales.QuoteReload()
		if entry.draft.Modified() {
			label = locales.DeployReload()
		}
		ui.Button(c, label).
			Disabled(p.state.Busy).
			OnClick(func() {
				p.entry = nil
			})
	})
	if entry.plan == nil {
		return
	}
	components.ReviewSurface(c.Key("preview")).Children(func() {
		for _, row := range entry.draft.Talks() {
			if row.Texts == entry.original[row.Index].Texts {
				continue
			}
			ui.Text(c, p.talkCaption(row)).Bold()
			for rank, id := range row.Texts {
				before := entry.original[row.Index].Texts[rank]
				if before != id {
					ui.Textf(c, "%s: %04X → %04X", []string{
						locales.SupportC(),
						locales.SupportB(),
						locales.SupportA(),
					}[rank], before, id).
						FontSize(components.FontCaption)
				}
			}
		}
		ui.Text(c, locales.SupportTalkApplyHelp()).
			FontSize(components.FontCaption).
			TextColor(c.Theme().TextMuted)
		label := locales.SupportApply()
		if entry.editText != nil {
			label = locales.QuoteApplyAndEdit()
		}
		ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.PrimaryButton(c, label).
				Disabled(p.state.Busy || stale || !entry.plan.Current(p.state.Session.Supports)).
				OnClick(func() {
					next := entry.editText
					entry.err = p.state.Edit(
						func() error {
							return p.state.Session.Supports.Apply(entry.plan)
						},
					)
					if entry.err == nil {
						p.entry = nil
						p.state.HistoryEpoch++
						p.state.Session.Refresh()
						if next != nil && p.openText != nil {
							p.openText(next.id)
						}
					}
				})
			ui.Button(c, locales.Cancel()).
				Disabled(p.state.Busy).
				OnClick(func() {
					entry.plan, entry.editText = nil, nil
				})
		})
	})
}
