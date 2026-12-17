package components

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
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
	search    ui.Element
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

func (choice *TextChoice) close() {
	choice.open = false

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
	state *editor.State,
	task TextChoiceTask,
) {
	c := ui.Current()
	if !choice.open {
		return
	}
	field := task.Field
	if field == "" {
		field = locales.QuoteText()
	}
	width, height := c.Size().Peek().Width, c.Size().Peek().Height
	open := ui.NewSignal(choice.open)
	ui.Dialog(open, func(panel ui.Element) {
		panel.Key(choice)
		var currentErr error = rom.ErrStale
		if task.Check != nil {
			currentErr = task.Check()
		}
		ui.Column().
			Style(style.Width(min(float32(560), max(float32(0), width-64))), style.Gap(12)).
			Children(func() {
				ui.Text(locales.TextChoiceTitle(field)).
					Style(style.FontSize(FontPanelTitle), style.FontWeight(style.Bold))
				if currentErr != nil {
					ui.Text(ErrorText(currentErr)).
						Style(style.TextColor(style.Palette.Danger))
				}
				ui.ScrollView().
					Style(style.MaxHeight(max(float32(100), height-200)), style.Gap(8)).
					Children(func() {
						TextReference(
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
							Ref(&choice.search)
						if choice.selected != choice.initial &&
							task.ChangedNotice != "" {
							ui.Text(task.ChangedNotice).
								Style(style.TextColor(style.Palette.Warning))
						}
					})
				readErr := choice.read(state)
				var selectionErr error
				if readErr == nil && choice.selected <= 65535 &&
					task.Validate != nil {
					selectionErr = task.Validate(uint16(choice.selected))
				}
				if choice.err != nil {
					ui.Text(ErrorText(choice.err)).
						Style(style.TextColor(style.Palette.Danger))
				} else if selectionErr != nil && currentErr == nil && choice.selected != 0 {
					ui.Text(ErrorText(selectionErr)).
						Style(style.TextColor(style.Palette.Danger))
				}
				ui.Row().Style(style.Gap(8)).Children(func() {
					label := locales.TextChoiceUse()
					if choice.selected == 0 && selectionErr == nil {
						label = locales.TextChoiceClear()
					}
					ui.PrimaryButton(label).
						Disabled(state.Busy || currentErr != nil || readErr != nil || selectionErr != nil || task.Choose == nil).
						OnClick(binding.Action(func() {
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
								choice.close()
							}
						}))
					ui.Button(locales.Cancel()).
						OnClick(binding.Action(func() {
							choice.close()
						}))
				})
			})
	})
	ui.Watch(open.Get, func(shown, was bool) {
		if !shown && was {
			choice.close()
			binding.Changed()
		}
	})
}
