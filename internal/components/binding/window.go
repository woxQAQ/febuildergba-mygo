package binding

import (
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
)

// Window publishes the UI thread's completed actions. A command may update
// several drafts, a document and its history before returning. Post once so
// observers see all of them together, even for commands from a native menu.
type Window struct {
	context *ui.Context
	version *ui.Signal[uint64]
	pending bool
	focus   func(editor.HistoryClaim)
	active  ui.Element
	claims  map[ui.Element]editor.HistoryClaim
	editors map[*string]*textBinding
	scrolls map[any]*viewport
}

// Widgets are mounted in a single window. Drop its registry on unmount,
// including when MyGo replaces the view after a language change.
var windows = make(map[*ui.Context]*Window)

func (w *Window) Mount(focus func(editor.HistoryClaim)) {
	c := ui.Current()
	*w = Window{
		context: c,
		version: ui.NewSignal(uint64(0)),
		focus:   focus,
	}
	w.ResetSession()
	windows[c] = w
	c.Root().OnChange(w.Refresh)
	version := w.version
	ui.OnCleanup(func() {
		if w.version == version {
			delete(windows, c)
			*w = Window{}
		}
	})
}

// ResetSession separates drafts even if the next document reuses the
// same page fields, values and record IDs.
func (w *Window) ResetSession() {
	w.active = ui.Element{}
	w.claims = make(map[ui.Element]editor.HistoryClaim)
	w.editors = make(map[*string]*textBinding)
	w.scrolls = make(map[any]*viewport)
}

// Refresh schedules a view update on the UI thread.
func (w *Window) Refresh() {
	if w.context == nil || w.pending {
		return
	}
	w.pending = true
	version := w.version
	w.context.Post(func() {
		if w.version == version {
			w.pending = false
			version.Set(version.Peek() + 1)
		}
	})
}

// Toast shows a transient notification inside the mounted window.
func (w *Window) Toast(message string) {
	if w.context == nil || message == "" {
		return
	}
	w.context.Toast(message)
}

// Toast shows a transient notification in the current UI context.
func Toast(message string) {
	if message == "" {
		return
	}
	ui.Current().Toast(message)
}

// Copy copies text to the clipboard and shows a confirmation toast when message is non-empty.
func Copy(text, message string) {
	c := ui.Current()
	c.WriteClipboard(text)
	if message != "" {
		c.Toast(message)
	}
}

// PreserveFocus follows a draft across a structural layout change, such
// as switching from a split navigation rail to a compact one. MyGo carries
// the edit history itself when the tree path stays the same.
func (w *Window) PreserveFocus() {
	for draft, old := range w.editors {
		if !old.element.FocusWithin() {
			continue
		}
		start, end := old.selection()
		editors := w.editors
		c := w.context
		ui.OnFrame(func(ui.Frame) bool {
			c.Post(func() {
				next := editors[draft]
				if next != nil && next.element.Valid() &&
					!c.Root().FocusWithin() {
					next.element.Focus()
					next.restore(start, end)
				}
			})
			return false
		})
		return
	}
}

// Version tracks application changes separately from native widget state.
func (w *Window) Version() uint64 { return w.version.Get() }

func (w *Window) Content(view func()) {
	c := ui.Current()
	type content struct {
		version uint64
		size    ui.Size
		theme   *ui.Theme
		locale  string
	}
	ui.DynamicOn(
		func() content { return content{w.Version(), c.Size().Get(), c.Theme(), c.Locale()} },
		func(content) { view() },
	)
}

func Claim(input ui.Element, claim editor.HistoryClaim) ui.Element {
	if w := windows[ui.Current()]; w != nil {
		claims := w.claims
		claims[input] = claim
		ui.OnCleanup(func() { delete(claims, input) })
	}
	return input
}

func (w *Window) follow(input ui.Element) {
	if w.focus == nil {
		return
	}
	ui.Watch(input.FocusWithin, func(focused, _ bool) {
		if focused {
			w.active = input
			w.focus(w.claims[input])
		} else if w.active == input {
			w.active = ui.Element{}
			w.focus(editor.HistoryClaimNone)
		}
	})
}

// DraftFocus keeps the draft's history while stale or disabled controls
// leave the window without a focus target.
func DraftFocus(
	scope ui.Element,
	active *bool,
	state *editor.State,
	history *editor.History,
) {
	c := ui.Current()
	w := windows[c]
	if *active {
		state.DraftHistory = history
	}
	ui.Watch(
		func() bool { return scope.FocusWithin() || *active && !c.Root().FocusWithin() },
		func(inside, _ bool) {
			*active = inside
			if inside {
				state.DraftHistory = history
			} else if state.DraftHistory == history {
				state.DraftHistory = nil
			}
			// Update menu routing without unmounting a canvas that just took
			// the pointer. The release will publish any change to its draft.
			if w != nil && w.focus != nil {
				w.focus(state.HistoryClaim)
			}
		},
	)
}

type viewport struct {
	state  *ui.ScrollState
	mounts int
}

// ScrollView keeps the offset when the same pane is mounted again. A new
// record or a different page releases the old pane and its position.
func ScrollView(key any) ui.Element {
	el := ui.ScrollView().Key(key)
	w := windows[ui.Current()]
	if w == nil {
		return el
	}
	positions := w.scrolls
	v := positions[key]
	if v == nil {
		v = &viewport{state: ui.NewScrollState()}
		positions[key] = v
	}
	v.mounts++
	ui.OnCleanup(func() {
		v.mounts--
		if v.mounts == 0 {
			delete(positions, key)
		}
	})
	return el.TrackScroll(v.state)
}
