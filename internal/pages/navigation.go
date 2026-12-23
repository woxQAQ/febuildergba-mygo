package pages

import (
	"runtime"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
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

func (w *Workspace) railIsCompact() bool {
	c := ui.Current()
	if w.railOverride {
		return w.railCollapsed
	}
	width := c.Size().Peek().Width
	return width < railAutoCompactWidth
}

func (w *Workspace) toggleRail() {
	compact := w.railIsCompact()
	w.railOverride = true
	w.railCollapsed = !compact
}

func (w *Workspace) clampRailSize(size float32) float32 {
	c := ui.Current()
	if size <= 0 {
		size = railExpandedWidth
	}
	minWidth := max(railMinWidth, c.TitleBar().Peek().Left+52)
	width := c.Size().Peek().Width
	maxWidth := railMaxWidth
	if width > 0 {
		maxWidth = min(railMaxWidth, max(minWidth, width-540))
	}
	return min(max(size, minWidth), maxWidth)
}

func (w *Workspace) syncRailSize() float32 {
	c := ui.Current()
	if w.railPreferred <= 0 {
		w.railPreferred = railExpandedWidth
	}
	width := c.Size().Peek().Width
	if w.railSize <= 0 || width != w.railAvailable {
		w.railAvailable = width
		w.railSize = w.clampRailSize(w.railPreferred)
	}
	return w.railSize
}

func (w *Workspace) railWidth() float32 {
	if w.Editor.Session == nil {
		return 0
	}
	if w.railIsCompact() {
		return railCompactWidth
	}
	return w.syncRailSize()
}

func (w *Workspace) sidebarFullHeight() bool {
	c := ui.Current()
	if w.Editor.Session == nil {
		return false
	}
	return w.railWidth() >= c.TitleBar().Peek().Left
}

func (w *Workspace) railToggleButton() {
	if w.Editor.Session == nil {
		return
	}
	compact := w.railIsCompact()
	icon := icons.Lucide.PanelLeftClose()
	if compact {
		icon = icons.Lucide.PanelLeftOpen()
	}
	shortcut := "Ctrl+\\"
	if runtime.GOOS == "darwin" {
		shortcut = "⌘\\"
	}
	label := locales.WorkspaceToggleRail()
	components.GhostIconButton(icon, label, false).
		Tooltip(label + " (" + shortcut + ")").
		OnClick(binding.Action(func() {
			w.toggleRail()
		}))
}

func (w *Workspace) navigation(fullHeight, inSplit bool) {
	c := ui.Current()
	worldMap := w.Editor.Session.WorldMap.Available()
	if w.page == worldMapPage && !worldMap {
		w.page = chaptersPage
	}
	compact := w.railIsCompact()
	railWidth := w.railWidth()
	t := ui.Untrack(c.Theme)

	column := ui.Column().Key("workspace-navigation").
		Style(style.MinHeight(0), style.Background(components.ChromeSurface(t))).
		Role(ui.RoleNavigation).
		Label(locales.WorkspacePages()).
		DragWindow()
	if inSplit {
		column.Style(style.Width(style.Fill), style.Height(style.Fill)).
			Style(style.MinWidth(0))
	} else {
		column.Style(style.Width(railWidth)).Style(style.NoShrink(true)).
			Style(style.BorderWidth(0, 1, 0, 0), style.BorderColor(style.Palette.Border))
	}
	column.Children(func() {
		if fullHeight {
			bar := c.TitleBar().Peek()
			top := ui.Row().Key("workspace-rail-header").
				Style(style.Height(max(components.HeaderHeight, bar.Height)), style.NoShrink(true), style.Align(style.Center)).
				DragWindow()
			if compact {
				top.Style(style.Justify(style.Center))
			} else {
				top.Style(style.Padding(0, 10, 0, bar.Left+8)).
					Style(style.Justify(style.End))
			}
			top.Children(func() {
				w.railToggleButton()
			})
		}
		if !compact {
			selected := ui.NewSignal(string(w.page))
			sidebar := ui.Sidebar(selected, func() {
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
					ui.SidebarSection(
						workspaceGroupLabel(group),
						binding.Disclosure(&w.railGroupsOpen[group]),
						func() {
							for _, destination := range pages {
								ui.SidebarItem(
									string(destination),
									workspacePageIcon(destination),
									locales.Label(string(destination)),
								)
							}
						},
					).Key(group)
				}
			}).
				Key("workspace-rail-pages").
				Style(
					style.Grow(1),
					style.MinHeight(0),
					style.Width(style.Fill),
					style.Background(components.ChromeSurface(t)),
				).
				OnChange(func() {
					if next := workspacePage(selected.Peek()); next != "" && next != w.page {
						w.page = next
						binding.Changed()
					}
				})
			if fullHeight {
				sidebar.Style(style.Padding(4, 6, 8, 6))
			} else {
				sidebar.Style(style.Padding(8, 6))
			}
		} else {
			pagesScroll := binding.ScrollView("workspace-rail-pages").
				Style(style.Grow(1), style.MinHeight(0), style.Gap(2))
			if fullHeight {
				pagesScroll.Style(style.Padding(4, 6, 8, 6))
			} else {
				pagesScroll.Style(style.Padding(8, 6))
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
						ui.Row().Key(group).
							Style(style.Justify(style.Center), style.Padding(4, 0)).
							Children(func() {
								ui.Divider().Style(style.Width(20))
							})
					}
					for _, destination := range pages {
						w.railPageItem(destination, true)
					}
				}
			})
		}
		w.toolWindows(compact)
	})
}

func (w *Workspace) railPageItem(
	destination workspacePage,
	compact bool,
) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	active := w.page == destination
	label := locales.Label(string(destination))
	icon := workspacePageIcon(destination)

	button := ui.ButtonBase().Key(destination).
		Style(style.Height(26), style.Radius(t.Radius)).
		FocusRing(true).
		Label(label).
		OnClick(binding.Action(func() {
			w.page = destination
		}))
	if compact {
		button.Style(style.Width(38)).
			Style(style.AlignSelf(style.Center)).
			Style(style.Justify(style.Center)).
			Tooltip(label)
	} else {
		button.Style(style.Width(style.Percent(100))).
			Style(style.Padding(0, 8, 0, 12)).
			Style(style.Justify(style.Start))
	}

	activeFill := style.Palette.Accent.Alpha(0.11)
	if t.Dark {
		activeFill = style.Palette.Accent.Alpha(0.20)
	}
	if active {
		button.Style(style.Background(activeFill))
	} else {
		button.Style(
			style.Hover(style.Background(style.Palette.SurfaceHover)),
			style.Pressed(style.Background(style.Palette.SurfacePressed)),
		)
	}
	if active {
		accent := style.Palette.Accent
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

	iconColor := style.Palette.TextMuted
	textColor := t.Text.Mix(t.TextMuted, 0.18)
	if active {
		iconColor = style.Palette.Accent
		textColor = style.Palette.Text
	}

	button.Children(func() {
		if compact {
			ui.Icon(icon).
				Style(style.Width(16), style.Height(16), style.TextColor(iconColor))
			return
		}
		ui.Row().
			Style(style.Gap(8), style.Align(style.Center), style.MinWidth(0)).
			Children(func() {
				ui.Icon(icon).
					Style(style.Width(15), style.Height(15), style.TextColor(iconColor), style.NoShrink(true))
				text := ui.Text(label).
					Style(style.SingleLine(true), style.TextColor(textColor), style.MinWidth(0))
				if active {
					text.Style(style.FontWeight(600))
				}
			})
	})
}

func (w *Workspace) toolWindows(compact bool) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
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
	ui.Column().Key("tool-windows").
		Style(style.NoShrink(true), style.Padding(6), style.Gap(2), style.BorderColor(style.Palette.Border), style.BorderWidth(1, 0, 0, 0)).
		Children(func() {
			if !compact {
				ui.Text(locales.WorkspaceToolWindows()).
					Style(style.Padding(2, 8, 3, 8), style.FontSize(components.FontAnnotation), style.FontWeight(600), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
			}
			for _, tool := range tools {
				disabled := w.Editor.Busy || tool.open == nil
				tip := tool.label
				if tool.shortcut != "" {
					tip += " (" + tool.shortcut + ")"
				}
				button := ui.ButtonBase().Key(tool.key).
					Style(style.Height(26), style.Radius(t.Radius)).
					FocusRing(true).
					Label(tool.label).
					Tooltip(tip).
					Disabled(disabled).
					OnClick(binding.Action(func() {
						if tool.open != nil {
							tool.open()
						}
					}))
				if compact {
					button.Style(style.Width(38)).
						Style(style.AlignSelf(style.Center)).
						Style(style.Justify(style.Center))
				} else {
					button.Style(style.Width(style.Percent(100))).
						Style(style.Padding(0, 8, 0, 12)).
						Style(style.Justify(style.Start))
				}
				if !disabled {
					button.Style(
						style.Hover(
							style.Background(style.Palette.SurfaceHover),
						),
						style.Pressed(
							style.Background(style.Palette.SurfacePressed),
						),
					)
				}
				iconColor, textColor := style.Palette.TextMuted, t.Text.Mix(
					t.TextMuted,
					0.22,
				)

				button.Children(func() {
					if compact {
						ui.Icon(tool.icon).
							Style(style.Width(15), style.Height(15), style.TextColor(iconColor))
						return
					}
					ui.Row().
						Style(style.Gap(8), style.Align(style.Center), style.MinWidth(0)).
						Children(func() {
							ui.Icon(tool.icon).
								Style(style.Width(14), style.Height(14), style.TextColor(iconColor), style.NoShrink(true))
							ui.Text(tool.label).
								Style(style.FontSize(components.FontCaption), style.SingleLine(true), style.TextColor(textColor), style.MinWidth(0))
						})
				})
			}
		})
}

func (w *Workspace) editorPage(recordTab int) {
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
	switch w.page {
	case textsPage:
		w.texts.View()
	case scriptsPage:
		w.scripts.View()
	case portraitsPage:
		w.portraits.View()
	case shopsPage:
		w.shops.View()
	case quotesPage:
		w.quotes.View()
	case supportsPage:
		w.supports.View()
	case arenaPage:
		w.arenas.View()
	case songsPage:
		// Refreshing the playback position also remounts these controls.
		// Stop only when navigation takes us off the music page.
		ui.OnCleanup(func() {
			if w.page != songsPage {
				w.songs.Deactivate()
			}
		})
		w.songs.View()
	case animationsPage:
		w.animations.View()
	case worldMapPage:
		w.worldmap.View()
	case patchesPage:
		w.patches.View()
	default:
		w.records.View(recordTab)
	}
}
