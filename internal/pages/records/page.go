// Package records owns record navigation, table settings and batch editing.
package records

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/maps"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

type pane struct {
	query       string
	sidebar     components.Sidebar
	selected    int
	visible     []records.Row
	initialized bool
	list        ui.ListState
	chosen      ui.Selection[int]
	layout      layoutDraft
	batch       batchDraft
}

type Page struct {
	state      *editor.State
	panes      []pane
	tab        int
	form       *form
	thumbnails components.Thumbnails
	selectKind func(records.Kind)
	itemMode   int
	icons      itemIconState
	assets     components.AssetActions
}

func New(
	state *editor.State,
	openHex func(int, int),
	openText func(uint16),
	selectKind func(records.Kind),
	assets components.AssetActions,
) *Page {
	a := &Page{
		state:      state,
		selectKind: selectKind,
		assets:     assets,
		panes:      make([]pane, len(records.Kinds)),
	}
	a.form = newForm(state, openHex, openText, a.Open)
	a.form.openItemIcon = a.openItemIcon
	return a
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

func (a *Page) SetMapTilesetActions(
	importConfig func(*maps.TilesetConfig, func(*maps.TilesetDraft, error)),
	exportConfig func(*maps.TilesetConfig),
) {
	a.form.chapter.SetTilesetActions(importConfig, exportConfig)
}

func (a *Page) SetMapPaletteActions(
	importPNG func(*maps.Palette, maps.PaletteSection, func(*maps.PaletteDraft, error)),
	exportPNG func(*maps.Palette, maps.PaletteSection),
) {
	a.form.chapter.SetPaletteActions(importPNG, exportPNG)
}

func (a *Page) SetMapGraphicsActions(
	importPNG func(*maps.Graphics, maps.GraphicsImport, func(*maps.GraphicsDraft, error)),
	exportPNG func(*maps.Graphics, int),
) {
	a.form.chapter.SetGraphicsActions(importPNG, exportPNG)
}

func (a *Page) Reset() {
	a.panes = make([]pane, len(records.Kinds))
	a.tab = 0
	a.itemMode = 0
	a.icons = itemIconState{
		generation: a.icons.generation + 1,
	}
	a.form.Reset()
	a.thumbnails = components.Thumbnails{}
}

func (a *Page) Deactivate() {
	a.form.chapter.Deactivate()
	a.form.textChoice = nil
	a.icons.target = nil
	a.icons.imageEditor.Deactivate()
	for index := range a.panes {
		a.panes[index].layout.move = nil
		a.panes[index].layout.grow = nil
	}
}

func (a *Page) View(c *ui.Context, tab int) {
	if a.tab != tab {
		a.panes[a.tab].layout.move = nil
		a.panes[a.tab].layout.grow = nil
	}
	a.tab = tab
	if records.Kinds[tab] != records.Items {
		a.icons.target = nil
		a.icons.imageEditor.Deactivate()
	}
	if records.Kinds[tab] != records.Chapters {
		a.form.chapter.Deactivate()
	}
	pane := &a.panes[tab]
	initial := components.SidebarWide
	if records.Kinds[tab] == records.Units ||
		records.Kinds[tab] == records.Classes {
		initial = components.SidebarCompact
	}
	pane.sidebar.Render(
		c,
		a.state,
		initial,
		func() {
			if records.Kinds[tab] == records.Items {
				a.itemNavigation(c)
			} else {
				a.records(c)
			}
		},
		func() {
			if records.Kinds[tab] == records.Items &&
				a.itemMode == itemIconTable {
				a.iconDetails(c)
			} else {
				a.details(c)
			}
		},
	)
}

// Footer supplies table controls to the application status bar.
func (a *Page) Footer(c *ui.Context) {
	if a.state.Session == nil ||
		(records.Kinds[a.tab] == records.Items && a.itemMode == itemIconTable) {
		return
	}
	a.tableLayout(c)
}

func (a *Page) details(c *ui.Context) {
	kind := records.Kinds[a.tab]
	table := a.state.Session.Records.Table(kind)
	if table == nil {
		a.form.textChoice = nil
		return
	}
	if table.Err != nil {
		a.form.textChoice = nil
		ui.Text(c, components.ErrorText(table.Err)).
			Padding(16).
			TextColor(c.Theme().Danger)
		return
	}
	rows := a.panes[a.tab].visible
	ids := a.panes[a.tab].selectedIDs(rows)
	if len(ids) > 1 {
		a.form.textChoice = nil
		a.batchEditor(c, table, ids)
		return
	}
	selected := a.panes[a.tab].selected
	if len(rows) == 0 || selected < 0 || selected >= len(rows) {
		a.form.textChoice = nil
		components.EmptyPane(c, locales.NoResults())
		return
	}
	a.form.View(c, kind, rows[selected], table, a.panes[a.tab].sidebar.Width())
}

func (a *Page) rows() []records.Row {
	if a.state.Session == nil || a.tab >= len(a.panes) {
		return nil
	}
	table := a.state.Session.Records.Table(records.Kinds[a.tab])
	if table == nil || table.Err != nil {
		return nil
	}
	query := strings.ToLower(strings.TrimSpace(a.panes[a.tab].query))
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

func (a *Page) records(c *ui.Context) {
	pane := &a.panes[a.tab]
	ui.Column(c.Key(a.tab)).FillWidth().Grow(1).MinWidth(0).MinHeight(0).Gap(8).Padding(12).Children(func() {
		if components.TextDraft(
			a.state,
			ui.SearchField(c.Key("search"), &pane.query).
				Placeholder(locales.Search()).
				Label(locales.Search()).
				Disabled(a.state.Busy),
		).Changed() {
			pane.chosen.Clear()
			pane.initialized = false
			pane.list = ui.ListState{}
		}
		selectedID := -1
		if pane.selected >= 0 && pane.selected < len(pane.visible) {
			selectedID = pane.visible[pane.selected].ID
		}
		rows := a.rows()
		pane.visible = rows
		pane.selected = -1
		for index, row := range rows {
			if row.ID == selectedID {
				pane.selected = index
				break
			}
		}
		if pane.selected < 0 && len(rows) > 0 {
			pane.selected = 0
		}
		if !pane.initialized && len(rows) > 0 {
			pane.chosen.Add(rows[pane.selected].ID)
			pane.initialized = true
		}
		pane.list.Selected = &pane.selected
		pane.list.Selection = &pane.chosen
		pane.list.Key = func(i int) any {
			return rows[i].ID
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
		ui.Table(c, &pane.list, cols, len(rows), func(row, col int) {
			if col == 0 {
				ui.Textf(c, "%02X", rows[row].ID).FontFeatures("tnum")
			} else {
				kind := records.Kinds[a.tab]
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					switch kind {
					case records.Units:
						portrait := a.thumbnails.Portrait(
							thumbnailSources(a.state),
							rows[row].ID,
						)
						if portrait.Available() {
							portrait.View(c, 28, rows[row].Name)
						} else {
							ui.Box(c).Size(28, 28).Shrink(0)
						}
					case records.Classes:
						standing := a.thumbnails.Standing(
							thumbnailSources(a.state),
							rows[row].ID,
						)
						ui.Row(c).Size(22, 22).Shrink(0).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
							standing.Inline(c, 22, rows[row].Name)
						})
					case records.Items:
						if iconID, err := a.state.Session.Records.Value(
							records.Items,
							rows[row].ID,
							"icon_id",
						); err == nil {
							preview := a.iconSource().preview(a, int(iconID))
							if preview != nil && preview.bitmap != nil {
								ui.Image(c, preview.bitmap).Size(20, 20).Shrink(0)
							} else {
								ui.Box(c).Size(20, 20).Shrink(0)
							}
						}
					}
					ui.Text(c, rows[row].Name).SingleLine().Grow(1).MinWidth(0)
				})
			}
		}).Grow(1).MinHeight(0).Label(locales.Label(string(records.Kinds[a.tab])))
		components.RecordCount(c, len(rows))
	})
}

func (a *Page) SetDefeatView(view func(*ui.Context, int, float32)) {
	a.form.defeatView = view
}

func (a *Page) OpenDefeat(id int) {
	a.Open(records.Units, id)
	a.form.selectProfileTab(records.Units, id, profileDefeatTab)
}

func (a *Page) SetSupportTalkOpener(open func(int, int)) {
	a.form.openSupportTalk = open
}

func (a *Page) OpenSupport(id int) {
	a.Open(records.Units, id)
	a.form.selectProfileTab(records.Units, id, profileSupportTab)
}

func (a *Page) SetPortraitOpener(open func(int)) {
	a.form.SetPortraitOpener(open)
}

func (a *Page) SetScriptOpener(open func(int, int)) {
	a.form.SetScriptOpener(open)
}

func (a *Page) OpenMapChange(chapter, id int) {
	a.Open(records.Chapters, chapter)
	a.form.OpenMapChange(chapter, id)
}

func (a *Page) OpenShop(chapter, location int) {
	a.Open(records.Chapters, chapter)
	a.form.OpenShop(chapter, location)
}

func (a *Page) OpenDeployment(chapter, site int) {
	a.Open(records.Chapters, chapter)
	a.form.OpenDeployment(chapter, site)
}

func (a *Page) Open(kind records.Kind, id int) {
	for index := range a.panes {
		a.panes[index].layout.move = nil
	}
	if kind == records.Items {
		a.itemMode = itemRecords
		a.icons.target = nil
		a.icons.imageEditor.Deactivate()
	}
	for i, k := range records.Kinds {
		if k != kind {
			continue
		}
		table := a.state.Session.Records.Table(kind)
		if table == nil || table.Err != nil {
			a.state.SetErr(edit.ErrLayout)
			return
		}
		for index, row := range table.Rows {
			if row.ID == id {
				a.tab = i
				a.selectKind(kind)
				a.panes[i].query = ""
				a.panes[i].visible = table.Rows
				a.panes[i].selected = index
				a.panes[i].chosen.Clear()
				a.panes[i].chosen.Add(id)
				a.panes[i].list.ScrollTo(index, ui.Center)
				return
			}
		}
	}
	a.state.SetErr(edit.ErrField)
}

// NavState reports the selected record, icon slot or sub-tab for workspace
// breadcrumbs and Back/Forward history.
func (a *Page) NavState(tab int) components.NavState {
	if a.state.Session == nil || tab < 0 || tab >= len(records.Kinds) {
		return components.NavState{}
	}
	kind := records.Kinds[tab]
	if kind == records.Items && a.itemMode == itemIconTable {
		iconID := -1
		if a.icons.selected >= 0 && a.icons.selected < len(a.icons.visible) {
			iconID = a.icons.visible[a.icons.selected]
		}
		crumbs := []components.NavCrumb{
			{
				Label: locales.ItemIconTable(),
			},
		}
		if iconID >= 0 {
			crumbs = append(crumbs, components.NavCrumb{
				Label: fmt.Sprintf("%02X", iconID),
			})
		}
		capturedID := iconID
		return components.NavState{
			Key:    fmt.Sprintf("item_icons/%d", iconID),
			Crumbs: crumbs,
			Restore: func() {
				a.itemMode = itemIconTable
				a.icons.target = nil
				a.icons.query = ""
				a.iconSource()
				a.icons.visible = a.icons.rows()
				for i, id := range a.icons.visible {
					if id == capturedID {
						a.icons.selected = i
						a.icons.list.ScrollTo(i, ui.Center)
						break
					}
				}
			},
		}
	}
	p := &a.panes[tab]
	rows := p.visible
	if len(rows) == 0 {
		table := a.state.Session.Records.Table(kind)
		if table != nil && table.Err == nil {
			rows = table.Rows
		}
	}
	if ids := p.selectedIDs(rows); len(ids) > 1 {
		return components.NavState{
			Key: fmt.Sprintf("%s/batch", kind),
			Crumbs: []components.NavCrumb{
				{
					Label: locales.BatchTitle(len(ids)),
				},
			},
			Restore: func() {
				a.selectKind(kind)
			},
		}
	}
	if len(rows) == 0 || p.selected < 0 || p.selected >= len(rows) {
		return components.NavState{
			Restore: func() {
				if kind == records.Items {
					a.itemMode = itemRecords
				}
				a.selectKind(kind)
			},
		}
	}
	row := rows[p.selected]
	recordLabel := fmt.Sprintf("%02X · %s", row.ID, row.Name)
	if strings.TrimSpace(row.Name) == "" {
		recordLabel = fmt.Sprintf("%02X", row.ID)
	}
	switch kind {
	case records.Units, records.Classes:
		table := a.state.Session.Records.Table(kind)
		tabs := profileTabs(table)
		entry := a.form.profileFor(kind, row.ID)
		secIdx := min(max(0, entry.section), len(tabs)-1)
		secTab := tabs[secIdx]
		rowID := row.ID
		return components.NavState{
			Key: fmt.Sprintf("%s/%d/%d", kind, rowID, secTab.id),
			Crumbs: []components.NavCrumb{
				{
					Label: recordLabel,
					OnClick: func() {
						a.form.selectProfileTab(kind, rowID, profileAbilitiesTab)
					},
				},
				{
					Label: secTab.label,
				},
			},
			Restore: func() {
				a.Open(kind, rowID)
				a.form.selectProfileTab(kind, rowID, secTab.id)
			},
		}
	case records.Chapters:
		rowID := row.ID
		mode := a.form.chapter.Mode()
		return components.NavState{
			Key: fmt.Sprintf("chapters/%d/%d", rowID, mode),
			Crumbs: []components.NavCrumb{
				{
					Label: recordLabel,
					OnClick: func() {
						a.form.chapter.SetMode(0)
					},
				},
				{
					Label: a.form.chapter.ModeLabel(),
				},
			},
			Restore: func() {
				a.Open(records.Chapters, rowID)
				a.form.chapter.SetMode(mode)
			},
		}
	default:
		rowID := row.ID
		return components.NavState{
			Key: fmt.Sprintf("%s/%d", kind, rowID),
			Crumbs: []components.NavCrumb{
				{
					Label: recordLabel,
				},
			},
			Restore: func() {
				a.Open(kind, rowID)
			},
		}
	}
}
