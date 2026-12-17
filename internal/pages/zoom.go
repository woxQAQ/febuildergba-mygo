package pages

import (
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
)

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

func (w *Workspace) zoomShortcuts() {
	ui.Shortcut(ui.Cmd, ui.KeyEqual, binding.Action(w.ZoomIn))
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyEqual, binding.Action(w.ZoomIn))
	ui.Shortcut(ui.Cmd, ui.KeyMinus, binding.Action(w.ZoomOut))
	ui.Shortcut(ui.Cmd, ui.Key0, binding.Action(w.ResetZoom))
}
