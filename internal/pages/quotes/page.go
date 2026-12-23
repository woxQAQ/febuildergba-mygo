// Package quotes owns drafts for native battle and defeat dialog tables.
package quotes

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/quote"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/input"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

type (
	fieldKey struct {
		row   uint64
		field string
	}
	valueInput struct {
		reference components.TextReferenceState
		text      string
		invalid   bool
	}
	tableState struct {
		draft    *quote.Draft
		preview  *quote.Plan
		err      error
		inputs   map[fieldKey]*valueInput
		rows     []quote.Entry
		filtered []int
		selected int
		list     binding.Cursor
		scripts  map[uint64]bool
		editText *textNavigation
	}
)

func (entry *tableState) invalid() bool {
	for _, row := range entry.rows {
		for key, input := range entry.inputs {
			if key.row == row.ID && input.invalid {
				return true
			}
		}
	}
	return false
}

func (entry *tableState) index() int {
	if entry.selected < 0 || entry.selected >= len(entry.filtered) {
		return -1
	}
	return entry.filtered[entry.selected]
}

type Page struct {
	state          *editor.State
	openRecord     func(records.Kind, int)
	openText       func(uint16)
	openScript     func(quote.Kind, int, int)
	sidebar        components.Sidebar
	category       int
	categoryChoice string
	query          string
	filterUnit     int
	tables         []quote.Table
	drafts         map[quote.Kind]*tableState
	thumbnails     components.Thumbnails
	battleScope    int
	scopeChoice    string
	dialog         components.DialogueContent
	textChoice     *dialogueTextChoice
}

func New(
	state *editor.State,
	openRecord func(records.Kind, int),
	openText func(uint16),
	openScript func(quote.Kind, int, int),
) *Page {
	return &Page{
		state:      state,
		openRecord: openRecord,
		openText:   openText,
		openScript: openScript,
		drafts:     make(map[quote.Kind]*tableState),
	}
}

// thumbnailSources names the editors a thumbnail row reads. The component holds
// no session, so each call passes the current one.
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

func (p *Page) Reset() {
	state, record, text, script, sidebar := p.state, p.openRecord, p.openText, p.openScript, p.sidebar
	*p = *New(state, record, text, script)
	p.sidebar = sidebar
}

// NavState reports the selected quote table and entry for workspace breadcrumbs
// and Back/Forward history.
func (p *Page) NavState() components.NavState {
	if len(p.tables) == 0 || p.category < 0 || p.category >= len(p.tables) {
		return components.NavState{}
	}
	table := p.tables[p.category]
	kind := table.Kind
	crumbs := []components.NavCrumb{
		{
			Label: p.tableLabel(kind),
			OnClick: func() {
				p.filterUnit = 0
				p.query = ""
			},
		},
	}
	entry := p.drafts[kind]
	if entry == nil || entry.draft == nil {
		return components.NavState{
			Key:    fmt.Sprintf("table/%s", kind),
			Crumbs: crumbs,
			Restore: func() {
				p.Open(kind, 0)
			},
		}
	}
	idx := entry.index()
	if idx < 0 || idx >= len(entry.rows) {
		return components.NavState{
			Key:    fmt.Sprintf("table/%s", kind),
			Crumbs: crumbs,
			Restore: func() {
				p.Open(kind, 0)
			},
		}
	}
	crumbs = append(crumbs, components.NavCrumb{
		Label: p.caption(entry, idx),
	})
	return components.NavState{
		Key:    fmt.Sprintf("quote/%s/%d", kind, idx),
		Crumbs: crumbs,
		Restore: func() {
			p.Open(kind, idx)
		},
	}
}

func (p *Page) Open(kind quote.Kind, index int) {
	p.battleScope, p.scopeChoice = 0, ""
	p.filterUnit = 0
	p.refreshTables()
	for i, table := range p.tables {
		if table.Kind == kind {
			p.category = i
			p.categoryChoice = ""
			p.query = ""
			entry := p.draft(table)
			entry.selected = index
			entry.filtered = nil
			if entry.draft != nil {
				for position, row := range entry.draft.Entries() {
					if index >= 0 && row.ID == uint64(index)+1 {
						entry.selected = position
						break
					}
				}
			}
			physical := entry.selected
			p.selectIndex(entry, physical)
			return
		}
	}
}

// OpenUnit selects a quote table and filters its list to entries involving unitID.
func (p *Page) OpenUnit(kind quote.Kind, unitID int) {
	p.battleScope, p.scopeChoice = 0, ""
	p.query = ""
	p.filterUnit = unitID
	p.refreshTables()
	target := -1
	for i, table := range p.tables {
		if table.Kind == kind {
			target = i
			break
		}
		if target < 0 && defeatTable(table.Kind) == defeatTable(kind) {
			target = i
		}
	}
	if target < 0 && len(p.tables) > 0 {
		target = 0
	}
	if target < 0 {
		return
	}
	p.category = target
	p.categoryChoice = ""
	entry := p.draft(p.tables[target])
	entry.selected = 0
	entry.filtered = nil
	entry.list = binding.Cursor{}
	p.filter(entry)
	if len(entry.filtered) > 0 {
		entry.list.ScrollTo(0, style.Center)
	}
}

func (p *Page) draft(table quote.Table) *tableState {
	entry := p.drafts[table.Kind]
	var selected uint64
	if entry != nil && entry.draft != nil &&
		!entry.draft.Current(p.state.Session.Quotes) &&
		!entry.draft.Modified() &&
		!entry.invalid() {
		if index := entry.index(); index >= 0 {
			selected = entry.rows[index].ID
		}
		entry = nil
	}
	if entry == nil || entry.draft == nil && table.Err == nil {
		entry = &tableState{
			selected: 0,
			inputs:   make(map[fieldKey]*valueInput),
			scripts:  make(map[uint64]bool),
		}
		entry.draft, entry.err = p.state.Session.Quotes.NewDraft(table.Kind)
		p.drafts[table.Kind] = entry
		if selected != 0 && entry.draft != nil {
			for index, row := range entry.draft.Entries() {
				if row.ID == selected {
					p.selectIndex(entry, index)
					break
				}
			}
		}
	}
	return entry
}

func (p *Page) name(kind records.Kind, id uint32) string {
	if table := p.state.Session.Records.Table(
		kind,
	); table != nil &&
		table.Err == nil {
		for _, row := range table.Rows {
			if row.ID == int(id) {
				return row.Name
			}
		}
	}
	return ""
}

func (p *Page) caption(entry *tableState, index int) string {
	id, _ := entry.draft.Value(index, quote.Unit)
	caption := p.unitName(id)
	if other, err := entry.draft.Value(index, quote.Opponent); err == nil {
		caption += " ↔ " + p.unitName(other)
	}
	return caption
}

func (p *Page) unitName(id uint32) string {
	if id == 0 {
		return locales.QuoteUnspecifiedSide()
	}
	if name := p.name(records.Units, id); name != "" {
		return name
	}
	return locales.QuoteUnknownUnit()
}

func (p *Page) filter(entry *tableState) {
	if entry.draft == nil {
		return
	}
	var selected uint64
	if index := entry.index(); index >= 0 && index < len(entry.rows) {
		selected = entry.rows[index].ID
	}
	entry.rows = entry.draft.Entries()
	entry.filtered = nil
	query := strings.ToLower(strings.TrimSpace(p.query))
	id, idErr := strconv.ParseUint(strings.TrimPrefix(query, "0x"), 16, 32)
	for i := range entry.rows {
		if p.filterUnit > 0 {
			unit, unitErr := entry.draft.Value(i, quote.Unit)
			opponent, oppErr := entry.draft.Value(i, quote.Opponent)
			matchedUnit := unitErr == nil && int(unit) == p.filterUnit ||
				oppErr == nil && int(opponent) == p.filterUnit
			if !matchedUnit {
				continue
			}
		}
		matches := query == "" ||
			strings.Contains(strings.ToLower(p.caption(entry, i)), query) ||
			idErr == nil && id == uint64(i)
		for _, field := range []string{quote.Unit, quote.Opponent, quote.Text, quote.FinalText} {
			value, err := entry.draft.Value(i, field)
			matches = matches ||
				idErr == nil && err == nil && uint64(value) == id
		}
		if matches && p.matchesBattle(entry, i) {
			entry.filtered = append(entry.filtered, i)
		}
	}
	entry.selected = min(max(0, entry.selected), len(entry.filtered)-1)
	for i, index := range entry.filtered {
		if entry.rows[index].ID == selected {
			entry.selected = i
			break
		}
	}
}

func (p *Page) View() {
	p.refreshTables()
	if len(p.tables) == 0 {
		return
	}
	p.category = max(0, min(p.category, len(p.tables)-1))
	table := p.tables[p.category]
	entry := p.draft(table)
	p.filter(entry)
	p.sidebar.Render(
		p.state,
		components.SidebarWide,
		func() {
			p.navigation(entry)
		},
		func() {
			p.detail(table, entry)
		},
	)
	p.textChoiceView()
}

func (p *Page) navigation(entry *tableState) {
	ui.Column().
		Key("navigation").
		Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(12), style.Gap(8)).
		Children(func() {
			labels := make([]string, len(p.tables))
			for i, table := range p.tables {
				labels[i] = p.tableLabel(table.Kind)
			}
			if !slices.Contains(labels, p.categoryChoice) {
				p.categoryChoice = labels[p.category]
			}
			if len(p.tables) > 1 {
				binding.Choice(&p.categoryChoice, labels).
					Label(locales.QuoteTable()).
					Disabled(p.state.Busy).
					OnChange(func() {
						if index := slices.Index(
							labels,
							p.categoryChoice,
						); index >= 0 {
							p.category = index
							p.query = ""
						}
					})
			}
			p.battleFilter(entry)
			components.TextDraft(
				p.state,
				binding.Text(&p.query, ui.SearchField).
					Placeholder(locales.QuoteSearch()).Key("quote-search").
					Label(locales.QuoteSearch()).
					Tooltip(locales.QuoteSearchHelp()).
					Disabled(p.state.Busy),
			)
			if p.filterUnit > 0 && p.filterUnit <= 255 {
				unitID := uint32(
					p.filterUnit,
				) // #nosec G115 -- Character IDs are bounded above.
				ui.Row().Key("unit-filter").
					Style(style.Gap(6), style.Align(style.Center)).
					Children(func() {
						ui.Textf("%02X · %s", p.filterUnit, p.unitName(unitID)).
							Style(style.FontSize(components.FontCaption), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
						ui.Button(locales.QuoteAllEntries()).
							Style(style.Height(24)).
							Disabled(p.state.Busy).
							OnClick(binding.Action(func() {
								p.filterUnit = 0
							}))
					})
			}
			entry.list.Selected = &entry.selected
			entry.list.Key = func(index int) any {
				return entry.rows[entry.filtered[index]].ID
			}
			canEditList := entry.draft != nil && !p.state.Busy &&
				entry.draft.Current(p.state.Session.Quotes)
			if canEditList {
				entry.list.Reorder = func(moved []int, to int) {
					from, dst, ok := binding.ReorderIndex(moved, to, len(entry.filtered))
					if !ok {
						return
					}
					srcIdx := entry.filtered[from]
					dstIdx := entry.filtered[dst]
					p.state.SetErr(entry.draft.Move(srcIdx, dstIdx))
					if p.state.Err == nil {
						entry.preview = nil
						entry.selected = dst
					}
				}
			} else {
				entry.list.Reorder = nil
			}
			entry.list.CellMenu = func(menu *ui.Menu, row, _ int) {
				if !canEditList || row < 0 || row >= len(entry.filtered) {
					return
				}
				idx := entry.filtered[row]
				menu.Item(locales.QuoteCopy()).
					Disabled(entry.invalid() || len(entry.rows) >= quote.MaxEntries).
					OnClick(binding.Action(func() {
						p.state.SetErr(entry.draft.Duplicate(idx))
						if p.state.Err == nil {
							entry.preview = nil
							p.query = ""
							p.selectIndex(entry, idx+1)
						}
					}))
				menu.Item(locales.QuoteDelete()).
					OnClick(binding.Action(func() {
						p.state.SetErr(entry.draft.Remove(idx))
						if p.state.Err == nil {
							entry.preview = nil
							entry.filtered = nil
							entry.rows = entry.draft.Entries()
							entry.list = binding.Cursor{}
						}
					}))
			}
			list := binding.Table(&entry.list, []ui.TableColumn{
				{
					ID:    "quote",
					Title: locales.QuoteRecords(),
				},
			}, len(entry.filtered), func(row, _ int) {
				p.listRow(entry, entry.filtered[row])
			}).Key(entry).
				Label(locales.QuoteRecords()).
				Disabled(p.state.Busy)
			list.Style(style.Grow(1))
			// Keyed lists can clear selection when a deleted row disappears.
			entry.selected = min(max(0, entry.selected), len(entry.filtered)-1)
			if entry.draft != nil {
				ui.Row().Key("list-actions").
					Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).
					Children(func() {
						p.structure(
							entry,
							p.state.Busy ||
								!entry.draft.Current(p.state.Session.Quotes),
						)
						ui.Box().Style(style.Grow(1))
						components.RecordCount(len(entry.filtered))
					})
			}
			if len(entry.filtered) == 0 {
				ui.Text(locales.QuoteNoMatches()).
					Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
			}
		})
}

func (p *Page) detail(table quote.Table, entry *tableState) {
	if !defeatTable(table.Kind) {
		p.battleDetail(table, entry)
		return
	}
	state, s := p.state, p.state.Session
	stale := entry.draft == nil || !entry.draft.Current(s.Quotes)
	disabled := stale || state.Busy
	available := components.ContentWidth(p.state, p.sidebar.Width(), 32)
	binding.ScrollView(entry).
		Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(16), style.Gap(12)).
		Children(func() {
			components.PageHeader(components.PageHeaderOptions{
				Title:     p.tableLabel(table.Kind),
				HelpTitle: locales.QuoteMatchingRules(),
				Help:      p.tableHelp(table.Kind),
			})
			components.InlineError(entry.err)
			if stale && entry.draft != nil {
				components.StaleBanner(locales.DeployStale())
			}
			if entry.draft == nil {
				p.actions(entry, stale)
				return
			}
			index := entry.index()
			if index < 0 {
				ui.Text(locales.QuoteNoMatches()).
					Style(style.TextColor(style.Palette.TextMuted))
				p.actions(entry, stale)
				return
			}
			row := entry.rows[index]
			ui.Column().Key(row.ID).Style(style.Gap(12)).Children(func() {
				components.FieldFlow().
					Style(style.Align(style.Start)).
					Children(func() {
						for _, field := range entry.draft.Fields() {
							if field.ID == quote.Text ||
								field.ID == quote.FinalText ||
								field.ID == quote.Script {
								continue
							}
							fieldWidth := float32(280)
							if field.ID == quote.Flag {
								fieldWidth = 116
							}
							ui.Column().Key(field.ID).
								Style(style.Width(fieldWidth), style.MaxWidth(style.Percent(
									100))).
								Children(func() {
									p.field(
										entry,
										field,
										disabled,
										fieldWidth,
										true,
									)
								})
						}
					})
				p.dialogueBody(entry, index, disabled)
				for _, field := range entry.draft.Fields() {
					if field.ID == quote.FinalText {
						p.field(
							entry,
							field,
							disabled,
							available,
							true,
						)
					}
				}
			})
			p.actions(entry, stale)
		})
}

func (p *Page) addButton(
	entry *tableState,
	disabled bool,
) ui.Element {
	return components.ActionButton(icons.Lucide.Plus(), locales.QuoteAdd()).
		Disabled(disabled || len(entry.rows) >= quote.MaxEntries).
		OnClick(binding.Action(func() {
			p.state.SetErr(p.addRecord(entry))
			if p.state.Err == nil && p.filterUnit > 0 && p.filterUnit <= 255 {
				p.state.SetErr(entry.draft.Set(
					len(entry.draft.Entries())-1,
					quote.Unit,
					uint32(p.filterUnit),
				)) // #nosec G115 -- Character IDs are bounded above.
			}
			if p.state.Err == nil {
				entry.preview = nil
				p.query = ""
				p.selectIndex(entry, len(entry.draft.Entries())-1)
			}
		}))
}

func (p *Page) structure(entry *tableState, disabled bool) {
	index := entry.index()
	ui.Row().Style(style.Wrap(true), style.Gap(6)).Children(func() {
		p.addButton(entry, disabled)
		components.ActionButton(icons.Lucide.Copy(), locales.QuoteCopy()).
			Disabled(disabled || index < 0 || entry.invalid() || len(entry.rows) >= quote.MaxEntries).
			OnClick(binding.Action(func() {
				p.state.SetErr(entry.draft.Duplicate(index))
				if p.state.Err == nil {
					entry.preview = nil
					p.query = ""
					p.selectIndex(entry, index+1)
				}
			}))
		components.ActionButton(icons.Lucide.Trash(), locales.QuoteDelete()).
			Disabled(disabled || index < 0).
			OnClick(binding.Action(func() {
				p.state.SetErr(entry.draft.Remove(index))
				if p.state.Err == nil {
					entry.preview = nil
					entry.filtered = nil
					entry.rows = entry.draft.Entries()
					entry.list = binding.Cursor{}
				}
			}))
		for _, direction := range []int{-1, 1} {
			icon, caption := icons.Lucide.ArrowUp(), locales.MoveUp()
			if direction > 0 {
				icon, caption = icons.Lucide.ArrowDown(), locales.MoveDown()
			}
			destination := -1
			if position := entry.selected + direction; position >= 0 &&
				position < len(entry.filtered) {
				destination = entry.filtered[position]
			}
			components.ActionButton(icon, caption).
				Tooltip(caption + "\n" + locales.QuoteOrderHelp()).
				Disabled(disabled || index < 0 || destination < 0).
				OnClick(binding.Action(func() {
					p.state.SetErr(entry.draft.Move(index, destination))
					if p.state.Err == nil {
						entry.preview = nil
					}
				}))
		}
	})
}

func (p *Page) choices(field quote.Field) ([]string, map[string]uint32) {
	var labels []string
	values := make(map[string]uint32)
	add := func(id uint32, label string) {
		caption := fmt.Sprintf("%02X", id)
		if strings.TrimSpace(label) != "" {
			caption = fmt.Sprintf("%02X · %s", id, label)
		}
		labels = append(labels, caption)
		values[caption] = id
	}
	switch field.ID {
	case quote.Unit, quote.Opponent:
		for id := field.Min; id <= 255; id++ {
			name := p.name(records.Units, id)
			if id == 0 {
				name = locales.QuoteAnyUnit()
			}
			add(id, name)
		}
	case quote.Chapter:
		if table := p.state.Session.Records.Table(
			records.Chapters,
		); table != nil &&
			table.Err == nil {
			for _, row := range table.Rows {
				if row.ID < 0 || row.ID > 255 ||
					uint32(row.ID) == p.state.Session.Quotes.AnyChapter() {
					continue
				}
				add(uint32(row.ID), row.Name)
			}
		}
		add(p.state.Session.Quotes.AnyChapter(), locales.QuoteAnyChapter())
		if triangle, available := p.state.Session.Quotes.TriangleChapter(
			p.tables[p.category].Kind,
		); available {
			add(triangle, locales.QuoteTriangle())
		}
	case quote.Route:
		add(0, locales.QuoteRouteCommon())
		add(1, locales.QuoteRouteEirika())
		add(2, locales.QuoteRouteEphraim())
		add(0xFF, locales.QuoteAnyRoute())

	}
	return labels, values
}

func defeatTable(kind quote.Kind) bool {
	return kind == quote.Death || kind == quote.DeathLyn ||
		kind == quote.DeathOther
}

func (p *Page) tableHelp(kind quote.Kind) string {
	// Help wording follows the format's declared capabilities, not a version
	// identity.
	if defeatTable(kind) {
		switch {
		case p.state.Session.Quotes.SilentDeath():
			return locales.QuoteFe8DeathHelp()
		case p.state.Session.Quotes.FallbackDeaths():
			return locales.QuoteFe7DeathHelp()
		default:
			return locales.QuoteFe6DeathHelp()
		}
	}
	switch {
	case p.state.Session.Quotes.BattleConditions():
		return locales.QuoteFe8Help()
	case p.state.Session.Quotes.FlagBlocksFallback():
		return locales.QuoteFe7Help()
	default:
		return locales.QuoteFe6Help()
	}
}

func fieldLabel(kind quote.Kind, field string) string {
	if field == quote.Unit {
		if kind == quote.Battle {
			return locales.QuotePairUnit()
		}
		if defeatTable(kind) {
			return locales.QuoteDefeatedUnit()
		}
	}
	if field == quote.Flag && defeatTable(kind) {
		return locales.QuoteDefeatFlag()
	}
	return locales.Label(field)
}

func (p *Page) fieldHelp(kind quote.Kind, field string) string {
	switch field {
	case quote.Unit, quote.Opponent:
		if kind == quote.Battle && p.state.Session.Quotes.BattleConditions() {
			return locales.QuoteFe8ViewsHelp() + "\n" + locales.QuoteReferenceHelp()
		}
		return locales.QuoteReferenceHelp()
	case quote.Text, quote.FinalText, quote.Route:
		return locales.QuoteReferenceHelp()
	case quote.Chapter:
		help := fmt.Sprintf(
			locales.QuoteChapterHelp(),
			p.state.Session.Quotes.AnyChapter(),
		)
		if value, available := p.state.Session.Quotes.TriangleChapter(
			kind,
		); available {
			help += "\n" + fmt.Sprintf(
				locales.QuoteTriangleChapterHelp(),
				value,
			)
		}
		return help + "\n" + locales.QuoteReferenceHelp()
	case quote.Script:
		return locales.QuoteScriptHelp()
	default:
		return ""
	}
}

func (p *Page) field(
	entry *tableState,
	field quote.Field,
	disabled bool,
	width float32,
	showLabel bool,
) {
	index := entry.index()
	value, _ := entry.draft.Value(index, field.ID)
	extended := !field.Editable(entry.rows[index].Raw)
	disabled = disabled || extended
	key := fieldKey{entry.rows[index].ID, field.ID}
	current := entry.inputs[key]
	if field.ID == quote.Text || field.ID == quote.FinalText {
		if current == nil {
			current = &valueInput{}
			entry.inputs[key] = current
		}
		label := fieldLabel(entry.draft.Kind(), field.ID)
		ui.Column().Style(style.Gap(4)).Children(func() {
			if showLabel {
				ui.Text(label).
					Style(style.FontSize(components.FontCaption), style.FontWeight(style.Bold)).
					Tooltip(p.fieldHelp(entry.draft.Kind(), field.ID))
			}
			components.TextReference(
				p.state,
				&current.reference,
				value,
				locales.QuoteEditor()+" / "+label,
				disabled,
				components.TextReferenceActions{
					Choose: func(id uint16) {
						entry.preview = nil
						p.state.SetErr(
							entry.draft.Set(index, field.ID, uint32(id)),
						)
						current.invalid = p.state.Err != nil
					},
					Open: p.openText,
				},
			)
		})
		return
	}
	labels, values := p.choices(field)
	if current == nil {
		current = &valueInput{
			text: fmt.Sprintf("0x%X", value),
		}
		for _, label := range labels {
			if values[label] == value {
				current.text = label
				break
			}
		}
		entry.inputs[key] = current
	}
	label := fieldLabel(entry.draft.Kind(), field.ID)
	help := p.fieldHelp(entry.draft.Kind(), field.ID)
	ui.Column().Style(style.Gap(4)).Children(func() {
		if showLabel {
			ui.Text(label).
				Style(style.FontSize(components.FontCaption), style.FontWeight(style.Bold)).
				Tooltip(help)
		}
		if extended {
			ui.Text(locales.QuoteExtendedUnit()).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
		}
		fieldRow := ui.Row().Style(style.Gap(0), style.Align(style.Center))
		if len(labels) == 0 {
			fieldRow.Style(style.Wrap(true)).Style(style.Gap(8))
		}
		fieldRow.Children(func() {
			if len(labels) > 0 {
				components.TextDraft(
					p.state,
					binding.Combobox(&current.text, labels).
						Style(style.Width(max(100, width)), style.Grow(1), style.MinWidth(0), style.MaxWidth(style.Percent(
							100))).
						Label(locales.QuoteEditor()+" / "+label).
						Tooltip(help).
						Disabled(disabled).
						OnChange(func() {
							entry.preview = nil
							if chosen, ok := values[current.text]; ok {
								p.state.SetErr(entry.draft.Set(
									index,
									field.ID,
									chosen,
								))
								current.invalid = p.state.Err != nil
							} else {
								current.invalid = true
							}
						}),
				)
			} else {
				control := components.TextDraft(
					p.state,
					binding.Text(&current.text, ui.TextInput).
						Style(style.Width(min(200, max(100, width))), style.MaxWidth(style.Percent(
							100))).
						Label(locales.QuoteEditor()+" / "+label).
						Tooltip(help).
						Disabled(disabled).
						OnChange(func() {
							entry.preview = nil
							number, err := input.ParseInteger(current.text)
							if field.ID == quote.Script {
								var address uint64
								address, err = strconv.ParseUint(
									strings.TrimPrefix(
										strings.ToLower(
											strings.TrimSpace(current.text),
										),
										"0x",
									),
									16,
									32,
								)
								if err == nil && address != 0 &&
									address < 0x08000000 {
									address += 0x08000000
								}
								number = int64(address)
							}
							current.invalid = err != nil || number < 0 ||
								number > int64(field.Max)
							if !current.invalid {
								p.state.SetErr(entry.draft.Set(
									index,
									field.ID,
									uint32(number),
								))
								current.invalid = p.state.Err != nil
							} // #nosec G115 -- Field bounds are checked above.
						}),
				)
				if current.invalid {
					control.Error(
						fmt.Sprintf(
							"%s: 0…%d",
							locales.AllowedRange(),
							field.Max,
						),
					)
				}
			}
			switch field.ID {
			case quote.Unit, quote.Opponent:
				caption := fmt.Sprintf("%02X · %s", value, p.unitName(value))
				disabled := p.state.Busy || value == 0 || value > 255 ||
					p.name(records.Units, value) == "" || p.openRecord == nil
				components.ReferenceLink(
					locales.OpenReference(caption),
					disabled,
					func() {
						p.openRecord(records.Units, int(value))
					},
				)
			case quote.Chapter:
				chapterName := p.name(records.Chapters, value)
				caption := fmt.Sprintf("%02X", value)
				if strings.TrimSpace(chapterName) != "" {
					caption = fmt.Sprintf("%02X · %s", value, chapterName)
				}
				disabled := p.state.Busy || value > 255 ||
					p.state.Session.Quotes.SpecialChapter(
						entry.draft.Kind(),
						value,
					) ||
					p.name(records.Chapters, value) == "" || p.openRecord == nil
				components.ReferenceLink(
					locales.OpenReference(caption),
					disabled,
					func() {
						p.openRecord(records.Chapters, int(value))
					},
				)
			case quote.Script:
				p.scriptLink(entry, index, p.state.Busy)
			}
		})
		if current.invalid {
			ui.Text(locales.QuoteInvalidInput()).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Danger))
		}
		if defeatTable(entry.draft.Kind()) {
			if field.ID == quote.Flag && value == 0x65 {
				ui.Text(locales.QuoteDeathHelp()).
					Style(style.FontSize(components.FontCaption))
			}
			if field.ID == quote.Script && value == 0 &&
				p.state.Session.Quotes.SilentDeath() {
				if text, err := entry.draft.Value(
					index,
					quote.Text,
				); err == nil &&
					text == 0 {
					ui.Text(locales.QuoteSilentDeath()).
						Style(style.FontSize(components.FontCaption))
				}
			}
		}
	})
}

func (p *Page) actions(entry *tableState, stale bool) {
	if next := entry.editText; next != nil {
		index := entry.index()
		id, err := entry.draft.Value(index, quote.Text)
		if stale || entry.preview == nil || index < 0 ||
			entry.rows[index].ID != next.row ||
			err != nil ||
			id != uint32(next.id) {
			entry.editText = nil
		}
	}
	modified := entry.draft != nil && entry.draft.Modified()
	invalid := entry.invalid()
	if !modified && !invalid && !stale && entry.err == nil {
		return
	}
	ui.Row().Style(style.Wrap(true), style.Gap(8)).Children(func() {
		if invalid {
			ui.Button(locales.QuoteInvalidInput()).
				Disabled(p.state.Busy).
				OnClick(binding.Action(func() {
					for index, row := range entry.rows {
						for key, input := range entry.inputs {
							if key.row == row.ID && input.invalid {
								p.query = ""
								p.filterUnit = 0
								p.battleScope, p.scopeChoice = 0, ""
								p.selectIndex(entry, index)
								return
							}
						}
					}
				}))
		}
		if entry.draft != nil {
			ui.Button(locales.QuotePreview()).
				Disabled(p.state.Busy || stale || !modified || invalid).
				OnClick(binding.Action(func() {
					entry.editText = nil
					preview, err := p.state.Session.Quotes.Plan(entry.draft)
					entry.preview, entry.err = preview, err
					p.state.SetErr(err)
				}))
		}
		reload := locales.QuoteReload()
		if modified || invalid {
			reload = locales.DeployReload()
		}
		ui.Button(reload).
			Disabled(p.state.Busy).
			OnClick(binding.Action(func() {
				delete(p.drafts, p.tables[p.category].Kind)
			}))
	})
	if plan := entry.preview; plan != nil {
		components.ReviewSurface().Children(func() {
			ui.Textf("%s · %d", p.tableLabel(entry.draft.Kind()), plan.Count()).
				Style(style.FontWeight(style.Bold))
			ui.Textf("0x%08X → 0x%08X", plan.Before(), plan.After()).
				Style(style.Font("monospace"), style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted)).
				Selectable()
			ui.Text(locales.QuotePreviewHelp()).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
			for _, site := range plan.Pointers() {
				ui.Textf("0x%08X → 0x%08X", site, 0x08000000+plan.After()).
					Selectable().
					Style(style.Font("monospace"), style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
			}
			for _, kind := range plan.Shared() {
				ui.Textf(
					"%s · %s",
					locales.QuoteShared(),
					locales.Label(string(kind)),
				).Style(style.FontSize(components.FontCaption))
			}
			ui.Text(locales.QuoteReferenceLimit()).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
			ui.Row().
				Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).
				Children(func() {
					label := locales.QuoteApply()
					if entry.editText != nil {
						label = locales.QuoteApplyAndEdit()
					}
					ui.PrimaryButton(label).
						Disabled(p.state.Busy || stale || entry.invalid() || !plan.Current(p.state.Session.Quotes)).
						OnClick(binding.Action(func() {
							next := entry.editText
							p.state.SetErr(
								p.state.ApplyDraft(
									func() error {
										return p.state.Session.Quotes.Apply(
											plan,
										)
									},
								),
							)
							if p.state.Err == nil {
								selected := entry.index()
								delete(p.drafts, entry.draft.Kind())
								fresh := p.draft(p.tables[p.category])
								p.selectIndex(fresh, selected)

								if next != nil && p.openText != nil {
									p.openText(next.id)
								}
							}
						}))
					ui.Button(locales.Cancel()).
						Disabled(p.state.Busy).
						OnClick(binding.Action(func() {
							entry.preview, entry.editText = nil, nil
						}))
				})
		})
	}
}
