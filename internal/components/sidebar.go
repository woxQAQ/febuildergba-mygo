package components

import (
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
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
	c *ui.Context,
	state *editor.State,
	initial float32,
	navigation, editor func(),
) ui.Element {
	if s.preferred == 0 {
		s.preferred = initial
	}
	width := WorkspaceWidth(c, state)
	if width != s.available {
		s.available = width
		s.shown = min(s.preferred, max(120, width-420))
	}
	return ui.Split(c, &s.shown, func() {
		t := c.Theme()
		ui.Column(c.Key("resource-browser")).Fill().MinWidth(0).MinHeight(0).
			Background(BrowserSurface(t)).Children(navigation)
	}, editor).
		SplitReset(initial).
		Grow(1).
		OnChange(func() {
			s.preferred = s.shown
		})
}
