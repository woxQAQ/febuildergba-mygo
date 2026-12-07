package worldmaps

import (
	"fmt"
	"image"

	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/worldmap"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

type backgroundState struct {
	request     *worldmap.Background
	draft       *worldmap.BackgroundDraft
	plan        *worldmap.BackgroundPlan
	image       *image.RGBA
	preview     bool
	err         error
	shownImage  *image.RGBA
	shownBitmap *ui.Bitmap
}

func (p *Page) SetBackgroundActions(
	importPNG func(*worldmap.Background, func(*worldmap.BackgroundDraft, error)),
	exportPNG func(*worldmap.Background),
) {
	p.importBackground, p.exportBackground = importPNG, exportPNG
}

func (p *Page) backgroundFiles(c *ui.Context) {
	tone := worldmap.BackgroundTone(p.backgroundTone)
	b, e := p.backgrounds[p.backgroundTone], p.state.Session.WorldMap
	exportLabel, importLabel := locales.WorldmapExportBackground(), locales.WorldmapImportBackground()
	if tone == worldmap.Darkened {
		exportLabel, importLabel = locales.WorldmapExportDarkBackground(), locales.WorldmapImportDarkBackground()
	}
	ui.Row(c.Key("background-files")).Wrap().Gap(8).Children(func() {
		ui.Button(c.Key("export-background"), exportLabel).
			Disabled(p.state.Busy || p.exportBackground == nil).
			OnClick(func() {
				source, err := e.Background(tone)
				b.err = err
				if err == nil {
					p.exportBackground(source)
				}
			})
		ui.Button(c.Key("import-background"), importLabel).
			Disabled(p.state.Busy || p.importBackground == nil).
			OnClick(func() {
				source, err := e.Background(tone)
				b.err = err
				if err != nil {
					return
				}
				session, tab := p.state.Session, p.tab
				b.request = source
				p.importBackground(
					source,
					func(draft *worldmap.BackgroundDraft, err error) {
						if p.state.Session != session ||
							p.backgrounds[tone] != b || b.request != source || p.tab != tab ||
							worldmap.BackgroundTone(
								p.backgroundTone,
							) != tone {
							return
						}
						b.request = nil
						if !source.Current(e) {
							return
						}
						b.err = err
						if err != nil || draft == nil {
							return
						}
						b.draft, b.image, b.preview = draft, draft.Image(), true
						b.plan, b.err = e.PlanBackground(draft)
						p.state.Report("editor.operation", b.err)
						p.imagesOpen = false
						p.imageFiles.Focus()
					},
				)
			})
	})
}

func (p *Page) backgroundPreview(c *ui.Context) {
	tone := worldmap.BackgroundTone(p.backgroundTone)
	b, e := p.backgrounds[p.backgroundTone], p.state.Session.WorldMap
	if b.err == nil && b.draft == nil {
		return
	}
	components.ReviewSurface(c.Key("background-preview")).Gap(6).Children(func() {
		components.InlineError(c, b.err)
		if b.draft == nil {
			return
		}
		stale := !b.draft.Current(e)
		if stale {
			components.StaleBanner(c.Key("stale"), locales.AssetImportStale())
		}
		scope := locales.WorldmapBackgroundScope()
		if tone == worldmap.Darkened {
			scope = locales.WorldmapDarkBackgroundScope()
		}
		ui.Text(c, scope).FontSize(components.FontCaption)
		previewLabel, applyLabel := locales.WorldmapPreviewBackground(), locales.WorldmapApplyBackground()
		if tone == worldmap.Darkened {
			previewLabel, applyLabel = locales.WorldmapPreviewDarkBackground(), locales.WorldmapApplyDarkBackground()
		}
		ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Checkbox(c.Key("preview-background"), &b.preview, previewLabel).
				Disabled(p.state.Busy || stale)
			ui.PrimaryButton(c.Key("apply-background"), applyLabel).
				Disabled(p.state.Busy || stale || !b.plan.Current(e)).
				OnClick(func() {
					b.err = p.state.Edit(
						func() error {
							return e.ApplyBackground(b.plan)
						},
					)
					if b.err == nil {
						p.state.Session.Refresh()
						p.state.HistoryEpoch++
						p.backgrounds[tone] = &backgroundState{}
						p.imageFiles.Focus(c)
					}
				})
			ui.Button(c.Key("cancel-background"), locales.Cancel()).
				Disabled(p.state.Busy).
				OnClick(func() {
					p.backgrounds[tone] = &backgroundState{}
					p.imageFiles.Focus(c)
				})
			if b.plan != nil {
				added := b.plan.Appended()
				ui.Text(c, fmt.Sprintf("+%d B", added.End-added.Start)).
					FontSize(components.FontCaption).
					Font("monospace").
					TextColor(c.Theme().TextMuted)
			}
		})
	})
}
