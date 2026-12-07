package records

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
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
	textChoice      *itemTextChoice
	itemChoices     map[fieldKey]*itemFieldChoice
	itemIcon        ui.Handle
	chapter         chapters.Page
	profiles        map[fieldKey]*profileState
	largePreview    bool
	sidebar         float32
	openHex         func(int, int)
	openText        func(uint16)
	openScript      func(int, int)
	openPortrait    func(int)
	openItemIcon    func(int, int)
	openSupportTalk func(int, int)
	thumbnails      components.Thumbnails
	defeatView      func(*ui.Context, int, float32)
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
	a.preview = assetPreview{}
	a.itemIcon = ui.Handle{}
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
			(entry.terrain.draft.Modified() || entry.terrain.invalid()) ||
			entry.support.draft != nil &&
				(entry.support.draft.Modified() || entry.support.invalid()) {
			retained := a.profileFor(key.Kind, key.Record)
			retained.section = entry.section
			retained.terrain = entry.terrain
			retained.support = entry.support
		}
	}
}

func (a *form) View(
	c *ui.Context,
	kind records.Kind,
	row records.Row,
	table *records.Table,
	sidebar float32,
) {
	a.sidebar = sidebar
	if choice := a.textChoice; choice != nil &&
		(kind != records.Items || choice.key.Record != row.ID) {
		a.textChoice = nil
	}
	if choice := a.portraitChoice; choice != nil &&
		(choice.kind != kind || choice.record != row.ID) {
		a.portraitChoice = nil
	}
	if kind == records.Units || kind == records.Classes {
		a.profile(c, kind, row, table)
		return
	}
	if kind == records.Items {
		a.item(c, row, table)
		return
	}
	preview := a.previewFor(kind, row.ID)
	ui.Column(c.Key(fmt.Sprintf("%s-%d", kind, row.ID))).
		Fill().
		Children(func() {
			ui.Scroll(c.Key("record")).
				Grow(1).
				Padding(16).
				Gap(16).
				Children(func() {
					ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
						if preview != nil && preview.bitmap != nil {
							scale := float32(1)
							bounds := preview.resource.Image.Bounds()
							if a.largePreview {
								scale *= 2
							}
							ui.Image(c, preview.bitmap).
								Size(float32(bounds.Dx())*scale, float32(bounds.Dy())*scale).
								Label(row.Name + " " + locales.ImagePreview())
						}
						ui.Textf(c, "%02X", row.ID).
							FontFeatures("tnum").
							TextColor(c.Theme().TextMuted).Shrink(0)
						if kind == records.Chapters {
							ui.Text(c, row.Name).
								FontSize(components.FontSectionTitle).
								Bold().Role(ui.RoleHeading).Level(1).
								Tooltip(row.Name).Grow(1).
								MinWidth(0).
								SingleLine()
						} else {
							a.nameEditor(c, kind, row).Grow(1).MinWidth(0)
						}
						if preview != nil && preview.bitmap != nil {
							ui.Checkbox(c, &a.largePreview, "2×").
								Label(locales.PreviewZoom())
						}
						if kind == records.Chapters && a.openScript != nil {
							label := locales.ChapterScripts()
							ui.Button(c, "").
								Label(label).
								Tooltip(locales.ScriptChapterOpen()).
								Disabled(a.state.Busy).
								Shrink(0).
								OnClick(func() {
									a.openScript(row.ID, 0)
								}).
								Children(func() {
									components.ActionLabel(
										c,
										icons.Lucide.ScrollText(),
										label,
									)
								})
						}
					})
					if preview != nil && preview.err != nil {
						ui.Text(c, components.ErrorText(preview.err)).
							TextColor(c.Theme().TextMuted)
					}
					if row.TextError != nil {
						ui.Text(c, locales.TextError()).
							TextColor(c.Theme().TextMuted)
					}
					if kind == records.Chapters {
						available := components.ContentWidth(
							c,
							a.state,
							sidebar,
							32,
						)
						a.chapter.Render(
							c,
							a.state,
							row,
							available,
							func(c *ui.Context, controlsWidth float32) {
								a.chapterFields(c, row, table, controlsWidth)
							},
						)
					} else {
						a.descriptionEditors(c, kind, row, table)
					}
					if kind != records.Chapters {
						a.recordFields(c, kind, row, table)
					}
				})
		})
}
