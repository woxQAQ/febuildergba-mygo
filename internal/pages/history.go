package pages

import (
	"runtime"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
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
func (h *navHistory) record(
	page workspacePage,
	state components.NavState,
) bool {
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

func (w *Workspace) syncNavigation(recordTab int) {
	c := ui.Current()
	state := w.pageNavState(recordTab)
	w.navHistory.record(w.page, state)
	fullKey := string(w.page) + "\x00" + state.Key
	if fullKey != w.lastNavKey {
		w.lastNavKey = fullKey
		// Page selection may settle after the header has mounted.
		crumbs := w.crumbs
		c.Post(func() {
			if w.crumbs == crumbs {
				crumbs.Set(fullKey)
			}
		})
	}
}

func (w *Workspace) historyButtons() {
	backTip := locales.WorkspaceBack() + " (Alt+←)"
	fwdTip := locales.WorkspaceForward() + " (Alt+→)"
	if runtime.GOOS == "darwin" {
		backTip = locales.WorkspaceBack() + " (⌘[)"
		fwdTip = locales.WorkspaceForward() + " (⌘])"
	}
	ui.Row().Key("nav-history-buttons").
		Style(style.Gap(2), style.Align(style.Center), style.NoShrink(true)).
		Children(func() {
			components.GhostIconButton(
				icons.Lucide.ChevronLeft(),
				locales.WorkspaceBack(),
				!w.CanGoBack() || w.Editor.Busy,
			).Style(style.Width(26), style.Height(26)).
				Tooltip(backTip).
				OnClick(binding.Action(w.GoBack))
			components.GhostIconButton(
				icons.Lucide.ChevronRight(),
				locales.WorkspaceForward(),
				!w.CanGoForward() || w.Editor.Busy,
			).Style(style.Width(26), style.Height(26)).
				Tooltip(fwdTip).
				OnClick(binding.Action(w.GoForward))
		})
}

func (w *Workspace) headerBreadcrumbs(recordTab int) {
	nav := w.pageNavState(recordTab)

	labels := make([]string, 0, 1+len(nav.Crumbs))
	actions := make([]func(), 0, 1+len(nav.Crumbs))

	labels = append(labels, locales.Label(string(w.page)))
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

	ui.Breadcrumbs(labels, func(chosen int) {
		if chosen >= 0 && chosen < len(actions) && actions[chosen] != nil &&
			!w.Editor.Busy {
			actions[chosen]()
		}
		binding.Changed()
	}).Key("path").Style(style.MinWidth(0), style.Shrink(1), style.FontSize(components.FontCaption)).Label(locales.WorkspaceBreadcrumbs())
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
		w.supports.OpenUnit(0)
	case worldMapPage:
		w.worldmap.Open(0)
	case songsPage:
		w.songs.Open(0)
	}
}
