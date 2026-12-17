package chapters

import (
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
)

// mapWorkspace places the map beside its controls on wide viewports and stacks
// them vertically when narrow so neither pane is squeezed behind an outer
// horizontal scrollbar.
func mapWorkspace(
	width float32,
	mapView, controls func(),
) {
	mapWorkspaceMeasured(
		width,
		func(_ float32) {
			if mapView != nil {
				mapView()
			}
		},
		func(_ float32) {
			if controls != nil {
				controls()
			}
		},
	)
}

// mapWorkspaceMeasured behaves like mapWorkspace while passing the computed
// width of each pane so nested adaptive grids size themselves accurately.
func mapWorkspaceMeasured(
	width float32,
	mapView, controls func(float32),
) {
	components.SplitPane(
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
				mapView(mapWidth)
			}
		},
		func(controlsWidth float32) {
			if controls != nil {
				controls(controlsWidth)
			}
		},
	)
}
