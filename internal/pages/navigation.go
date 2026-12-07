package pages

import (
	"runtime"
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

const (
	railExpandedWidth    float32 = 168
	railMinWidth         float32 = 136
	railMaxWidth         float32 = 280
	railCompactWidth     float32 = 48
	railAutoCompactWidth float32 = 1040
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

func workspaceGroupLabel(group workspaceGroup) string {
	switch group {
	case dataGroup:
		return locales.WorkspaceData()
	case scenarioGroup:
		return locales.WorkspaceScenario()
	case assetsGroup:
		return locales.WorkspaceAssets()
	default:
		return locales.WorkspaceTools()
	}
}

func workspacePageIcon(page workspacePage) *ui.SVG {
	switch page {
	case charactersPage:
		return icons.Lucide.User()
	case classesPage:
		return icons.Lucide.Shield()
	case itemsPage:
		return icons.Lucide.Sword()
	case supportsPage:
		return icons.Lucide.HeartHandshake()
	case arenaPage:
		return icons.Lucide.Trophy()
	case chaptersPage:
		return icons.Lucide.Map()
	case scriptsPage:
		return icons.Lucide.ScrollText()
	case worldMapPage:
		return icons.Lucide.Compass()
	case shopsPage:
		return icons.Lucide.Store()
	case quotesPage:
		return icons.Lucide.MessagesSquare()
	case textsPage:
		return icons.Lucide.FileText()
	case portraitsPage:
		return icons.Lucide.Frame()
	case songsPage:
		return icons.Lucide.AudioLines()
	case animationsPage:
		return icons.Lucide.Clapperboard()
	default:
		return icons.Lucide.Wrench()
	}
}

func (w *Workspace) railIsCompact(c *ui.Context) bool {
	if w.railOverride {
		return w.railCollapsed
	}
	width, _ := c.Size()
	return width < railAutoCompactWidth
}

func (w *Workspace) toggleRail(c *ui.Context) {
	compact := w.railIsCompact(c)
	w.railOverride = true
	w.railCollapsed = !compact
}

func (w *Workspace) clampRailSize(c *ui.Context, size float32) float32 {
	if size <= 0 {
		size = railExpandedWidth
	}
	minWidth := max(railMinWidth, c.TitleBar().Left+52)
	width, _ := c.Size()
	maxWidth := railMaxWidth
	if width > 0 {
		maxWidth = min(railMaxWidth, max(minWidth, width-540))
	}
	return min(max(size, minWidth), maxWidth)
}

func (w *Workspace) syncRailSize(c *ui.Context) float32 {
	if w.railPreferred <= 0 {
		w.railPreferred = railExpandedWidth
	}
	width, _ := c.Size()
	if w.railSize <= 0 || width != w.railAvailable {
		w.railAvailable = width
		w.railSize = w.clampRailSize(c, w.railPreferred)
	}
	return w.railSize
}

func (w *Workspace) railWidth(c *ui.Context) float32 {
	if w.Editor.Session == nil {
		return 0
	}
	if w.railIsCompact(c) {
		return railCompactWidth
	}
	return w.syncRailSize(c)
}

func (w *Workspace) sidebarFullHeight(c *ui.Context) bool {
	if w.Editor.Session == nil {
		return false
	}
	return w.railWidth(c) >= c.TitleBar().Left
}

func (w *Workspace) railToggleButton(c *ui.Context) {
	if w.Editor.Session == nil {
		return
	}
	compact := w.railIsCompact(c)
	icon := icons.Lucide.PanelLeftClose()
	if compact {
		icon = icons.Lucide.PanelLeftOpen()
	}
	shortcut := "Ctrl+\\"
	if runtime.GOOS == "darwin" {
		shortcut = "⌘\\"
	}
	label := locales.WorkspaceToggleRail()
	components.GhostIconButton(c.Key("toggle-rail"), icon, label, false).
		Tooltip(label + " (" + shortcut + ")").
		OnClick(func() {
			w.toggleRail(c)
		})
}

func (w *Workspace) navigation(c *ui.Context, fullHeight, inSplit bool) {
	worldMap := w.Editor.Session.WorldMap.Available()
	if w.page == worldMapPage && !worldMap {
		w.page = chaptersPage
	}
	compact := w.railIsCompact(c)
	railWidth := w.railWidth(c)
	t := c.Theme()

	column := ui.Column(c.Key("workspace-navigation")).
		MinHeight(0).
		Background(components.ChromeSurface(t)).
		Role(ui.RoleNavigation).
		Label(locales.WorkspacePages()).
		DragWindow()
	if inSplit {
		column.Fill().MinWidth(0)
	} else {
		column.Width(railWidth).
			Shrink(0).
			BorderWidth(0, 1, 0, 0).
			BorderColor(t.Border)
	}
	column.Children(func() {
		if fullHeight {
			bar := c.TitleBar()
			top := ui.Row(c.Key("workspace-rail-header")).
				Height(max(components.HeaderHeight, bar.Height)).
				Shrink(0).
				AlignItems(ui.Center).
				DragWindow()
			if compact {
				top.Justify(ui.Center)
			} else {
				top.Padding(0, 10, 0, bar.Left+8).Justify(ui.End)
			}
			top.Children(func() {
				w.railToggleButton(c)
			})
		}
		pagesScroll := ui.Scroll(c.Key("workspace-rail-pages")).
			Grow(1).
			MinHeight(0).
			Gap(2)
		if fullHeight {
			pagesScroll.Padding(4, 6, 8, 6)
		} else {
			pagesScroll.Padding(8, 6)
		}
		pagesScroll.Children(func() {
			for groupIndex, groupPages := range workspaceGroups {
				group := workspaceGroup(groupIndex)
				pages := groupPages
				if group == scenarioGroup && !worldMap {
					pages = slices.DeleteFunc(
						slices.Clone(pages),
						func(page workspacePage) bool {
							return page == worldMapPage
						},
					)
				}
				if len(pages) == 0 {
					continue
				}
				if groupIndex > 0 {
					if compact {
						ui.Row(c.Key(group)).
							Justify(ui.Center).
							Padding(4, 0).
							Children(func() {
								ui.Box(c).
									Width(20).
									Height(1).
									Background(t.Border)
							})
					} else {
						ui.Box(c).Height(4)
					}
				}
				if !compact {
					ui.Text(c.Key(group), workspaceGroupLabel(group)).
						Padding(3, 8, 2, 10).
						FontSize(components.FontAnnotation).
						FontWeight(600).
						TextColor(t.TextMuted).
						SingleLine()
				}
				for _, destination := range pages {
					w.railPageItem(c, destination, compact)
				}
			}
		})
		w.toolWindows(c, compact)
	})
}

func (w *Workspace) railPageItem(
	c *ui.Context,
	destination workspacePage,
	compact bool,
) {
	t := c.Theme()
	active := w.page == destination
	label := locales.Label(string(destination))
	icon := workspacePageIcon(destination)

	button := ui.ButtonBase(c.Key(destination)).
		Height(26).
		Radius(t.Radius).
		FocusRing(true).
		Label(label).
		OnClick(func() {
			w.page = destination
		})
	if compact {
		button.Width(38).AlignSelf(ui.Center).Justify(ui.Center).Tooltip(label)
	} else {
		button.WidthPercent(100).Padding(0, 8, 0, 12).Justify(ui.Start)
	}

	activeFill := t.Accent.Alpha(0.11)
	if t.Dark {
		activeFill = t.Accent.Alpha(0.20)
	}
	if active {
		button.Background(activeFill)
	} else if button.Pressed() {
		button.Background(t.SurfacePressed)
	} else if button.Hovered() {
		button.Background(t.SurfaceHover)
	}
	if active {
		accent := t.Accent
		button.DrawOver(func(p *ui.Painter, r ui.Rect) {
			barH := float32(14)
			p.Fill(
				ui.Rect{
					X: r.X + 2,
					Y: r.Y + (r.H-barH)/2,
					W: 3,
					H: barH,
				},
				accent,
				1.5,
			)
		})
	}

	iconColor := t.TextMuted
	textColor := t.Text.Mix(t.TextMuted, 0.18)
	if active {
		iconColor = t.Accent
		textColor = t.Text
	} else if button.Hovered() {
		iconColor = t.Text
		textColor = t.Text
	}

	button.Children(func() {
		if compact {
			ui.Icon(c, icon).Size(16, 16).TextColor(iconColor)
			return
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).MinWidth(0).Children(func() {
			ui.Icon(c, icon).Size(15, 15).TextColor(iconColor).Shrink(0)
			text := ui.Text(c, label).
				SingleLine().
				TextColor(textColor).
				MinWidth(0)
			if active {
				text.FontWeight(600)
			}
		})
	})
}

func (w *Workspace) toolWindows(c *ui.Context, compact bool) {
	t := c.Theme()
	hexShortcut, logShortcut := "Ctrl+Shift+H", "Ctrl+Shift+L"
	if runtime.GOOS == "darwin" {
		hexShortcut, logShortcut = "⌘⇧H", "⌘⇧L"
	}
	tools := []struct {
		key      string
		label    string
		shortcut string
		icon     *ui.SVG
		open     func()
	}{
		{
			key:   "tool-diagnostic",
			label: locales.Diagnostic(),
			icon:  icons.Lucide.Stethoscope(),
			open:  w.Actions.OpenDiagnostics,
		},
		{
			key:      "tool-hex",
			label:    locales.HexEditor(),
			shortcut: hexShortcut,
			icon:     icons.Lucide.Binary(),
			open:     w.Actions.OpenHexEditor,
		},
		{
			key:      "tool-log",
			label:    locales.LogViewer(),
			shortcut: logShortcut,
			icon:     icons.Lucide.Terminal(),
			open:     w.Actions.OpenLog,
		},
	}
	ui.Column(c.Key("tool-windows")).
		Shrink(0).
		Padding(6).
		Gap(2).
		BorderWidth(1, 0, 0, 0).
		BorderColor(t.Border).
		Children(func() {
			if !compact {
				ui.Text(c, locales.WorkspaceToolWindows()).
					Padding(2, 8, 3, 8).
					FontSize(components.FontAnnotation).
					FontWeight(600).
					TextColor(t.TextMuted).
					SingleLine()
			}
			for _, tool := range tools {
				disabled := w.Editor.Busy || tool.open == nil
				tip := tool.label
				if tool.shortcut != "" {
					tip += " (" + tool.shortcut + ")"
				}
				button := ui.ButtonBase(c.Key(tool.key)).
					Height(26).
					Radius(t.Radius).
					FocusRing(true).
					Label(tool.label).
					Tooltip(tip).
					Disabled(disabled).
					OnClick(func() {
						if tool.open != nil {
							tool.open()
						}
					})
				if compact {
					button.Width(38).AlignSelf(ui.Center).Justify(ui.Center)
				} else {
					button.WidthPercent(100).Padding(0, 8, 0, 12).Justify(ui.Start)
				}
				if !disabled {
					if button.Pressed() {
						button.Background(t.SurfacePressed)
					} else if button.Hovered() {
						button.Background(t.SurfaceHover)
					}
				}
				iconColor, textColor := t.TextMuted, t.Text.Mix(t.TextMuted, 0.22)
				if !disabled && button.Hovered() {
					iconColor, textColor = t.Text, t.Text
				}
				button.Children(func() {
					if compact {
						ui.Icon(c, tool.icon).Size(15, 15).TextColor(iconColor)
						return
					}
					ui.Row(c).Gap(8).AlignItems(ui.Center).MinWidth(0).Children(func() {
						ui.Icon(c, tool.icon).Size(14, 14).TextColor(iconColor).Shrink(0)
						ui.Text(c, tool.label).
							FontSize(components.FontCaption).
							SingleLine().
							TextColor(textColor).
							MinWidth(0)
					})
				})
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
	if w.page != animationsPage {
		w.animations.Deactivate()
	}
	if w.page != songsPage {
		w.songs.Deactivate()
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
