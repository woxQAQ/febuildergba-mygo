package quotes

import (
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/quote"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
	"github.com/woxQAQ/febuildergba-mygo/rom"
)

// textNavigation binds a preview's follow-up action to the selected record.
type textNavigation struct {
	row uint64
	id  uint16
}

type dialogueTextChoice struct {
	view  components.TextChoice
	entry *tableState
	row   uint64
}

// dialogueBody shares the normal text workflow. Native death conditions and
// script-reference editing remain specific to their owning operation.
func (p *Page) dialogueBody(
	c *ui.Context,
	entry *tableState,
	index int,
	disabled bool,
) {
	row := entry.rows[index]
	textID, textErr := entry.draft.Value(index, quote.Text)
	script, scriptErr := entry.draft.Value(index, quote.Script)
	empty := ""
	if script != 0 {
		empty = locales.QuoteUsingScript()
	} else if defeatTable(entry.draft.Kind()) && p.state.Session.Quotes.SilentDeath() {
		empty = locales.DefeatSilent()
	}
	actions := components.DialogueActions{}
	if entry.draft.Modified() {
		actions.EditLabel = locales.QuoteApplyThenEdit()
	}
	if textErr == nil {
		actions.Choose = func() {
			p.beginTextChoice(entry, row.ID)
		}
		if !entry.invalid() && p.openText != nil {
			actions.Edit = func() {
				p.editDialogueText(entry, textID)
			}
		}
	}
	if defeatTable(entry.draft.Kind()) {
		actions.Menu = func(menu *ui.Menu) {
			p.defeatMenu(menu, entry, index, disabled)
		}
	} else if scriptErr == nil || textID != 0 {
		actions.Menu = func(menu *ui.Menu) {
			p.battleContentMenu(menu, entry, index, disabled)
		}
	}
	p.dialog.Render(c, p.state, textID, disabled, empty, actions)
	if defeatTable(entry.draft.Kind()) {
		p.defeatDetails(c.Key("death-details"), entry, index, disabled)
	} else if scriptErr == nil && (script != 0 || entry.scripts[row.ID]) {
		for _, field := range entry.draft.Fields() {
			if field.ID == quote.Script {
				p.field(
					c.Key(field.ID),
					entry,
					field,
					disabled,
					240,
					true,
				)
			}
		}
	}
}

func (p *Page) battleContentMenu(
	menu *ui.Menu,
	entry *tableState,
	index int,
	disabled bool,
) {
	if _, err := entry.draft.Value(index, quote.Script); err == nil &&
		menu.Item(locales.QuoteLinkScript()).Disabled(disabled).Chosen() {
		entry.scripts[entry.rows[index].ID] = true
	}
	textID, err := entry.draft.Value(index, quote.Text)
	if menu.Item(locales.QuoteClearText()).
		Disabled(disabled || err != nil || textID == 0).
		Chosen() {
		p.state.SetErr(entry.draft.Set(index, quote.Text, 0))
		entry.preview, entry.editText = nil, nil
		p.dialog.FocusChoose()
	}
}

func (p *Page) editDialogueText(entry *tableState, id uint32) {
	if p.state.Busy || p.state.Session == nil || id == 0 || id > 65535 ||
		p.openText == nil ||
		p.drafts[entry.draft.Kind()] != entry ||
		!entry.draft.Current(p.state.Session.Quotes) ||
		entry.invalid() {
		return
	}
	if !entry.draft.Modified() {
		p.openText(uint16(id))
		return
	}
	index := entry.index()
	if index < 0 {
		return
	}
	entry.preview, entry.err = p.state.Session.Quotes.Plan(entry.draft)
	p.state.Report("quote.preview", entry.err)
	if entry.err == nil {
		entry.editText = &textNavigation{
			row: entry.rows[index].ID,
			id:  uint16(id),
		}
	}
}

func (p *Page) textChoiceIndex(choice *dialogueTextChoice) (int, error) {
	entry := choice.entry
	if p.state.Session == nil || entry.draft == nil ||
		p.drafts[entry.draft.Kind()] != entry ||
		!entry.draft.Current(p.state.Session.Quotes) {
		return -1, rom.ErrStale
	}
	for index, row := range entry.draft.Entries() {
		if row.ID == choice.row {
			return index, nil
		}
	}
	return -1, rom.ErrStale
}

func (p *Page) beginTextChoice(entry *tableState, row uint64) {
	if p.state.Busy {
		return
	}
	choice := &dialogueTextChoice{
		entry: entry,
		row:   row,
	}
	index, err := p.textChoiceIndex(choice)
	if err != nil {
		p.state.SetErr(err)
		return
	}
	id, err := entry.draft.Value(index, quote.Text)
	if err != nil {
		p.state.SetErr(err)
		return
	}
	choice.view.Open(id, p.dialog.FocusChoose)
	p.textChoice = choice
}

func (p *Page) textChoiceView(c *ui.Context) {
	choice := p.textChoice
	if choice == nil {
		return
	}
	choice.view.Render(c, p.state, components.TextChoiceTask{
		Check: func() error {
			_, err := p.textChoiceIndex(choice)
			return err
		},
		Choose: func(id uint16) error {
			index, err := p.textChoiceIndex(choice)
			if err != nil {
				return err
			}
			entry := choice.entry
			if err := entry.draft.Set(
				index,
				quote.Text,
				uint32(id),
			); err != nil {
				return err
			}
			entry.preview, entry.err, entry.editText = nil, nil, nil
			delete(entry.inputs, fieldKey{choice.row, quote.Text})
			return nil
		},
	})
	if !choice.view.IsOpen() {
		p.textChoice = nil
	}
}
