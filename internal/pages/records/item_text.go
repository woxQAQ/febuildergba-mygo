package records

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
	"github.com/woxQAQ/febuildergba-mygo/rom"
)

type itemTextChoice struct {
	view     components.TextChoice
	key      fieldKey
	session  *game.Session
	revision uint64
	layout   records.Layout
	original uint16
}

func (a *form) itemTextAction(
	c *ui.Context,
	key fieldKey,
	label string,
	id uint16,
) {
	action := &a.textReferenceDraft(key).input
	if id == 0 {
		ui.Button(c, locales.TextChoiceTitle(label)+"…").Bind(action).
			Disabled(a.state.Busy).
			OnClick(func() {
				a.beginItemTextChoice(key)
			})
		return
	}
	components.ActionButton(c, icons.Lucide.Ellipsis(), locales.ItemTextActions(label)).
		Width(26).
		Bind(action).
		Disabled(a.state.Busy).
		PopoverMenuButton(func(menu *ui.Menu) {
			if menu.Item(locales.ItemChangeText()).
				Disabled(a.state.Busy).
				Chosen() {
				a.beginItemTextChoice(key)
			}
			if menu.Item(fmt.Sprintf("%s (%04X)", locales.QuoteOpenText(), id)).
				Disabled(a.state.Busy || a.openText == nil).Chosen() {
				a.openText(id)
			}
		})
}

func (a *form) beginItemTextChoice(key fieldKey) {
	if a.state.Busy || key.Kind != records.Items {
		return
	}
	table, _, _, err := a.state.Session.Records.Resolve(
		key.Kind,
		key.Record,
		key.Field,
	)
	if err != nil {
		a.state.SetErr(err)
		return
	}
	value, err := a.state.Session.Records.Value(key.Kind, key.Record, key.Field)
	if err != nil {
		a.state.SetErr(err)
		return
	}
	if value < 0 || value > 65535 {
		a.state.SetErr(edit.ErrValue)
		return
	}
	choice := &itemTextChoice{
		key:      key,
		session:  a.state.Session,
		revision: a.state.Session.Document.State().Revision,
		layout:   table.Layout,
		original: uint16(value),
	}
	choice.view.Open(
		uint32(value),
		func() {
			a.textReferenceDraft(key).input.Focus()
		},
	)
	a.textChoice = choice
}

func (choice *itemTextChoice) current(state *editor.State) bool {
	if !choice.view.IsOpen() || state.Session != choice.session ||
		state.Session.Document.State().Revision != choice.revision {
		return false
	}
	table := state.Session.Records.Table(choice.key.Kind)
	if table == nil || table.Err != nil || table.Layout != choice.layout {
		return false
	}
	value, err := state.Session.Records.Value(
		choice.key.Kind,
		choice.key.Record,
		choice.key.Field,
	)
	return err == nil && value == int64(choice.original)
}

func (a *form) chooseItemText(c *ui.Context) {
	choice := a.textChoice
	if choice == nil {
		return
	}
	notice := ""
	if draft := a.texts[choice.key]; draft != nil &&
		draft.text != draft.original {
		notice = locales.ItemTextDiscardDraft()
	}
	choice.view.Render(c, a.state, components.TextChoiceTask{
		Field: locales.Label(
			strings.TrimSuffix(choice.key.Field, "_id"),
		),
		ChangedNotice: notice,
		Check: func() error {
			if a.textChoice != choice || !choice.current(a.state) {
				return rom.ErrStale
			}
			return nil
		},
		Choose: func(id uint16) error {
			if a.textChoice != choice || !choice.current(a.state) {
				return rom.ErrStale
			}
			if id == choice.original {
				return nil
			}
			if err := a.state.Edit(func() error {
				return a.state.Session.Records.Set(
					choice.key.Kind,
					[]int{
						choice.key.Record,
					},
					choice.key.Field,
					int64(id),
				)
			}); err != nil {
				return err
			}
			delete(a.texts, choice.key)
			return nil
		},
	})
	if !choice.view.IsOpen() {
		a.textChoice = nil
	}
}
