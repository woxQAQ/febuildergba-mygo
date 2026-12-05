// Package eventeditor owns chapter-script navigation and instruction drafts.
package eventeditor

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/event"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
	"github.com/woxQAQ/febuildergba-mygo/rom"
)

type (
	numberDraft struct {
		reference components.TextReferenceState
		text      string
		value     int64
		invalid   bool
	}
	referenceDraft struct {
		choice string
		value  int64
	}
	operandKey struct {
		instruction uint64
		field       string
	}
	scriptKey struct {
		chapter int
		site    int
		source  string
	}
	draftState struct {
		key        scriptKey
		data       *event.ScriptDraft
		selected   int
		list       ui.ListState
		inputs     map[operandKey]*numberDraft
		preview    *event.ScriptPlan
		command    string
		references map[operandKey]*referenceDraft
		movements  map[operandKey]*movementDraft
	}
)

func (draft *draftState) structuralChanged(selected int) {
	draft.preview = nil
	draft.list.Choose(selected)
	draft.list.ScrollIntoView(selected)
	live := make(map[uint64]bool)
	for _, row := range draft.data.Instructions() {
		live[row.ID] = true
	}
	for key := range draft.inputs {
		if !live[key.instruction] {
			delete(draft.inputs, key)
		}
	}
	for key := range draft.movements {
		if !live[key.instruction] {
			delete(draft.movements, key)
		}
	}
	for key := range draft.references {
		if !live[key.instruction] {
			delete(draft.references, key)
		}
	}
}

func (draft *draftState) invalid() bool {
	for _, movement := range draft.movements {
		if movement.invalid {
			return true
		}
	}
	for _, input := range draft.inputs {
		if input.invalid {
			return true
		}
	}
	return false
}

type Page struct {
	state          *editor.State
	openHex        func(int, int)
	openText       func(uint16)
	openDeployment func(int, int)
	openMapChange  func(int, int)
	openWorldMap   func(event.ScriptTarget, int)
	openPortrait   func(int)
	openQuote      func(string, int, int)
	openChapter    func(int)
	portrait       portraitPreview
	chapter        int
	chapterChoice  string
	site           int
	query          string
	selected       int
	sidebar        components.Sidebar
	list           ui.ListState
	entries        []event.ScriptEntry
	rows           []event.ScriptEntry
	err            error
	drafts         map[scriptKey]*draftState
}

func New(
	state *editor.State,
	openHex func(int, int),
	openText func(uint16),
	openDeployment func(int, int),
) *Page {
	return &Page{
		state:          state,
		openHex:        openHex,
		openText:       openText,
		openDeployment: openDeployment,
		drafts:         make(map[scriptKey]*draftState),
	}
}

func (page *Page) SetMapChangeOpener(
	open func(int, int),
) {
	page.openMapChange = open
}

func (page *Page) SetWorldMapOpener(
	open func(event.ScriptTarget, int),
) {
	page.openWorldMap = open
}

func (page *Page) SetPortraitOpener(open func(int)) {
	page.openPortrait = open
}

func (page *Page) SetQuoteOpener(
	open func(string, int, int),
) {
	page.openQuote = open
}

func (page *Page) SetChapterOpener(open func(int)) {
	page.openChapter = open
}

func (page *Page) Reset() {
	mapChange, worldMap, face, quote, chapter := page.openMapChange, page.openWorldMap, page.openPortrait, page.openQuote, page.openChapter
	state, hex, text, units, sidebar := page.state, page.openHex, page.openText, page.openDeployment, page.sidebar
	*page = *New(state, hex, text, units)
	page.sidebar = sidebar
	page.openMapChange = mapChange
	page.openWorldMap = worldMap
	page.openPortrait = face
	page.openQuote = quote
	page.openChapter = chapter
}

func (page *Page) refresh() {
	selectedSource := ""
	if page.selected >= 0 && page.selected < len(page.rows) {
		page.site = page.rows[page.selected].Pointer
		selectedSource = page.rows[page.selected].Source
	}
	page.entries, page.err = page.state.Session.Events.ScriptEntries(
		page.chapter,
	)
	page.rows = nil
	query := strings.TrimPrefix(
		strings.ToLower(strings.TrimSpace(page.query)),
		"0x",
	)
	for _, entry := range page.entries {
		caption := fmt.Sprintf(
			"%s %08X %08X",
			entryCaption(entry),
			entry.Pointer,
			entry.Address,
		)
		if query == "" || strings.Contains(strings.ToLower(caption), query) {
			page.rows = append(page.rows, entry)
		}
	}
	page.selected = -1
	for index, entry := range page.rows {
		if entry.Pointer == page.site &&
			(selectedSource == "" || entry.Source == selectedSource) {
			page.selected = index
			break
		}
	}
	if page.selected < 0 && len(page.rows) > 0 {
		page.selected = 0
		page.site = page.rows[0].Pointer
	}
}

func (page *Page) Open(chapter, site int) {
	page.chapter, page.site, page.query = chapter, site, ""
	page.selected = -1
	page.chapterChoice = ""
	page.refresh()
	if page.selected >= 0 {
		page.list.ScrollTo(page.selected, ui.Center)
	}
}

// OpenInstruction selects a committed text operand without replacing an existing
// draft. Entry roles distinguish aliases in independent scene directories.
func (page *Page) OpenInstruction(chapter, site, address int, source string) {
	page.Open(chapter, site)
	for index, entry := range page.rows {
		if entry.Pointer != site || entry.Source != source {
			continue
		}
		page.selected = index
		page.list.ScrollTo(index, ui.Center)
		draft, err := page.draft(entry)
		if err != nil {
			page.state.SetErr(err)
			return
		}
		if !draft.data.Current(page.state.Session.Events) {
			page.state.SetErr(rom.ErrStale)
			return
		}
		for row, instruction := range draft.data.Instructions() {
			if instruction.Address == address {
				draft.list.Choose(row)
				draft.list.ScrollTo(row, ui.Center)
				return
			}
		}
		page.state.SetErr(event.ErrScriptStructure)
		return
	}
	page.state.SetErr(event.ErrScript)
}

func (page *Page) View(c *ui.Context) {
	page.refresh()
	page.sidebar.Render(
		c,
		page.state,
		330,
		func() {
			page.navigation(c)
		},
		func() {
			page.editor(c)
		},
	)
}

func (page *Page) navigation(c *ui.Context) {
	state := page.state
	ui.Column(c.Key("script-navigation")).
		Fill().
		Gap(8).
		Padding(12).
		Children(func() {
			var chapters []int
			var captions []string
			if table := state.Session.Records.Table(
				records.Chapters,
			); table != nil &&
				table.Err == nil {
				for _, row := range table.Rows {
					chapters = append(chapters, row.ID)
					captions = append(
						captions,
						fmt.Sprintf("%02X · %s", row.ID, row.Name),
					)
				}
			}
			if state.Session.Events.WorldMapEventsAvailable() {
				chapters = append(chapters, event.WorldMapScripts)
				captions = append(
					captions,
					locales.Label("script_worldmap_directory"),
				)
			}
			if state.Session.Events.QuoteScriptsAvailable() {
				chapters = append(chapters, event.QuoteScripts)
				captions = append(captions, locales.ScriptQuoteDirectory())
			}
			selected := slices.Index(chapters, page.chapter)
			if selected >= 0 &&
				!slices.Contains(captions, page.chapterChoice) {
				page.chapterChoice = captions[selected]
			}
			ui.Select(c.Key("script-chapter"), &page.chapterChoice, captions).
				MaxWidthPercent(100).
				Label(locales.ScriptChapter()).
				Disabled(state.Busy).
				OnChange(func() {
					if index := slices.Index(
						captions,
						page.chapterChoice,
					); index >= 0 {
						page.chapter = chapters[index]
						page.selected = -1
						page.site = 0
						page.query = ""
						page.list = ui.ListState{}
					}
				})
			components.TextDraft(
				state,
				ui.SearchField(c.Key("search"), &page.query).
					Label(locales.ScriptSearch()).
					Placeholder(locales.ScriptSearch()).
					Disabled(state.Busy).
					OnChange(func() {
						page.list = ui.ListState{}
					}),
			)
			if page.err != nil {
				ui.Text(c, components.ErrorText(page.err)).
					TextColor(c.Theme().Danger)
				return
			}
			page.list.Selected = &page.selected
			page.list.Key = func(index int) any {
				entry := page.rows[index]
				return struct {
					site   int
					source string
				}{entry.Pointer, entry.Source}
			}
			columns := []ui.TableColumn{
				{
					ID:    "source",
					Title: locales.ScriptSource(),
				},
			}
			if page.sidebar.Width() >= 270 {
				columns = append(columns, ui.TableColumn{
					ID:    "address",
					Title: locales.ScriptAddress(),
					Width: 104,
					Fixed: true,
				})
			}
			ui.Table(c.Key("script-entries"), &page.list, columns, len(page.rows), func(index, column int) {
				entry := page.rows[index]
				if column == 0 {
					ui.Row(c).Grow(1).Gap(4).AlignItems(ui.Center).
						Tooltip(fmt.Sprintf("%s · 0x%08X → 0x%08X", entryCaption(entry), entry.Pointer, entry.Address)).
						Children(func() {
							caption := locales.Label(entry.Source)
							if entry.Chapter == event.QuoteScripts {
								caption = entryCaption(entry)
							}
							ui.Text(c, caption).
								SingleLine().
								Width(0).
								Grow(1).
								MinWidth(0)
							if entry.WorldMap && entry.EventID >= 0 {
								ui.Textf(c, "%02X", entry.EventID).
									Font("monospace").
									Shrink(0)
							}
						})
				} else {
					ui.Textf(c, "%08X", entry.Address).Font("monospace")
				}
			}).
				Grow(1).
				Label(locales.ScriptEntries()).
				OnChange(func() {
					if page.selected >= 0 && page.selected < len(page.rows) {
						page.site = page.rows[page.selected].Pointer
					}
				})
			ui.Text(c, locales.RecordSummary(len(page.rows))).
				FontSize(components.FontCaption).
				TextColor(c.Theme().TextMuted)
		})
}

func draftKey(entry event.ScriptEntry) scriptKey {
	return scriptKey{entry.Chapter, entry.Pointer, entry.Source}
}

func (page *Page) draft(entry event.ScriptEntry) (*draftState, error) {
	key := draftKey(entry)
	draft := page.drafts[key]
	if draft != nil && !draft.data.Current(page.state.Session.Events) &&
		!draft.data.Modified() &&
		!draft.invalid() {
		delete(page.drafts, key)
		draft = nil
	}
	if draft == nil {
		data, err := page.state.Session.Events.NewScriptDraft(
			entry.Chapter,
			entry.Pointer,
		)
		if err != nil {
			return nil, err
		}
		draft = &draftState{
			key:        key,
			data:       data,
			inputs:     make(map[operandKey]*numberDraft),
			references: make(map[operandKey]*referenceDraft),
		}
		draft.list.Selected = &draft.selected
		page.drafts[key] = draft
	}
	return draft, nil
}

func (page *Page) editor(c *ui.Context) {
	if page.err != nil || page.selected < 0 || page.selected >= len(page.rows) {
		ui.Text(c, locales.NoResults()).
			Padding(16).
			TextColor(c.Theme().TextMuted)
		return
	}
	entry := page.rows[page.selected]
	draft, err := page.draft(entry)
	if err != nil {
		ui.Text(c, components.ErrorText(err)).
			Padding(16).
			TextColor(c.Theme().Danger)
		return
	}
	ui.Scroll(c.Key(entry.Pointer)).
		Grow(1).
		Padding(16).
		Gap(12).
		Children(func() {
			ui.Column(c.Key("script-header")).
				Gap(4).
				Padding(0, 0, 10, 0).
				BorderWidth(0, 0, 1, 0).
				BorderColor(c.Theme().Border).
				Children(func() {
					ui.Row(c).Wrap().Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, entryCaption(entry)).
							FontSize(components.FontSectionTitle).
							Bold().
							Role(ui.RoleHeading).
							Level(1).
							Grow(1)
						if page.chapter >= 0 && page.openChapter != nil {
							ui.Button(c.Key("open-chapter"), locales.EventOpenChapter()).
								Disabled(page.state.Busy).
								OnClick(func() {
									page.openChapter(page.chapter)
								})
						}
					})
					ui.Textf(c, "0x%08X → 0x%08X", entry.Pointer, entry.Address).
						Selectable().
						Font("monospace").
						FontSize(components.FontCaption).
						TextColor(c.Theme().TextMuted).
						Tooltip(locales.ScriptScope())
				})
			if !draft.data.Current(page.state.Session.Events) {
				components.NoticeBanner(
					c.Key("stale"),
					c.Theme().Danger,
					locales.DeployStale(),
				)
			}
			if entry.Record >= 0 && page.openQuote != nil {
				ui.Button(c, locales.ScriptOpenQuote()).
					Disabled(page.state.Busy || !draft.data.Current(page.state.Session.Events)).
					OnClick(func() {
						page.openQuote(
							entry.Source,
							entry.Record,
							entry.Pointer,
						)
					})
			}
			if !draft.data.Complete() {
				ui.Text(c, locales.ScriptPartial()).TextColor(c.Theme().Warning)
			} else if !draft.data.Relocatable() {
				ui.Text(c, locales.ScriptOpaque()).
					FontSize(components.FontCaption).
					TextColor(c.Theme().TextMuted)
			}
			rows := draft.data.Instructions()
			if len(rows) == 0 {
				ui.Button(c, locales.ScriptCreate()).
					Disabled(page.state.Busy || !draft.data.Current(page.state.Session.Events) || !draft.data.Relocatable()).
					OnClick(func() {
						page.state.SetErr(draft.data.Insert(
							0,
							event.ScriptEnd,
						))
						if page.state.Err == nil {
							draft.structuralChanged(0)
						}
					})
			} else {
				page.instructionTable(c, draft, rows)
			}
			if draft.selected >= 0 && draft.selected < len(rows) {
				ui.Row(c.Key("script-structure")).Children(func() {
					page.commands(c, draft)
				})
				ui.Column(c.Key("script-operands")).Gap(8).Children(func() {
					ui.Text(c, locales.Label(string(rows[draft.selected].Op))).
						Bold()
					page.operands(c, draft, rows[draft.selected])
				})
			}
			ui.Column(c.Key("script-actions")).Gap(8).Children(func() {
				page.actions(c, draft)
			})
		})
}
