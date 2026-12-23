package pages

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/pages/hexeditor"
)

// HexEditor owns a tool window's byte draft and history focus. Its document
// state is shared with the owning workspace.
type HexEditor struct {
	window           binding.Window
	Editor           *editor.State
	Reload           func()
	MenuStateChanged func()
	page             *hexeditor.Page
	session          *game.Session
	menuState        struct {
		text bool
		undo bool
		redo bool
		busy bool
	}
}

func NewHexEditor(source *editor.State) *HexEditor {
	state := source.NewView()
	return &HexEditor{
		Editor: state,
		page:   hexeditor.New(state),
	}
}

func (viewer *HexEditor) syncSession() {
	if viewer.session != viewer.Editor.Session {
		viewer.window.ResetSession()
		viewer.session = viewer.Editor.Session
		viewer.page.Reset()
	}
}

func (viewer *HexEditor) Open(address, length int) {
	viewer.syncSession()
	viewer.page.Open(address, length)
	viewer.Refresh()
}

func (viewer *HexEditor) Refresh() { viewer.window.Refresh() }

func (viewer *HexEditor) View() {
	components.ApplyTheme()
	components.SetupToastViewport()
	viewer.window.Mount(viewer.menu)
	viewer.window.Content(func() {
		viewer.syncSession()
		state := viewer.Editor
		ui.Column().
			Key("hex-window").
			Style(style.Width(style.Fill), style.Height(style.Fill)).
			Children(func() {
				components.ErrorBanner(state)
				components.ExternalChangeBanner(state, viewer.Reload)
				viewer.page.View()
				if state.Session != nil {
					components.DocumentStatus(state)
				}
			})
		viewer.menu(editor.HistoryClaimNone)
	})
	ui.Shortcut(ui.Cmd, ui.KeyZ, binding.Action(viewer.Editor.Undo))
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ, binding.Action(viewer.Editor.Redo))
}

func (viewer *HexEditor) menu(claim editor.HistoryClaim) {
	state := viewer.Editor
	state.HistoryClaim = claim
	state.ResolveHistoryFocus(ui.Current().FocusTakesText())
	history := state.History()
	context := struct {
		text bool
		undo bool
		redo bool
		busy bool
	}{
		text: state.TextFocused,
		undo: history.Undo != nil,
		redo: history.Redo != nil,
		busy: state.Busy,
	}
	if context != viewer.menuState {
		viewer.menuState = context
		if viewer.MenuStateChanged != nil {
			viewer.MenuStateChanged()
		}
	}
}
