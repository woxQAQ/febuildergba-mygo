package records

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/quote"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
	"github.com/woxQAQ/febuildergba-mygo/internal/pages/records/chapters"
)

type form struct {
	state           *editor.State
	drafts          map[fieldKey]*fieldDraft
	texts           map[fieldKey]*textDraft
	preview         assetPreview
	portraitChoice  *portraitChoice
	textChoice      *recordTextChoice
	itemChoices     map[fieldKey]*itemFieldChoice
	itemIcon        ui.Element
	chapter         chapters.Page
	profiles        map[fieldKey]*profileState
	classSection    int
	largePreview    bool
	sidebar         float32
	openHex         func(int, int)
	openText        func(uint16)
	openScript      func(int, int)
	openPortrait    func(int)
	openItemIcon    func(int, int)
	openSupport     func(int)
	openSupportTalk func(int, int)
	openQuote       func(quote.Kind, int)
	thumbnails      components.Thumbnails
	jump            func(records.Kind, int)
}

func newForm(
	state *editor.State,
	openHex func(int, int),
	openText func(uint16),
	jump func(records.Kind, int),
) *form {
	f := &form{
		state:    state,
		openHex:  openHex,
		openText: openText,
		jump:     jump,
	}
	f.chapter.SetNavigation(chapters.Navigation{
		Jump:       jump,
		OpenHex:    openHex,
		OpenText:   openText,
		OpenScript: f.openScript,
	})
	return f
}

func (a *form) SetPortraitOpener(open func(int)) {
	a.openPortrait = open
}

func (a *form) SetScriptOpener(open func(int, int)) {
	a.openScript = open
	a.chapter.SetNavigation(chapters.Navigation{
		Jump:       a.jump,
		OpenHex:    a.openHex,
		OpenText:   a.openText,
		OpenScript: a.openScript,
	})
}

func (a *form) OpenMapChange(chapter, id int) {
	a.chapter.OpenMapChange(a.state, chapter, id)
}

func (a *form) OpenShop(chapter, location int) {
	a.chapter.OpenShop(a.state, chapter, location)
}

func (a *form) OpenDeployment(
	chapter, site int,
) {
	a.chapter.OpenDeployment(a.state, chapter, site)
}

func (a *form) Reset() {
	a.ClearDrafts()
	a.profiles = nil
	a.classSection = classAbilitiesTab
	a.preview = assetPreview{}
	a.itemIcon = ui.Element{}
	a.thumbnails = components.Thumbnails{}
	a.chapter.Reset()
}

func (a *form) ClearDrafts() {
	a.portraitChoice = nil
	a.textChoice = nil
	a.itemChoices = nil
	a.drafts = nil
	a.texts = nil
	profiles := a.profiles
	a.profiles = nil
	// Layout changes invalidate resource drafts without discarding pending input.
	for key, entry := range profiles {
		if entry.terrain.draft != nil &&
			(entry.terrain.draft.Modified() || entry.terrain.invalid()) {
			retained := a.profileFor(key.Kind, key.Record)
			retained.terrain = entry.terrain
		}
	}
}

func (a *form) View(
	kind records.Kind,
	row records.Row,
	table *records.Table,
	sidebar float32,
) {
	a.sidebar = sidebar
	if choice := a.textChoice; choice != nil &&
		(choice.key.Kind != kind || choice.key.Record != row.ID) {
		a.textChoice = nil
	}
	if choice := a.portraitChoice; choice != nil &&
		(choice.kind != kind || choice.record != row.ID) {
		a.portraitChoice = nil
	}
	if kind == records.Units || kind == records.Classes {
		a.profile(kind, row, table)
		return
	}
	if kind == records.Items {
		a.item(row, table)
		return
	}
	preview := a.previewFor(kind, row.ID)
	ui.Column().Key(fmt.Sprintf("%s-%d", kind, row.ID)).
		Style(style.Width(style.Fill), style.Height(style.Fill)).
		Children(func() {
			binding.ScrollView("record").
				Style(style.Grow(1), style.Padding(16), style.Gap(16)).
				Children(func() {
					ui.Row().
						Style(style.Gap(12), style.Align(style.Center)).
						Children(func() {
							if preview != nil && preview.bitmap != nil {
								scale := float32(1)
								bounds := preview.resource.Image.Bounds()
								if a.largePreview {
									scale *= 2
								}
								ui.Image(preview.bitmap).
									Style(style.Width(float32(bounds.Dx())*scale), style.Height(float32(bounds.Dy())*scale)).
									Label(row.Name + " " + locales.ImagePreview())
							}
							ui.Textf("%02X", row.ID).
								Style(style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
							if kind == records.Chapters {
								ui.Text(row.Name).
									Style(style.FontSize(components.FontSectionTitle), style.FontWeight(style.Bold), style.Grow(1), style.MinWidth(0), style.SingleLine(true)).
									Role(ui.RoleHeading).Level(1).
									Tooltip(row.Name)
							} else {
								a.nameEditor(kind, row).
									Style(style.Grow(1), style.MinWidth(0))
							}
							if preview != nil && preview.bitmap != nil {
								binding.Checkbox(&a.largePreview, "2×").
									Label(locales.PreviewZoom())
							}
							if kind == records.Chapters && a.openScript != nil {
								label := locales.ChapterScripts()
								ui.Button("").
									Label(label).
									Tooltip(locales.ScriptChapterOpen()).
									Disabled(a.state.Busy).
									Style(style.NoShrink(true)).
									OnClick(binding.Action(func() {
										a.openScript(row.ID, 0)
									})).
									Children(func() {
										components.ActionLabel(
											icons.Lucide.ScrollText(),
											label,
										)
									})
							}
						})
					if preview != nil && preview.err != nil {
						ui.Text(components.ErrorText(preview.err)).
							Style(style.TextColor(style.Palette.TextMuted))
					}
					if row.TextError != nil {
						ui.Text(locales.TextError()).
							Style(style.TextColor(style.Palette.TextMuted))
					}
					if kind == records.Chapters {
						available := components.ContentWidth(
							a.state,
							sidebar,
							32,
						)
						a.chapter.Render(
							a.state,
							row,
							available,
							func(controlsWidth float32) {
								a.chapterFields(row, table, controlsWidth)
							},
						)
					} else {
						a.descriptionEditors(kind, row, table)
					}
					if kind != records.Chapters {
						a.recordFields(kind, row, table)
					}
				})
		})
}
