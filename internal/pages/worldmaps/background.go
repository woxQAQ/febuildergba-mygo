package worldmaps

import (
	"image"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/worldmap"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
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

func (p *Page) backgroundFiles() {
	tone := worldmap.BackgroundTone(p.backgroundTone)
	b, e := p.backgrounds[p.backgroundTone], p.state.Session.WorldMap
	exportLabel, importLabel := locales.WorldmapExportBackground(), locales.WorldmapImportBackground()
	if tone == worldmap.Darkened {
		exportLabel, importLabel = locales.WorldmapExportDarkBackground(), locales.WorldmapImportDarkBackground()
	}
	ui.Row().
		Key("background-files").
		Style(style.Wrap(true), style.Gap(8)).
		Children(func() {
			ui.Button(exportLabel).Key("export-background").
				Disabled(p.state.Busy || p.exportBackground == nil).
				OnClick(binding.Action(func() {
					source, err := e.Background(tone)
					b.err = err
					if err == nil {
						p.exportBackground(source)
					}
				}))
			ui.Button(importLabel).Key("import-background").
				Disabled(p.state.Busy || p.importBackground == nil).
				OnClick(binding.Action(func() {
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
				}))
		})
}

func (p *Page) backgroundPreview() {
	tone := worldmap.BackgroundTone(p.backgroundTone)
	b, e := p.backgrounds[p.backgroundTone], p.state.Session.WorldMap
	if b.err == nil && b.draft == nil {
		return
	}
	components.ReviewSurface().Style(style.Gap(6)).Children(func() {
		components.InlineError(b.err)
		if b.draft == nil {
			return
		}
		stale := !b.draft.Current(e)
		if stale {
			components.StaleBanner(locales.AssetImportStale())
		}
		scope := locales.WorldmapBackgroundScope()
		if tone == worldmap.Darkened {
			scope = locales.WorldmapDarkBackgroundScope()
		}
		ui.Text(scope).Style(style.FontSize(components.FontCaption))
		previewLabel, applyLabel := locales.WorldmapPreviewBackground(), locales.WorldmapApplyBackground()
		if tone == worldmap.Darkened {
			previewLabel, applyLabel = locales.WorldmapPreviewDarkBackground(), locales.WorldmapApplyDarkBackground()
		}
		ui.Row().
			Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).
			Children(func() {
				binding.Checkbox(&b.preview, previewLabel).
					Key("preview-background").
					Disabled(p.state.Busy || stale)
				ui.PrimaryButton(applyLabel).Key("apply-background").
					Disabled(p.state.Busy || stale || !b.plan.Current(e)).
					OnClick(binding.Action(func() {
						b.err = p.state.ApplyDraft(
							func() error {
								return e.ApplyBackground(b.plan)
							},
						)
						if b.err == nil {
							p.state.Session.Refresh()

							p.backgrounds[tone] = &backgroundState{}
							p.imageFiles.Focus()
						}
					}))
				ui.Button(locales.Cancel()).Key("cancel-background").
					Disabled(p.state.Busy).
					OnClick(binding.Action(func() {
						p.backgrounds[tone] = &backgroundState{}
						p.imageFiles.Focus()
					}))
				if b.plan != nil {
					added := b.plan.Appended()
					ui.Textf("+%d B", added.End-added.Start).
						Style(style.FontSize(components.FontCaption), style.Font("monospace"), style.TextColor(style.Palette.TextMuted))
				}
			})
	})
}
