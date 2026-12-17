package components

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
)

// Standard sidebar initial widths keep the vertical split consistent when
// switching across pages instead of jumping arbitrarily.
const (
	SidebarCompact float32 = 260
	SidebarWide    float32 = 310
)

// Sidebar retains the preferred navigation width while making room for the
// editor when the window narrows, the navigation rail expands or the interface
// zoom increases.
type Sidebar struct {
	preferred float32
	shown     float32
	available float32
}

func (s *Sidebar) Width() float32 {
	return s.shown
}

func (s *Sidebar) Render(
	state *editor.State,
	initial float32,
	navigation, editor func(),
) ui.Element {
	c := ui.Current()
	if s.preferred == 0 {
		s.preferred = initial
	}
	width := WorkspaceWidth(state)
	maxShown := max(float32(160), min(float32(460), width-420))
	if width != s.available {
		s.available = width
		s.shown = min(max(160, s.preferred), maxShown)
	}
	position := ui.NewSignal(s.shown)
	return ui.Split(position, func() {
		t := ui.Untrack(c.Theme)
		ui.Column().
			Key("resource-browser").
			Style(style.Width(style.Fill), style.Height(style.Fill), style.MinWidth(0), style.MinHeight(0), style.Background(BrowserSurface(t))).
			Children(navigation)
	}, editor).
		Limits(ui.SplitLimits{FirstMin: 160, FirstMax: maxShown}).
		Reset(initial).
		Style(style.Grow(1)).
		OnChange(func() {
			s.shown = position.Peek()
			s.preferred = s.shown
		})
}
