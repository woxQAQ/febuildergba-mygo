package pages

import (
	"runtime"

	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

const maxNavHistory = 64

type navEntry struct {
	page    workspacePage
	key     string
	restore func()
}

// navHistory keeps a bounded Back/Forward stack of visited workspace locations.
type navHistory struct {
	entries   []navEntry
	cursor    int
	restoring bool
}

func (h *navHistory) reset() {
	h.entries = nil
	h.cursor = -1
	h.restoring = false
}

func (h *navHistory) canBack() bool {
	return h.cursor > 0 && h.cursor < len(h.entries)
}

func (h *navHistory) canForward() bool {
	return h.cursor >= 0 && h.cursor+1 < len(h.entries)
}

// record appends a new location when navigation moves away from the current
// cursor. Transient empty keys on the same page (such as an empty search filter)
// are ignored so filtering does not pollute Back/Forward history.
func (h *navHistory) record(page workspacePage, state components.NavState) bool {
	if h.restoring {
		h.restoring = false
		return false
	}
	if h.cursor >= 0 && h.cursor < len(h.entries) {
		cur := h.entries[h.cursor]
		if cur.page == page && (cur.key == state.Key || state.Key == "") {
			if cur.key == state.Key && state.Restore != nil {
				h.entries[h.cursor].restore = state.Restore
			}
			return false
		}
	}
	entry := navEntry{
		page:    page,
		key:     state.Key,
		restore: state.Restore,
	}
	if h.cursor >= 0 && h.cursor+1 < len(h.entries) {
		h.entries = h.entries[:h.cursor+1]
	}
	h.entries = append(h.entries, entry)
	if len(h.entries) > maxNavHistory {
		drop := len(h.entries) - maxNavHistory
		h.entries = append(h.entries[:0], h.entries[drop:]...)
	}
	h.cursor = len(h.entries) - 1
	return true
}

func (h *navHistory) back() (navEntry, bool) {
	if !h.canBack() {
		return navEntry{}, false
	}
	h.cursor--
	h.restoring = true
	return h.entries[h.cursor], true
}

func (h *navHistory) forward() (navEntry, bool) {
	if !h.canForward() {
		return navEntry{}, false
	}
	h.cursor++
	h.restoring = true
	return h.entries[h.cursor], true
}

// CanGoBack reports whether the workspace has a previous navigation location.
func (w *Workspace) CanGoBack() bool {
	return w.Editor.Session != nil && w.navHistory.canBack()
}

// CanGoForward reports whether the workspace has a forward navigation location.
func (w *Workspace) CanGoForward() bool {
	return w.Editor.Session != nil && w.navHistory.canForward()
}

// GoBack restores the previous visited page and record/sub-tab.
func (w *Workspace) GoBack() {
	if w.Editor.Session == nil || w.Editor.Busy {
		return
	}
	entry, ok := w.navHistory.back()
	if !ok {
		return
	}
	w.applyNavEntry(entry)
}

// GoForward restores the next visited page and record/sub-tab.
func (w *Workspace) GoForward() {
	if w.Editor.Session == nil || w.Editor.Busy {
		return
	}
	entry, ok := w.navHistory.forward()
	if !ok {
		return
	}
	w.applyNavEntry(entry)
}

func (w *Workspace) applyNavEntry(entry navEntry) {
	w.page = entry.page
	if entry.restore != nil {
		entry.restore()
	}
	w.lastNavKey = string(entry.page) + "\x00" + entry.key
}

func (w *Workspace) pageNavState(recordTab int) components.NavState {
	if recordTab >= 0 {
		return w.records.NavState(recordTab)
	}
	switch w.page {
	case supportsPage:
		return w.supports.NavState()
	case arenaPage:
		return w.arenas.NavState()
	case scriptsPage:
		return w.scripts.NavState()
	case worldMapPage:
		return w.worldmap.NavState()
	case shopsPage:
		return w.shops.NavState()
	case quotesPage:
		return w.quotes.NavState()
	case textsPage:
		return w.texts.NavState()
	case portraitsPage:
		return w.portraits.NavState()
	case songsPage:
		return w.songs.NavState()
	case animationsPage:
		return w.animations.NavState()
	case patchesPage:
		return w.patches.NavState()
	default:
		return components.NavState{}
	}
}

func (w *Workspace) syncNavigation(c *ui.Context, recordTab int) {
	state := w.pageNavState(recordTab)
	w.navHistory.record(w.page, state)
	fullKey := string(w.page) + "\x00" + state.Key
	if fullKey != w.lastNavKey {
		w.lastNavKey = fullKey
		// Trigger one immediate repaint so the breadcrumb bar reflects selection
		// changes that happened inside editorPage on this frame.
		c.After(0)
	}
}

func (w *Workspace) breadcrumbBar(c *ui.Context, recordTab int) {
	t := c.Theme()
	nav := w.pageNavState(recordTab)

	labels := make([]string, 0, 1+len(nav.Crumbs))
	actions := make([]func(), 0, 1+len(nav.Crumbs))

	pageLabel := locales.Label(string(w.page))
	labels = append(labels, pageLabel)
	actions = append(actions, func() {
		w.resetPageToRoot(recordTab)
	})
	for _, crumb := range nav.Crumbs {
		if crumb.Label == "" {
			continue
		}
		labels = append(labels, crumb.Label)
		actions = append(actions, crumb.OnClick)
	}

	backTip := locales.WorkspaceBack() + " (Alt+←)"
	fwdTip := locales.WorkspaceForward() + " (Alt+→)"
	if runtime.GOOS == "darwin" {
		backTip = locales.WorkspaceBack() + " (⌘[)"
		fwdTip = locales.WorkspaceForward() + " (⌘])"
	}

	ui.Row(c.Key("workspace-breadcrumbs")).
		Height(32).
		Padding(0, 12).
		Gap(6).
		AlignItems(ui.Center).
		Background(components.ChromeSurface(t).Mix(t.Background, 0.5)).
		BorderWidth(0, 0, 1, 0).
		BorderColor(t.Border).
		Shrink(0).
		Children(func() {
			ui.Row(c.Key("nav-history-buttons")).
				Gap(2).
				AlignItems(ui.Center).
				Shrink(0).
				Children(func() {
					components.ActionButton(
						c.Key("nav-back"),
						icons.Lucide.ChevronLeft(),
						locales.WorkspaceBack(),
					).
						Size(24, 22).
						Tooltip(backTip).
						Disabled(!w.CanGoBack() || w.Editor.Busy).
						OnClick(w.GoBack)
					components.ActionButton(
						c.Key("nav-forward"),
						icons.Lucide.ChevronRight(),
						locales.WorkspaceForward(),
					).
						Size(24, 22).
						Tooltip(fwdTip).
						Disabled(!w.CanGoForward() || w.Editor.Busy).
						OnClick(w.GoForward)
				})
			ui.Box(c).
				Width(1).
				Height(14).
				Background(t.Border).
				Shrink(0)
			chosen := len(labels) - 1
			if ui.Breadcrumbs(c.Key("path"), labels, &chosen).
				Grow(1).
				MinWidth(0).
				FontSize(components.FontCaption).
				Label(locales.WorkspaceBreadcrumbs()).
				Changed() {
				if chosen >= 0 && chosen < len(actions) && actions[chosen] != nil &&
					!w.Editor.Busy {
					actions[chosen]()
				}
			}
		})
}

func (w *Workspace) resetPageToRoot(recordTab int) {
	if recordTab >= 0 {
		kind := records.Kinds[recordTab]
		// Clicking the top page crumb in Items exits Icon mode; in Units/Classes/Chapters
		// it steps back to the default detail tab via the record crumb action.
		if kind == records.Items {
			table := w.Editor.Session.Records.Table(records.Items)
			if table != nil && table.Err == nil && len(table.Rows) > 0 {
				w.records.Open(records.Items, table.Rows[0].ID)
			}
			return
		}
		nav := w.records.NavState(recordTab)
		if len(nav.Crumbs) > 0 && nav.Crumbs[0].OnClick != nil {
			nav.Crumbs[0].OnClick()
		}
		return
	}
	switch w.page {
	case supportsPage:
		w.supports.OpenPair(0, 0)
	case worldMapPage:
		w.worldmap.Open(0)
	case songsPage:
		w.songs.Open(0)
	}
}
