package worldmaps

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/worldmap"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

// viewImages dedicates a top-level tab to world-map daytime/darkened backgrounds
// and road tileset PNG export/replace so image management is immediately
// discoverable instead of buried inside a specific route's detail view.
func (p *Page) viewImages(c *ui.Context) {
	if !p.state.Session.WorldMap.Available() {
		components.EmptyPane(c, locales.WorldmapUnavailable())
		return
	}
	tone := worldmap.BackgroundTone(p.backgroundTone)
	b := p.backgrounds[p.backgroundTone]
	shown, bgErr := p.state.Session.WorldMap.BackgroundImage(tone)
	if b.preview && b.image != nil && b.draft.Current(p.state.Session.WorldMap) {
		shown = b.image
	}
	if shown != nil && (b.shownBitmap == nil || b.shownImage != shown) {
		b.shownImage = shown
		b.shownBitmap = ui.NewBitmap(shown).Pixelated()
	}
	available := components.ContentWidth(c, p.state, 0, 32)
	ui.Scroll(c.Key("worldmap-images-page")).
		Fill().
		MinWidth(0).
		Padding(16).
		Gap(14).
		Children(func() {
			components.PageHeader(c.Key("images-header"), components.PageHeaderOptions{
				Title: locales.WorldmapImagesTab(),
				Help: strings.Join([]string{
					locales.WorldmapImageDrafts(),
					locales.WorldmapBackgroundFormat(),
					locales.WorldmapDarkBackgroundFormat(),
					locales.WorldmapRoadTilesetFormat(),
				}, "\n\n"),
			})
			components.SplitPane(
				c.Key("images-split"),
				available,
				components.SplitPaneOptions{
					Breakpoint:        840,
					PrimaryRatio:      0.55,
					PrimaryMinWidth:   400,
					SecondaryMinWidth: 320,
					Gap:               20,
				},
				func(leftWidth float32) {
					ui.Column(c.Key("background-section")).Gap(10).Children(func() {
						components.CanvasToolbar(
							c.Key("bg-toolbar"),
							func() {
								ui.Segmented(c.Key("background-tone"), &p.backgroundTone, locales.WorldmapDaytime(), locales.WorldmapDarkened()).
									Label(locales.WorldmapBackgroundTone()).
									Disabled(p.state.Busy).
									OnChange(p.cancelBackgroundImports)
							},
							func() {
								p.backgroundFiles(c)
							},
						)
						if bgErr != nil {
							components.InlineError(c, bgErr)
						} else if b.shownBitmap != nil {
							t := c.Theme()
							ui.ScrollHorizontal(c.Key("worldmap-bg-stage")).
								Width(min(float32(worldmap.MapWidth+18), max(120, leftWidth))).
								MaxWidthPercent(100).
								Padding(8).
								Background(components.StageSurface(t)).
								Border(1, t.Border).
								Radius(t.Radius).
								Shrink(0).
								Children(func() {
									ui.Image(c.Key("worldmap-bg-preview"), b.shownBitmap).
										Size(worldmap.MapWidth, worldmap.MapHeight).
										Shrink(0).
										Label(locales.WorldmapBackgroundTone())
								})
						}
						p.backgroundPreview(c)
					})
				},
				func(_ float32) {
					ui.Column(c.Key("road-tileset-section")).Gap(10).Children(func() {
						components.SectionHeader(c, locales.WorldmapRoadTools(), "", nil)
						p.roadTilesetFiles(c)
						p.roadTilesetPreview(c)
					})
				},
			)
		})
}
