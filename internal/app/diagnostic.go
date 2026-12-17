package app

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
	"github.com/woxQAQ/febuildergba-mygo/internal/pages"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// diagnosticWindow is one scan window per ROM. It keeps its own report: a rescan
// replaces it whole, so the list never mixes two document revisions.
type diagnosticWindow struct {
	window *mygo.Window
	page   *pages.DiagnosticView
}

// openDiagnostic shows the scan window for the owner's ROM, opening it the first
// time. The scan runs when the window is built, which is why no background work
// is needed: it reads one snapshot and takes well under a tenth of a second.
func (m *application) openDiagnostic(owner *mygo.Window) *diagnosticWindow {
	a := m.windows[owner]
	if a == nil || a.Editor.Session == nil {
		return nil
	}
	if tool := m.diagnosticWindows[owner]; tool != nil {
		tool.window.Show()
		tool.window.Focus()
		tool.page.Reload()
		return tool
	}
	page := pages.NewDiagnosticView(a.Editor)
	page.OpenOwner = func(resource romwrite.Owner) bool {
		workspace := m.windows[owner]
		if workspace == nil || !workspace.OpenOwner(resource) {
			return false
		}
		workspace.Refresh()
		owner.Focus()
		return true
	}
	page.OpenHex = func(address, length int) {
		if viewer := m.openHexEditor(owner); viewer != nil {
			viewer.page.Open(address, length)
		}
	}
	tool := &diagnosticWindow{
		page: page,
	}
	win := mygo.NewWindow(mygo.WindowOptions{
		Width:     1000,
		Height:    640,
		MinWidth:  760,
		MinHeight: 420,
		Title:     locales.Diagnostic(),
		Content: ui.View(func() {
			page.View()
		}),
	})
	tool.window = win
	m.diagnosticWindows[owner] = tool
	win.OnClosed(func() {
		if m.diagnosticWindows[owner] == tool {
			delete(m.diagnosticWindows, owner)
		}
	})
	win.Show()
	return tool
}
