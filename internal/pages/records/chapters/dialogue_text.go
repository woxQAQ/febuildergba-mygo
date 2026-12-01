package chapters

import (
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
	"github.com/woxQAQ/febuildergba-mygo/rom"
)

// A condition list uses positional indices. Its topology changes whenever rows
// are added or removed, invalidating tasks captured against the old positions.
type dialogueTextTarget struct {
	key      eventKey
	entry    *eventState
	index    int
	topology uint64
}

type dialogueTextChoice struct {
	view   components.TextChoice
	target dialogueTextTarget
}

type dialogueTextNavigation struct {
	target dialogueTextTarget
	id     uint16
	open   func(uint16)
}

func (v *Page) dialogueText(
	state *editor.State,
	target dialogueTextTarget,
) (uint16, error) {
	if state.Session == nil || state.Session != v.session ||
		v.chapter != target.key.chapter ||
		v.events[target.key] != target.entry ||
		target.entry.topology != target.topology ||
		!target.entry.data.Current(state.Session.Events) {
		return 0, rom.ErrStale
	}
	id, created := target.entry.data.Dialog(target.index)
	if !created {
		return 0, rom.ErrStale
	}
	return id, nil
}

func (v *Page) dialogueContent(
	c *ui.Context,
	state *editor.State,
	entry *eventState,
	id uint16,
) {
	target := dialogueTextTarget{
		key:      eventKey{v.chapter, entry.data.Table()},
		entry:    entry,
		index:    entry.selected,
		topology: entry.topology,
	}
	actions := components.DialogueActions{
		Choose: func() {
			if state.Busy {
				return
			}
			current, err := v.dialogueText(state, target)
			if err != nil {
				state.SetErr(err)
				return
			}
			choice := &dialogueTextChoice{
				target: target,
			}
			choice.view.Open(uint32(current), entry.content.FocusChoose)
			v.textChoice = choice
		},
	}
	if v.nav.OpenText != nil && !entry.invalid() {
		actions.Edit = func() {
			v.editDialogueText(state, target, v.nav.OpenText)
		}
	}
	if entry.data.Modified() {
		actions.EditLabel = locales.QuoteApplyThenEdit()
	}
	entry.content.Render(
		c,
		state,
		uint32(id),
		!entry.data.Current(state.Session.Events),
		"",
		actions,
	)
}

func (v *Page) dialogueChoiceView(c *ui.Context, state *editor.State) {
	choice := v.textChoice
	if choice == nil {
		return
	}
	target := choice.target
	choice.view.Render(c, state, components.TextChoiceTask{
		Field: locales.TalkText(),
		Check: func() error {
			_, err := v.dialogueText(state, target)
			return err
		},
		Validate: func(id uint16) error {
			_, err := state.Session.Events.DialogueText(id)
			return err
		},
		Choose: func(id uint16) error {
			if _, err := v.dialogueText(state, target); err != nil {
				return err
			}
			if err := target.entry.data.SetDialogue(
				target.index,
				id,
			); err != nil {
				return err
			}
			target.entry.preview, target.entry.editText = nil, nil
			return nil
		},
	})
	if !choice.view.IsOpen() {
		v.textChoice = nil
	}
}

func (v *Page) editDialogueText(
	state *editor.State,
	target dialogueTextTarget,
	open func(uint16),
) {
	if state.Busy || open == nil || target.entry.invalid() {
		return
	}
	id, err := v.dialogueText(state, target)
	if err != nil || id == 0 {
		return
	}
	entry := target.entry
	entry.preview, err = state.Session.Events.PlanConditions(entry.data)
	state.SetErr(err)
	if err == nil {
		entry.editText = &dialogueTextNavigation{
			target: target,
			id:     id,
			open:   open,
		}
	}
}

func (v *Page) checkDialogueNavigation(state *editor.State, entry *eventState) {
	next := entry.editText
	if next == nil {
		return
	}
	id, err := v.dialogueText(state, next.target)
	if err != nil || entry.preview == nil ||
		entry.selected != next.target.index ||
		id != next.id {
		entry.editText = nil
	}
}
