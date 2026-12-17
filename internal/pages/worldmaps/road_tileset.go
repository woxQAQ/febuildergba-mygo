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

type roadTilesetState struct {
	request   *worldmap.RoadTileset
	draft     *worldmap.RoadTilesetDraft
	plan      *worldmap.RoadTilesetPlan
	image     *image.RGBA
	preview   bool
	err       error
	route     *worldmap.RouteDraft
	road      *image.RGBA
	roadInput *image.RGBA
}

func (p *Page) SetRoadTilesetActions(
	importPNG func(*worldmap.RoadTileset, func(*worldmap.RoadTilesetDraft, error)),
	exportPNG func(*worldmap.RoadTileset),
) {
	p.importRoadTileset, p.exportRoadTileset = importPNG, exportPNG
}

func (p *Page) previewRoadTileset() *worldmap.RoadTilesetDraft {
	s := p.roadTileset
	if s.preview && s.draft.Current(p.state.Session.WorldMap) {
		return s.draft
	}
	return nil
}

func (p *Page) roadTilesetFiles() {
	s, e := p.roadTileset, p.state.Session.WorldMap
	ui.Row().
		Key("road-tileset-files").
		Style(style.Wrap(true), style.Gap(8)).
		Children(func() {
			ui.Button(locales.WorldmapExportRoadTileset()).
				Key("export-road-tileset").
				Disabled(p.state.Busy || p.exportRoadTileset == nil).
				OnClick(binding.Action(func() {
					source, err := e.RoadTileset()
					s.err = err
					if err == nil {
						p.exportRoadTileset(source)
					}
				}))
			ui.Button(locales.WorldmapImportRoadTileset()).
				Key("import-road-tileset").
				Disabled(p.state.Busy || p.importRoadTileset == nil).
				OnClick(binding.Action(func() {
					source, err := e.RoadTileset()
					s.err = err
					if err != nil {
						return
					}
					session, tab := p.state.Session, p.tab
					s.request = source
					p.importRoadTileset(
						source,
						func(draft *worldmap.RoadTilesetDraft, err error) {
							if p.state.Session != session ||
								p.roadTileset != s || s.request != source || p.tab != tab {
								return
							}
							s.request = nil
							if !source.Current(e) {
								return
							}
							s.err = err
							if err != nil || draft == nil {
								return
							}
							s.draft, s.image, s.preview = draft, draft.Image(), true
							s.route, s.road, s.roadInput = nil, nil, nil
							s.plan, s.err = e.PlanRoadTileset(draft)
							p.state.Report("editor.operation", s.err)
							p.imagesOpen = false
							p.imageFiles.Focus()
							if p.routes.active != nil {
								p.routes.active.clearRoadGesture()
							}
						},
					)
				}))
		})
}

func (p *Page) roadTilesetPreview() {
	s, e := p.roadTileset, p.state.Session.WorldMap
	if s.err == nil && s.draft == nil {
		return
	}
	components.ReviewSurface().Style(style.Gap(6)).Children(func() {
		components.InlineError(s.err)
		if s.draft == nil {
			return
		}
		stale := !s.draft.Current(e)
		if stale {
			components.StaleBanner(locales.AssetImportStale())
		}
		ui.Text(locales.WorldmapRoadTilesetScope()).
			Style(style.FontSize(components.FontCaption))
		ui.Row().
			Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).
			Children(func() {
				binding.Checkbox(&s.preview, locales.WorldmapPreviewRoadTileset()).
					Key("preview-road-tileset").
					Disabled(p.state.Busy || stale)
				ui.PrimaryButton(locales.WorldmapApplyRoadTileset()).
					Key("apply-road-tileset").
					Disabled(p.state.Busy || stale || !s.plan.Current(e)).
					OnClick(binding.Action(func() {
						s.err = p.state.ApplyDraft(
							func() error {
								return e.ApplyRoadTileset(s.plan)
							},
						)
						if s.err == nil {
							p.state.Session.Refresh()

							p.roadTileset = &roadTilesetState{}
							p.imageFiles.Focus()
						}
					}))
				ui.Button(locales.Cancel()).Key("cancel-road-tileset").
					Disabled(p.state.Busy).
					OnClick(binding.Action(func() {
						p.roadTileset = &roadTilesetState{}
						p.imageFiles.Focus()
					}))
				if s.plan != nil {
					added := s.plan.Appended()
					ui.Textf("+%d B", added.End-added.Start).
						Style(style.FontSize(components.FontCaption), style.Font("monospace"), style.TextColor(style.Palette.TextMuted))
				}
			})
	})
}
