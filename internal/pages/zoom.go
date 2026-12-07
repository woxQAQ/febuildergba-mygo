package pages

import "github.com/egoist/mygo/ui"

var zoomLevels = [...]int{75, 100, 125, 150}

// ZoomPercent is a window display preference, independent of map magnification.
func (w *Workspace) ZoomPercent() int {
	return zoomLevels[w.zoomLevel]
}

func (w *Workspace) CanZoomIn() bool {
	return w.zoomLevel < len(zoomLevels)-1
}

func (w *Workspace) CanZoomOut() bool {
	return w.zoomLevel > 0
}

func (w *Workspace) ZoomIn() {
	w.zoomLevel = min(w.zoomLevel+1, len(zoomLevels)-1)
}

func (w *Workspace) ZoomOut() {
	w.zoomLevel = max(w.zoomLevel-1, 0)
}

func (w *Workspace) ResetZoom() {
	w.zoomLevel = 1
}

func (w *Workspace) zoomShortcuts(c *ui.Context) {
	c.OnShortcut(ui.Cmd, ui.KeyEqual, w.ZoomIn)
	c.OnShortcut(ui.Cmd|ui.Shift, ui.KeyEqual, w.ZoomIn)
	c.OnShortcut(ui.Cmd, ui.KeyMinus, w.ZoomOut)
	c.OnShortcut(ui.Cmd, ui.Key0, w.ResetZoom)
}
