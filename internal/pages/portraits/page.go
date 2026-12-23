// Package portraits owns shared portrait resources, part positioning and PNG edits.
package portraits

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/graphics"
	"github.com/woxQAQ/febuildergba-mygo/game/portrait"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

const (
	mouthPart   = "portrait_mouth"
	eyePart     = "portrait_eye"
	mouthXField = mouthPart + "_x"
	mouthYField = mouthPart + "_y"
	eyeXField   = eyePart + "_x"
	eyeYField   = eyePart + "_y"
	blinkField  = "portrait_blink"
)

type numberDraft struct {
	text    string
	value   int64
	epoch   uint64
	invalid bool
}
type viewState struct {
	section    int
	eye        int
	mouth      int
	part       int
	zoom       int
	markers    bool
	drafts     map[string]*numberDraft
	blink      string
	blinkLabel string
	blinkValue int
}

type Page struct {
	state         *editor.State
	actions       components.AssetActions
	openRecord    func(records.Kind, int)
	sidebar       components.Sidebar
	query         string
	viewMode      int
	selected      int
	list          binding.Cursor
	rows          []portrait.Entry
	err           error
	portrait      *portrait.Portrait
	views         map[int]*viewState
	thumbnails    map[int]*ui.Bitmap
	thumbRevision uint64
	main          *ui.Bitmap
	mini          *ui.Bitmap
	sheet         *ui.Bitmap
	check         *ui.Bitmap
	frameKey      string
	frameErr      error
	editor        components.AssetEditor
	drag          *positionDrag
}

func New(
	state *editor.State,
	actions components.AssetActions,
	openRecord func(records.Kind, int),
) *Page {
	return &Page{
		state:      state,
		actions:    actions,
		openRecord: openRecord,
		selected:   -1,
		views:      make(map[int]*viewState),
		thumbnails: make(map[int]*ui.Bitmap),
	}
}

func (page *Page) Reset() {
	state, actions, record, sidebar := page.state, page.actions, page.openRecord, page.sidebar
	*page = *New(state, actions, record)
	page.sidebar = sidebar
}

func (page *Page) Deactivate() {
	page.editor.Deactivate()
}

func (page *Page) refresh() {
	selectedID := -1
	if page.selected >= 0 && page.selected < len(page.rows) {
		selectedID = page.rows[page.selected].ID
	}
	entries, err := page.state.Session.Portraits.Entries()
	page.err = err
	query := strings.ToLower(strings.TrimSpace(page.query))
	id, idErr := strconv.ParseUint(strings.TrimPrefix(query, "0x"), 16, 16)
	page.rows = nil
	for _, entry := range entries {
		if query == "" ||
			strings.Contains(strings.ToLower(entry.Name), query) ||
			idErr == nil && entry.ID == int(id) {
			page.rows = append(page.rows, entry)
		}
	}
	page.selected = -1
	if len(page.rows) > 0 {
		page.selected = 0
	}
	if selectedID < 0 {
		for index, entry := range page.rows {
			if !entry.Empty {
				page.selected = index
				break
			}
		}
	}
	for index, entry := range page.rows {
		if entry.ID == selectedID {
			page.selected = index
			break
		}
	}
	revision := page.state.Session.Document.State().Revision
	if page.thumbRevision != revision {
		page.thumbnails = make(map[int]*ui.Bitmap)
		page.thumbRevision = revision
	}
}

func (page *Page) Open(id int) {
	page.editor.Deactivate()
	page.query = ""
	page.selected = -1
	page.refresh()
	page.list = binding.Cursor{}
	for index, entry := range page.rows {
		if entry.ID == id {
			page.selected = index
			page.list.ScrollTo(index, style.Center)
			return
		}
	}
	page.query = fmt.Sprintf("0x%04X", id)
	page.selected = -1
	page.refresh()
}

// NavState reports the selected portrait slot for workspace breadcrumbs and
// Back/Forward history.
func (page *Page) NavState() components.NavState {
	if page.selected < 0 || page.selected >= len(page.rows) {
		return components.NavState{}
	}
	entry := page.rows[page.selected]
	label := fmt.Sprintf("%04X", entry.ID)
	if strings.TrimSpace(entry.Name) != "" {
		label = fmt.Sprintf("%04X · %s", entry.ID, entry.Name)
	}
	id := entry.ID
	return components.NavState{
		Key: fmt.Sprintf("portrait/%d", id),
		Crumbs: []components.NavCrumb{
			{
				Label: label,
			},
		},
		Restore: func() {
			page.Open(id)
		},
	}
}

func (page *Page) View() {
	page.refresh()
	page.sidebar.Render(
		page.state,
		components.SidebarCompact,
		func() {
			page.navigation()
		},
		func() {
			page.detail()
		},
	)
}

func (page *Page) thumbnail(entry portrait.Entry) *ui.Bitmap {
	thumb, loaded := page.thumbnails[entry.ID]
	if !loaded {
		preview, _ := page.state.Session.Portraits.Mini(entry.ID)
		if entry.ClassCard {
			preview, _ = page.state.Session.Images.Preview(
				graphics.Ref{
					Kind: graphics.Portrait,
					ID:   entry.ID,
				},
			)
		}
		if preview.Image != nil {
			thumb = ui.NewBitmap(preview.Image)
			thumb.Pixelated()
		}
		page.thumbnails[entry.ID] = thumb
	}
	return thumb
}

func (page *Page) navigation() {
	ui.Column().
		Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(12), style.Gap(8)).
		Children(func() {
			ui.Row().
				Style(style.Gap(6), style.Align(style.Center), style.NoShrink(true)).
				Children(func() {
					components.TextDraft(
						page.state,
						binding.Text(&page.query, ui.SearchField).
							Placeholder(locales.PortraitSearch()).Key("search").
							Style(style.Grow(1), style.MinWidth(0)).
							Label(locales.PortraitSearch()).
							Disabled(page.state.Busy).
							OnChange(func() {
								page.list = binding.Cursor{}
							}),
					)
					components.IconSegments(
						&page.viewMode,
						components.IconOption{
							Icon:  icons.Lucide.List(),
							Label: locales.ViewList(),
						},
						components.IconOption{
							Icon:  icons.Lucide.LayoutGrid(),
							Label: locales.ViewGrid(),
						},
					).Key("portrait-view-mode")
				})
			if page.err != nil {
				ui.Text(components.ErrorText(page.err)).
					Style(style.TextColor(style.Palette.Danger))
				return
			}
			page.list.Selected = &page.selected
			page.list.Key = func(index int) any {
				return page.rows[index].ID
			}
			page.list.Label = func(index int) string {
				entry := page.rows[index]
				name := entry.Name
				if name == "" {
					name = portraitKind(entry)
				}
				return fmt.Sprintf("%04X · %s", entry.ID, name)
			}
			page.list.CellMenu = func(menu *ui.Menu, row, _ int) {
				if row < 0 || row >= len(page.rows) {
					return
				}
				entry := page.rows[row]
				menu.Item(locales.CopyId()).OnClick(func() {
					binding.Copy(fmt.Sprintf("0x%04X", entry.ID), locales.ToastCopied())
				})
				if entry.Name != "" {
					menu.Item(locales.CopyName()).OnClick(func() {
						binding.Copy(entry.Name, locales.ToastCopied())
					})
				}
			}
			if page.viewMode == 1 {
				binding.Grid(&page.list, len(page.rows), 72, 74, func(row int, _ ui.ListRow) {
					entry := page.rows[row]
					name := entry.Name
					if name == "" {
						name = portraitKind(entry)
					}
					thumb := page.thumbnail(entry)
					ui.Column().
						Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(3), style.Padding(4)).
						Tooltip(fmt.Sprintf("%04X · %s", entry.ID, name)).
						Children(func() {
							if thumb != nil {
								ui.Image(thumb).Style(style.Width(40), style.Height(40))
							} else {
								ui.Box().Style(style.Width(40), style.Height(40))
							}
							ui.Textf("%04X", entry.ID).
								Style(style.FontSize(components.FontAnnotation), style.FontFeatures("tnum"))
						})
				}).
					Key("portraits-grid").
					Style(style.Grow(1)).
					Label(locales.PortraitTable()).
					Disabled(page.state.Busy)
			} else {
				columns := []ui.TableColumn{
					{
						ID:    "preview",
						Title: "",
						Width: 38,
						Fixed: true,
					},
					{
						ID:    "id",
						Title: "ID",
						Width: 48,
						Fixed: true,
					},
					{
						ID:    "name",
						Title: locales.PortraitUses(),
					},
				}
				binding.Table(&page.list, columns, len(page.rows), func(row, col int) {
					entry := page.rows[row]
					switch col {
					case 0:
						thumb := page.thumbnail(entry)
						if thumb != nil {
							ui.Image(thumb).Style(style.Width(28), style.Height(28))
						} else {
							ui.Box().Style(style.Width(28), style.Height(28))
						}
					case 1:
						ui.Textf("%04X", entry.ID).
							Style(style.FontFeatures("tnum"), style.FontSize(components.FontCaption))
					case 2:
						name := entry.Name
						if name == "" {
							name = portraitKind(entry)
						}
						ui.Text(name).Style(style.SingleLine(true))
					}
				}).
					Style(style.Grow(1)).
					Label(locales.PortraitTable()).
					Disabled(page.state.Busy)
			}
			components.RecordCount(len(page.rows))
		})
}

func portraitKind(entry portrait.Entry) string {
	if entry.Empty {
		return locales.PortraitEmpty()
	}
	if entry.ClassCard {
		return locales.PortraitClassCard()
	}
	return locales.PortraitFace()
}

func (page *Page) viewFor(id int) *viewState {
	v := page.views[id]
	if v == nil {
		v = &viewState{
			markers:    true,
			part:       1,
			zoom:       2,
			drafts:     make(map[string]*numberDraft),
			blinkValue: -1,
		}
		page.views[id] = v
	}
	return v
}

func (page *Page) load(id int) {
	if page.portrait != nil && page.portrait.Entry.ID == id &&
		page.portrait.Current(page.state.Session.Portraits) {
		return
	}
	page.portrait, page.err = page.state.Session.Portraits.Read(id)
	page.frameKey = ""
	page.mini, page.sheet = nil, nil
	if page.portrait != nil {
		if page.portrait.Mini != nil {
			page.mini = ui.NewBitmap(page.portrait.Mini)
			page.mini.Pixelated()
		}
		if page.portrait.Sheet != nil {
			page.sheet = ui.NewBitmap(page.portrait.Sheet)
			page.sheet.Pixelated()
		}
	}
}

func (page *Page) detail() {
	c := ui.Current()
	if page.err != nil || page.selected < 0 || page.selected >= len(page.rows) {
		page.editor.Deactivate()
		components.EmptyPane(locales.NoResults())
		return
	}
	entry := page.rows[page.selected]
	ref := graphics.Ref{
		Kind: graphics.Portrait,
		ID:   entry.ID,
	}
	page.editor.SetTarget(page.state, ref)
	page.load(entry.ID)
	if page.err != nil || page.portrait == nil {
		ui.Column().Style(style.Padding(16), style.Gap(8)).Children(func() {
			components.InlineError(page.err)
			page.editor.RenderButtons(page.state, ref, page.actions)
			page.editor.RenderPreview(page.state)
		})
		return
	}
	p, v := page.portrait, page.viewFor(entry.ID)
	available := components.ContentWidth(page.state, page.sidebar.Width(), 0)
	t := ui.Untrack(c.Theme)
	name := entry.Name
	status := ""
	if name == "" {
		name = portraitKind(entry)
	} else {
		status = portraitKind(entry)
	}
	ui.Column().
		Key(entry.ID).
		Style(style.Width(style.Fill), style.Height(style.Fill)).
		Children(func() {
			ui.Column().Key("header-wrap").
				Style(style.NoShrink(true), style.Padding(12, 16, 0, 16)).
				Children(func() {
					help := ""
					if len(p.Fields) > 0 {
						help = locales.Label("portrait_grid_help")
					}
					components.PageHeader(components.PageHeaderOptions{
						ID:           fmt.Sprintf("%04X", entry.ID),
						Title:        name,
						Status:       status,
						StatusAccent: style.Palette.TextMuted,
						Help:         help,
						Actions: func() {
							if page.sheet != nil {
								page.editor.RenderButtons(
									page.state,
									graphics.Ref{
										Kind: graphics.Portrait,
										ID:   entry.ID,
									},
									page.actions,
								)
							}
						},
					})
				})
			if available >= 780 {
				components.SplitPane(
					available,
					components.SplitPaneOptions{
						Breakpoint:     780,
						SecondaryWidth: 300,
						NoGap:          true,
						FillHeight:     true,
					},
					func(_ float32) {
						binding.ScrollView("workspace").
							Style(style.Grow(1), style.Padding(16), style.Gap(14)).
							Children(func() {
								page.workspace(p, v)
							})
					},
					func(_ float32) {
						binding.ScrollView("inspector").
							Style(style.Grow(1), style.Padding(16), style.Gap(16), style.Background(components.BrowserSurface(t)), style.BorderColor(style.Palette.Border), style.BorderWidth(0, 0, 0, 1)).
							Children(func() {
								page.inspector(p, v)
							})
					},
				)
			} else {
				binding.ScrollView("narrow").
					Style(style.Grow(1), style.Padding(16), style.Gap(16)).
					Children(func() {
						page.workspace(p, v)
						ui.Column().Key("inspector-narrow").
							Style(style.Width(style.Percent(100)), style.MinWidth(0), style.Gap(16), style.Padding(14, 0, 0, 0), style.BorderColor(style.Palette.Border), style.BorderWidth(1, 0, 0, 0)).
							Children(func() {
								page.inspector(p, v)
							})
					})
			}
		})
}
