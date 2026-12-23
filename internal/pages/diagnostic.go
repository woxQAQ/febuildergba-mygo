package pages

import (
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/pages/diagnostic"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// DiagnosticView owns a scan window. The report is a snapshot of one document
// revision, so a rescan replaces it rather than growing it.
type DiagnosticView struct {
	window    binding.Window
	Editor    *editor.State
	OpenHex   func(address, length int)
	OpenOwner func(owner romwrite.Owner) bool
	page      *diagnostic.Page
}

func NewDiagnosticView(source *editor.State) *DiagnosticView {
	state := source.NewView()
	return &DiagnosticView{
		Editor: state,
		page:   diagnostic.New(state),
	}
}

func (view *DiagnosticView) Reload() {
	view.page.Reload()
	view.window.Refresh()
}

func (view *DiagnosticView) View() {
	view.page.OpenHex = view.OpenHex
	view.page.OpenOwner = view.OpenOwner
	components.ApplyTheme()
	components.SetupToastViewport()
	view.window.Mount(nil)
	view.window.Content(view.page.View)
}
