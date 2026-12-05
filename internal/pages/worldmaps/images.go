package worldmaps

import (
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
		ui.Text(c, locales.WorldmapUnavailable()).Padding(16)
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
	ui.Scroll(c.Key("worldmap-images-page")).
		Fill().
		MinWidth(0).
		Padding(16).
		Gap(14).
		Children(func() {
			ui.Column(c.Key("images-header")).
				Gap(4).
				Padding(0, 0, 10, 0).
				BorderWidth(0, 0, 1, 0).
				BorderColor(c.Theme().Border).
				Children(func() {
					ui.Text(c, locales.WorldmapImagesTab()).
						FontSize(components.FontSectionTitle).
						Bold().
						Role(ui.RoleHeading).
						Level(1)
					ui.Text(c, locales.WorldmapImageDrafts()).
						FontSize(components.FontCaption).
						TextColor(c.Theme().TextMuted)
				})
			ui.Row(c.Key("image-tools")).
				Wrap().
				Gap(8).
				AlignItems(ui.Center).
				Children(func() {
					ui.Tabs(c.Key("background-tone"), &p.backgroundTone, locales.WorldmapDaytime(), locales.WorldmapDarkened()).
						Label(locales.WorldmapBackgroundTone()).
						Disabled(p.state.Busy).
						OnChange(p.cancelBackgroundImports)
				})
			if bgErr != nil {
				ui.Text(c, components.ErrorText(bgErr)).
					FontSize(components.FontCaption).
					TextColor(c.Theme().Danger)
			} else if b.shownBitmap != nil {
				t := c.Theme()
				ui.Box(c.Key("worldmap-bg-stage")).
					AlignSelf(ui.Start).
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
			ui.Column(c.Key("image-file-actions")).Gap(12).Children(func() {
				p.backgroundFiles(c)
				p.backgroundPreview(c)
				p.roadTilesetFiles(c)
				p.roadTilesetPreview(c)
			})
		})
}
