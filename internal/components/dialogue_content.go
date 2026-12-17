package components

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

// DialogueActions supplies operations for the displayed reference. The owner
// decides whether editing first requires applying a pending domain draft.
type DialogueActions struct {
	EditLabel string
	Edit      func()
	Choose    func()
	Menu      func(*ui.Menu)
}

// DialogueContent owns the shared reading layout and stable action identities.
// Domain drafts and resource selection remain owned by the surrounding page.
type DialogueContent struct {
	choose ui.Element
	menu   ui.Element
}

func (view *DialogueContent) ChooseHandle() *ui.Element {
	return &view.choose
}

func (view *DialogueContent) MenuHandle() *ui.Element {
	return &view.menu
}

func (view *DialogueContent) FocusChoose() {
	view.choose.Focus()
}

func (view *DialogueContent) RenderMenu(
	disabled bool,
	build func(*ui.Menu),
) {
	ActionButton(icons.Lucide.Ellipsis(), locales.QuoteContentActions()).
		Ref(&view.menu).Disabled(disabled).PopoverMenuButton(build)
}

// DialogueEmptyText overrides the empty-state copy when the owner has more
// context than "no content", such as a script taking over the dialog.
func (view *DialogueContent) Render(
	state *editor.State,
	id uint32,
	disabled bool,
	overrideEmpty string,
	actions DialogueActions,
) {
	c := ui.Current()
	disabled = disabled || state.Busy
	empty := overrideEmpty
	ui.Column().Style(style.Gap(10)).Children(func() {
		ui.Row().Key("actions").
			Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).
			Children(func() {
				ui.Text(locales.QuoteText()).
					Style(style.FontSize(FontPanelTitle), style.FontWeight(style.Bold))
				if id != 0 {
					ui.Textf("%04X", id).
						Style(style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted))
				}
				ui.Box().Style(style.Grow(1))
				if id != 0 {
					label := actions.EditLabel
					if label == "" {
						label = locales.QuoteEditText()
					}
					ui.Button(label).
						Disabled(disabled || id > 65535 || actions.Edit == nil).
						OnClick(binding.Action(actions.Edit))
				}
				if actions.Choose != nil {
					label := locales.QuoteChangeText()
					if id == 0 {
						label = locales.QuoteSetText()
					}
					ui.Button(label).Ref(&view.choose).
						Disabled(disabled).
						OnClick(binding.Action(actions.Choose))
				}
				if actions.Menu != nil {
					view.RenderMenu(disabled, actions.Menu)
				}
			})
		if id == 0 {
			if empty == "" {
				empty = locales.QuoteNoContent()
			}
			ui.Text(empty).Style(style.TextColor(style.Palette.TextMuted))
			return
		}
		if id > 65535 {
			ui.Text(locales.GameInvalidValue()).
				Style(style.TextColor(style.Palette.Danger))
			return
		}
		value, err := state.Session.Texts.Value(uint16(id))
		if err != nil {
			ui.Text(ErrorText(err)).Style(style.TextColor(style.Palette.Danger))
			return
		}
		body := value.Plain
		if strings.TrimSpace(body) == "" {
			body = locales.QuoteControlOnly()
		}
		t := ui.Untrack(c.Theme)
		height := min(
			float32(360),
			max(float32(88), float32(strings.Count(body, "\n")+1)*20+24),
		)
		binding.ScrollView("body").
			Style(style.Height(height), style.Padding(10, 14), style.Background(StageSurface(t)), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(t.Radius)).
			Label(locales.QuoteReadingPreview()).
			Children(func() {
				ui.Text(body).Style(style.MaxWidth(560)).Selectable()
			})
	})
}
