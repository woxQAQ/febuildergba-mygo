package worldmaps

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/worldmap"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

// viewImages dedicates a top-level tab to world-map daytime/darkened backgrounds
// and road tileset PNG export/replace so image management is immediately
// discoverable instead of buried inside a specific route's detail view.
func (p *Page) viewImages() {
	c := ui.Current()
	if !p.state.Session.WorldMap.Available() {
		components.EmptyPane(locales.WorldmapUnavailable())
		return
	}
	tone := worldmap.BackgroundTone(p.backgroundTone)
	b := p.backgrounds[p.backgroundTone]
	shown, bgErr := p.state.Session.WorldMap.BackgroundImage(tone)
	if b.preview && b.image != nil &&
		b.draft.Current(p.state.Session.WorldMap) {
		shown = b.image
	}
	if shown != nil && (b.shownBitmap == nil || b.shownImage != shown) {
		b.shownImage = shown
		b.shownBitmap = ui.NewBitmap(shown).Pixelated()
	}
	available := components.ContentWidth(p.state, 0, 32)
	binding.ScrollView("worldmap-images-page").
		Style(style.Width(style.Fill), style.Height(style.Fill), style.MinWidth(0), style.Padding(16), style.Gap(14)).
		Children(func() {
			components.PageHeader(components.PageHeaderOptions{
				Title: locales.WorldmapImagesTab(),
				Help: strings.Join([]string{
					locales.WorldmapImageDrafts(),
					locales.WorldmapBackgroundFormat(),
					locales.WorldmapDarkBackgroundFormat(),
					locales.WorldmapRoadTilesetFormat(),
				}, "\n\n"),
			})
			components.SplitPane(
				available,
				components.SplitPaneOptions{
					Breakpoint:        840,
					PrimaryRatio:      0.55,
					PrimaryMinWidth:   400,
					SecondaryMinWidth: 320,
					Gap:               20,
				},
				func(leftWidth float32) {
					ui.Column().
						Key("background-section").
						Style(style.Gap(10)).
						Children(func() {
							components.CanvasToolbar(
								func() {
									binding.Segmented(&p.backgroundTone, locales.WorldmapDaytime(), locales.WorldmapDarkened()).
										Key("background-tone").
										Label(locales.WorldmapBackgroundTone()).
										Disabled(p.state.Busy).
										OnChange(p.cancelBackgroundImports)
								},
								func() {
									p.backgroundFiles()
								},
							)
							if bgErr != nil {
								components.InlineError(bgErr)
							} else if b.shownBitmap != nil {
								t := ui.Untrack(c.Theme)
								ui.ScrollView().
									Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(min(float32(worldmap.MapWidth+18), max(120, leftWidth))), style.MaxWidth(style.Percent(
										100),
									), style.Padding(8), style.Background(components.StageSurface(t)), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(t.Radius), style.NoShrink(true)).
									Key("worldmap-bg-stage").
									Children(func() {
										ui.Image(b.shownBitmap).
											Key("worldmap-bg-preview").
											Style(style.Width(worldmap.MapWidth), style.Height(worldmap.MapHeight), style.NoShrink(true)).
											Label(locales.WorldmapBackgroundTone())
									})
							}
							p.backgroundPreview()
						})
				},
				func(_ float32) {
					ui.Column().
						Key("road-tileset-section").
						Style(style.Gap(10)).
						Children(func() {
							components.SectionHeader(
								locales.WorldmapRoadTools(),
								"",
								nil,
							)
							p.roadTilesetFiles()
							p.roadTilesetPreview()
						})
				},
			)
		})
}
