package chapters

import (
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/internal/components"
)

// mapWorkspace places the map beside its controls on wide viewports and stacks
// them vertically when narrow so neither pane is squeezed behind an outer
// horizontal scrollbar.
func mapWorkspace(
	c *ui.Context,
	width float32,
	mapView, controls func(*ui.Context),
) {
	mapWorkspaceMeasured(
		c,
		width,
		func(c *ui.Context, _ float32) {
			if mapView != nil {
				mapView(c)
			}
		},
		func(c *ui.Context, _ float32) {
			if controls != nil {
				controls(c)
			}
		},
	)
}

// mapWorkspaceMeasured behaves like mapWorkspace while passing the computed
// width of each pane so nested adaptive grids size themselves accurately.
func mapWorkspaceMeasured(
	c *ui.Context,
	width float32,
	mapView, controls func(*ui.Context, float32),
) {
	components.SplitPane(
		c.Key("map-workspace"),
		width,
		components.SplitPaneOptions{
			Breakpoint:        740,
			PrimaryRatio:      0.45,
			PrimaryMinWidth:   280,
			SecondaryMinWidth: 360,
			Gap:               16,
		},
		func(mapWidth float32) {
			if mapView != nil {
				mapView(c, mapWidth)
			}
		},
		func(controlsWidth float32) {
			if controls != nil {
				controls(c, controlsWidth)
			}
		},
	)
}
