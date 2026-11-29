package components

import (
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
	"github.com/woxQAQ/febuildergba-mygo/rom"
)

// TextChoice stages an existing text ID independently of its owner.
type TextChoice struct {
	open      bool
	initial   uint32
	selected  uint32
	reference TextReferenceState
	search    ui.Handle
	restore   func()
	err       error
}

// TextChoiceTask supplies the captured target and its domain constraints.
// ChangedNotice describes discarded input only when the reference changes.
type TextChoiceTask struct {
	Field         string
	ChangedNotice string
	Check         func() error
	Validate      func(uint16) error
	Choose        func(uint16) error
}

func (choice *TextChoice) Open(id uint32, restore func()) {
	*choice = TextChoice{
		open:     true,
		initial:  id,
		selected: id,
		restore:  restore,
	}
	choice.search.Focus()
}

func (choice *TextChoice) IsOpen() bool {
	return choice.open
}

func (choice *TextChoice) close(c *ui.Context) {
	choice.open = false
	choice.search.CancelFocus(c)
	if choice.restore != nil {
		restore := choice.restore
		choice.restore = nil
		restore()
	}
}

func (choice *TextChoice) read(state *editor.State) error {
	if choice.selected > 65535 {
		return edit.ErrValue
	}
	_, err := state.Session.Texts.Value(uint16(choice.selected))
	return err
}

// Render shares selection, readback, failure feedback and focus restoration.
// Check and Choose operate on the captured owner, never the current selection.
func (choice *TextChoice) Render(
	c *ui.Context,
	state *editor.State,
	task TextChoiceTask,
) {
	if !choice.open {
		return
	}
	field := task.Field
	if field == "" {
		field = locales.QuoteText()
	}
	width, height := c.Size()
	modal := ui.Modal(c.Key(choice), &choice.open, func() {
		var currentErr error = rom.ErrStale
		if task.Check != nil {
			currentErr = task.Check()
		}
		ui.Column(c).
			Width(min(float32(560), max(float32(0), width-64))).
			Gap(12).
			Children(func() {
				ui.Text(c, locales.TextChoiceTitle(field)).
					FontSize(FontPanelTitle).
					Bold()
				if currentErr != nil {
					ui.Text(c, ErrorText(currentErr)).
						TextColor(c.Theme().Danger)
				}
				ui.Scroll(c).
					MaxHeight(max(float32(100), height-200)).
					Gap(8).
					Children(func() {
						TextReference(
							c,
							state,
							&choice.reference,
							choice.selected,
							locales.TextChoiceSearch(),
							currentErr != nil,
							TextReferenceActions{
								Choose: func(id uint16) {
									choice.selected, choice.err = uint32(
										id,
									), nil
								},
							},
						).
							Bind(&choice.search)
						if choice.selected != choice.initial &&
							task.ChangedNotice != "" {
							ui.Text(c, task.ChangedNotice).
								TextColor(c.Theme().Warning)
						}
					})
				readErr := choice.read(state)
				var selectionErr error
				if readErr == nil && choice.selected <= 65535 &&
					task.Validate != nil {
					selectionErr = task.Validate(uint16(choice.selected))
				}
				if choice.err != nil {
					ui.Text(c, ErrorText(choice.err)).
						TextColor(c.Theme().Danger)
				} else if selectionErr != nil && currentErr == nil && choice.selected != 0 {
					ui.Text(c, ErrorText(selectionErr)).
						TextColor(c.Theme().Danger)
				}
				ui.Row(c).Gap(8).Children(func() {
					label := locales.TextChoiceUse()
					if choice.selected == 0 && selectionErr == nil {
						label = locales.TextChoiceClear()
					}
					ui.PrimaryButton(c, label).
						Disabled(state.Busy || currentErr != nil || readErr != nil || selectionErr != nil || task.Choose == nil).
						OnClick(func() {
							if state.Busy || task.Check == nil ||
								task.Choose == nil {
								return
							}
							if choice.err = task.Check(); choice.err != nil {
								return
							}
							if choice.err = choice.read(
								state,
							); choice.err != nil {
								return
							}
							if choice.selected > 65535 {
								return
							}
							id := uint16(choice.selected)
							if task.Validate != nil {
								if choice.err = task.Validate(
									id,
								); choice.err != nil {
									return
								}
							}
							choice.err = task.Choose(id)
							state.Report("text.choose", choice.err)
							if choice.err == nil {
								choice.close(c)
							}
						})
					ui.Button(c, locales.Cancel()).
						OnClick(func() {
							choice.close(c)
						})
				})
			})
	})
	if modal.Dismissed() {
		choice.close(c)
	}
}
