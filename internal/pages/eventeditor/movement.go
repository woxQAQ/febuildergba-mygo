package eventeditor

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/event"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

type movementDraft struct {
	selected  string
	command   string
	value     string
	signature string
	invalid   bool
}

var movementLabels = [...]string{
	"script_move_left",
	"script_move_right",
	"script_move_down",
	"script_move_up",
	"script_move_halt",
	"script_face_left",
	"script_face_right",
	"script_face_down",
	"script_face_up",
	"script_move_sleep",
	"script_move_bump",
	"",
	"script_move_speed",
	"script_move_camera_on",
	"script_move_camera_off",
}

func (page *Page) movement(
	draft *draftState,
	row event.ScriptInstruction,
	field event.ScriptField,
) {
	if draft.movements == nil {
		draft.movements = make(map[operandKey]*movementDraft)
	}
	key := operandKey{row.ID, field.ID}
	state := draft.movements[key]
	if state == nil {
		state = &movementDraft{}
		draft.movements[key] = state
	}
	disabled := page.state.Busy ||
		!draft.data.Current(page.state.Session.Events)
	steps, err := draft.data.Movement(draft.selected, field.ID)
	ui.Column().Key(key).Style(style.Gap(8)).Children(func() {
		components.SectionHeader(
			locales.Label(field.ID),
			"",
			nil,
		).Tooltip(locales.Label("script_movement_editor_help"))
		if err != nil {
			ui.Text(components.ErrorText(err)).
				Style(style.TextColor(style.Palette.TextMuted))
			ui.Button(locales.Label("script_movement_create")).
				Disabled(disabled).
				OnClick(binding.Action(func() {
					page.state.SetErr(draft.data.SetMovement(
						draft.selected,
						field.ID,
						[]event.ScriptMovementStep{
							{
								Command: 4,
							},
						},
					))
					draft.preview = nil
				}))
			return
		}
		var captions []string
		for index, step := range steps {
			label := locales.Label(movementLabels[step.Command])
			captions = append(captions, fmt.Sprintf("%d · %s", index+1, label))
		}
		index := slices.Index(captions, state.selected)
		if index < 0 {
			index = 0
			state.selected = captions[0]
		}
		signature := fmt.Sprintf("%v/%d", steps, index)
		if signature != state.signature {
			state.signature = signature
			state.value = strconv.Itoa(steps[index].Value)
			state.invalid = false
		}
		update := func(next []event.ScriptMovementStep, selected int) {
			page.state.SetErr(draft.data.SetMovement(
				draft.selected,
				field.ID,
				next,
			))
			draft.preview = nil
			if page.state.Err == nil {
				state.selected = ""
				if selected >= 0 && selected < len(next) {
					label := locales.Label(
						movementLabels[next[selected].Command],
					)
					state.selected = fmt.Sprintf("%d · %s", selected+1, label)
				}
			}
		}
		ui.Text(strings.Join(captions, "  →  ")).
			Style(style.FontSize(components.FontCaption))
		ui.Row().Style(style.Wrap(true), style.Gap(8)).Children(func() {
			binding.Choice(&state.selected, captions).Key("step").
				Style(style.Width(230), style.MaxWidth(style.Percent(
					100))).
				Label(locales.Label("script_movement_step")).
				Disabled(disabled)
			if steps[index].Command == 9 || steps[index].Command == 12 {
				minimum := 1
				if steps[index].Command == 12 {
					minimum = 16
				}
				control := components.TextDraft(
					page.state,
					binding.Text(&state.value, ui.TextInput).Key("value").
						Style(style.Width(100)).
						Label(locales.Label("script_movement_value")).
						Disabled(disabled).
						OnChange(func() {
							draft.preview = nil
							value, err := strconv.Atoi(state.value)
							state.invalid = err != nil || value < minimum ||
								value > 127
							if state.invalid {
								return
							}
							next := slices.Clone(steps)
							next[index].Value = value
							page.state.SetErr(draft.data.SetMovement(
								draft.selected,
								field.ID,
								next,
							))
							state.invalid = page.state.Err != nil
						}),
				)
				if state.invalid {
					control.Error(fmt.Sprintf("%d…127", minimum))
				}
			}
			components.ActionButton(icons.Lucide.Trash(), locales.ScriptDelete()).
				Disabled(disabled || index == len(steps)-1).
				OnClick(binding.Action(func() {
					next := slices.Delete(slices.Clone(steps), index, index+1)
					update(next, min(index, len(next)-1))
				}))
			components.ActionButton(icons.Lucide.ArrowUp(), locales.MoveUp()).
				Disabled(disabled || index == 0 || index == len(steps)-1).
				OnClick(binding.Action(func() {
					next := slices.Clone(steps)
					next[index-1], next[index] = next[index], next[index-1]
					update(next, index-1)
				}))
			components.ActionButton(icons.Lucide.ArrowDown(), locales.MoveDown()).
				Disabled(disabled || index >= len(steps)-2).
				OnClick(binding.Action(func() {
					next := slices.Clone(steps)
					next[index+1], next[index] = next[index], next[index+1]
					update(next, index+1)
				}))
		})
		var commands []string
		var codes []byte
		for code, label := range movementLabels {
			if label == "" || code == 4 {
				continue
			}
			commands = append(commands, locales.Label(label))
			codes = append(
				codes,
				byte(code),
			)
		}
		if !slices.Contains(commands, state.command) {
			state.command = commands[1]
		}
		ui.Row().Style(style.Wrap(true), style.Gap(8)).Children(func() {
			binding.Choice(&state.command, commands).Key("command").
				Style(style.Width(230), style.MaxWidth(style.Percent(
					100))).
				Label(locales.ScriptNewCommand()).
				Disabled(disabled)
			ui.Button(locales.Label("script_movement_insert")).
				Disabled(disabled).
				OnClick(binding.Action(func() {
					choice := slices.Index(commands, state.command)
					if choice < 0 {
						return
					}
					step := event.ScriptMovementStep{
						Command: codes[choice],
					}
					if step.Command == 9 {
						step.Value = 1
					}
					if step.Command == 12 {
						step.Value = 16
					}
					update(
						slices.Insert(slices.Clone(steps), index, step),
						index,
					)
				}))
		})
	})
}
