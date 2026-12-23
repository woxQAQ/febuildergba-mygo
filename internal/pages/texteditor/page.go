// Package texteditor owns text-ID navigation and revision-bound text drafts.
package texteditor

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/text"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

type draft struct {
	text     string
	original string
	revision uint64
	preview  *text.Plan
	err      error
}

type Page struct {
	state          *editor.State
	openUse        func(text.Use)
	sidebar        components.Sidebar
	query          string
	lastQuery      string
	selected       int
	list           binding.Cursor
	entries        []text.Entry
	rows           []text.Entry
	revision       uint64
	indexed        bool
	indexErr       error
	drafts         map[uint16]*draft
	importFile     func(*text.File, func(*text.Import, string, error))
	exportFile     func(*text.File, []uint16)
	fileEpoch      uint64
	fileDraft      *text.Import
	filePlan       *text.ImportPlan
	fileErr        error
	fileRows       []text.FileEntry
	fileComparison *comparison
	fileSelection  int
	fileSplit      float32
	fileList       binding.Cursor
	filesFocus     ui.Element
	fileName       string
	reviewFocus    ui.Element
	findOpen       *ui.Signal[bool]
	findQuery      *ui.Signal[string]
	findCurrent    *ui.Signal[int]
}

func New(state *editor.State, openUse func(text.Use)) *Page {
	return &Page{
		state:       state,
		openUse:     openUse,
		drafts:      make(map[uint16]*draft),
		findOpen:    ui.NewSignal(false),
		findQuery:   ui.NewSignal(""),
		findCurrent: ui.NewSignal(0),
	}
}

func findTextMatches(body, query string) [][2]int {
	q := strings.ToLower(query)
	if q == "" {
		return nil
	}
	hay := strings.ToLower(body)
	var hits [][2]int
	offset := 0
	for offset < len(hay) {
		pos := strings.Index(hay[offset:], q)
		if pos < 0 {
			break
		}
		startByte := offset + pos
		endByte := startByte + len(q)
		hits = append(hits, [2]int{
			len([]rune(hay[:startByte])),
			len([]rune(hay[:endByte])),
		})
		offset = startByte + max(1, len(q))
	}
	return hits
}

func (p *Page) Reset() {
	state, openUse, sidebar := p.state, p.openUse, p.sidebar
	importFile, exportFile := p.importFile, p.exportFile
	epoch := p.fileEpoch + 1
	*p = *New(state, openUse)
	p.sidebar = sidebar
	p.importFile, p.exportFile, p.fileEpoch = importFile, exportFile, epoch
}

func (p *Page) refresh() {
	revision := p.state.Session.Document.State().Revision
	changed := !p.indexed || p.revision != revision
	var selectedID uint16
	if p.selected >= 0 && p.selected < len(p.rows) {
		selectedID = p.rows[p.selected].ID
	}
	if changed {
		p.entries, p.indexErr = p.state.Session.Texts.Entries()
		p.revision, p.indexed = revision, true
	}
	if !changed && p.query == p.lastQuery {
		return
	}
	query := strings.ToLower(strings.TrimSpace(p.query))
	textID, idErr := strconv.ParseUint(strings.TrimPrefix(query, "0x"), 16, 16)
	p.rows = nil
	for _, entry := range p.entries {
		if query == "" ||
			strings.Contains(strings.ToLower(entry.Content), query) ||
			(idErr == nil && uint64(entry.ID) == textID) {
			p.rows = append(p.rows, entry)
		}
	}
	p.selected = -1
	for i, entry := range p.rows {
		if entry.ID == selectedID {
			p.selected = i
			break
		}
	}
	if p.selected < 0 && len(p.rows) > 0 {
		p.selected = 0
	}
	if p.query != p.lastQuery {
		p.list = binding.Cursor{}
	}
	p.lastQuery = p.query
}

func (p *Page) Open(id uint16) {
	p.fileEpoch++
	p.query = ""
	p.refresh()
	for i, entry := range p.rows {
		if entry.ID == id {
			p.selected = i
			p.list.ScrollTo(i, style.Center)
			return
		}
	}
	p.selected = -1
	p.state.SetErr(text.ErrText)
}

// NavState reports the active text ID or file review for workspace breadcrumbs
// and Back/Forward history.
func (p *Page) NavState() components.NavState {
	if p.fileDraft != nil {
		name := p.fileName
		if name == "" {
			name = locales.TextEditor()
		}
		return components.NavState{
			Key: "file-review",
			Crumbs: []components.NavCrumb{
				{
					Label: name,
				},
			},
		}
	}
	if p.selected < 0 || p.selected >= len(p.rows) {
		return components.NavState{}
	}
	id := p.rows[p.selected].ID
	return components.NavState{
		Key: fmt.Sprintf("text/%04X", id),
		Crumbs: []components.NavCrumb{
			{
				Label: fmt.Sprintf("%04X", id),
			},
		},
		Restore: func() {
			p.Open(id)
		},
	}
}

func (p *Page) View() {
	p.refresh()
	ui.Column().Key("text-page").
		Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).
		Children(func() {
			if p.fileDraft != nil {
				p.fileReview()
			} else {
				p.sidebar.Render(
					p.state,
					components.SidebarWide,
					func() {
						p.navigation()
					},
					func() {
						p.editor()
					},
				)
			}
		})
}

func (p *Page) navigation() {
	ui.Column().
		Key("text-list").
		Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(8), style.Padding(12)).
		Children(func() {
			components.TextDraft(
				p.state,
				binding.Text(&p.query, ui.SearchField).
					Placeholder(locales.SearchText()).Key("search").
					Label(locales.SearchText()).
					Disabled(p.state.Busy).
					OnChange(p.refresh),
			)
			if p.indexErr != nil {
				ui.Text(components.ErrorText(p.indexErr)).
					Style(style.TextColor(style.Palette.Danger))
				binding.ScrollView("file-actions").
					Style(style.Grow(1)).
					Children(func() {
						p.fileActions()
					})
				return
			}
			p.list.Selected = &p.selected
			p.list.Key = func(i int) any {
				return p.rows[i].ID
			}
			columns := []ui.TableColumn{
				{
					ID:    "id",
					Title: "ID",
					Width: 60,
					Fixed: true,
				},
				{
					ID:    "text",
					Title: locales.TextContent(),
				},
			}
			binding.Table(&p.list, columns, len(p.rows), func(row, col int) {
				entry := p.rows[row]
				switch {
				case col == 0:
					ui.Textf("%04X", entry.ID).Style(style.FontFeatures("tnum"))
				case entry.Err != nil:
					ui.Text(components.ErrorText(entry.Err)).
						Style(style.SingleLine(true), style.TextColor(style.Palette.Danger))
				default:
					ui.Text(strings.ReplaceAll(entry.Content, "\n", " ")).
						Style(style.SingleLine(true))
				}
			}).Style(style.Grow(1)).Label(locales.TextEditor())
			components.RecordCount(len(p.rows))
		})
}

func (p *Page) draftFor(id uint16, value text.Value) *draft {
	d := p.drafts[id]
	revision := p.state.Session.Document.State().Revision
	if d == nil || (d.text == d.original && d.original != value.Content) {
		d = &draft{
			text:     value.Content,
			original: value.Content,
			revision: revision,
		}
		p.drafts[id] = d
	}
	if d.revision != revision {
		d.preview = nil
		d.revision = revision
	}
	return d
}

func (p *Page) editor() {
	if len(p.rows) == 0 || p.selected < 0 || p.selected >= len(p.rows) {
		components.EmptyPane(locales.NoResults())
		return
	}
	id := p.rows[p.selected].ID
	value, err := p.state.Session.Texts.Read(id)
	if err != nil {
		ui.Text(components.ErrorText(err)).
			Style(style.Padding(16), style.TextColor(style.Palette.Danger))
		return
	}
	d := p.draftFor(id, value)
	stale := d.original != value.Content
	unavailable := p.state.Busy || !value.Editable || stale
	ui.Column().
		Key(id).
		Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(16), style.Gap(12)).
		Children(func() {
			components.PageHeader(components.PageHeaderOptions{
				ID:        fmt.Sprintf("%04X", id),
				Title:     locales.TextEditor(),
				HelpTitle: locales.TextControlReference(),
				Help: locales.TextControlHelp() + "\n\n" + strings.Join(
					p.state.Session.Texts.Commands(),
					" ",
				),
				Actions: func() {
					components.ActionButton(icons.Lucide.Search(), locales.FindInPage()).
						Disabled(p.state.Busy).
						OnClick(func() {
							p.findOpen.Set(true)
						})
					p.fileActions()
				},
			})
			ui.Shortcut(ui.Cmd, ui.KeyF, func() {
				p.findOpen.Set(true)
			})
			ui.FindBar(
				p.findOpen,
				p.findQuery,
				func() int {
					return len(findTextMatches(d.text, p.findQuery.Get()))
				},
				p.findCurrent,
			)
			area := binding.Text(&d.text, ui.TextArea)
			area.Key(d).
				Style(style.Grow(1)).
				Label(locales.TextContent()).
				Tooltip(locales.DescriptionEditScope()).
				ReadOnly(!value.Editable).
				Disabled(p.state.Busy).
				OnChange(func() {
					d.preview, d.err = nil, nil
				})
			ui.Watch(
				func() [2]int {
					if !p.findOpen.Get() {
						return [2]int{-1, -1}
					}
					hits := findTextMatches(d.text, p.findQuery.Get())
					idx := p.findCurrent.Get()
					if len(hits) == 0 || idx < 0 || idx >= len(hits) {
						return [2]int{-1, -1}
					}
					return hits[idx]
				},
				func(span, prev [2]int) {
					if span[0] >= 0 && span != prev {
						area.SetTextSelection(span[0], span[1])
					}
				},
			)
			if stale {
				components.StaleBanner(locales.TextDraftStale())
			} else if !value.Editable {
				ui.Text(components.ErrorText(value.ReadOnlyReason)).
					Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
			}
			if d.text != value.Content || stale {
				ui.Row().Style(style.Gap(8)).Children(func() {
					ui.Button(locales.PreviewText()).
						Disabled(unavailable).
						OnClick(binding.Action(func() {
							d.preview, d.err = p.state.Session.Texts.PlanID(
								id,
								d.text,
							)
							p.state.Report("editor.operation", d.err)
						}))
					ui.Button(locales.ReloadText()).
						Disabled(p.state.Busy).
						OnClick(binding.Action(func() {
							delete(p.drafts, id)
						}))
				})
			}
			components.InlineError(d.err)
			if d.preview == nil {
				uses, complete := p.state.Session.Texts.Uses(id)
				components.TextUses(
					p.state,
					uses,
					complete,
					p.openUse,
				)
			}
			p.preview(id, d, unavailable)
		})
}

func (p *Page) preview(id uint16, d *draft, unavailable bool) {
	if d.preview == nil {
		return
	}
	edit := d.preview
	components.ReviewSurface().Children(func() {
		if !edit.Current(p.state.Session.Texts) {
			unavailable = true
			components.NoticeBanner(
				style.Palette.Danger,
				locales.DeployStale(),
			)
		}
		ui.Text(locales.TextEditSummary(fmt.Sprintf("0x%04X", id), len(edit.Uses()))).
			Style(style.FontSize(components.FontCaption))
		components.TextUses(
			p.state,
			edit.Uses(),
			edit.UsesComplete(),
			p.openUse,
		)
		ui.Row().
			Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).
			Children(func() {
				ui.PrimaryButton(locales.ApplyText()).
					Disabled(unavailable).
					OnClick(binding.Action(func() {
						if err := p.state.Edit(
							func() error {
								return p.state.Session.Texts.Apply(edit)
							},
						); err != nil {
							d.err, d.preview = err, nil
							return
						}
						delete(p.drafts, id)
					}))
				ui.Button(locales.Cancel()).
					Disabled(p.state.Busy).
					OnClick(binding.Action(func() {
						d.preview = nil
					}))
			})
	})
}
