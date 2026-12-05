package components

import (
	"strings"

	"github.com/egoist/mygo/ui"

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
	choose ui.Handle
	menu   ui.Handle
}

func (view *DialogueContent) ChooseHandle() *ui.Handle {
	return &view.choose
}

func (view *DialogueContent) MenuHandle() *ui.Handle {
	return &view.menu
}

func (view *DialogueContent) FocusChoose() {
	view.choose.Focus()
}

func (view *DialogueContent) RenderMenu(
	c *ui.Context,
	disabled bool,
	build func(*ui.Menu),
) {
	ActionButton(c, icons.Lucide.Ellipsis(), locales.QuoteContentActions()).
		Bind(&view.menu).Disabled(disabled).PopoverMenuButton(build)
}

// DialogueEmptyText overrides the empty-state copy when the owner has more
// context than "no content", such as a script taking over the dialog.
func (view *DialogueContent) Render(
	c *ui.Context,
	state *editor.State,
	id uint32,
	disabled bool,
	overrideEmpty string,
	actions DialogueActions,
) {
	disabled = disabled || state.Busy
	empty := overrideEmpty
	ui.Column(c).Gap(10).Children(func() {
		ui.Row(c.Key("actions")).
			Wrap().
			Gap(8).
			AlignItems(ui.Center).
			Children(func() {
				ui.Text(c, locales.QuoteText()).FontSize(FontPanelTitle).Bold()
				if id != 0 {
					ui.Textf(c, "%04X", id).
						FontFeatures("tnum").
						TextColor(c.Theme().TextMuted)
				}
				ui.Box(c).Grow(1)
				if id != 0 {
					label := actions.EditLabel
					if label == "" {
						label = locales.QuoteEditText()
					}
					ui.Button(c, label).
						Disabled(disabled || id > 65535 || actions.Edit == nil).
						OnClick(actions.Edit)
				}
				if actions.Choose != nil {
					label := locales.QuoteChangeText()
					if id == 0 {
						label = locales.QuoteSetText()
					}
					ui.Button(c, label).Bind(&view.choose).
						Disabled(disabled).OnClick(actions.Choose)
				}
				if actions.Menu != nil {
					view.RenderMenu(c.Key("more"), disabled, actions.Menu)
				}
			})
		if id == 0 {
			if empty == "" {
				empty = locales.QuoteNoContent()
			}
			ui.Text(c, empty).TextColor(c.Theme().TextMuted)
			return
		}
		if id > 65535 {
			ui.Text(c, locales.GameInvalidValue()).TextColor(c.Theme().Danger)
			return
		}
		value, err := state.Session.Texts.Value(uint16(id))
		if err != nil {
			ui.Text(c, ErrorText(err)).TextColor(c.Theme().Danger)
			return
		}
		body := value.Plain
		if strings.TrimSpace(body) == "" {
			body = locales.QuoteControlOnly()
		}
		t := c.Theme()
		height := min(
			float32(360),
			max(float32(88), float32(strings.Count(body, "\n")+1)*20+24),
		)
		ui.Scroll(c.Key("body")).Height(height).Padding(10, 14).
			Background(StageSurface(t)).
			Border(1, t.Border).
			Radius(t.Radius).
			Label(locales.QuoteReadingPreview()).Children(func() {
			ui.Text(c, body).MaxWidth(560).Selectable()
		})
	})
}
