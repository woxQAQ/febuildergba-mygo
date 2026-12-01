package pages

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

// workspacePage names an editor independently of its position in the navigation.
// The values also identify its translated label, and record pages reuse their kind.
type workspacePage string

const (
	charactersPage workspacePage = workspacePage(records.Units)
	classesPage    workspacePage = workspacePage(records.Classes)
	itemsPage      workspacePage = workspacePage(records.Items)
	chaptersPage   workspacePage = workspacePage(records.Chapters)
	supportsPage   workspacePage = "support_editor"
	arenaPage      workspacePage = "arena_editor"
	scriptsPage    workspacePage = "script_editor"
	worldMapPage   workspacePage = "worldmap"
	shopsPage      workspacePage = "shop_entries"
	quotesPage     workspacePage = "quote_editor"
	textsPage      workspacePage = "text_editor"
	portraitsPage  workspacePage = "portrait_table"
	songsPage      workspacePage = "sound_editor"
	animationsPage workspacePage = "animation_table"
	patchesPage    workspacePage = "patch_catalog"
)

type workspaceGroup int

const (
	dataGroup workspaceGroup = iota
	scenarioGroup
	assetsGroup
	toolsGroup
	workspaceGroupCount
)

var workspaceGroups = [workspaceGroupCount][]workspacePage{
	dataGroup: {
		charactersPage,
		classesPage,
		itemsPage,
		supportsPage,
		arenaPage,
	},
	scenarioGroup: {
		chaptersPage,
		scriptsPage,
		worldMapPage,
		shopsPage,
		quotesPage,
	},
	assetsGroup: {textsPage, portraitsPage, songsPage, animationsPage},
	toolsGroup:  {patchesPage},
}

func (w *Workspace) navigation(c *ui.Context) {
	active := dataGroup
	for group, pages := range workspaceGroups {
		if slices.Contains(pages, w.page) {
			active = workspaceGroup(group)
			break
		}
	}
	worldMap := w.Editor.Session.WorldMap.Available()
	if w.page == worldMapPage && !worldMap {
		w.page = chaptersPage
	}
	w.lastPage[active] = w.page

	ui.Row(c.Key("workspace-navigation")).
		Wrap().Padding(5, 16).GapX(16).GapY(4).AlignItems(ui.Center).Shrink(0).
		Background(components.ChromeSurface(c.Theme())).
		BorderWidth(0, 0, 1, 0).BorderColor(c.Theme().Border).
		Children(func() {
			selected := int(active)
			workspaceGroupControl(c, &selected)

			group := workspaceGroup(selected)
			pages := workspaceGroups[group]
			if group == scenarioGroup && !worldMap {
				pages = slices.DeleteFunc(
					slices.Clone(pages),
					func(page workspacePage) bool {
						return page == worldMapPage
					},
				)
			}
			page := max(slices.Index(pages, w.lastPage[group]), 0)
			ui.Row(c.Key(group)).
				AlignItems(ui.Center).
				Gap(8).
				Shrink(0).
				Children(func() {
					labels := make([]string, len(pages))
					for index, destination := range pages {
						labels[index] = locales.Label(string(destination))
					}
					ui.Tabs(c.Key("workspace-pages"), &page, labels...).
						Label(locales.WorkspacePages()).Shrink(0)
					if group == toolsGroup {
						w.toolWindows(c)
					}
				})
			w.page = pages[page]
		})
}

func workspaceGroupControl(c *ui.Context, selected *int) {
	options := [workspaceGroupCount]struct {
		label string
		icon  *ui.SVG
	}{
		dataGroup:     {locales.WorkspaceData(), icons.Lucide.Database()},
		scenarioGroup: {locales.WorkspaceScenario(), icons.Lucide.Map()},
		assetsGroup:   {locales.WorkspaceAssets(), icons.Lucide.LibraryBig()},
		toolsGroup:    {locales.WorkspaceTools(), icons.Lucide.Wrench()},
	}
	parts := ui.SegmentedBase(c.Key("workspace-groups"), selected, len(options))
	t := c.Theme()
	parts.Track.Label(locales.WorkspaceNavigation()).Padding(2).Gap(2).
		Background(t.Surface).Border(1, t.Border).Radius(t.Radius).
		Children(func() {
			for index, option := range options {
				item := parts.Segment(index).
					Label(option.label).
					Padding(4, 8).
					Radius(t.Radius)
				if *selected == index {
					item.Background(t.Accent).TextColor(t.AccentText)
				} else if item.Hovered() {
					item.Background(t.SurfaceHover)
				}
				item.Children(
					func() {
						components.ActionLabel(c, option.icon, option.label)
					},
				)
			}
		})
}

func (w *Workspace) toolWindows(c *ui.Context) {
	label := locales.WorkspaceToolWindows()
	ui.Button(c.Key("tool-windows"), "").Label(label).Shrink(0).
		Children(func() {
			components.ActionLabel(c, icons.Lucide.PanelTop(), label)
			ui.Icon(c, icons.Lucide.ChevronDown()).Size(12, 12)
		}).PopoverMenuButton(func(menu *ui.Menu) {
		tools := []struct {
			label string
			open  func()
		}{
			{locales.Diagnostic(), w.Actions.OpenDiagnostics},
			{locales.HexEditor(), w.Actions.OpenHexEditor},
			{locales.LogViewer(), w.Actions.OpenLog},
		}
		for _, tool := range tools {
			if menu.Item(tool.label).
				Disabled(w.Editor.Busy || tool.open == nil).
				Chosen() {
				tool.open()
			}
		}
	})
}

func (w *Workspace) editorPage(c *ui.Context, recordTab int) {
	if recordTab < 0 {
		w.records.Deactivate()
	}
	if w.page != textsPage {
		w.texts.Deactivate()
	}
	if w.page != portraitsPage {
		w.portraits.Deactivate()
	}
	if w.page != worldMapPage {
		w.worldmap.Deactivate()
	}
	switch w.page {
	case textsPage:
		w.texts.View(c)
	case scriptsPage:
		w.scripts.View(c)
	case portraitsPage:
		w.portraits.View(c)
	case shopsPage:
		w.shops.View(c)
	case quotesPage:
		w.quotes.View(c)
	case supportsPage:
		w.supports.View(c)
	case arenaPage:
		w.arenas.View(c)
	case songsPage:
		w.songs.View(c)
	case animationsPage:
		w.animations.View(c)
	case worldMapPage:
		w.worldmap.View(c)
	case patchesPage:
		w.patches.View(c)
	default:
		w.records.View(c, recordTab)
	}
}
